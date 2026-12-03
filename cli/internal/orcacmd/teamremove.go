//go:build unix

package orcacmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/restarter/lets-workflow/cli/internal/fsutil"
	"github.com/restarter/lets-workflow/cli/internal/gitutil"
	"github.com/restarter/lets-workflow/cli/internal/teamfile"
	"github.com/restarter/lets-workflow/cli/internal/wtcreator"
)

// ExitTeamFileStale: team-remove - the team file's git_dir is not the git dir of the
// worktree now at its path (a replacement worktree); nothing is removed (lets-t5nom).
const ExitTeamFileStale = 20

// Exits of the Orca removal core (lets-t5nom K6), beside ExitTeamFileStale.
const (
	ExitGoCreated      = 21 // remove / team-remove: the worktree is recorded as created by LETS (git) - /lets:worktree remove
	ExitCreatorUnknown = 22 // remove / team-remove: no creator record - the owner's answer (lets worktree creator --set) first
)

// Team worktree removal states (TeamRemoveInfo.State).
const (
	TeamRemoveNotAttempted = "not_attempted" // Orca absent, not running, or its ps failed - Go never removes an Orca worktree
	TeamNotListed          = "not_listed"
	TeamRefused            = "refused"
	TeamRemoved            = "removed"
	TeamArchiveHookFailed  = "archive_hook_failed"
	TeamRemoveAmbiguous    = "ambiguous"
)

// TeamRemoveOptions configures TeamRemove; Name is `team_<callsign>`.
type TeamRemoveOptions struct {
	Repo, Name string
}

// TeamRemoveInfo is what TeamRemove did.
type TeamRemoveInfo struct {
	Attempted bool   `json:"attempted"`
	Path      string `json:"path,omitempty"`
	Branch    string `json:"branch,omitempty"`
	State     string `json:"state"`
	Reason    string `json:"reason,omitempty"`
}

// TeamRemoveResult is the team-remove envelope.
type TeamRemoveResult struct {
	Envelope
	Team *TeamRemoveInfo `json:"team,omitempty"`
}

// remoteCheck is the unpushed net (a seam for tests).
var remoteCheck = gitutil.RemotesContainAny

// TeamRemove removes an Orca-created team worktree THROUGH Orca: `orca worktree rm
// --run-hooks`, never forced and never waiving a failed archive hook. The target is
// exactly one path: the team file's worktree, whose recorded git_dir must match
// (team_file_stale) - never a row found by name or branch (lets-t5nom). The path then
// goes through removeAt, the core `lets orca remove` shares.
func TeamRemove(ctx context.Context, o TeamRemoveOptions) (*TeamRemoveResult, error) {
	res := &TeamRemoveResult{Envelope: Envelope{SchemaVersion: SchemaVersion, Subcommand: "team-remove", Steps: []Step{}}}
	fail := failer(res)
	if !validTeamName(o.Name) {
		return fail(&Error{Code: ExitUsage, Kind: "name_invalid", Message: fmt.Sprintf("--name %q is not a team worktree name (team_<callsign>)", o.Name)})
	}
	repo, e := resolveMainCheckout(o.Repo)
	if e != nil {
		return fail(e)
	}
	info := &TeamRemoveInfo{State: TeamRemoveNotAttempted}
	res.Team, res.OK = info, true

	// lets-t5nom (K2): exactly one path - the team file's worktree, checked against
	// the git dir it records. Never a name or a branch: another repository's Orca row
	// of the same name is never the target.
	wt, werr := teamfile.Worktree(filepath.Join(repo, ".lets", "teams"), strings.TrimPrefix(o.Name, "team_"))
	if errors.Is(werr, teamfile.ErrStaleTeam) {
		info.State, info.Reason = TeamRefused, "team_file_stale"
		return fail(&Error{Code: ExitTeamFileStale, Kind: "team_file_stale", Message: fmt.Sprintf("the team file's git_dir does not match the worktree now at its recorded path - a replacement worktree is never removed (%v)", werr)})
	}
	if werr != nil || wt == "" {
		msg := "the team file names no worktree for " + o.Name
		if werr != nil {
			msg += " (" + werr.Error() + ")"
		}
		info.State, info.Reason = TeamNotListed, "not_listed"
		return fail(&Error{Code: ExitNotListed, Kind: "not_listed", Message: msg})
	}
	return removeAt(ctx, repo, wt, o.Name, res)
}

