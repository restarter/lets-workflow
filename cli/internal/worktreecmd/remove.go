//go:build unix

package worktreecmd

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/restarter/lets-workflow/cli/internal/taskstate"
	"github.com/restarter/lets-workflow/cli/internal/trackeradapter"
	"github.com/restarter/lets-workflow/cli/internal/wtcreator"
)

// hasUserChanges returns true if `git status --porcelain` output contains any line
// that is not LETS-managed: `.lets`, a `.lets.pre-adopt*` directory adopt moved
// aside, each declared store link, and each link's parent directory entry (git
// shows an untracked `?? .beads/` for a parent create or adopt made). They are
// untracked relative to the worktree's branch HEAD and would otherwise mask the
// "is this worktree dirty?" question.
func hasUserChanges(porcelain string, links []trackeradapter.Link) bool {
	for _, l := range strings.Split(porcelain, "\n") {
		if l == "" {
			continue
		}
		// Porcelain lines are "XY <path>" (2 status chars + space + path).
		if len(l) < 4 {
			return true
		}
		path := strings.TrimSuffix(strings.TrimSpace(l[2:]), "/")
		// git C-quotes a path with special characters ("dir\tx/.DS_Store").
		if strings.HasPrefix(path, "\"") {
			if u, err := strconv.Unquote(path); err == nil {
				path = u
			}
		}
		if path == ".lets" || strings.HasPrefix(path, ".lets/") || strings.HasPrefix(path, ".lets.pre-adopt") || isDeclaredLink(path, links) {
			continue
		}
		if strings.HasPrefix(l, "??") && filepath.Base(path) == ".DS_Store" {
			continue // untracked macOS Finder litter, never user work (lets-yeyhz); a tracked one that changed stays dirty
		}
		return true
	}
	return false
}

// gitWorktreeRemove runs `git worktree remove --force` - a test seam.
var gitWorktreeRemove = func(ctx context.Context, root, path string) ([]byte, error) {
	return gitWorktreeRemoveCmd(ctx, root, path).CombinedOutput()
}

// gitWorktreeRemoveCmd is the remove command, in the C locale so the
// "Directory not empty" match below holds in every locale.
func gitWorktreeRemoveCmd(ctx context.Context, root, path string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", "-C", root, "worktree", "remove", "--force", path)
	cmd.Env = gitCEnv()
	return cmd
}

// beforeLitterFinish runs inside finishLitter between its walk and its deletes - a
// test seam (a process that kept a reference into the moved tree writes there).
var beforeLitterFinish = func(dir string) {}

// afterLitterLstat runs inside finishLitter between a path's Lstat and its delete -
// a test seam for a swap in that window.
var afterLitterLstat = func(p string) {}

// finishLitter deletes a tree that held only Finder litter, non-recursively and
// deepest first: a regular .DS_Store file (Lstat right before, never following a
// symlink) or an empty directory (rmdir, which fails if anything appeared in it).
// Anything else, or any failed delete, stops it at once; it returns that path and
// deletes nothing more. A process holding a reference into the tree can still
// write there after the check - this never deletes what it wrote.
func finishLitter(dir string) (stuck string, err error) {
	var paths []string
	if werr := filepath.WalkDir(dir, func(p string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		paths = append(paths, p)
		return nil
	}); werr != nil {
		return dir, werr
	}
	beforeLitterFinish(dir)
	for i := len(paths) - 1; i >= 0; i-- {
		p := paths[i]
		fi, err := os.Lstat(p)
		if err != nil {
			return p, err
		}
		afterLitterLstat(p)
		// syscall, not os.Remove: os.Remove tries unlink before rmdir, so a directory
		// swapped for a user file after the Lstat would lose that file. Rmdir fails
		// on anything but an empty directory (ENOTEMPTY, ENOTDIR); Unlink fails on a
		// directory.
		switch {
		case fi.IsDir():
			if err = syscall.Rmdir(p); err != nil {
				// Name what appeared, so the owner sees which file stopped it.
				if entries, rerr := os.ReadDir(p); rerr == nil && len(entries) > 0 {
					names := make([]string, 0, 3)
					for _, e := range entries[:min(len(entries), 3)] {
						names = append(names, e.Name())
					}
					err = fmt.Errorf("%w: holds %s", err, strings.Join(names, ", "))
				}
			}
		case fi.Mode().IsRegular() && fi.Name() == ".DS_Store":
			err = syscall.Unlink(p)
		default:
			return p, errors.New("not Finder litter")
		}
		if err != nil {
			return p, err
		}
	}
	return "", nil
}

