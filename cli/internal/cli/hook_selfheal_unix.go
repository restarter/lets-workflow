//go:build unix

package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/restarter/lets-workflow/cli/internal/ccregistry"
	"github.com/restarter/lets-workflow/cli/internal/gitutil"
	"github.com/restarter/lets-workflow/cli/internal/taskstate"
	"github.com/restarter/lets-workflow/cli/internal/teamfile"
	"github.com/restarter/lets-workflow/cli/internal/worktreecmd"
)

// selfHealLockDeadline bounds how long a session start waits for another adopt
// (the orca.yaml setup hook may be running the same adopt right now).
var selfHealLockDeadline = 3 * time.Second

// selfHealFn is the SessionStart self-heal; a var so tests can spy on it.
var selfHealFn = selfHeal

// selfHeal adopts an unlinked linked worktree of an initialized LETS project before
// LETS Config is built - an Orca worktree whose setup hook did not run (GUI PATH, async
// hook, uncommitted orca.yaml) otherwise gets a Config from a .lets/.env that does not
// exist yet - and then, in every linked worktree (just adopted, or linked before
// lets-urmfa), declares the main .lets/ as an additional directory so the NEXT session
// writes .lets/ without a prompt. Gates run cheapest first, and any miss returns "" with
// no file touched. It returns a Notice only when adopt failed or waited out its lock, or
// when the declaration could not be made (a tracked settings file or a .gitignore
// negation excepted - the project's choice, reported by create / adopt when they run).
// Last, in a team worktree, it removes the team file's known stale lines
// (teamMigrateNotice) - only when no other live lead session can be writing it; each
// removal is one Notice line, after the step-5 Notice.
func selfHeal(root, rulesPath, sessionID string) string {
	if root == "" {
		return ""
	}
	// 1. a linked worktree (a .git file with gitdir: + commondir; no fork; a
	//    submodule is not one)
	mainRoot, ok := gitutil.LinkedWorktreeMain(root)
	if !ok {
		return ""
	}
	// 2. an initialized LETS project: a repo that never ran `lets init` is left
	//    alone even with a user-scoped plugin
	if _, err := os.Stat(filepath.Join(mainRoot, ".lets", ".env")); err != nil {
		return ""
	}
	// 3. not an agent worktree (/lets:execute --parallel, Agent isolation)
	if under(root, filepath.Join(mainRoot, ".claude", "worktrees")) {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var notices []string
	// 4. not linked yet: adopt. A failed adopt leaves the worktree unlinked, so step 5
	//    (which declares the link) is skipped, as before.
	adoptFailed := false
	if fi, err := os.Lstat(filepath.Join(root, ".lets")); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		if notice := adoptNotice(ctx, root, rulesPath); notice != "" {
			notices, adoptFailed = append(notices, notice), true
		}
	}
	// 5. linked: the main .lets/ as an additional directory (lets-urmfa). After an adopt
	//    that already declared it this is one read and one check-ignore.
	if !adoptFailed {
		if st, kind := worktreecmd.EnsureLetsAdditionalDir(ctx, root, mainRoot); st.Status == worktreecmd.StepWarn && kind != worktreecmd.SettingsLocalTracked && kind != worktreecmd.SettingsLocalNotIgnored {
			notices = append(notices, st.Message)
		}
	}
	// 6. a team worktree: the team file loses its known stale lines (lets-taero K12)
	notices = append(notices, teamMigrateNotices(root, mainRoot, sessionID)...)
	return strings.Join(notices, "\n")
}

// teamMigrateNotices runs teamfile.Migrate for the team that claims the worktree at
// root, and returns one Notice line per removed line (or one for a failure). No
// team, a FindByWorktree error or a busy lock -> nothing. FindByWorktree's warnings
// name only OTHER malformed files, so they never block this team's migration and
// add no Notice here (`lets worktree info` and /lets:start report them). It never
// blocks or fails the hook.
//
// The migration lock serialises hooks; it cannot stop a model's Edit, so the step
// defers (nothing, the next start retries) unless the hook's own Claude Code process
// is identified (ccregistry.CallerSession, its id equal to the payload's session_id)
// and no OTHER live registry process carries the lead's name - the team file's
// lead_name, else <c>-lead - another process with the same session id included.
func teamMigrateNotices(root, mainRoot, sessionID string) []string {
	gitDir, ok := gitutil.LinkedWorktreeGitDir(root)
	if !ok {
		return nil
	}
	teams := filepath.Join(mainRoot, ".lets", "teams")
	team, ok, _, err := teamfile.FindByWorktree(teams, root, gitDir)
	if err != nil || !ok {
		return nil
	}
	if !noOtherLead(teams, team, sessionID) {
		return nil
	}
	msgs, err := teamfile.Migrate(teams, team)
	switch {
	case errors.Is(err, teamfile.ErrMigrateBusy):
		return nil
	case err != nil:
		return []string{fmt.Sprintf("Team file %s: not migrated (%v)", team, err)}
	}
	out := make([]string, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, fmt.Sprintf("Team file %s: %s", team, m))
	}
	return out
}

