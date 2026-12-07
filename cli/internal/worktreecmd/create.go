//go:build unix

package worktreecmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/restarter/lets-workflow/cli/internal/gitutil"
	"github.com/restarter/lets-workflow/cli/internal/initcmd"
	"github.com/restarter/lets-workflow/cli/internal/letsconfig"
	"github.com/restarter/lets-workflow/cli/internal/trackeradapter"
	"github.com/restarter/lets-workflow/cli/internal/wtcreator"
)

// CreateOptions configures the create flow.
type CreateOptions struct {
	Name               string
	Branch             string // explicit branch ref (--branch); may contain '/'. Empty = derive from Name.
	Mode               BranchMode
	Base               string
	NoSymlinkLets      bool
	NoStoreLinks       bool   // skip the tracker adapter's declared store links (--no-store-links; --no-symlink-beads alias)
	PluginRoot         string // plugin root for the adapter fallback (--plugin-root, else CLAUDE_PLUGIN_ROOT)
	SwitchMainIfNeeded bool
	FetchTimeout       time.Duration // bound for the implicit base's fetch (0 = 20 s); no CLI flag
}

// gitWorktreeAdd runs `git <args>` for Step 7 - a test seam (the ownership race).
var gitWorktreeAdd = func(ctx context.Context, args []string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Env = gitCEnv()
	return cmd.CombinedOutput()
}

// gitCEnv is the environment with LC_ALL=C (any existing LC_ALL dropped), so git
// prints the English messages classifyWorktreeAddErr matches: a translated
// collision must never pass the rollback guard as a generic failure.
func gitCEnv() []string {
	env := make([]string, 0, len(os.Environ())+1)
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "LC_ALL=") {
			env = append(env, kv)
		}
	}
	return append(env, "LC_ALL=C")
}

// minGitVersion is required for `git worktree remove --force` (since 2.17).
const minGitVersion = "2.17"