// nonLitter returns up to max paths (relative to dir) under dir that are not Finder
// litter: anything but a directory or a regular file named .DS_Store - a symlink,
// any other file, an entry the walk could not read. Symlinks are never followed;
// empty directories are litter.
func nonLitter(dir string, max int) []string {
	var out []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		rel, rerr := filepath.Rel(dir, p)
		if rerr != nil {
			rel = p
		}
		switch {
		case err != nil:
			out = append(out, rel)
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
		case d.IsDir():
			return nil
		case d.Type().IsRegular() && d.Name() == ".DS_Store":
			return nil
		default:
			out = append(out, rel)
		}
		if len(out) >= max {
			return filepath.SkipAll
		}
		return nil
	})
	return out
}

// isDeclaredLink reports whether path is a declared store link or one of its parents.
func isDeclaredLink(path string, links []trackeradapter.Link) bool {
	for _, l := range links {
		if path == l.Path {
			return true
		}
		for dir := filepath.ToSlash(filepath.Dir(l.Path)); dir != "." && dir != "/"; dir = filepath.ToSlash(filepath.Dir(dir)) {
			if path == dir {
				return true
			}
		}
	}
	return false
}

// RemoveOptions configures the remove flow.
type RemoveOptions struct {
	Name         string
	Force        bool
	DeleteBranch bool
	ForceBranch  bool   // if DeleteBranch and target unmerged: use -D instead of -d
	BranchOnly   bool   // skip worktree removal; just delete the branch (R3 follow-up)
	Branch       string // explicit branch name when BranchOnly=true
}