// noOtherLead is the migration's liveness guard: true only when the hook's own
// process is identified as session sessionID and no other live registry process is
// named the team's lead. Every doubt (no lead_name read, a lead name the registry
// cannot match, a degraded registry, an unidentified caller, a different id) is
// false - defer.
func noOtherLead(teams, team, sessionID string) bool {
	lead, err := teamfile.LeadName(teams, team)
	if err != nil {
		return false
	}
	if lead == "" {
		lead = team + "-lead" // the fallback worktreecmd info applies
	}
	if !ccregistry.ValidName(lead) {
		return false // no registry entry is NameOK under it: a live lead would go unseen
	}
	snap := ccregistry.Read(ccregistry.HomeDir())
	if snap.Degraded != nil {
		return false
	}
	self, err := snap.CallerSession()
	if err != nil || sessionID == "" || self.SessionID != sessionID {
		return false
	}
	for _, e := range snap.Entries {
		if e.NameOK && e.Name == lead && e.Pid != self.Pid {
			return false
		}
	}
	return true
}

// adoptNotice runs the self-heal's adopt: "" when it linked the worktree, else the
// Notice (lock busy, or the failure with its remediation).
func adoptNotice(ctx context.Context, root, rulesPath string) string {
	pluginRoot := ""
	if rulesPath != "" {
		pluginRoot = filepath.Dir(filepath.Dir(rulesPath)) // <plugin>/rules/lets-rules.md
	}
	res, err := worktreecmd.Adopt(ctx, root, worktreecmd.AdoptOptions{PluginRoot: pluginRoot, LockDeadline: selfHealLockDeadline})
	if err == nil && res != nil && res.OK {
		return ""
	}
	var e *worktreecmd.Error
	if errors.As(err, &e) && e.Kind == "adopt_lock_busy" {
		return fmt.Sprintf("adopt skipped: %s - /lets:start retries", e.Message)
	}
	kind, msg, remediation := "adopt_failed", "", ""
	if res != nil && res.Error != nil {
		kind, msg, remediation = res.Error.Kind, res.Error.Message, res.Error.Remediation
	} else if err != nil {
		msg = err.Error()
	}
	out := fmt.Sprintf("This worktree is not linked to the LETS project yet and adopt failed (%s): %s", kind, msg)
	if remediation != "" {
		out += " - " + remediation
	}
	return out + ". Nothing was deleted or forced."
}

// under reports whether path lies inside dir (both resolved through symlinks).
func under(path, dir string) bool {
	if p, err := filepath.EvalSymlinks(path); err == nil {
		path = p
	}
	if d, err := filepath.EvalSymlinks(dir); err == nil {
		dir = d
	}
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// sessionGuardFn builds the task-state session guard for the session sid; a var so
// tests spy.
var sessionGuardFn = sessionGuard

// sessionGuard judges from ONE registry snapshot: liveness, a re-mint proven by the
// stored session_proof, a parked session continued in THIS caller (lets-56ymc), and
// the caller's own proof. No registry at all keeps the unguarded refresh.
//
// Self proves own only through ccregistry.CallerSession: the nearest Claude Code
// process above this command must BE session own - a session id (the hook payload,
// $CLAUDE_CODE_SESSION_ID) is a claim, and a session launched inside another one is
// its own caller, never its parent's. ErrNoCallerSession, any other walk error, or a
// caller row that is another session (registry lag after /clear included) records no
// proof: fail closed, and a later Go write fills it.
func sessionGuard(sid string) taskstate.SessionGuard {
	snap := ccregistry.Read(ccregistry.HomeDir())
	if snap.Degraded != nil && snap.Degraded.Reason == "registry_absent" {
		return taskstate.SessionGuard{}
	}
	return taskstate.SessionGuard{
		Liveness: func(s string) taskstate.Liveness { return sessionLiveness(snap, s) },
		Rotated: func(s string, p taskstate.Proof) (string, bool) {
			if snap.ContinuedIn(s, sid) {
				return sid, true
			}
			if p.Session != s || p.Pid <= 0 {
				return "", false
			}
			if !snap.SameProcess(p.Pid, p.Started.UnixMilli()) {
				return "", false // the proof's process is gone or the pid was reused
			}
			return snap.Rotated(s, p.Pid, p.Started)
		},
		Self: func(own string) (taskstate.Proof, bool) {
			e, err := snap.CallerSession()
			if err != nil || e.SessionID != own || e.Pid <= 0 || e.StartedAt <= 0 {
				return taskstate.Proof{}, false
			}
			return taskstate.Proof{Session: own, Pid: e.Pid, Started: time.UnixMilli(e.StartedAt)}, true
		},
	}
}

// sessionLiveness: a session runs when the registry lists it, under peerProtocol 1
// or (Loose) another one. Not listed is dead only when the registry was read in
// full; an unparseable live entry might be it, and any other degraded read proves
// nothing - both unknown, so the guard holds.
func sessionLiveness(snap ccregistry.Snapshot, sid string) taskstate.Liveness {
	if _, ok := snap.Find(sid); ok {
		return taskstate.LiveAlive
	}
	if _, ok := snap.Loose[sid]; ok {
		return taskstate.LiveAlive
	}
	if snap.Degraded == nil {
		return taskstate.LiveDead
	}
	if snap.Degraded.Reason != "registry_protocol_unknown" {
		return taskstate.LiveUnknown
	}
	for _, why := range snap.Unrecognized {
		if why == "unparseable" {
			return taskstate.LiveUnknown
		}
	}
	return taskstate.LiveDead
}