// Create executes the full create flow. Returns CreateResult and an error
// (nil on success). Caller (cobra wrapper) maps error to exit code via
// ExitCode(err) and emits the JSON envelope.
//
// Task 4a skeleton: validate → guard → resolveBranch → gitignore → git
// worktree add. Task 4b appends post-create symlinks + verify + rollback.
func Create(ctx context.Context, projectRoot string, opts CreateOptions) (*CreateResult, error) {
	result := &CreateResult{
		Envelope: Envelope{
			SchemaVersion: SchemaVersion,
			Subcommand:    "create",
			ProjectRoot:   projectRoot,
			Steps:         []Step{},
		},
	}
	addStep := func(status, msg string) {
		result.Steps = append(result.Steps, Step{Status: status, Message: msg})
	}
	fail := func(e *Error) (*CreateResult, error) {
		result.OK = false
		result.Error = &ErrorInfo{Kind: e.Kind, Message: e.Message, Remediation: e.Remediation}
		return result, e
	}
	// restoreMainIfSwitched is called by the pre-rollback failure paths
	// (Steps 6 + 7) to undo an earlier Step 5 --switch-main-if-needed.
	// Without this, a Step 6 gitignore failure (or Step 7 git-worktree-add
	// failure) after Step 5 auto-switched main would leave the user's main
	// on the merge-branch when they expected the original. Steps 8/9/10
	// route through rollback() which handles this itself.
	//
	// When the restore itself fails (transient git issue, foreign uid, etc.)
	// we surface a residual via result.Rollback so the JSON envelope makes
	// the partial state visible alongside the primary error — not buried
	// in Steps[] (review S-3).
	restoreMainIfSwitched := func(prev string) {
		if prev == "" {
			return
		}
		if !restoreMainBranch(ctx, projectRoot, prev, &result.Envelope, "restore: ") {
			if result.Rollback == nil {
				result.Rollback = &RollbackInfo{Attempted: true, Succeeded: false}
			} else {
				result.Rollback.Succeeded = false
			}
			result.Rollback.Residual = append(result.Rollback.Residual,
				fmt.Sprintf("main_repo_on_branch:%s (expected %s)", currentBranchOr(ctx, projectRoot), prev))
		}
	}

	// Pre-flight: minimum git version.
	if err := checkGitVersion(ctx); err != nil {
		var e *Error
		if errors.As(err, &e) {
			return fail(e)
		}
		return fail(&Error{Code: ExitGitFailed, Kind: "git_version", Cause: err})
	}

	// Step 1: validate name.
	if err := ValidateName(ctx, opts.Name); err != nil {
		var e *Error
		if errors.As(err, &e) {
			return fail(e)
		}
		return fail(&Error{Code: ExitUsage, Kind: "name_validation", Cause: err})
	}

	// Step 2: guard not-inside-worktree. Uses projectRoot-anchored check so
	// callers (and tests) that pass a fresh repo while running from inside an
	// unrelated worktree are not falsely rejected.
	if inside, _ := initcmd.DetectInsideWorktreeAt(projectRoot); inside {
		addStep(StepErr, "guard: cannot create worktree from inside a worktree")
		return fail(ErrInsideWorktree())
	}
	addStep(StepOK, "guard: in main repo")

	// Step 3: the base. An explicit --base is used exactly as given (validated in
	// Step 4). Without one, a NEW branch's base is resolved in Step 4b - an attach
	// needs none and never pays for a fetch.
	base := opts.Base

	// Step 4: resolve branch (attach vs create). opts.Branch, when set, decouples
	// the attached/created ref from the worktree dir name (lets-x5ucf).
	plan, err := ResolveBranch(ctx, projectRoot, opts.Name, opts.Branch, opts.Mode, base)
	if err != nil {
		var e *Error
		if errors.As(err, &e) {
			return fail(e)
		}
		return fail(&Error{Code: ExitGitFailed, Kind: "resolve_branch", Cause: err})
	}
	addStep(StepOK, fmt.Sprintf("branch: %s (%s)", plan.Branch, plan.Mode))

	// Step 4b (lets-qjt3h): a new branch's implicit base - one policy for every cut
	// (gitutil.ResolveBase): <remote>/<merge> after a bounded fetch, never the local
	// <merge> while a remote is configured; the local <merge> with a notice when none
	// is. The cut uses the resolved sha with --no-track (Step 7), so the branch gets
	// no upstream. Before Step 6, so a refusal writes nothing.
	var baseRes *gitutil.BaseResolution
	var baseRef string // stays "" for an attach, as base_ref was before
	if plan.Mode == "created" {
		baseRef = base
		if base == "" {
			merge := mergeBranch(projectRoot)
			br, refusal := gitutil.ResolveBase(ctx, projectRoot, merge, gitutil.BaseOptions{FetchTimeout: opts.FetchTimeout})
			if refusal != nil {
				addStep(StepErr, "base: "+refusal.Message)
				return fail(ErrBaseRefusal(refusal, merge, true))
			}
			for _, n := range br.Notes {
				addStep(StepWarn, n)
			}
			baseRes, baseRef, plan.Base = br, br.Ref, br.Sha
		} else {
			baseRes = &gitutil.BaseResolution{Source: gitutil.BaseFromExplicit, Sha: revParse(ctx, projectRoot, base)}
		}
		addStep(StepOK, fmt.Sprintf("base ref: %s (%s)", baseRef, baseRes.Sha))
	}

	// Step 5: attach pre-check — refuse if branch is checked out in main.
	// If --switch-main-if-needed: capture prevBranch BEFORE switch so rollback
	// can restore it. prevMainBranch stored on result so rollback() can read.
	var prevMainBranch string
	if plan.Mode == "attached" {
		cur, _ := currentBranch(ctx, projectRoot)
		if cur == plan.Branch {
			if !opts.SwitchMainIfNeeded {
				return fail(ErrBranchCheckedOutInMain(plan.Branch))
			}
			if err := ensureCleanTree(ctx, projectRoot); err != nil {
				var e *Error
				if errors.As(err, &e) {
					return fail(e)
				}
				return fail(&Error{Code: ExitDirtyWorktree, Kind: "main_repo_dirty", Cause: err})
			}
			prevMainBranch = cur // capture before switch
			mergeBase := mergeBranch(projectRoot)
			if out, err := exec.CommandContext(ctx, "git", "-C", projectRoot, "switch", mergeBase).CombinedOutput(); err != nil {
				return fail(&Error{
					Code:    ExitGitFailed,
					Kind:    "main_switch_failed",
					Message: redactCreds(strings.TrimSpace(string(out))),
					Cause:   err,
				})
			}
			addStep(StepWarn, fmt.Sprintf("auto-switched main repo to %s (was on %s); will restore on rollback", mergeBase, prevMainBranch))
		}
	}

	// Step 5b (lets-fh3yq): attach pre-check - the branch checked out in ANOTHER
	// worktree. After Step 5, so 13 branch_checked_out_in_main and
	// --switch-main-if-needed keep precedence (git refuses one branch in two
	// worktrees, so after Step 5 only other worktrees can hold it); before Step 6,
	// so a refusal writes nothing. A failed list skips the check - git's own
	// refusal still lands in classifyWorktreeAddErr.
	if plan.Mode == "attached" {
		if held, ok := checkedOutBranches(ctx, projectRoot); ok {
			if p, in := held[plan.Branch]; in {
				restoreMainIfSwitched(prevMainBranch)
				addStep(StepErr, "guard: "+plan.Branch+" is checked out at "+p)
				return fail(ErrBranchInUseOtherWorktree(plan.Branch, p))
			}
		}
	}

	// Step 6: ensure .gitignore entries via shared initcmd helper
	// (race-safe via flock + integrity check after Task 3 hardening).
	gi, err := initcmd.EnsureGitignore(ctx, projectRoot, []string{".worktrees/", ".lets"})
	if err != nil {
		restoreMainIfSwitched(prevMainBranch)
		return fail(&Error{
			Code:    ExitFilesystem,
			Kind:    "gitignore_update",
			Message: err.Error(),
			Cause:   err,
		})
	}
	if len(gi.Added) > 0 {
		addStep(StepOK, gi.Summary())
	} else {
		addStep(StepSkip, gi.Summary())
	}
	for _, w := range gi.Warnings() {
		addStep(StepWarn, w)
	}

	// Step 7: git worktree add (no pre-existence Lstat; trust git's atomic registration).
	wtPath := filepath.Join(projectRoot, ".worktrees", opts.Name)
	var gitArgs []string
	switch {
	case plan.Mode == "attached":
		gitArgs = []string{"-C", projectRoot, "worktree", "add", wtPath, plan.Branch}
	case baseRes != nil && baseRes.Source != gitutil.BaseFromExplicit:
		gitArgs = []string{"-C", projectRoot, "worktree", "add", "--no-track", "-b", plan.Branch, wtPath, plan.Base}
	default: // explicit --base: exactly as before
		gitArgs = []string{"-C", projectRoot, "worktree", "add", "-b", plan.Branch, wtPath, plan.Base}
	}
	_, preErr := os.Lstat(wtPath)
	absentBefore := os.IsNotExist(preErr) // a permission or I/O error is NOT proof of absence
	if out, err := gitWorktreeAdd(ctx, gitArgs); err != nil {
		msg := redactCreds(strings.TrimSpace(string(out)))
		kind, code, remediation := classifyWorktreeAddErr(msg, opts.Name, wtPath, plan.Branch)
		e := &Error{Code: code, Kind: kind, Message: msg, Remediation: remediation, Cause: err}
		// git creates the checkout, then runs the repo's post-checkout hook, and returns
		// the hook's status (lets-41cpf): a failing hook leaves a registered worktree
		// with no .lets link. Roll back only what THIS add created: the path was absent
		// before it, git did not report a collision (another create may own the path or
		// the branch - worktree_path_exists / branch_in_use_other_worktree are left
		// alone), and the checkout there is on the branch this add asked for.
		_, statErr := os.Lstat(filepath.Join(wtPath, ".git"))
		ours := absentBefore && statErr == nil && kind == "git_worktree_add_failed" &&
			currentBranchOf(ctx, wtPath) == plan.Branch
		if ours {
			e.Remediation = "git worktree add created the checkout but exited non-zero - often the repository's post-checkout hook; fix it and re-run create"
			result.Worktree = &WorktreeInfo{Name: opts.Name, Path: wtPath, Branch: plan.Branch, BranchMode: plan.Mode, BaseRef: baseRef, BaseResolution: baseRes}
			return rollback(ctx, result, projectRoot, wtPath, plan, prevMainBranch, "git worktree add failed", e)
		}
		restoreMainIfSwitched(prevMainBranch)
		return fail(e)
	}
	addStep(StepOK, "git worktree add")
	// lets-t5nom: who created it - read by remove. Never fatal: an unknown creator
	// fails safe (remove asks the owner).
	if err := wtcreator.Record(wtPath, wtcreator.Go); err != nil {
		addStep(StepWarn, "creator record not written ("+err.Error()+") - remove will ask who created it")
	}

	// Stash for Task 4b: wtPath + plan are now the active state. Task 4b
	// installs symlinks, runs verify, and on failure invokes rollback.
	result.Worktree = &WorktreeInfo{
		Name:           opts.Name,
		Path:           wtPath,
		Branch:         plan.Branch,
		BranchMode:     plan.Mode,
		BaseRef:        baseRef,
		BaseResolution: baseRes,
	}
	result.NextSteps = &NextSteps{AbsolutePath: wtPath}

	// Step 8: symlink .lets/ (a pre-existing real dir can only be the statusline race
	// in a worktree lets just made, so create mode replaces it).
	addSteps := func(steps []Step) { result.Steps = append(result.Steps, steps...) }
	letsSymlinked := false
	if !opts.NoSymlinkLets {
		var letsSteps []Step
		if _, err := linkLets(projectRoot, wtPath, modeCreate, func(s, m string) { letsSteps = append(letsSteps, Step{Status: s, Message: m}) }); err != nil {
			addSteps(letsSteps)
			return rollback(ctx, result, projectRoot, wtPath, plan, prevMainBranch, "symlink .lets/", err)
		}
		addSteps(letsSteps)
		letsSymlinked = true
	} else {
		addStep(StepSkip, ".lets/ symlink disabled by flag")
	}

	// Step 9: the tracker adapter's declared store links (tracker-<name>.md `## Worktree`
	// `links:`), never a hardcoded store path.
	var storeLinks []StoreLink
	if !opts.NoStoreLinks {
		links := loadStoreLinks(projectRoot, opts.PluginRoot, addStep)
		for _, l := range links {
			var linkSteps []Step
			linked, err := linkStore(projectRoot, wtPath, l, func(s, m string) { linkSteps = append(linkSteps, Step{Status: s, Message: m}) })
			addSteps(linkSteps)
			storeLinks = append(storeLinks, StoreLink{Path: l.Path, Linked: linked})
			if err != nil {
				return rollback(ctx, result, projectRoot, wtPath, plan, prevMainBranch, "store link "+l.Path, err)
			}
		}
	} else {
		addStep(StepSkip, "store links disabled by flag")
	}

	// Step 9.5: ensure the LETS-managed symlinks are ignored INSIDE the worktree
	// via the shared info/exclude (lets-x5ucf). EnsureGitignore (Step 6) only
	// touches the main repo's working .gitignore; the worktree checks out its
	// branch's committed copy, which can lack the entry (or carry a dir-only
	// `/.lets/` that misses the `.lets` symlink) - leaving the links as untracked
	// noise. Only ignore what we actually linked; best-effort.
	var excludes []string
	if letsSymlinked {
		excludes = append(excludes, ".lets", ".lets.pre-adopt*")
	}
	for _, sl := range storeLinks {
		if sl.Linked {
			excludes = append(excludes, sl.Path)
		}
	}
	if len(excludes) > 0 {
		if err := ensureWorktreeExcludes(ctx, projectRoot, excludes); err != nil {
			addStep(StepWarn, fmt.Sprintf("could not update .git/info/exclude (%s): %v - symlinks may show as untracked in the worktree", strings.Join(excludes, ", "), err))
		} else {
			addStep(StepOK, "info/exclude ensured ("+strings.Join(excludes, ", ")+")")
		}
	}

	// Step 10: verify.
	if err := VerifyCreate(ctx, projectRoot, wtPath, plan, storeLinks); err != nil {
		return rollback(ctx, result, projectRoot, wtPath, plan, prevMainBranch, "verify failed", err)
	}
	addStep(StepOK, "verify: branch, symlinks, paths")

	// Step 10.4: copy the main checkout's .worktreeinclude files (lets-5whww). After
	// verify, so a rollback never has to undo it; before Step 10.5, whose settings
	// merge would otherwise pre-create a listed settings.local.json. Never fatal.
	result.Steps = append(result.Steps, copyWorktreeInclude(ctx, projectRoot, wtPath)...)

	// Step 10.5: declare the main .lets/ as an additional directory (lets-urmfa), so a
	// session in this worktree writes the team file, snapshots and caches without an
	// approval prompt. After verify, so a rollback never has to undo it; never fatal.
	if letsSymlinked {
		st, _ := EnsureLetsAdditionalDir(ctx, wtPath, projectRoot)
		result.Steps = append(result.Steps, st)
	}

	// Success.
	result.OK = true
	result.Worktree.LetsSymlinked = letsSymlinked
	result.Worktree.StoreLinks = storeLinks
	result.Worktree.StoreLinked = allLinked(storeLinks)
	result.Worktree.BeadsSymlinked = result.Worktree.StoreLinked // deprecated alias, see result.go
	// .lets ignore sanity: after Step 9.5 the symlink should be ignored in every
	// worktree. If it still isn't (exclude write failed, or a genuinely tracked
	// .lets), warn — it would surface as untracked. Check `.lets` (no slash) so a
	// symlink is matched, unlike the old dir-only `.lets/` probe.
	if letsSymlinked {
		if cmd := exec.CommandContext(ctx, "git", "-C", projectRoot, "check-ignore", "-q", ".lets"); cmd.Run() != nil {
			addStep(StepWarn, ".lets is NOT ignored by git — the worktree symlink may show as untracked; add `.lets` to .git/info/exclude or .gitignore")
		}
	}
	// Auto-switch UX: success-path notification. Main repo is now on a different
	// branch than user started on; surface explicit restore command.
	if prevMainBranch != "" {
		addStep(StepWarn, fmt.Sprintf("main repo left on %s (was on %s); restore with: git -C %s switch %s",
			mergeBranch(projectRoot), prevMainBranch, projectRoot, prevMainBranch))
	}
	return result, nil
}