// RemoveOptions configures Remove; Path is the worktree (required).
type RemoveOptions struct {
	Repo, Path string
}

// Remove removes the Orca-created worktree at o.Path THROUGH Orca (`lets orca
// remove`, lets-t5nom K6): the same core and envelope as TeamRemove, subcommand
// "remove".
func Remove(ctx context.Context, o RemoveOptions) (*TeamRemoveResult, error) {
	res := &TeamRemoveResult{Envelope: Envelope{SchemaVersion: SchemaVersion, Subcommand: "remove", Steps: []Step{}}}
	fail := failer(res)
	if o.Path == "" {
		return fail(&Error{Code: ExitUsage, Kind: "usage", Message: "--path is required"})
	}
	path, err := filepath.Abs(o.Path)
	if err != nil {
		return fail(&Error{Code: ExitUsage, Kind: "usage", Message: err.Error()})
	}
	if real, rerr := filepath.EvalSymlinks(path); rerr == nil {
		path = real
	}
	repo, e := resolveMainCheckout(o.Repo)
	if e != nil {
		return fail(e)
	}
	res.Team, res.OK = &TeamRemoveInfo{State: TeamRemoveNotAttempted}, true
	return removeAt(ctx, repo, path, filepath.Base(path), res)
}

// failer is the envelope's failure path.
func failer(res *TeamRemoveResult) func(*Error) (*TeamRemoveResult, error) {
	return func(e *Error) (*TeamRemoveResult, error) {
		res.OK = false
		res.Error = &ErrorInfo{Kind: e.Kind, Message: e.Message, Remediation: e.Remediation}
		return res, e
	}
}

