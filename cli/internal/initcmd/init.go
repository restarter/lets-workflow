package initcmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/restarter/lets-workflow/cli/internal/drift"
	"github.com/restarter/lets-workflow/cli/internal/gitutil"
	"github.com/restarter/lets-workflow/cli/internal/version"
)

// StepStatus is a typed enum for step result categories.
// Underlying type is string so the value is also a human-readable label.
type StepStatus string

const (
	StepOK      StepStatus = "ok"
	StepSkip    StepStatus = "skip"
	StepWarn    StepStatus = "warn"
	StepErr     StepStatus = "err"
	StepMigrate StepStatus = "migrate"
)

// DriftStateDelegated is an initcmd-local pseudo-state for the DriftReport
// JSON: the project rules copy is DELIBERATELY absent (LETS_RULES_SCOPE=user,
// rules come from the global ~/.claude/rules copy). NOT a drift.State const -
// the drift package keeps pure file-compare semantics; consumers switching
// exhaustively on canonical drift states hit their default for this value.
const DriftStateDelegated = drift.State("delegated")

// Step describes one apply step result for caller rendering.
type Step struct {
	Status  StepStatus `json:"status"`
	Message string     `json:"message"`
}

// Run executes init in linear order. Idempotent. Refuses if projectRoot is
// $HOME or filesystem root.
//
// Returns Result with Steps slice for the caller to render. Returns error only
// for hard failures (refused preconditions, write errors).
//
// Partial-completion contract: when Run returns an error mid-flight, it ALSO
// returns a Result with Steps populated for work completed so far. Callers
// should render returned Steps even on error so the user sees what was already
// done. Soft warnings (bd not found, foreign statusline) become Steps with
// status StepWarn / StepMigrate, not errors.
func Run(ctx context.Context, prefs Prefs, projectRoot, pluginRoot string) (Result, error) {
	result := NewResult(projectRoot, pluginRoot)

	if err := guardProjectRoot(projectRoot); err != nil {
		return result, err
	}

	// 0. git context (informational - cobra wrapper validated repo presence
	// before calling Run; we just surface the branch for symmetry with the
	// beads step at the end).
	if branch := gitutil.Branch(projectRoot, 2*time.Second); branch != "" {
		result.Add(Step{Status: StepOK, Message: fmt.Sprintf("git (branch: %s)", branch)})
	} else if !gitutil.HasCommits(projectRoot, 2*time.Second) {
		result.Add(Step{Status: StepOK, Message: "git (no commits yet)"})
	} else {
		result.Add(Step{Status: StepOK, Message: "git (detached HEAD)"})
	}

	// 1. .lets/ structure
	dirs := []string{
		filepath.Join(projectRoot, ".lets"),
		filepath.Join(projectRoot, ".lets", "sessions"),
		filepath.Join(projectRoot, ".lets", "reviews"),
		filepath.Join(projectRoot, ".lets", "plans"),
		filepath.Join(projectRoot, ".lets", "execution"),
		filepath.Join(projectRoot, ".lets", "cache"),
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return result, fmt.Errorf("mkdir %s: %w", d, err)
		}
	}
	if err := os.Chmod(filepath.Join(projectRoot, ".lets", "cache"), 0o700); err != nil {
		return result, err
	}
	result.Add(Step{Status: StepOK, Message: ".lets/ structure (5 dirs)"})

	// 2. .gitignore — LETS-owned paths + .mcp.json. An MCP-based tracker adapter's
	// .mcp.json can carry a secret token, and the tracker docs promise `lets init`
	// gitignores it - so we own that entry. `bd init` writes its own .beads/ entries
	// (and its own auto-generated CLAUDE.md / AGENTS.md hook block); we don't speak for it.
	// A .mcp.json git already tracks is left alone: ignoring a tracked file does
	// nothing, so a warn step names it instead.
	gi, err := EnsureGitignore(ctx, projectRoot, []string{".lets/", ".worktrees/", ".mcp.json"})
	if err != nil {
		return result, err
	}
	if len(gi.Added) > 0 {
		result.Add(Step{Status: StepOK, Message: gi.Summary()})
	} else {
		result.Add(Step{Status: StepSkip, Message: gi.Summary()})
	}
	for _, w := range gi.Warnings() {
		result.Add(Step{Status: StepWarn, Message: w})
	}

	// 3. statusline.sh migration
	if msg, err := MigrateStatuslineSh(projectRoot); err != nil {
		return result, err
	} else if msg != "" {
		result.Add(Step{Status: StepMigrate, Message: msg})
	}

	// 4. yaml→env migration (if applicable)
	if msg, did, err := MigrateYamlToEnv(projectRoot); err != nil {
		return result, err
	} else if did {
		result.Add(Step{Status: StepMigrate, Message: msg})
	} else if msg != "" {
		// Soft warning - yaml present but unreadable (permissions etc).
		result.Add(Step{Status: StepWarn, Message: msg})
	}

	// 5. .env (version-aware regenerate; RegenerateEnv decides skip vs write)
	envPath := filepath.Join(projectRoot, ".lets", ".env")
	envExists := false
	if _, err := os.Stat(envPath); err == nil {
		envExists = true
	}
	// Fresh creation requires all prefs flags - the only path that can't infer
	// values from existing .env or yaml migration.
	if !envExists {
		if prefs.Language == "" || prefs.MergeBranch == "" || prefs.PRFlow == "" {
			return result, fmt.Errorf("creating new .env requires --language, --merge-branch, --pr-flow")
		}
	}
	action, err := RegenerateEnv(envPath, prefs)
	if err != nil {
		return result, err
	}
	result.EnvAction = action
	switch action.Kind {
	case EnvCreated:
		result.Add(Step{Status: StepOK, Message: fmt.Sprintf(".lets/.env created (%s, %s, %s, %s)", version.Format(action.NewVersion), prefs.Language, prefs.MergeBranch, prefs.PRFlow)})
	case EnvSkip:
		result.Add(Step{Status: StepSkip, Message: fmt.Sprintf(".lets/.env (%s, in sync)", version.Format(action.PrevVersion))})
	case EnvRegenerated:
		msg := fmt.Sprintf(".lets/.env regenerated (%s -> %s", version.Format(action.PrevVersion), version.Format(action.NewVersion))
		if len(action.ChangedKeys) > 0 {
			msg += fmt.Sprintf(", %d keys changed", len(action.ChangedKeys))
		}
		msg += ")"
		result.Add(Step{Status: StepOK, Message: msg})
	}

	// 5b. orca.yaml when the project selects the orca launcher (a no-op otherwise).
	if step, err := EnsureOrcaYAML(projectRoot); err != nil {
		return result, err
	} else if step.Message != "" {
		result.Add(step)
	}

	// 6. .env.example always refreshes from canonical letsconfig defaults
	// (no plugin template file — Go is the single source of truth).
	examplePath := filepath.Join(projectRoot, ".lets", ".env.example")
	if err := AtomicWriteBytes(examplePath, renderEnvExample(), 0o644); err != nil {
		return result, err
	}
	result.Add(Step{Status: StepOK, Message: ".lets/.env.example (refreshed)"})

	// 7. statusLine (value-match: detect canonical command; no provenance marker).
	// A settings.json git tracks is shared with the team: the personal
	// settings.local.json takes the statusLine instead (lets-xgsei).
	steps, restart, err := ensureStatusLine(ctx, projectRoot)
	if err != nil {
		return result, err
	}
	for _, st := range steps {
		result.Add(st)
	}
	if restart {
		result.RestartHint = RestartHintText
	}

	// 8. .claude/rules/lets-rules.md (drift-aware)
	rulesSrc := filepath.Join(pluginRoot, "rules", "lets-rules.md")
	rulesDst := filepath.Join(projectRoot, ".claude", "rules", "lets-rules.md")
	rulesData, readErr := os.ReadFile(rulesSrc)
	if readErr != nil {
		// Plugin rules unreadable. Populate Drift.State explicitly so JSON consumers
		// can disambiguate "drift check ran, equal" from "drift check failed".
		result.Drift = DriftReport{Detected: false, State: drift.StatePluginUnreadable}
		result.Add(Step{Status: StepWarn, Message: fmt.Sprintf("plugin rules missing: %s", rulesSrc)})
	} else {
		dr := drift.Check(rulesSrc, rulesDst)
		result.Drift = DriftReport{
			Detected:         dr.Detected(),
			State:            dr.State,
			InstalledVersion: dr.InstalledVersion,
			PluginVersion:    dr.PluginVersion,
			Message:          drift.Message(dr),
		}
		scope := effectiveRulesScope(filepath.Join(projectRoot, ".lets", ".env"))
		if dr.State == drift.StateMissing && scope == "user" {
			// Delegated: absence of the project copy IS the target state
			// (LETS_RULES_SCOPE=user - rules come from ~/.claude/rules). Neutralize
			// the drift report - init.md renders drift.message when detected, and
			// "run /lets:init to install" would contradict the user's persisted
			// choice. Message stays empty for the same reason.
			result.Drift = DriftReport{Detected: false, State: DriftStateDelegated, PluginVersion: dr.PluginVersion}
			result.Add(Step{Status: StepSkip, Message: ".claude/rules/lets-rules.md (delegated - LETS_RULES_SCOPE=user, rules come from ~/.claude/rules)"})
		} else if dr.Detected() {
			if err := os.MkdirAll(filepath.Dir(rulesDst), 0o755); err != nil {
				return result, err
			}
			if err := AtomicWriteBytes(rulesDst, rulesData, 0o644); err != nil {
				return result, err
			}
			// Recompute drift against newly-written file. Symmetric to the
			// pre-write check; surfaces any post-write inconsistency (atomic-rename
			// oddity, frontmatter corruption) as a non-equal state instead of
			// silently lying that all is well.
			drPost := drift.Check(rulesSrc, rulesDst)
			result.Drift = DriftReport{
				Detected:         drPost.Detected(),
				State:            drPost.State,
				InstalledVersion: drPost.InstalledVersion,
				PluginVersion:    drPost.PluginVersion,
				Message:          drift.Message(drPost),
			}
			result.RestartHint = RestartHintText // installed, refreshed or updated: rules load at session start
			switch dr.State {
			case drift.StateMissing:
				result.Add(Step{Status: StepOK, Message: fmt.Sprintf(".claude/rules/lets-rules.md installed (v%s)", dr.PluginVersion)})
			case drift.StateUnknown:
				result.Add(Step{Status: StepOK, Message: fmt.Sprintf(".claude/rules/lets-rules.md refreshed (was: unparseable, now v%s)", dr.PluginVersion)})
			case drift.StateOutdated, drift.StateAhead:
				result.Add(Step{Status: StepOK, Message: fmt.Sprintf(".claude/rules/lets-rules.md updated (v%s -> v%s)", dr.InstalledVersion, dr.PluginVersion)})
			}
		} else {
			result.Add(Step{Status: StepSkip, Message: fmt.Sprintf(".claude/rules/lets-rules.md (v%s up to date)", dr.InstalledVersion)})
		}
	}

	// 8b. .claude/rules/tracker-<name>.md (conditional on the RESOLVED LETS_TRACKER)
	//
	// Read the resolved tracker from the just-written .lets/.env (Step 5) - NOT
	// prefs.Tracker. The cobra layer fills prefs.Tracker from --tracker or the
	// canonical default; mergePrefs (inside RegenerateEnv) reconciles an existing
	// project's customized LETS_TRACKER and writes the winner to .env. So .env is
	// the single source of the resolved value here, for both a fresh --tracker
	// pick and a re-init that must preserve an existing non-beads adapter.
	activeTracker := resolvedTracker(envPath)
	if tracker := activeTracker; tracker != "" {
		rulesDir := filepath.Join(projectRoot, ".claude", "rules")
		// An explicit --tracker that lost to an existing .env value on re-init:
		// surface it (mergePrefs keeps the existing adapter; --tracker is a
		// fresh-init pick). Only when the requested flag differs from the winner.
		if prefs.TrackerExplicit && prefs.Tracker != "" && prefs.Tracker != tracker {
			result.Add(Step{Status: StepWarn, Message: fmt.Sprintf("--tracker=%q ignored: existing project LETS_TRACKER=%q wins on re-init (edit .lets/.env to change it); --tracker applies to a fresh init only.", prefs.Tracker, tracker)})
		}
		if !ValidTrackerName(tracker) {
			// Never filepath.Join an unsanitized value - a hand-edited .env with
			// LETS_TRACKER=../x must not escape .claude/rules/. Fail safe.
			result.Add(Step{Status: StepWarn, Message: fmt.Sprintf("LETS_TRACKER %q is not a valid adapter name ([a-z0-9-]) - skipping tracker install", tracker)})
		} else {
			trackerSrc := filepath.Join(pluginRoot, "rules", "tracker-"+tracker+".md")
			trackerData, terr := os.ReadFile(trackerSrc)
			switch {
			case os.IsNotExist(terr):
				// No plugin-shipped source for this adapter. If the project already has
				// an installed copy in .claude/rules/, treat it as a user-authored
				// (custom) adapter - keep it and skip quietly; a shipped-set warning
				// would nag a deliberate choice. Warn only when no adapter file exists
				// at all (a likely typo in LETS_TRACKER).
				trackerDst := filepath.Join(rulesDir, "tracker-"+tracker+".md")
				if _, derr := os.Stat(trackerDst); derr == nil {
					result.Add(Step{Status: StepSkip, Message: fmt.Sprintf(".claude/rules/tracker-%s.md kept (user-authored adapter - not shipped)", tracker)})
				} else {
					result.Add(Step{Status: StepWarn, Message: fmt.Sprintf("no adapter shipped for LETS_TRACKER=%q (expected tracker-%s.md) - check the value", tracker, tracker)})
				}
			case terr != nil:
				return result, fmt.Errorf("read tracker rules %s: %w", trackerSrc, terr)
			default:
				trackerDst := filepath.Join(rulesDir, "tracker-"+tracker+".md")
				// Drop a previously-installed, plugin-shipped tracker file that is no
				// longer active (tracker switch). Whitelist-gated - user files safe.
				removed, removeFailed := CleanupShippedTrackerFiles(rulesDir, tracker)
				for _, r := range removed {
					result.Add(Step{Status: StepOK, Message: fmt.Sprintf(".claude/rules/%s removed (tracker switched to %q)", r, tracker)})
				}
				for _, f := range removeFailed {
					result.Add(Step{Status: StepWarn, Message: fmt.Sprintf("could not remove stale .claude/rules/%s - two adapters are loaded; remove it manually", f)})
				}
				dtr := drift.Check(trackerSrc, trackerDst)
				if dtr.Detected() {
					if err := os.MkdirAll(rulesDir, 0o755); err != nil {
						return result, err
					}
					if err := AtomicWriteBytes(trackerDst, trackerData, 0o644); err != nil {
						return result, fmt.Errorf("write tracker rules: %w", err)
					}
					result.RestartHint = RestartHintText // the adapter installed, refreshed or updated
					switch dtr.State {
					case drift.StateMissing:
						result.Add(Step{Status: StepOK, Message: fmt.Sprintf(".claude/rules/tracker-%s.md installed (v%s)", tracker, dtr.PluginVersion)})
					case drift.StateUnknown:
						result.Add(Step{Status: StepOK, Message: fmt.Sprintf(".claude/rules/tracker-%s.md refreshed (was: unparseable, now v%s)", tracker, dtr.PluginVersion)})
					default:
						result.Add(Step{Status: StepOK, Message: fmt.Sprintf(".claude/rules/tracker-%s.md updated (v%s -> v%s)", tracker, dtr.InstalledVersion, dtr.PluginVersion)})
					}
				} else {
					result.Add(Step{Status: StepSkip, Message: fmt.Sprintf(".claude/rules/tracker-%s.md (v%s up to date)", tracker, dtr.InstalledVersion)})
				}
				// Scaffold the optional board profile once (create-if-absent).
				if msg, berr := ScaffoldBoardOnce(pluginRoot, rulesDir, tracker); berr != nil {
					result.Add(Step{Status: StepWarn, Message: berr.Error()})
				} else if msg != "" {
					result.Add(Step{Status: StepOK, Message: msg})
				}
			}
		}
	}

	// 9. beads. A non-beads adapter implies the skip regardless of the flag -
	// `bd init` on a none (or custom) project would create a wrong-store .beads/
	// workspace. Belt-and-suspenders with init.md's $SKIP_BEADS_FLAG (the markdown
	// sets the flag as UX; the binary must be correct for direct-CLI callers too).
	switch {
	case prefs.SkipBeads:
		result.Add(Step{Status: StepSkip, Message: "beads (--skip-beads)"})
	case activeTracker != "" && activeTracker != "beads":
		result.Add(Step{Status: StepSkip, Message: fmt.Sprintf("beads (LETS_TRACKER=%s - non-beads adapter, bd init skipped)", activeTracker)})
	default:
		for _, s := range runBeadsInit(ctx, projectRoot) {
			result.Add(s)
		}
	}

	return result, nil
}