// Remove tears down a worktree (or in --branch-only mode, just the branch).
// Re-derives the actual branch via `git -C <wtPath> branch --show-current` so
// attach-mode worktrees (branch != worktree-<name>) are handled correctly.
func Remove(ctx context.Context, projectRoot string, opts RemoveOptions) (*RemoveResult, error) {
	res := &RemoveResult{
		Envelope: Envelope{
			SchemaVersion: SchemaVersion,
			Subcommand:    "remove",
			ProjectRoot:   projectRoot,
			Steps:         []Step{},
		},
	}
	addStep := func(status, msg string) {
		res.Steps = append(res.Steps, Step{Status: status, Message: msg})
	}
	fail := func(e *Error) (*RemoveResult, error) {
		res.OK = false
		res.Error = &ErrorInfo{Kind: e.Kind, Message: e.Message, Remediation: e.Remediation}
		return res, e
	}

	if err := ValidateName(ctx, opts.Name); err != nil {
		var e *Error
		if errors.As(err, &e) {
			return fail(e)
		}
		return fail(&Error{Code: ExitUsage, Kind: "name_validation", Cause: err})
	}

	// --branch-only path: skip all worktree FS ops, just delete the branch.
	if opts.BranchOnly {
		if opts.Branch == "" {
			return fail(&Error{
				Code:    ExitUsage,
				Kind:    "branch_only_no_branch",
				Message: "--branch-only requires --branch <name>",
			})
		}
		if !opts.DeleteBranch {
			return fail(&Error{
				Code:    ExitUsage,
				Kind:    "branch_only_no_delete",
				Message: "--branch-only requires --delete-branch",
			})
		}
		msg, e := deleteBranch(ctx, projectRoot, opts.Branch, opts.ForceBranch, mergeBranch(projectRoot))
		if e != nil {
			return fail(e)
		}
		addStep(StepOK, msg)
		res.OK = true
		res.Removed = &RemovedInfo{Name: opts.Name, Branch: opts.Branch, BranchDeleted: true}
		return res, nil
	}

	// Full worktree+branch removal path. K7 (lets-t5nom): the name is looked up
	// among this repository's registered worktrees, flat or Orca-nested.
	wtPath, kind := lookupWorktree(ctx, projectRoot, opts.Name)
	switch kind {
	case "worktree_ambiguous":
		return fail(&Error{
			Code:        ExitWorktreeAmbiguous,
			Kind:        "worktree_ambiguous",
			Message:     fmt.Sprintf("more than one worktree named %q under %s/.worktrees/: %s", opts.Name, projectRoot, strings.Join(namedUnderWorktrees(ctx, projectRoot, opts.Name), ", ")),
			Remediation: "none of them is the one Go-recorded worktree of that name: an orca one goes through `lets orca remove --path <p>`; an unknown one gets `lets worktree creator --path <p> --set go|orca` first; two or more go ones cannot be told apart by name - rename or remove one by hand",
		})
	case "worktree_external":
		return fail(&Error{
			Code:        ExitGeneric,
			Kind:        "worktree_external",
			Message:     fmt.Sprintf("worktree %q lives outside %s/.worktrees/", opts.Name, projectRoot),
			Remediation: "archive it in Orca or run lets worktree release from inside it",
		})
	}
	if _, err := os.Lstat(wtPath); err != nil {
		if !slices.Contains(worktreePaths(ctx, projectRoot), wtPath) {
			return removeAlreadyGone(ctx, projectRoot, opts, res, addStep, fail)
		}
		// Registered but the directory is gone: the normal flow prunes it - nothing
		// on disk can be lost, and the record went with the directory.
	} else {
		// K6 (lets-t5nom): removal is routed by the creator record, before the nets
		// and before --force is considered.
		switch c, _ := wtcreator.Of(wtPath); c {
		case wtcreator.Go:
			// the Go route below
		case wtcreator.Orca:
			return fail(&Error{Code: ExitOrcaCreated, Kind: "orca_created",
				Message:     fmt.Sprintf("%s was created by Orca - LETS never removes it with git", wtPath),
				Remediation: fmt.Sprintf("lets orca remove --path %s (Orca's archive hook runs lets worktree release)", wtPath)})
		default:
			return fail(&Error{Code: ExitCreatorUnknown, Kind: "creator_unknown",
				Message:     fmt.Sprintf("no record of who created %s", wtPath),
				Remediation: fmt.Sprintf("ask the owner, then lets worktree creator --path %s --set go|orca and remove again", wtPath)})
		}
	}
	addStep(StepOK, fmt.Sprintf("found worktree at %s", wtPath))

	// Re-derive actual branch (attach case: branch != worktree-<name>).
	branchOut, _ := exec.CommandContext(ctx, "git", "-C", wtPath, "branch", "--show-current").Output()
	branch := strings.TrimSpace(string(branchOut))

	// Safety check unless --force. The LETS-managed `.lets` and declared store
	// symlinks always appear as untracked in the worktree (their branch HEAD
	// commit doesn't carry these paths). Filter them out so a freshly-created
	// worktree is not falsely classified as "dirty".
	statusOut, _ := exec.CommandContext(ctx, "git", "-C", wtPath, "status", "--porcelain", "--untracked-files=all").Output()
	dirty := hasUserChanges(string(statusOut), loadStoreLinks(projectRoot, "", func(string, string) {}))
	if dirty && !opts.Force {
		return fail(&Error{
			Code:        ExitDirtyWorktree,
			Kind:        "dirty_worktree",
			Message:     "worktree has uncommitted changes",
			Remediation: "commit, stash, or run with --force to discard",
		})
	}
	addStep(StepOK, "safety check (clean or --force)")

	// Unpushed-commits safety net (parity with pre-rewrite markdown Step R2).
	// `git log @{u}.. --oneline` lists local commits not present in the
	// upstream branch. When it fails - no upstream configured, or one configured
	// but gone - and a remote is configured with no upstream, the commits no
	// remote-tracking ref holds are counted instead (lets-qjt3h KD9); only when
	// nothing can be counted do we surface a warn step naming why and continue
	// (caller can still see the branch will be deleted if --delete-branch is set).
	// Skipped under --force.
	if !opts.Force {
		out, err := exec.CommandContext(ctx, "git", "-C", wtPath, "log", "@{u}..", "--oneline").CombinedOutput()
		switch {
		case err == nil && len(strings.TrimSpace(string(out))) > 0:
			count := strings.Count(strings.TrimSpace(string(out)), "\n") + 1
			return fail(&Error{
				Code:        ExitUnpushedCommits,
				Kind:        "unpushed_commits",
				Message:     fmt.Sprintf("worktree has %d unpushed commit(s) on branch %q", count, branch),
				Remediation: "push the branch (or pass --force to discard them along with the worktree)",
			})
		case err != nil:
			// No upstream - the normal state of a branch an implicit cut made (KD6). With a
			// remote configured, count the commits no remote-tracking ref holds: they
			// exist only here, which is what this gate protects (lets-qjt3h KD9).
			n, counted, why := unpushedWithoutUpstream(ctx, wtPath, branch)
			switch {
			case counted && n > 0:
				return fail(&Error{
					Code:        ExitUnpushedCommits,
					Kind:        "unpushed_commits",
					Message:     fmt.Sprintf("worktree has %d commit(s) on branch %q that no remote has (no upstream configured)", n, branch),
					Remediation: "push the branch (or pass --force to discard them along with the worktree)",
				})
			case counted:
				addStep(StepOK, "no unpushed commits (no upstream; every commit is on a remote)")
			default:
				// An upstream configured but gone (a squash-merged, deleted PR branch), no
				// remote configured (nothing is ever pushed there), or git failed: don't
				// block, but flag it - and why - so the JSON envelope makes the gap visible.
				addStep(StepWarn, "skipped unpushed-commits check ("+why+")")
			}
		default:
			addStep(StepOK, "no unpushed commits on upstream")
		}
	}

	// Path-descendant guard before any destructive op.
	if !pathDescendantOfWorktrees(projectRoot, wtPath) {
		return fail(&Error{
			Code:    ExitFilesystem,
			Kind:    "remove_refused_path_escape",
			Message: fmt.Sprintf("path %q outside %s/.worktrees/; refusing", wtPath, projectRoot),
		})
	}

	if out, err := gitWorktreeRemove(ctx, projectRoot, wtPath); err != nil {
		msg := redactCreds(strings.TrimSpace(string(out)))
		// Finder can re-create .DS_Store while git deletes the tree, and git stops at
		// the non-empty directory with the tree half gone (lets-yeyhz). Finish exactly
		// that case - and only when what is left is Finder litter: RemoveAll is the one
		// irreversible step, and in a race the leftovers could be anything (MAIN-LETS).
		// Any other failure (a locked worktree, permissions) stays an error.
		if !strings.Contains(msg, "Directory not empty") {
			return fail(&Error{Code: ExitGitFailed, Kind: "git_worktree_remove_failed", Message: msg, Cause: err})
		}
		// Move the tree aside first, so nothing written to wtPath after the check can
		// be deleted with it: the check and the RemoveAll see the same, renamed tree.
		aside := wtPath + ".removing-" + strconv.Itoa(os.Getpid())
		if rnErr := os.Rename(wtPath, aside); rnErr != nil {
			return fail(&Error{Code: ExitGitFailed, Kind: "git_worktree_remove_failed", Message: msg + "; could not move the rest aside to finish: " + rnErr.Error(), Cause: err})
		}
		putBack := func(why string) (*RemoveResult, error) {
			if backErr := os.Rename(aside, wtPath); backErr != nil {
				why += "; it could not be moved back and is at " + aside + " (" + backErr.Error() + ")"
			}
			return fail(&Error{Code: ExitGitFailed, Kind: "git_worktree_remove_failed", Message: msg + "; " + why,
				Remediation: "check those files, then remove the directory by hand and run `git worktree prune`", Cause: err})
		}
		if !pathDescendantOfWorktrees(projectRoot, aside) {
			return putBack(fmt.Sprintf("left in place - %q is outside %s/.worktrees/", aside, projectRoot))
		}
		if other := nonLitter(aside, 3); len(other) > 0 {
			return putBack("left in place - not only .DS_Store remains: " + strings.Join(other, ", "))
		}
		if stuck, rmErr := finishLitter(aside); rmErr != nil {
			where := "what remains is at " + aside
			if _, statErr := os.Lstat(aside); statErr == nil {
				if os.Rename(aside, wtPath) == nil {
					where = "what remains was moved back to " + wtPath
				}
			}
			return fail(&Error{Code: ExitGitFailed, Kind: "git_worktree_remove_failed",
				Message:     fmt.Sprintf("%s; finishing stopped at %s (%v) - %s", msg, stuck, rmErr, where),
				Remediation: "check what remains, then remove the directory by hand and run `git worktree prune`", Cause: err})
		}
		addStep(StepWarn, "git worktree remove stopped at a non-empty directory - finished by deleting the .DS_Store files and empty directories left")
	}
	_ = exec.CommandContext(ctx, "git", "-C", projectRoot, "worktree", "prune").Run()
	addStep(StepOK, "git worktree remove + prune")

	// Clean the per-branch task-state file (and the legacy session ref) now that the
	// worktree is gone. Keyed by the RE-DERIVED branch, so attach-mode worktrees
	// (branch != worktree-<name>) are cleaned too - the dir name alone would miss them.
	if branch != "" {
		cleanTaskState(projectRoot, branch)
		addStep(StepOK, "removed task-state file")
	}

	// Combined-mode: --delete-branch in same call also deletes the branch.
	branchDeleted := false
	if opts.DeleteBranch && branch != "" {
		msg, e := deleteBranch(ctx, projectRoot, branch, opts.ForceBranch, mergeBranch(projectRoot))
		if e != nil {
			return fail(e)
		}
		branchDeleted = true
		addStep(StepOK, msg)
	}

	res.OK = true
	res.Removed = &RemovedInfo{
		Name:                  opts.Name,
		Path:                  wtPath,
		Branch:                branch,
		BranchDeleted:         branchDeleted,
		HadUncommittedChanges: dirty,
		Forced:                opts.Force,
	}
	return res, nil
}