func checkGitVersion(ctx context.Context) error {
	out, err := exec.CommandContext(ctx, "git", "--version").Output()
	if err != nil {
		return &Error{Code: ExitGitFailed, Kind: "git_not_found", Cause: err}
	}
	// Parse "git version 2.40.1" — naive: extract third whitespace-token.
	fields := strings.Fields(string(out))
	if len(fields) < 3 {
		return nil // can't parse, allow through
	}
	if compareSemver(fields[2], minGitVersion) < 0 {
		return &Error{
			Code:        ExitGitFailed,
			Kind:        "git_too_old",
			Message:     fmt.Sprintf("git %s+ required; you have %s", minGitVersion, fields[2]),
			Remediation: "upgrade git",
		}
	}
	return nil
}

// classifyWorktreeAddErr maps a failed `git worktree add` to a typed kind. The
// branch-in-use text differs by git version - ">= 2.42: is already used by
// worktree at", "2.39: is already checked out at" (lets-fh3yq). Step 5b's porcelain
// pre-check is the primary detector; this is the race fallback.
func classifyWorktreeAddErr(msg, name, wtPath, branch string) (kind string, code int, remediation string) {
	stale := "if path is stale: lets worktree remove " + name + " (use --force if dirty)"
	// Only a git `fatal: ` line naming THIS add's own path or branch is a collision:
	// the output also carries the repository's hook output, and a hook can print
	// "already exists" - even as a fatal line of its own git call - which must not
	// pass for a collision (that would skip the rollback of the checkout the add made).
	pathExists := "fatal: '" + wtPath + "' already exists"
	branchExists := "fatal: a branch named '" + branch + "' already exists"
	checkedOut := "fatal: '" + branch + "' is already checked out at"
	usedBy := "fatal: '" + branch + "' is already used by worktree"
	// "fatal: '<path>' is a missing but already registered worktree" / "... but locked
	// worktree": the path collides with another registration.
	missingButRegistered := "fatal: '" + wtPath + "' is a missing but"
	for _, line := range strings.Split(msg, "\n") {
		l := strings.TrimSpace(line)
		switch {
		// Path collision (`.worktrees/foo` already exists, or the `worktree-foo` branch
		// already exists when creating in new-branch mode).
		case strings.HasPrefix(l, pathExists), strings.HasPrefix(l, missingButRegistered), branch != "" && strings.HasPrefix(l, branchExists):
			return "worktree_path_exists", ExitWorktreeExists, stale
		case branch != "" && (strings.HasPrefix(l, checkedOut) || strings.HasPrefix(l, usedBy)):
			return "branch_in_use_other_worktree", ExitBranchConflict, "the target branch is checked out in another worktree; lets worktree list to find it, then remove or pick a different name"
		}
	}
	return "git_worktree_add_failed", ExitGitFailed, stale
}

