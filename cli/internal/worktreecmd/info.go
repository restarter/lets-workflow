//go:build unix

package worktreecmd

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/restarter/lets-workflow/cli/internal/ccregistry"
	"github.com/restarter/lets-workflow/cli/internal/fsutil"
	"github.com/restarter/lets-workflow/cli/internal/gitutil"
	"github.com/restarter/lets-workflow/cli/internal/initcmd"
	"github.com/restarter/lets-workflow/cli/internal/letsconfig"
	"github.com/restarter/lets-workflow/cli/internal/taskid"
	"github.com/restarter/lets-workflow/cli/internal/taskstate"
	"github.com/restarter/lets-workflow/cli/internal/teamfile"
	"github.com/restarter/lets-workflow/cli/internal/trackeradapter"
)

// Info classifies dir relative to git worktrees:
//   - in main repo: in_worktree=false, worktree=main row, main_root=project root
//   - in worktree: in_worktree=true, worktree=this worktree's row, main_root=main repo
//   - outside any repo: ok=false, error.kind=not_in_repo, exit=ExitNotInRepo
//
// dir is typically the current working directory but the signature lets
// callers (and tests) target a specific path.
func Info(ctx context.Context, dir string) (*InfoResult, error) {
	res := &InfoResult{
		Envelope: Envelope{
			SchemaVersion: SchemaVersion,
			Subcommand:    "info",
			Steps:         []Step{},
		},
	}
	// Use the consolidated initcmd detector (path-anchored variant).
	inWt, mainRoot := gitutil.DetectInsideWorktreeAt(dir)
	if mainRoot == "" {
		res.OK = false
		res.Error = &ErrorInfo{Kind: "not_in_repo", Message: "not inside a git repository"}
		return res, &Error{Code: ExitNotInRepo, Kind: "not_in_repo", Message: "not inside a git repository"}
	}

	res.ProjectRoot = mainRoot
	res.MainRoot = mainRoot
	res.InWorktree = inWt

	// Resolve `dir` (which may be a subdirectory of the worktree) to the
	// worktree's root so the .lets / declared store link probes hit the
	// actual symlink locations. Falls back to the caller-supplied dir if
	// git can't resolve.
	probeRoot := dir
	if out, err := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--show-toplevel").Output(); err == nil {
		if top := strings.TrimSpace(string(out)); top != "" {
			probeRoot = top
		}
	}

	branch := ""
	if out, err := exec.CommandContext(ctx, "git", "-C", probeRoot, "branch", "--show-current").Output(); err == nil {
		branch = strings.TrimSpace(string(out))
	}
	headOut, _ := exec.CommandContext(ctx, "git", "-C", probeRoot, "rev-parse", "HEAD").Output()
	e := porcelainEntry{Path: probeRoot, Branch: branch, HEAD: strings.TrimSpace(string(headOut))}
	wt := annotateWorktree(ctx, mainRoot, e, loadStoreLinks(mainRoot, "", func(string, string) {}))
	if inWt {
		wt.Name = filepath.Base(probeRoot)
	}
	if slug, ok := taskstate.Slug(branch); ok {
		if st, err := taskstate.Read(filepath.Join(mainRoot, ".lets"), slug); err == nil && taskid.Valid(st.Task) {
			wt.Task = st.Task
		}
	}
	if cwd, err := os.Getwd(); err == nil && fsutil.SameDir(gitutil.ProjectRoot(cwd, 2*time.Second), probeRoot) {
		wt.OrcaWorktreeID = stripControl(os.Getenv("ORCA_WORKTREE_ID"))
	}
	// A team file problem is reported, never fatal: info still answers for the worktree.
	gitDir, _ := exec.CommandContext(ctx, "git", "-C", probeRoot, "rev-parse", "--absolute-git-dir").Output()
	team, ok, warnings, err := teamfile.FindByWorktree(filepath.Join(mainRoot, ".lets", "teams"), probeRoot, strings.TrimSpace(string(gitDir)))
	for _, w := range warnings {
		res.Steps = append(res.Steps, Step{Status: StepWarn, Message: w})
	}
	if err != nil {
		res.Steps = append(res.Steps, Step{Status: StepWarn, Message: "team: " + err.Error()})
	} else if ok {
		res.Team = team
		res.TeamLead = teamLeadOf(filepath.Join(mainRoot, ".lets", "teams"), team)
		if tl, err := teamLaunchOf(filepath.Join(mainRoot, ".lets", "teams"), team); err != nil {
			res.Steps = append(res.Steps, Step{Status: StepWarn, Message: "team file launch commands unreadable: " + err.Error()})
		} else {
			res.TeamLaunch = tl
		}
	}
	home, _ := os.UserHomeDir()
	res.LaunchMode = launchModeInfo(mainRoot, home)
	if !res.LaunchMode.Valid {
		res.Steps = append(res.Steps, Step{Status: StepWarn, Message: "LETS_LAUNCH_MODE " + strconv.Quote(res.LaunchMode.Value) + " (" + res.LaunchMode.Source + ") is not one of default | auto | all-in; treated as default"})
	}
	res.Worktree = &wt
	res.OK = true
	return res, nil
}