// deleteBranch is the ONE branch-delete step shared by --branch-only, the combined
// remove, and the already-gone path. Unforced, a branch that is an ancestor of the
// resolved remote's <merge> (else the local one) is deleted with -D: `git branch -d` measures
// "merged" against the LOCAL merge-branch, which lags its origin in a worktree setup
// and would refuse a branch that is merged upstream. Anything else keeps -d, which
// git measures against the branch's own upstream when it has one (else HEAD): a
// pushed branch is deleted - its commits live on the remote - and a branch with
// commits nowhere else fails with branch_unmerged.
func deleteBranch(ctx context.Context, root, branch string, force bool, merge string) (string, *Error) {
	flag, note := "-d", ""
	switch {
	case force:
		flag = "-D"
	default:
		if ok, ref := mergedUpstream(ctx, root, branch, merge); ok {
			flag = "-D"
			note = fmt.Sprintf("merged into %s (merge-base); ", shortRef(ref))
		}
	}
	// `--` between flags and the branch name prevents git from treating a branch
	// name that starts with "-" as another flag.
	out, err := exec.CommandContext(ctx, "git", "-C", root, "branch", flag, "--", branch).CombinedOutput()
	if err != nil {
		if flag == "-d" && strings.Contains(string(out), "not fully merged") {
			names := []string{}
			for _, ref := range mergeRefs(ctx, root, merge) {
				names = append(names, shortRef(ref))
			}
			return "", &Error{
				Code:        ExitBranchUnmerged,
				Kind:        "branch_unmerged",
				Message:     fmt.Sprintf("branch %q has unmerged commits", branch),
				Remediation: fmt.Sprintf("not merged into %s, and not pushed to its upstream; a squash/rebase merge is not detectable - pass --force-branch", strings.Join(names, " or ")),
				Cause:       err,
			}
		}
		return "", &Error{
			Code:    ExitGitFailed,
			Kind:    "branch_delete_failed",
			Message: redactCreds(strings.TrimSpace(string(out))),
			Cause:   err,
		}
	}
	if note != "" {
		return fmt.Sprintf("branch %q %sdeleted with -D", branch, note), nil
	}
	return fmt.Sprintf("branch %q deleted", branch), nil
}