// guardProjectRoot refuses dangerous root paths.
func guardProjectRoot(root string) error {
	abs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	if abs == "/" || abs == "" {
		return fmt.Errorf("refusing to init in filesystem root: %s", abs)
	}
	if home, err := os.UserHomeDir(); err == nil && abs == home {
		return fmt.Errorf("refusing to init in $HOME: %s", abs)
	}
	return nil
}

// runBeadsInit invokes `bd init` (if bd on PATH) with 60s timeout.
//
// Detection of "already initialized" goes through `bd status` rather than
// filesystem-layout sniffing — bd's internal layout has changed before
// (.beads/dolt -> .beads/embeddeddolt/<dbname>/) and value-by-asking-bd is
// the same pattern we use for git via `git rev-parse`.
func runBeadsInit(ctx context.Context, projectRoot string) []Step {
	bdPath, err := exec.LookPath("bd")
	if err != nil {
		return []Step{{Status: StepWarn, Message: "bd (beads) not on PATH - install beads plugin"}}
	}

	// Authoritative source-of-truth: ask bd if workspace exists.
	// bd status exits 0 in initialized workspace, non-zero otherwise.
	statusCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	statusCmd := exec.CommandContext(statusCtx, bdPath, "status")
	statusCmd.Dir = projectRoot
	if err := statusCmd.Run(); err == nil {
		return []Step{{Status: StepSkip, Message: "beads (already initialized)"}}
	}

	// Not initialized -> run bd init
	timeoutCtx, cancel2 := context.WithTimeout(ctx, 60*time.Second)
	defer cancel2()
	cmd := exec.CommandContext(timeoutCtx, bdPath, "init")
	cmd.Dir = projectRoot
	out, err := cmd.CombinedOutput()
	if err != nil {
		return []Step{{Status: StepWarn, Message: fmt.Sprintf("bd init failed: %v\n%s", err, strings.TrimSpace(string(out)))}}
	}

	// bd config set hash_length 5 - best effort
	configCmd := exec.CommandContext(timeoutCtx, bdPath, "config", "set", "hash_length", "5")
	configCmd.Dir = projectRoot
	_ = configCmd.Run()

	steps := []Step{{Status: StepOK, Message: "beads initialized"}}
	return steps
}

