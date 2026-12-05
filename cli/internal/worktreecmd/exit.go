//go:build unix

package worktreecmd

import "errors"

// Exit codes returned by `lets worktree` subcommands. 0-2 are the standard
// shell conventions; 10..21 are typed failure classes that scripts can
// branch on without parsing prose. 22..29 reserved for future `adopt` and
// related subcommands (see backlog on lets-rqep4).
const (
	ExitOK                   = 0
	ExitGeneric              = 1
	ExitUsage                = 2
	ExitNotInRepo            = 10
	ExitInsideWorktree       = 11
	ExitWorktreeExists       = 12
	ExitBranchConflict       = 13 // overloaded; parse error.kind for specifics. See decisions table.
	ExitDirtyWorktree        = 14
	ExitBranchUnmerged       = 15
	ExitGitFailed            = 16
	ExitFilesystem           = 17
	ExitStaleWorktreePath    = 18
	ExitSymlinkSourceMissing = 19
	ExitVerifyFailed         = 20
	ExitUnpushedCommits      = 21
	ExitLetsDirConflict      = 22 // adopt: a real .lets with non-cache content (never deleted)
	ExitNotLinkedWorktree    = 23 // adopt / release: the directory is not a linked worktree
	ExitStoreLinkFailed      = 24 // a declared store link could not be made (foreign file at the link path)
	ExitTaskFileConflict     = 25 // adopt: .task-<slug> already names a different task
	ExitTaskStateLockBusy    = 26 // task-state: the lock was still held at the --wait deadline
	ExitTeamExists           = 27 // team-init: .lets/teams/<callsign>.md exists (the filesystem refused the link)
	ExitTemplateMissing      = 28 // team-init: <plugin-root>/templates/team.md is missing
	ExitNotTeamWorktree      = 29 // switch: no team file claims this worktree
	ExitUntrackedPresent     = 30 // switch --park: a new path (untracked or staged) has no --include
	ExitNoRemoteBase         = 31 // create (implicit base) / switch / base: a remote is configured but <remote>/<merge> is missing (no_remote_base), or which remote is ambiguous (remote_ambiguous); never the local <merge> while a remote is configured
	// 32 retired (members_live, lets-gbfpd) - never reused
	ExitTargetIsMergeBranch = 33 // switch: the target branch is the merge-branch
	ExitCallsignLive        = 34 // team-init: no free lead name for the callsign, or the explicit --lead-name is held by a live session or recorded by another team file
	ExitSessionHeld         = 35 // task-state set / switch: a live foreign session holds the session: line; nothing was written
	ExitCreatorConflict     = 36 // creator --set: the worktree is already recorded with the other creator; nothing written
	ExitCreatorUnreadable   = 37 // creator --set: the record file holds neither go nor orca; never overwritten
	ExitOrcaCreated         = 38 // remove: the worktree is recorded as Orca-created - lets orca remove, never git
	ExitCreatorUnknown      = 39 // remove: no creator record - the owner's answer (creator --set) first
	ExitWorktreeAmbiguous   = 40 // remove: more than one registered worktree of that name under .worktrees/
)

// ExitCode maps an error to its numeric exit code via errors.As.
// Returns ExitOK for nil, the typed code for a *Error (even when wrapped
// via fmt.Errorf("...%w", ...)), and ExitGeneric otherwise.
func ExitCode(err error) int {
	if err == nil {
		return ExitOK
	}
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ExitGeneric
}