// Why unpushedWithoutUpstream did not count (the remove warn names it, c4-F1).
const (
	uncountedUpstreamGone = "upstream configured but gone"
	uncountedNoRemote     = "no remote configured"
	uncountedGitFailed    = "git failed"
)

// unpushedWithoutUpstream counts the commits of the worktree's HEAD that no
// remote-tracking ref holds, for a branch with NO upstream configured - the state an
// implicit cut leaves (lets-qjt3h KD9). counted=false, with why, when an upstream is
// configured but gone (a PR merged with `--delete-branch` + prune: after a squash or rebase merge the rewritten
// commits are on no remote, yet merged), with no remote configured (nothing is ever
// pushed there, and --not --remotes would count the whole history), or when git fails.
func unpushedWithoutUpstream(ctx context.Context, wtPath, branch string) (n int, counted bool, why string) {
	if exec.CommandContext(ctx, "git", "-C", wtPath, "config", "--get", "branch."+branch+".merge").Run() == nil {
		return 0, false, uncountedUpstreamGone
	}
	remotes, err := exec.CommandContext(ctx, "git", "-C", wtPath, "remote").Output()
	switch {
	case err != nil:
		return 0, false, uncountedGitFailed
	case len(strings.Fields(string(remotes))) == 0:
		return 0, false, uncountedNoRemote
	}
	out, err := exec.CommandContext(ctx, "git", "-C", wtPath, "rev-list", "--count", "HEAD", "--not", "--remotes").Output()
	if err != nil {
		return 0, false, uncountedGitFailed
	}
	if n, err = strconv.Atoi(strings.TrimSpace(string(out))); err != nil {
		return 0, false, uncountedGitFailed
	}
	return n, true, ""
}