// teamLeadOf compares the team's lead_name with this session's registry name (one
// registry read). match is unknown when there is no session id, the registry is
// absent or degraded, or this session is not listed.
func teamLeadOf(teamsDir, team string) *TeamLead {
	tl := &TeamLead{Match: "unknown"}
	if name, err := teamfile.LeadName(teamsDir, team); err == nil && name != "" {
		tl.Name = name
	} else {
		tl.Name = team + "-lead"
	}
	sid := os.Getenv("CLAUDE_CODE_SESSION_ID")
	if sid == "" {
		return tl
	}
	snap := ccregistry.Read(ccregistry.HomeDir())
	if snap.Degraded != nil {
		return tl
	}
	name, state := snap.NameOf(sid)
	if state == ccregistry.NameUnlisted {
		return tl
	}
	tl.Self, tl.Match = name, "other"
	if name == tl.Name {
		tl.Match = "lead"
	}
	return tl
}

// teamLaunchOf reads agent_command / orca_agent from the team file
// <teamsDir>/<team>.md (teamfile.LaunchCommands) and classifies both. A repeated
// key, a value that does not parse, or a frontmatter that does not close is an
// error: the launch command would be ambiguous, so it is never classified.
func teamLaunchOf(teamsDir, team string) (*TeamLaunch, error) {
	agent, orca, err := teamfile.LaunchCommands(teamsDir, team)
	if err != nil {
		return nil, err
	}
	tl := &TeamLaunch{AgentCommand: agent, OrcaAgent: orca}
	tl.Class, tl.Warnings = ClassifyLaunch(tl.AgentCommand)
	tl.OrcaClass, tl.OrcaWarnings = ClassifyLaunch(tl.OrcaAgent)
	if tl.Warnings == nil {
		tl.Warnings = []string{}
	}
	if tl.OrcaWarnings == nil {
		tl.OrcaWarnings = []string{}
	}
	return tl, nil
}

// TaskCandidateFor returns ONLY the created-shape task candidate for dir's HEAD
// branch (or, with refFile, for the ref written in that file - the route for an
// untrusted ref such as a pull request head, which is never typed into a shell).
// No annotateWorktree, no git status: detect-task calls this on its hot path.
// pluginRoot is the adapter fallback ("" reads $CLAUDE_PLUGIN_ROOT).
func TaskCandidateFor(ctx context.Context, dir, refFile, pluginRoot string) (*InfoResult, error) {
	res := &InfoResult{Envelope: Envelope{SchemaVersion: SchemaVersion, Subcommand: "info", Steps: []Step{}}}
	inWt, mainRoot := gitutil.DetectInsideWorktreeAt(dir)
	if mainRoot == "" {
		res.Error = &ErrorInfo{Kind: "not_in_repo", Message: "not inside a git repository"}
		return res, &Error{Code: ExitNotInRepo, Kind: "not_in_repo", Message: "not inside a git repository"}
	}
	res.ProjectRoot, res.MainRoot, res.InWorktree = mainRoot, mainRoot, inWt
	cand := &TaskCandidate{}
	res.TaskCandidate = cand
	res.OK = true

	branch := ""
	if refFile != "" {
		data, err := os.ReadFile(refFile)
		if err != nil {
			cand.Reason = "ref_file_unreadable"
			return res, nil
		}
		ref := strings.TrimSpace(string(data))
		if ref == "" || strings.ContainsAny(ref, "\n\r") || exec.CommandContext(ctx, "git", "check-ref-format", "--branch", ref).Run() != nil {
			cand.Reason = "ref_invalid"
			return res, nil
		}
		branch = strings.TrimPrefix(ref, "refs/heads/")
	} else {
		branch = currentBranchOf(ctx, dir)
	}
	cand.Branch = branch
	if branch == "" {
		cand.Reason = "detached_head"
		return res, nil
	}
	home, _ := os.UserHomeDir()
	tracker := letsconfig.ResolvedEnv(mainRoot, home, nil)["LETS_TRACKER"]
	if tracker == "" {
		tracker = "beads"
	}
	pluginRoot, err := initcmd.DetectPluginRoot(pluginRoot)
	if err != nil {
		pluginRoot = ""
	}
	conv, diag := trackeradapter.LoadConventionDiagnosed(mainRoot, tracker, pluginRoot)
	// The same warn steps branch-name and switch print (lets-3ii73): a reason
	// alone never told a board author which line to add.
	for _, w := range diag.Warnings {
		res.Steps = append(res.Steps, Step{Status: StepWarn, Message: w})
	}
	if diag.Invalid != "" {
		res.Steps = append(res.Steps, Step{Status: StepWarn, Message: trackeradapter.ReasonConventionDeclarationInvalid + ": " + diag.Invalid})
	}
	if !conv.Declared {
		cand.Reason = trackeradapter.ReasonConventionUndeclared
		if slices.Contains(diag.Reasons, trackeradapter.ReasonConventionDeclarationInvalid) {
			cand.Reason = trackeradapter.ReasonConventionDeclarationInvalid
		}
		return res, nil
	}
	id, tmpl, ok := conv.ParseBranch(branch, trackeradapter.Created)
	if !ok || !taskid.Valid(id) {
		cand.Reason = "no_match"
		return res, nil
	}
	cand.ID, cand.Template, cand.Source = id, tmpl, "created"
	return res, nil
}