// removeAt is the Orca removal core (lets-t5nom K6), on exactly one path:
//  1. the creator record must be orca - go is go_created, none is creator_unknown;
//  2. Orca absent, not running, or its ps failing is not_attempted, exit 0 - the
//     caller stops; Go never removes an Orca worktree;
//  3. Orca must list a row at path (all rows - item 4 proves the path is ours), and
//  4. git must register path for repo - else not_listed;
//  5. LETS's nets, each a separate command in the worktree: no uncommitted or
//     untracked change, HEAD proven on a remote - else refused;
//  6. `orca worktree rm --run-hooks`, never forced, never waiving the archive hook;
//  7. the outcome classified from both sides (git, Orca's ps), never retried.
func removeAt(ctx context.Context, repo, path, label string, res *TeamRemoveResult) (*TeamRemoveResult, error) {
	add := func(status, msg string) { res.Steps = append(res.Steps, Step{Status: status, Message: msg}) }
	fail := failer(res)
	info := res.Team
	notListed := func(msg string) (*TeamRemoveResult, error) {
		info.State, info.Reason = TeamNotListed, "not_listed"
		return fail(&Error{Code: ExitNotListed, Kind: "not_listed", Message: msg})
	}
	refuse := func(e *Error) (*TeamRemoveResult, error) {
		info.State, info.Reason = TeamRefused, e.Kind
		return fail(e)
	}

	switch cr, _ := wtcreator.Of(path); cr {
	case wtcreator.Orca:
	case wtcreator.Go:
		return refuse(&Error{Code: ExitGoCreated, Kind: "go_created",
			Message:     fmt.Sprintf("%s was created by LETS (git) - Orca never removes it", path),
			Remediation: "/lets:worktree remove (lets worktree remove), with its dirty / unpushed nets"})
	default:
		return refuse(&Error{Code: ExitCreatorUnknown, Kind: "creator_unknown",
			Message:     fmt.Sprintf("no record of who created %s", path),
			Remediation: fmt.Sprintf("ask the owner, then lets worktree creator --path %s --set go|orca and remove again", path)})
	}

	notAttempted := func(reason string, f *Failure) (*TeamRemoveResult, error) {
		info.Reason = reason
		add(StepWarn, fmt.Sprintf("orca not used (%s) - nothing was removed; Go never removes an Orca worktree", f.Error()))
		return res, nil
	}
	c, f := NewClient()
	if f != nil {
		return notAttempted(f.Reason, f)
	}
	if _, f := c.Status(ctx); f != nil {
		return notAttempted(f.Reason, f)
	}
	rows, f := c.Ps(ctx)
	if f != nil {
		return notAttempted("ps_failed", f)
	}
	row, ok := rowAt(rows, path)
	if !ok {
		return notListed("Orca lists no worktree at " + path + " - a Go-created worktree goes through /lets:worktree remove")
	}
	if !slices.ContainsFunc(gitWorktreePaths(ctx, repo), func(p string) bool { return fsutil.SameDir(p, path) }) {
		return notListed("git registers no worktree of this repository at " + path)
	}
	info.Path, info.Branch = path, strings.TrimPrefix(row.Branch, "refs/heads/")

	// Nets, each a separate command in the worktree.
	status, err := gitRaw(ctx, info.Path, "status", "--porcelain", "--untracked-files=all")
	if err != nil {
		return refuse(&Error{Code: ExitDirtyWorktree, Kind: "dirty_worktree", Message: "cannot read the worktree's status: " + err.Error()})
	}
	if s := strings.TrimSpace(status); s != "" {
		return refuse(&Error{Code: ExitDirtyWorktree, Kind: "dirty_worktree", Message: "the team worktree has changes:\n" + s, Remediation: "commit or remove them in the team session; nothing is forced"})
	}
	head := gitIn(ctx, info.Path, "rev-parse", "HEAD")
	state, _, _, rerr := remoteCheck(ctx, info.Path, head, 0)
	if state != gitutil.RemotePushed {
		msg := fmt.Sprintf("HEAD %s is %s", head, state)
		if rerr != nil {
			msg += " (" + rerr.Error() + ")"
		}
		return refuse(&Error{Code: ExitUnpushedCommits, Kind: "unpushed_commits", Message: msg, Remediation: "push the team branch, or finish its work in the team session; nothing is forced"})
	}

	info.Attempted = true
	rctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	_, rf := c.Run(rctx, "worktree rm", "worktree", "rm", "--worktree", "path:"+info.Path, "--run-hooks", "--json")
	cancel()
	if rf != nil && strings.Contains(rf.Detail, "worktree_archive_hook_failed") {
		info.State, info.Reason = TeamArchiveHookFailed, "archive_hook_failed"
		return fail(&Error{Code: ExitArchiveHookFailed, Kind: "archive_hook_failed", Message: "Orca's archive hook failed; the worktree stays: " + rf.Detail, Remediation: "fix the hook, then disband again; the hook is never waived"})
	}
	if rf != nil {
		add(StepWarn, "orca worktree rm reported: "+rf.Error()+" - classifying from git and Orca")
	}

	gitHas := false
	for _, p := range gitWorktreePaths(ctx, repo) {
		if fsutil.SameDir(p, info.Path) {
			gitHas = true
		}
	}
	rows, pf := c.Ps(ctx)
	orcaHas := pf != nil
	if pf == nil {
		_, orcaHas = rowAt(rows, info.Path)
	}
	if !gitHas && !orcaHas {
		info.State = TeamRemoved
		add(StepOK, fmt.Sprintf("orca removed %s (%s); its archive hook ran", label, info.Path))
		return res, nil
	}
	info.State, info.Reason = TeamRemoveAmbiguous, "remove_ambiguous"
	var still []string
	if gitHas {
		still = append(still, "git still lists "+info.Path)
	}
	switch {
	case pf != nil:
		still = append(still, "Orca's ps failed ("+pf.Error()+")")
	case orcaHas:
		still = append(still, "Orca still lists "+info.Path)
	}
	return fail(&Error{Code: ExitRemoveAmbiguous, Kind: "remove_ambiguous", Message: "after orca worktree rm: " + strings.Join(still, "; "), Remediation: "check `orca worktree ps` and `git worktree list`; nothing is retried"})
}

// gitRaw runs git in dir and returns its raw stdout.
func gitRaw(ctx context.Context, dir string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...).Output()
	return string(out), err
}

// RenderTeamRemove writes a human-readable summary of a team-remove result.
func RenderTeamRemove(w io.Writer, env Envelope, t *TeamRemoveInfo) {
	if env.Error != nil {
		fmt.Fprintf(w, "Error: %s: %s\n", env.Error.Kind, env.Error.Message)
		return
	}
	if t == nil {
		return
	}
	if t.State == TeamRemoved {
		fmt.Fprintf(w, "Orca removed %s\n", t.Path)
		return
	}
	fmt.Fprintf(w, "Orca not used (%s) - nothing was removed\n", t.Reason)
}