// lookupWorktree finds <name> among the worktrees git registers for root: under
// <root>/.worktrees/ at depth 1 (flat, LETS and Orca) or depth 2 (Orca's nested
// <repo>/<name>), by basename. Exactly one is the target; of several, the one
// recorded as Go-created when exactly one is, else worktree_ambiguous; a match only
// outside .worktrees/ is worktree_external. No
// match: the flat path, for the already-gone / not-found flow (lets-t5nom K7).
func lookupWorktree(ctx context.Context, root, name string) (path string, kind string) {
	in, out := splitNamed(ctx, root, name)
	switch {
	case len(in) == 1:
		return in[0], ""
	case len(in) > 1:
		// Exactly one Go-recorded candidate is the Go route's own target (lets
		// worktree remove takes only a name); the others go through their routes.
		var goPaths []string
		for _, p := range in {
			if c, _ := wtcreator.Of(p); c == wtcreator.Go {
				goPaths = append(goPaths, p)
			}
		}
		if len(goPaths) == 1 {
			return goPaths[0], ""
		}
		return "", "worktree_ambiguous"
	case len(out) > 0:
		return "", "worktree_external"
	}
	return filepath.Join(root, ".worktrees", name), ""
}

// namedUnderWorktrees lists the registered worktrees named name under .worktrees/
// (depth 1 or 2), each with its creator - what a worktree_ambiguous message names.
func namedUnderWorktrees(ctx context.Context, root, name string) []string {
	in, _ := splitNamed(ctx, root, name)
	out := make([]string, 0, len(in))
	for _, p := range in {
		c, _ := wtcreator.Of(p)
		out = append(out, p+" ("+c+")")
	}
	return out
}