// compareSemver returns -1/0/1 for a<b, a==b, a>b on dotted-numeric versions.
// Tolerates "-rc.1" suffix by stripping at first '-'.
func compareSemver(a, b string) int {
	norm := func(s string) []int {
		if i := strings.IndexByte(s, '-'); i >= 0 {
			s = s[:i]
		}
		parts := strings.Split(s, ".")
		out := make([]int, len(parts))
		for i, p := range parts {
			n, _ := strconv.Atoi(p)
			out[i] = n
		}
		return out
	}
	av, bv := norm(a), norm(b)
	maxLen := len(av)
	if len(bv) > maxLen {
		maxLen = len(bv)
	}
	for i := 0; i < maxLen; i++ {
		var x, y int
		if i < len(av) {
			x = av[i]
		}
		if i < len(bv) {
			y = bv[i]
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

// loadStoreLinks reads the active tracker adapter's declared store links. A load
// reason (missing adapter, undeclared links, an adapter older than the plugin) is a
// warning naming /lets:update, never a failure.
func loadStoreLinks(projectRoot, pluginFlag string, addStep func(status, msg string)) []trackeradapter.Link {
	home, _ := os.UserHomeDir()
	tracker := letsconfig.ResolvedEnv(projectRoot, home, nil)["LETS_TRACKER"]
	if tracker == "" {
		tracker = "beads"
	}
	pluginRoot, err := initcmd.DetectPluginRoot(pluginFlag)
	if err != nil {
		pluginRoot = ""
	}
	wt, reason := trackeradapter.Load(projectRoot, tracker, pluginRoot)
	if reason != "" {
		addStep(StepWarn, fmt.Sprintf("tracker adapter %q: %s - %s", tracker, reason, adapterAdvice(reason, tracker, pluginRoot)))
	}
	return wt.Links
}

// allLinked reports whether every declared store link is a symlink (and there is at least one).
func allLinked(links []StoreLink) bool {
	if len(links) == 0 {
		return false
	}
	for _, l := range links {
		if !l.Linked {
			return false
		}
	}
	return true
}

// mergeBranch resolves LETS_MERGE_BRANCH through the ONE resolver
// (project .lets/.env over ~/.lets/.env, then the origin default branch, then main).
func mergeBranch(projectRoot string) string {
	home, _ := os.UserHomeDir()
	return letsconfig.ResolvedEnv(projectRoot, home, func(r string) string { return gitutil.DefaultBranch(r, 2*time.Second) })["LETS_MERGE_BRANCH"]
}

func currentBranch(ctx context.Context, repo string) (string, error) {
	out, err := exec.CommandContext(ctx, "git", "-C", repo, "branch", "--show-current").Output()
	return strings.TrimSpace(string(out)), err
}

// ensureWorktreeExcludes appends any missing entries to the repo's shared git
// exclude file (the common dir's info/exclude). Why not the tracked .gitignore:
// EnsureGitignore writes the main repo's WORKING .gitignore, but a fresh worktree
// checks out its branch's COMMITTED .gitignore — which may lack the LETS entries
// (or carry only a directory-form `/.lets/` that can't match the `.lets` symlink),
// leaving `.lets` / the declared store links showing as untracked inside the worktree
// (lets-x5ucf, child-repo scenario). info/exclude lives in the common git dir,
// so it is shared across main + every worktree, is untracked, and is never pushed
// to collaborators — the right layer to ignore LETS-managed symlinks regardless of
// the committed .gitignore. Best-effort: the caller surfaces failures as a StepWarn,
// never blocks create. Entries are narrow (`.lets`, each declared link path) so
// untracked non-LETS content next to a link still surfaces in `git status`.
func ensureWorktreeExcludes(ctx context.Context, projectRoot string, entries []string) error {
	out, err := exec.CommandContext(ctx, "git", "-C", projectRoot, "rev-parse", "--git-path", "info/exclude").Output()
	if err != nil {
		return fmt.Errorf("resolve info/exclude path: %w", err)
	}
	p := strings.TrimSpace(string(out))
	if p == "" {
		return fmt.Errorf("empty info/exclude path")
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(projectRoot, p)
	}
	data, err := os.ReadFile(p)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	existing := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		// Exact (minus a CR): an escaped trailing space (`/local.md\ `) is part of the
		// entry. The trimmed form keeps matching the entries older runs wrote.
		existing[strings.TrimRight(line, "\r")] = true
		existing[strings.TrimSpace(line)] = true
	}
	var toAppend []string
	for _, e := range entries {
		if !existing[e] {
			toAppend = append(toAppend, e)
		}
	}
	if len(toAppend) == 0 {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	buf := append([]byte{}, data...)
	if len(buf) > 0 && buf[len(buf)-1] != '\n' {
		buf = append(buf, '\n')
	}
	for _, e := range toAppend {
		buf = append(buf, []byte(e+"\n")...)
	}
	return initcmd.AtomicWriteBytes(p, buf, 0o644)
}

// ensureCleanTree refuses if main repo has uncommitted changes OR is mid-operation
// (rebase, merge, cherry-pick, bisect).
func ensureCleanTree(ctx context.Context, repo string) error {
	out, _ := exec.CommandContext(ctx, "git", "-C", repo, "status", "--porcelain").Output()
	if len(strings.TrimSpace(string(out))) > 0 {
		return &Error{
			Code:        ExitDirtyWorktree,
			Kind:        "main_repo_dirty",
			Message:     "main repo has uncommitted changes",
			Remediation: "commit or stash changes in main repo, then retry",
		}
	}
	// Check mid-operation markers.
	gitDir, err := exec.CommandContext(ctx, "git", "-C", repo, "rev-parse", "--git-dir").Output()
	if err != nil {
		return &Error{Code: ExitGitFailed, Kind: "git_dir_lookup", Cause: err}
	}
	gd := strings.TrimSpace(string(gitDir))
	if !filepath.IsAbs(gd) {
		gd = filepath.Join(repo, gd)
	}
	// Mid-op markers we refuse to switch through. Review S-12 added
	// REVERT_HEAD (git revert with conflicts) and AUTO_MERGE (git 2.41+
	// recursive merge in progress) on top of the original five.
	for _, marker := range []string{
		"rebase-merge", "rebase-apply",
		"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD",
		"BISECT_LOG", "AUTO_MERGE",
	} {
		if _, err := os.Stat(filepath.Join(gd, marker)); err == nil {
			return &Error{
				Code:        ExitDirtyWorktree,
				Kind:        "main_repo_mid_op",
				Message:     fmt.Sprintf("main repo is mid-operation (%s present)", marker),
				Remediation: "complete or abort the in-progress operation in main, then retry",
			}
		}
	}
	return nil
}