// PrintSteps writes step results to w using simple text format.
func PrintSteps(w io.Writer, steps []Step) {
	for _, s := range steps {
		fmt.Fprintf(w, "%-10s %s\n", "["+string(s.Status)+"]", s.Message)
	}
}

const (
	settingsRel      = ".claude/settings.json"
	settingsLocalRel = ".claude/settings.local.json"
	statusLineProbe  = 2 * time.Second
)

// ensureStatusLine is init step 7. The effective statusLine is the local file's
// when it holds one (Claude Code's precedence), else settings.json's. Foreign or
// canonical -> left alone. Otherwise the target is settings.local.json when git
// tracks settings.json or the local file already holds the statusLine, else
// settings.json (with .bak, as before). Fail closed: when git cannot tell
// whether a file it would write is tracked, nothing is written. A project
// outside any git repository counts as untracked. restart is true when a file
// was written.
func ensureStatusLine(ctx context.Context, projectRoot string) (steps []Step, restart bool, err error) {
	add := func(status StepStatus, msg string) { steps = append(steps, Step{Status: status, Message: msg}) }
	sPath := filepath.Join(projectRoot, filepath.FromSlash(settingsRel))
	lPath := filepath.Join(projectRoot, filepath.FromSlash(settingsLocalRel))

	sSettings, serr := readSettingsJSON(sPath)
	if serr != nil {
		add(StepWarn, fmt.Sprintf("%s malformed - skipped: %v", settingsRel, serr))
		return steps, false, nil
	}
	lSettings, lerr := readSettingsJSON(lPath)
	if lerr != nil {
		add(StepWarn, fmt.Sprintf("%s malformed - skipped: %v", settingsLocalRel, lerr))
		return steps, false, nil
	}

	holder, state := settingsRel, detectStatusLineField(sSettings)
	lHolds := false
	if ls := detectStatusLineField(lSettings); ls != StatusLineAbsent {
		holder, state, lHolds = settingsLocalRel, ls, true
	}
	switch state {
	case StatusLineForeign:
		add(StepSkip, holder+" statusLine is user-customized - left alone")
		return steps, false, nil
	case StatusLineLetsDirect:
		add(StepSkip, holder+" (statusLine canonical)")
		return steps, false, nil
	}

	// Absent or LetsBashWrapper: a write is coming. Never through a symlinked
	// .claude - git sees no index entry through it, so a tracked file behind it
	// would look untracked.
	if fi, err := os.Lstat(filepath.Dir(sPath)); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		add(StepWarn, filepath.Dir(sPath)+" is a symlink - LETS never writes through one; add the statusLine there yourself")
		return steps, false, nil
	}

	// Pick the target.
	cannotTell := func(rel string, cause error) {
		add(StepWarn, fmt.Sprintf("could not tell whether git tracks %s (%v) - statusLine left alone", rel, cause))
	}
	inRepo := false
	switch _, rerr := gitutil.ProjectRootErr(projectRoot, statusLineProbe); {
	case rerr == nil:
		inRepo = true
	case errors.Is(rerr, gitutil.ErrNotARepo):
		// No repository: nothing is tracked.
	default:
		cannotTell(settingsRel, rerr)
		return steps, false, nil
	}
	tracked := func(rel string) (bool, error) {
		if !inRepo {
			return false, nil
		}
		pctx, cancel := context.WithTimeout(ctx, statusLineProbe)
		defer cancel()
		return gitutil.Tracked(pctx, projectRoot, rel)
	}
	// Probed whether or not settings.json is on disk: a tracked file deleted from
	// the disk is still in git's index.
	sTracked, terr := tracked(settingsRel)
	if terr != nil {
		cannotTell(settingsRel, terr)
		return steps, false, nil
	}

	if !sTracked && !lHolds {
		if err := SetStatusLine(sPath); err != nil {
			return steps, false, err
		}
		add(StepOK, settingsRel+" statusLine -> 'lets statusline'")
		return steps, true, nil
	}

	// The local file is the target. Never written through a symlink.
	if fi, err := os.Lstat(lPath); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		add(StepWarn, lPath+" is a symlink - LETS never writes through one; add the statusLine there yourself")
		return steps, false, nil
	}
	lTracked, terr := tracked(settingsLocalRel)
	if terr != nil {
		cannotTell(settingsLocalRel, terr)
		return steps, false, nil
	}
	if lTracked {
		add(StepWarn, `git tracks `+settingsLocalRel+` - add "statusLine": {"type": "command", "command": "lets statusline"} to it yourself`)
		return steps, false, nil
	}
	if err := writeStatusLine(lPath, false); err != nil {
		return steps, false, err
	}
	add(StepOK, settingsLocalRel+" statusLine -> 'lets statusline'")
	if inRepo {
		ictx, cancel := context.WithTimeout(ctx, statusLineProbe)
		ignored, ierr := gitutil.Ignored(ictx, projectRoot, settingsLocalRel)
		cancel()
		if ierr == nil && !ignored {
			add(StepWarn, settingsLocalRel+" is not ignored by git - add it to .gitignore so this personal file is never committed")
		}
	}
	return steps, true, nil
}