// splitNamed splits the registered worktrees whose basename is name into those
// under <root>/.worktrees/ at depth 1 or 2 and the rest. Paths are compared after
// symlink resolution, so a root given through a symlink still matches git's paths.
func splitNamed(ctx context.Context, root, name string) (in, out []string) {
	resolve := func(p string) string {
		if real, err := filepath.EvalSymlinks(p); err == nil {
			return real
		}
		return p
	}
	base := resolve(filepath.Join(root, ".worktrees"))
	for _, p := range worktreePaths(ctx, root) {
		if filepath.Base(p) != name {
			continue
		}
		rel, err := filepath.Rel(base, resolve(p))
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && strings.Count(filepath.ToSlash(rel), "/") <= 1 {
			in = append(in, p)
		} else {
			out = append(out, p)
		}
	}
	return in, out
}

// worktreePaths lists every worktree path git knows for root (main checkout included).
func worktreePaths(ctx context.Context, root string) []string {
	out, _ := exec.CommandContext(ctx, "git", "-C", root, "worktree", "list", "--porcelain").Output()
	var paths []string
	for _, line := range strings.Split(string(out), "\n") {
		if p, ok := strings.CutPrefix(line, "worktree "); ok {
			paths = append(paths, strings.TrimSpace(p))
		}
	}
	return paths
}

// cleanTaskState removes the per-branch task-state file (through taskstate, its one
// owner, which also sweeps stranded atomic-write temps) and the legacy session ref.
func cleanTaskState(projectRoot, branch string) {
	slug, ok := taskstate.Slug(branch)
	if !ok {
		return
	}
	letsDir := filepath.Join(projectRoot, ".lets")
	_ = taskstate.Remove(letsDir, slug, time.Now().Add(3*time.Second))
	_ = os.Remove(filepath.Join(letsDir, "sessions", ".session-start-ref-"+slug))
}

// removeAlreadyGone finishes the branch step for a worktree whose directory and git
// registration are both gone (removed by hand, by another tool, or by an earlier run
// that died after `git worktree remove`). Idempotent: with no candidate branch left
// it is still worktree_not_found.
func removeAlreadyGone(ctx context.Context, projectRoot string, opts RemoveOptions, res *RemoveResult,
	addStep func(status, msg string), fail func(*Error) (*RemoveResult, error)) (*RemoveResult, error) {
	var branch string
	for _, c := range []string{opts.Branch, conventionCandidate(ctx, projectRoot, opts.Name), "worktree-" + opts.Name, opts.Name} {
		if c != "" && refExists(ctx, projectRoot, "refs/heads/"+c) {
			branch = c
			break
		}
	}
	if branch == "" {
		return fail(&Error{
			Code:        ExitGeneric,
			Kind:        "worktree_not_found",
			Message:     fmt.Sprintf("worktree %q not found", opts.Name),
			Remediation: "run `lets worktree list` to see available worktrees",
		})
	}
	addStep(StepOK, fmt.Sprintf("worktree %q already gone; finishing the branch step for %q", opts.Name, branch))
	cleanTaskState(projectRoot, branch)
	branchDeleted := false
	if opts.DeleteBranch {
		msg, e := deleteBranch(ctx, projectRoot, branch, opts.ForceBranch, mergeBranch(projectRoot))
		if e != nil {
			return fail(e)
		}
		branchDeleted = true
		addStep(StepOK, msg)
	}
	res.OK = true
	res.Removed = &RemovedInfo{Name: opts.Name, Branch: branch, BranchDeleted: branchDeleted, AlreadyGone: true}
	return res, nil
}
