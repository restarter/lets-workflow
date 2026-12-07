//go:build unix

package worktreecmd_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/restarter/lets-workflow/cli/internal/worktreecmd"
	"github.com/restarter/lets-workflow/cli/internal/wtcreator"
)

func TestRemove_Clean(t *testing.T) {
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "foo", Mode: worktreecmd.BranchAuto}); err != nil {
		t.Fatal(err)
	}
	res, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "foo"})
	if err != nil || !res.OK {
		t.Fatalf("err=%v ok=%v", err, res.OK)
	}
	if _, err := os.Stat(filepath.Join(repo, ".worktrees", "foo")); !os.IsNotExist(err) {
		t.Errorf("worktree dir still exists")
	}
}

func TestRemove_DirtyBlocks(t *testing.T) {
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	cr, _ := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "foo", Mode: worktreecmd.BranchAuto})
	if err := os.WriteFile(filepath.Join(cr.Worktree.Path, "new.txt"), []byte("dirty"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "foo"})
	var e *worktreecmd.Error
	if !errors.As(err, &e) || e.Code != worktreecmd.ExitDirtyWorktree {
		t.Errorf("want ExitDirtyWorktree, got %v", err)
	}
}

func TestRemove_DirtyForce(t *testing.T) {
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	cr, _ := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "foo", Mode: worktreecmd.BranchAuto})
	if err := os.WriteFile(filepath.Join(cr.Worktree.Path, "new.txt"), []byte("dirty"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "foo", Force: true})
	if err != nil || !res.OK {
		t.Fatalf("err=%v ok=%v", err, res.OK)
	}
}

func TestRemove_DeleteBranchMerged(t *testing.T) {
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "foo", Mode: worktreecmd.BranchAuto}); err != nil {
		t.Fatal(err)
	}
	res, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "foo", DeleteBranch: true})
	if err != nil || !res.OK {
		t.Fatal(err)
	}
	if !res.Removed.BranchDeleted {
		t.Error("expected branch_deleted=true")
	}
	out, _ := exec.Command("git", "-C", repo, "branch", "--list", "worktree-foo").Output()
	if strings.Contains(string(out), "worktree-foo") {
		t.Errorf("branch survived: %s", out)
	}
}

func TestRemove_DeleteBranchUnmerged(t *testing.T) {
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	cr, _ := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "foo", Mode: worktreecmd.BranchAuto})
	runIn(t, cr.Worktree.Path, "git", "commit", "--allow-empty", "-m", "wt commit")
	_, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{
		Name: "foo", Force: true, DeleteBranch: true,
	})
	var e *worktreecmd.Error
	if !errors.As(err, &e) || e.Code != worktreecmd.ExitBranchUnmerged {
		t.Errorf("want ExitBranchUnmerged, got %v", err)
	}
}

// Unpushed-commits guard: parity with pre-rewrite markdown Step R2. A
// worktree with local commits ahead of upstream must block remove without
// --force. The original safety net was lost when the markdown rewrote into
// a thin dispatcher; this re-adds it as a typed error in the Go subcommand.
func TestRemove_UnpushedCommitsBlocks(t *testing.T) {
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	cr, _ := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "foo", Mode: worktreecmd.BranchAuto})
	// Stand up an upstream by registering the main repo itself as a remote,
	// pointing the worktree's branch upstream at remote/main, then committing
	// onto the worktree branch so log @{u}.. has output.
	runIn(t, repo, "git", "remote", "add", "origin", repo)
	runIn(t, repo, "git", "fetch", "origin", "--quiet")
	runIn(t, cr.Worktree.Path, "git", "branch", "--set-upstream-to=origin/main")
	runIn(t, cr.Worktree.Path, "git", "commit", "--allow-empty", "-m", "wt commit")

	_, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "foo"})
	var e *worktreecmd.Error
	if !errors.As(err, &e) || e.Code != worktreecmd.ExitUnpushedCommits || e.Kind != "unpushed_commits" {
		t.Errorf("want ExitUnpushedCommits/unpushed_commits, got %v (kind=%q)", err, func() string {
			if e == nil {
				return ""
			}
			return e.Kind
		}())
	}
}

// --force bypasses the unpushed-commits guard the same way it bypasses the
// dirty-worktree guard.
func TestRemove_UnpushedCommitsForce(t *testing.T) {
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	cr, _ := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "foo", Mode: worktreecmd.BranchAuto})
	runIn(t, repo, "git", "remote", "add", "origin", repo)
	runIn(t, repo, "git", "fetch", "origin", "--quiet")
	runIn(t, cr.Worktree.Path, "git", "branch", "--set-upstream-to=origin/main")
	runIn(t, cr.Worktree.Path, "git", "commit", "--allow-empty", "-m", "wt commit")

	res, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "foo", Force: true})
	if err != nil || !res.OK {
		t.Fatalf("--force should bypass unpushed-commits guard: err=%v ok=%v", err, res.OK)
	}
}

// No upstream configured (common for attach-mode worktrees on local-only
// branches): the check is skipped with a warn step rather than blocking.
func TestRemove_NoUpstreamSkipsCheck(t *testing.T) {
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "foo", Mode: worktreecmd.BranchAuto}); err != nil {
		t.Fatal(err)
	}
	// No remote, no upstream — `git log @{u}..` fails. Should warn-and-continue.
	res, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "foo"})
	if err != nil || !res.OK {
		t.Fatalf("no-upstream worktree should remove cleanly: err=%v ok=%v", err, res.OK)
	}
	hasWarn := false
	for _, s := range res.Steps {
		if s.Status == worktreecmd.StepWarn && strings.Contains(s.Message, "skipped unpushed-commits check (no remote configured)") {
			hasWarn = true
		}
	}
	if !hasWarn {
		t.Errorf("expected a warn step naming why the check was skipped (no remote configured); got steps=%+v", res.Steps)
	}
}

// R3 single-trip flow: remove worktree first, then call --branch-only follow-up.
func TestRemove_BranchOnly_AfterWorktreeRemoved(t *testing.T) {
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	cr, _ := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "foo", Mode: worktreecmd.BranchAuto})
	branch := cr.Worktree.Branch
	if _, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "foo"}); err != nil {
		t.Fatal(err)
	}
	res, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{
		Name: "foo", BranchOnly: true, Branch: branch, DeleteBranch: true,
	})
	if err != nil || !res.OK || res.Removed == nil || !res.Removed.BranchDeleted {
		t.Errorf("R3 branch-only failed: err=%v ok=%v removed=%+v", err, res.OK, res.Removed)
	}
}

// Legacy state: bd-worktree's stale .beads/redirect must not block removal.
func TestRemove_MigrationFromLegacyState(t *testing.T) {
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	wtPath := filepath.Join(repo, ".worktrees", "legacy")
	runIn(t, repo, "git", "worktree", "add", "-b", "worktree-legacy", wtPath, "main")
	recordCreator(t, wtPath, wtcreator.Go)
	if err := os.MkdirAll(filepath.Join(wtPath, ".beads"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wtPath, ".beads", "redirect"), []byte("../../.beads"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "legacy", Force: true})
	if err != nil || !res.OK {
		t.Errorf("legacy worktree removal failed: err=%v ok=%v", err, res.OK)
	}
}

// Remove deletes the per-branch .task state file (keyed by the re-derived
// branch) along with the legacy session ref - lets-dsdmp.
func TestRemove_DeletesTaskStateFile(t *testing.T) {
	repo := initRepo(t)
	sessions := filepath.Join(repo, ".lets", "sessions")
	if err := os.MkdirAll(sessions, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "foo", Mode: worktreecmd.BranchAuto}); err != nil {
		t.Fatal(err)
	}
	// take-task would have written these for branch worktree-foo.
	taskFile := filepath.Join(sessions, ".task-worktree-foo")
	legacyFile := filepath.Join(sessions, ".session-start-ref-worktree-foo")
	for _, f := range []string{taskFile, legacyFile} {
		if err := os.WriteFile(f, []byte("task: lets-x\nstart: abc\nsession: s sid\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	res, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "foo"})
	if err != nil || !res.OK {
		t.Fatalf("err=%v ok=%v", err, res.OK)
	}
	for _, f := range []string{taskFile, legacyFile} {
		if _, err := os.Stat(f); !os.IsNotExist(err) {
			t.Errorf("state file %s not cleaned up after remove: %v", filepath.Base(f), err)
		}
	}
}

// Attach-mode: the worktree dir name differs from the branch, so the state file
// is keyed by the RE-DERIVED branch. Deriving the slug from the dir name would
// miss it - this locks the re-derivation in remove.go (lets-dsdmp, review S4).
func TestRemove_DeletesTaskStateFile_AttachMode(t *testing.T) {
	repo := initRepo(t)
	sessions := filepath.Join(repo, ".lets", "sessions")
	if err := os.MkdirAll(sessions, 0o755); err != nil {
		t.Fatal(err)
	}
	// Existing branch attached to a worktree whose dir name ("myattach") != branch.
	runIn(t, repo, "git", "branch", "feature/bar")
	wtPath := filepath.Join(repo, ".worktrees", "myattach")
	runIn(t, repo, "git", "worktree", "add", wtPath, "feature/bar")
	recordCreator(t, wtPath, wtcreator.Go)
	// take-task keys by the attached branch (feature/bar -> feature-bar), NOT the dir.
	taskFile := filepath.Join(sessions, ".task-feature-bar")
	if err := os.WriteFile(taskFile, []byte("task: lets-x\nstart: abc\nsession: s sid\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "myattach", Force: true})
	if err != nil || !res.OK {
		t.Fatalf("err=%v ok=%v", err, res.OK)
	}
	if _, err := os.Stat(taskFile); !os.IsNotExist(err) {
		t.Errorf("attach-mode .task-feature-bar not cleaned (dir-name slug would miss it): %v", err)
	}
}

func TestRemove_DeleteBranchMergedUpstreamWhileLocalMainLags(t *testing.T) {
	repo := initRepoWithOrigin(t)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	cr, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "foo", Mode: worktreecmd.BranchAuto})
	if err != nil {
		t.Fatal(err)
	}
	runIn(t, cr.Worktree.Path, "git", "commit", "-q", "--allow-empty", "-m", "work")
	runIn(t, repo, "git", "push", "-q", "origin", "worktree-foo:main") // merged upstream; local main lags
	runIn(t, repo, "git", "fetch", "-q", "origin")

	res, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "foo", DeleteBranch: true})
	if err != nil || !res.OK {
		t.Fatalf("err=%v ok=%v", err, res != nil && res.OK)
	}
	if !res.Removed.BranchDeleted {
		t.Error("expected branch_deleted=true for a branch merged into origin/main")
	}
	var sawMergeBase bool
	for _, s := range res.Steps {
		if strings.Contains(s.Message, "merged into origin/main") {
			sawMergeBase = true
		}
	}
	if !sawMergeBase {
		t.Errorf("steps do not name the merge-base decision: %+v", res.Steps)
	}
}

func TestRemove_AlreadyGoneFinishesBranchStep(t *testing.T) {
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	cr, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "gone", Mode: worktreecmd.BranchAuto})
	if err != nil {
		t.Fatal(err)
	}
	runIn(t, repo, "git", "worktree", "remove", "--force", cr.Worktree.Path)
	runIn(t, repo, "git", "worktree", "prune")

	res, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "gone", DeleteBranch: true})
	if err != nil || !res.OK {
		t.Fatalf("err=%v", err)
	}
	if !res.Removed.AlreadyGone || !res.Removed.BranchDeleted || res.Removed.Branch != "worktree-gone" {
		t.Errorf("removed = %+v, want already_gone + branch_deleted for worktree-gone", res.Removed)
	}
	if out, _ := exec.Command("git", "-C", repo, "branch", "--list", "worktree-gone").Output(); len(out) != 0 {
		t.Errorf("branch still exists: %s", out)
	}

	// A second run has nothing left to finish: worktree_not_found.
	_, err = worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "gone", DeleteBranch: true})
	var e *worktreecmd.Error
	if !errors.As(err, &e) || e.Kind != "worktree_not_found" {
		t.Errorf("second run: want worktree_not_found, got %v", err)
	}
}

func TestRemove_ExternalWorktreeRefused(t *testing.T) {
	repo := initRepo(t)
	ext := filepath.Join(realTempDir(t), "outside")
	if err := os.MkdirAll(ext, 0o755); err != nil {
		t.Fatal(err)
	}
	runIn(t, repo, "git", "worktree", "add", "-q", "-b", "bar-branch", filepath.Join(ext, "bar"))

	_, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "bar", DeleteBranch: true})
	var e *worktreecmd.Error
	if !errors.As(err, &e) || e.Kind != "worktree_external" {
		t.Fatalf("want worktree_external, got %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(ext, "bar")); statErr != nil {
		t.Errorf("external worktree must be left alone: %v", statErr)
	}
}

func TestRemove_LetsManagedEntriesAreNotDirty(t *testing.T) {
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, ".beads"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".beads", ".env"), []byte("X=1"), 0o600); err != nil {
		t.Fatal(err)
	}
	installAdapter(t, repo, "beads", "links: `.beads/.env` (0600).")
	cr, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "foo", Mode: worktreecmd.BranchAuto})
	if err != nil {
		t.Fatal(err)
	}
	// adopt's moved-aside cache dir is LETS-managed too
	if err := os.MkdirAll(filepath.Join(cr.Worktree.Path, ".lets.pre-adopt", "cache"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cr.Worktree.Path, ".lets.pre-adopt", "cache", "usage"), []byte("u"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "foo"})
	if err != nil || !res.OK || res.Removed.HadUncommittedChanges {
		t.Fatalf("a worktree holding only LETS-managed entries must not be dirty: err=%v removed=%+v", err, res.Removed)
	}
}

func TestList_StoreLinksFromAdapter(t *testing.T) {
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, ".beads"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".beads", ".env"), []byte("X=1"), 0o600); err != nil {
		t.Fatal(err)
	}
	installAdapter(t, repo, "beads", "links: `.beads/.env` (0600).")
	if _, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "foo", Mode: worktreecmd.BranchAuto}); err != nil {
		t.Fatal(err)
	}
	res, err := worktreecmd.List(context.Background(), repo)
	if err != nil || len(res.Worktrees) != 1 {
		t.Fatalf("err=%v worktrees=%+v", err, res.Worktrees)
	}
	w := res.Worktrees[0]
	if !w.StoreLinked || !w.BeadsSymlinked || len(w.StoreLinks) != 1 || !w.StoreLinks[0].Linked {
		t.Errorf("store links = %+v linked=%v", w.StoreLinks, w.StoreLinked)
	}
	var b strings.Builder
	worktreecmd.RenderList(&b, res)
	if !strings.Contains(b.String(), "STORE") || strings.Contains(b.String(), "BEADS") {
		t.Errorf("list table must show STORE, not BEADS:\n%s", b.String())
	}
}

// No upstream but a remote (lets-qjt3h KD9): a commit that no remote has still blocks.
func TestRemove_NoUpstreamUnpushedBlocks(t *testing.T) {
	repo := initRepoWithOrigin(t)
	mustMkdir(t, filepath.Join(repo, ".lets"))
	cr, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "foo", Mode: worktreecmd.BranchAuto})
	if err != nil {
		t.Fatal(err)
	}
	runIn(t, cr.Worktree.Path, "git", "commit", "-q", "--allow-empty", "-m", "never pushed")
	_, err = worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "foo"})
	var e *worktreecmd.Error
	if !errors.As(err, &e) || e.Code != worktreecmd.ExitUnpushedCommits || e.Kind != "unpushed_commits" {
		t.Fatalf("want 21 unpushed_commits for a never-pushed branch without upstream, got %v", err)
	}
}

// Cut from the remote base with nothing new: no upstream, every commit is on a
// remote - removes, with an ok step and no skip warning.
func TestRemove_NoUpstreamNothingNewRemoves(t *testing.T) {
	repo := initRepoWithOrigin(t)
	mustMkdir(t, filepath.Join(repo, ".lets"))
	if _, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "foo", Mode: worktreecmd.BranchAuto}); err != nil {
		t.Fatal(err)
	}
	res, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "foo"})
	if err != nil || !res.OK {
		t.Fatalf("err=%v ok=%v", err, res != nil && res.OK)
	}
	for _, s := range res.Steps {
		if s.Status == worktreecmd.StepWarn && strings.Contains(s.Message, "skipped unpushed-commits check") {
			t.Errorf("a counted check must not warn: %+v", res.Steps)
		}
	}
}

// An upstream configured but gone - a squash-merged PR's --delete-branch deleted the remote
// branch and a fetch pruned it: the commits are on no remote, yet merged. Remove
// keeps today's warn, never a false 21 (skeptic2).
func TestRemove_GoneUpstreamKeepsWarn(t *testing.T) {
	repo := initRepoWithOrigin(t)
	mustMkdir(t, filepath.Join(repo, ".lets"))
	cr, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "foo", Mode: worktreecmd.BranchAuto})
	if err != nil {
		t.Fatal(err)
	}
	runIn(t, cr.Worktree.Path, "git", "commit", "-q", "--allow-empty", "-m", "squash-merged later")
	runIn(t, cr.Worktree.Path, "git", "push", "-q", "-u", "origin", "worktree-foo")
	runIn(t, repo, "git", "push", "-q", "origin", "--delete", "worktree-foo")
	runIn(t, repo, "git", "fetch", "-q", "--prune", "origin")
	res, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "foo"})
	if err != nil || !res.OK {
		t.Fatalf("a gone upstream must not block: err=%v", err)
	}
	warned := false
	for _, s := range res.Steps {
		warned = warned || (s.Status == worktreecmd.StepWarn && strings.Contains(s.Message, "skipped unpushed-commits check (upstream configured but gone)"))
	}
	if !warned {
		t.Errorf("want the skip warn naming a gone upstream: %+v", res.Steps)
	}
}

// TestRemove_DSStoreIsNotDirty: Finder's .DS_Store, at any level, is OS litter,
// not user work (lets-yeyhz).
func TestRemove_DSStoreIsNotDirty(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null") // a global excludesfile must not hide it
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	cr, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "foo", Mode: worktreecmd.BranchAuto})
	if err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(cr.Worktree.Path, ".DS_Store"), "x", 0o644)
	mustWrite(t, filepath.Join(cr.Worktree.Path, "sub", ".DS_Store"), "x", 0o644)
	res, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "foo"})
	if err != nil || !res.OK {
		t.Fatalf(".DS_Store must not make the worktree dirty: err=%v res=%+v", err, res)
	}
	if _, err := os.Stat(cr.Worktree.Path); !os.IsNotExist(err) {
		t.Errorf("the worktree survived: %v", err)
	}
}

// A .DS_Store under a directory git C-quotes (a tab in its name) is litter too.
func TestRemove_DSStoreQuotedPathIsNotDirty(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	cr, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "foo", Mode: worktreecmd.BranchAuto})
	if err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(cr.Worktree.Path, "dir\tx", ".DS_Store"), "x", 0o644)
	if res, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "foo"}); err != nil || !res.OK {
		t.Fatalf("a quoted .DS_Store path must not be dirty: err=%v", err)
	}
}

// removeFixture creates worktree foo and returns the repo and its path.
func removeFixture(t *testing.T) (repo, wt string) {
	t.Helper()
	repo = initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	cr, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "foo", Mode: worktreecmd.BranchAuto})
	if err != nil {
		t.Fatal(err)
	}
	return repo, cr.Worktree.Path
}

// halfRemove fakes git deleting the tree but stopping at a non-empty directory:
// everything except keep (relative paths) is deleted; the registration stays.
func halfRemove(t *testing.T, keep ...string) {
	t.Helper()
	restore := worktreecmd.SetGitWorktreeRemoveForTesting(func(_ context.Context, _, path string) ([]byte, error) {
		entries, err := os.ReadDir(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if err := os.RemoveAll(filepath.Join(path, e.Name())); err != nil {
				t.Fatal(err)
			}
		}
		for _, k := range keep {
			mustWrite(t, filepath.Join(path, k), "x", 0o644)
		}
		mustMkdir(t, filepath.Join(path, "empty"))
		return []byte("error: failed to delete '" + path + "': Directory not empty"), errors.New("exit status 255")
	})
	t.Cleanup(restore)
}

func wantRemoveFailed(t *testing.T, err error) *worktreecmd.Error {
	t.Helper()
	var e *worktreecmd.Error
	if !errors.As(err, &e) || e.Code != worktreecmd.ExitGitFailed || e.Kind != "git_worktree_remove_failed" {
		t.Fatalf("want 16 git_worktree_remove_failed, got %v", err)
	}
	return e
}

func TestRemove_FinishesAHalfRemovedTree(t *testing.T) {
	repo, wt := removeFixture(t)
	halfRemove(t, filepath.Join("sub", ".DS_Store"))
	res, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "foo"})
	if err != nil || !res.OK {
		t.Fatalf("only Finder litter left - remove must finish: err=%v res=%+v", err, res)
	}
	warned := false
	for _, s := range res.Steps {
		warned = warned || (s.Status == worktreecmd.StepWarn && strings.Contains(s.Message, "finished by deleting the .DS_Store files and empty directories left"))
	}
	if !warned {
		t.Errorf("want the finish warn step: %+v", res.Steps)
	}
	if _, err := os.Lstat(wt); !os.IsNotExist(err) {
		t.Errorf("the directory survived: %v", err)
	}
	if out, _ := exec.Command("git", "-C", repo, "worktree", "list", "--porcelain").Output(); strings.Contains(string(out), wt) {
		t.Errorf("the registration survived:\n%s", out)
	}
}

func TestRemove_HalfRemovedWithUserFileStays(t *testing.T) {
	repo, wt := removeFixture(t)
	halfRemove(t, "notes.md", ".DS_Store")
	_, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "foo"})
	e := wantRemoveFailed(t, err)
	if !strings.Contains(e.Message, "notes.md") {
		t.Errorf("the message must name notes.md: %q", e.Message)
	}
	if _, err := os.Stat(filepath.Join(wt, "notes.md")); err != nil {
		t.Errorf("notes.md must stay at the original path: %v", err)
	}
	if aside, _ := filepath.Glob(wt + ".removing-*"); len(aside) != 0 {
		t.Errorf("the tree must be moved back, found %v", aside)
	}
}

func TestRemove_OtherFailureStaysAnError(t *testing.T) {
	repo, wt := removeFixture(t)
	restore := worktreecmd.SetGitWorktreeRemoveForTesting(func(context.Context, string, string) ([]byte, error) {
		return []byte("fatal: cannot remove a locked working tree, lock reason: x\nuse 'remove -f -f' to override or unlock first; '" + wt + "' is locked"), errors.New("exit status 128")
	})
	defer restore()
	_, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "foo"})
	_ = wantRemoveFailed(t, err)
	if _, err := os.Stat(filepath.Join(wt, ".git")); err != nil {
		t.Errorf("the tree must be intact: %v", err)
	}
}

func TestRemove_LockedWorktreeForceStaysIntact(t *testing.T) {
	repo, wt := removeFixture(t)
	runIn(t, repo, "git", "worktree", "lock", wt)
	_, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "foo", Force: true})
	_ = wantRemoveFailed(t, err)
	if _, err := os.Stat(filepath.Join(wt, ".git")); err != nil {
		t.Errorf("a locked worktree must stay intact: %v", err)
	}
}

// A tracked .DS_Store that changed is a user change (lets-5whww review fix 9).
func TestRemove_TrackedDSStoreChangeIsDirty(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	repo, wt := removeFixture(t)
	mustWrite(t, filepath.Join(wt, ".DS_Store"), "v1", 0o644)
	runIn(t, wt, "git", "add", "-f", ".DS_Store")
	runIn(t, wt, "git", "commit", "-q", "-m", "track it")
	mustWrite(t, filepath.Join(wt, ".DS_Store"), "v2", 0o644)
	_, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "foo"})
	var e *worktreecmd.Error
	if !errors.As(err, &e) || e.Kind != "dirty_worktree" {
		t.Fatalf("a modified tracked .DS_Store must be dirty, got %v", err)
	}
}

// A file written through a reference into the moved tree after the litter check
// is never deleted: the finish removes only .DS_Store files and empty directories,
// non-recursively (lets-5whww Codex review fix 1).
func TestRemove_FinishNeverDeletesALateWrite(t *testing.T) {
	repo, wt := removeFixture(t)
	halfRemove(t, filepath.Join("sub", ".DS_Store"))
	// The seam runs after finishLitter's walk: the walk never saw notes.md, so it is
	// the rmdir of sub that must refuse (lets-5whww Codex round 2, fix 2a).
	restore := worktreecmd.SetBeforeLitterFinishForTesting(func(aside string) {
		mustWrite(t, filepath.Join(aside, "sub", "notes.md"), "late", 0o644)
	})
	defer restore()
	_, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "foo"})
	e := wantRemoveFailed(t, err)
	if !strings.Contains(e.Message, "notes.md") || !strings.Contains(e.Message, "moved back to "+wt) {
		t.Errorf("the error must name the file and where it is: %q", e.Message)
	}
	if data, err := os.ReadFile(filepath.Join(wt, "sub", "notes.md")); err != nil || string(data) != "late" {
		t.Errorf("notes.md must survive at %s: %q %v", wt, data, err)
	}
}

// The remove runs in the C locale, so "Directory not empty" matches (fix 3).
func TestRemove_GitRunsInTheCLocale(t *testing.T) {
	t.Setenv("LC_ALL", "de_DE.UTF-8")
	cmd := worktreecmd.GitWorktreeRemoveCmdForTesting(context.Background(), "/r", "/r/.worktrees/x")
	var lcAll []string
	for _, kv := range cmd.Env {
		if strings.HasPrefix(kv, "LC_ALL=") {
			lcAll = append(lcAll, kv)
		}
	}
	if len(lcAll) != 1 || lcAll[0] != "LC_ALL=C" {
		t.Errorf("want exactly LC_ALL=C, got %q", lcAll)
	}
	if want := []string{"git", "-C", "/r", "worktree", "remove", "--force", "/r/.worktrees/x"}; strings.Join(cmd.Args, " ") != strings.Join(want, " ") {
		t.Errorf("args = %q", cmd.Args)
	}
}

// A directory Lstat saw, swapped for a user file of the same name between that
// Lstat and the delete, is never unlinked: rmdir fails with ENOTDIR, where
// os.Remove would have unlinked the file (fix 2b, f4 fix 1).
func TestRemove_FinishNeverUnlinksASwappedDirectory(t *testing.T) {
	repo, wt := removeFixture(t)
	halfRemove(t, filepath.Join("sub", ".DS_Store")) // also leaves the empty dir "empty"
	swapped := false
	restore := worktreecmd.SetAfterLitterLstatForTesting(func(p string) {
		if filepath.Base(p) != "empty" || swapped {
			return
		}
		swapped = true
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
		mustWrite(t, p, "user", 0o644)
	})
	defer restore()
	_, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "foo"})
	e := wantRemoveFailed(t, err)
	if !swapped {
		t.Fatal("the seam never saw the empty directory")
	}
	if !strings.Contains(e.Message, syscall.ENOTDIR.Error()) {
		t.Errorf("the finish must stop with ENOTDIR (%q): %q", syscall.ENOTDIR.Error(), e.Message)
	}
	if !strings.Contains(e.Message, "empty") || !strings.Contains(e.Message, "moved back to "+wt) {
		t.Errorf("the error must name the file and where it is: %q", e.Message)
	}
	if data, err := os.ReadFile(filepath.Join(wt, "empty")); err != nil || string(data) != "user" {
		t.Errorf("the user file must survive at %s: %q %v", wt, data, err)
	}
}

func recordCreator(t *testing.T, wt, v string) {
	t.Helper()
	if err := wtcreator.Record(wt, v); err != nil {
		t.Fatalf("record %s: %v", v, err)
	}
}

func wantKind(t *testing.T, err error, code int, kind string) {
	t.Helper()
	var e *worktreecmd.Error
	if !errors.As(err, &e) || e.Kind != kind || e.Code != code {
		t.Fatalf("err = %v, want %s (exit %d)", err, kind, code)
	}
}

// lets-t5nom K7: Orca's nested layout .worktrees/<repo>/<name> is found by name.
func TestRemove_NestedLayoutFound(t *testing.T) {
	repo := initRepo(t)
	mustMkdir(t, filepath.Join(repo, ".lets"))
	wt := filepath.Join(repo, ".worktrees", "repo", "foo")
	runIn(t, repo, "git", "worktree", "add", "-q", "-b", "foo", wt)
	recordCreator(t, wt, wtcreator.Go)
	res, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "foo"})
	if err != nil || !res.OK || res.Removed.Path != wt {
		t.Fatalf("nested: %+v, %v", res.Removed, err)
	}
	if _, err := os.Stat(wt); !os.IsNotExist(err) {
		t.Errorf("the nested worktree is still there: %v", err)
	}
}

func TestRemove_FlatAndNestedSameName(t *testing.T) {
	repo := initRepo(t)
	flat := filepath.Join(repo, ".worktrees", "foo")
	nested := filepath.Join(repo, ".worktrees", "repo", "foo")
	runIn(t, repo, "git", "worktree", "add", "-q", "-b", "foo-a", flat)
	runIn(t, repo, "git", "worktree", "add", "-q", "-b", "foo-b", nested)
	recordCreator(t, flat, wtcreator.Go)
	recordCreator(t, nested, wtcreator.Go)
	_, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "foo", Force: true})
	wantKind(t, err, worktreecmd.ExitWorktreeAmbiguous, "worktree_ambiguous")
	if !strings.Contains(err.Error(), flat+" (go)") || !strings.Contains(err.Error(), nested+" (go)") {
		t.Errorf("both paths must be named with their creator: %v", err)
	}
	for _, p := range []string{flat, nested} {
		if _, serr := os.Stat(p); serr != nil {
			t.Errorf("%s must stay: %v", p, serr)
		}
	}
}

// A depth-3 match is not under .worktrees/ for the lookup: worktree_external.
func TestRemove_DeeperNestingIsExternal(t *testing.T) {
	repo := initRepo(t)
	deep := filepath.Join(repo, ".worktrees", "a", "b", "foo")
	runIn(t, repo, "git", "worktree", "add", "-q", "-b", "foo", deep)
	_, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "foo"})
	wantKind(t, err, worktreecmd.ExitGeneric, "worktree_external")
}

func TestRemove_OrcaCreatedRefused(t *testing.T) {
	for _, force := range []bool{false, true} {
		repo := initRepo(t)
		wt := filepath.Join(repo, ".worktrees", "foo")
		runIn(t, repo, "git", "worktree", "add", "-q", "-b", "foo", wt)
		recordCreator(t, wt, wtcreator.Orca)
		res, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "foo", Force: force, DeleteBranch: true, ForceBranch: force})
		wantKind(t, err, worktreecmd.ExitOrcaCreated, "orca_created")
		if !strings.Contains(res.Error.Remediation, "lets orca remove --path "+wt) {
			t.Errorf("remediation: %s", res.Error.Remediation)
		}
		if _, serr := os.Stat(wt); serr != nil {
			t.Errorf("force=%v: the worktree must stay: %v", force, serr)
		}
		runIn(t, repo, "git", "rev-parse", "--verify", "refs/heads/foo")
	}
}

func TestRemove_CreatorUnknownRefused(t *testing.T) {
	repo := initRepo(t)
	wt := filepath.Join(repo, ".worktrees", "foo")
	runIn(t, repo, "git", "worktree", "add", "-q", "-b", "foo", wt)
	for _, force := range []bool{false, true} {
		res, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "foo", Force: force, DeleteBranch: true})
		wantKind(t, err, worktreecmd.ExitCreatorUnknown, "creator_unknown")
		if !strings.Contains(res.Error.Remediation, "lets worktree creator --path "+wt+" --set go|orca") {
			t.Errorf("remediation: %s", res.Error.Remediation)
		}
		if _, serr := os.Stat(wt); serr != nil {
			t.Errorf("force=%v: the worktree must stay: %v", force, serr)
		}
	}
	runIn(t, repo, "git", "rev-parse", "--verify", "refs/heads/foo")

	// The owner's answer recorded: the Go route with its nets.
	if _, err := worktreecmd.Creator(context.Background(), repo, worktreecmd.CreatorOptions{Path: wt, Set: wtcreator.Go}); err != nil {
		t.Fatal(err)
	}
	res, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "foo"})
	if err != nil || !res.OK {
		t.Fatalf("after --set go: %v", err)
	}
	if _, serr := os.Stat(wt); !os.IsNotExist(serr) {
		t.Errorf("removed: %v", serr)
	}
}

// A registered worktree whose directory is gone keeps today's prune flow: there is
// no record to read and nothing on disk to lose.
func TestRemove_RegisteredButGonePrunes(t *testing.T) {
	repo := initRepo(t)
	wt := filepath.Join(repo, ".worktrees", "foo")
	runIn(t, repo, "git", "worktree", "add", "-q", "-b", "foo", wt)
	if err := os.RemoveAll(wt); err != nil {
		t.Fatal(err)
	}
	res, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "foo", Force: true})
	if err != nil || !res.OK {
		t.Fatalf("prune case: %v", err)
	}
	if out, _ := exec.Command("git", "-C", repo, "worktree", "list", "--porcelain").Output(); strings.Contains(string(out), wt) {
		t.Errorf("still registered:\n%s", out)
	}
}

// A Go-created flat worktree and an Orca-nested one of the same name: the Go one
// is the Go route's target; the Orca one is untouched (lets-t5nom c3 r1).
func TestRemove_FlatGoAndNestedOrcaSameName(t *testing.T) {
	repo := initRepo(t)
	mustMkdir(t, filepath.Join(repo, ".lets"))
	flat := filepath.Join(repo, ".worktrees", "foo")
	nested := filepath.Join(repo, ".worktrees", "repo", "foo")
	runIn(t, repo, "git", "worktree", "add", "-q", "-b", "foo-a", flat)
	runIn(t, repo, "git", "worktree", "add", "-q", "-b", "foo-b", nested)
	recordCreator(t, flat, wtcreator.Go)
	recordCreator(t, nested, wtcreator.Orca)
	res, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "foo"})
	if err != nil || !res.OK || res.Removed.Path != flat {
		t.Fatalf("go + orca: %+v, %v", res.Removed, err)
	}
	if _, serr := os.Stat(flat); !os.IsNotExist(serr) {
		t.Errorf("the Go worktree must be removed: %v", serr)
	}
	if _, serr := os.Stat(nested); serr != nil {
		t.Errorf("the Orca worktree must stay: %v", serr)
	}
	if v, _ := wtcreator.Of(nested); v != wtcreator.Orca {
		t.Errorf("the Orca record must stay: %q", v)
	}
}

// Orca + unknown (no go): ambiguous, and the remediation names both routes.
func TestRemove_SameNameNoGoAmbiguous(t *testing.T) {
	repo := initRepo(t)
	flat := filepath.Join(repo, ".worktrees", "foo")
	nested := filepath.Join(repo, ".worktrees", "repo", "foo")
	runIn(t, repo, "git", "worktree", "add", "-q", "-b", "foo-a", flat)
	runIn(t, repo, "git", "worktree", "add", "-q", "-b", "foo-b", nested)
	recordCreator(t, nested, wtcreator.Orca)
	res, err := worktreecmd.Remove(context.Background(), repo, worktreecmd.RemoveOptions{Name: "foo", Force: true})
	wantKind(t, err, worktreecmd.ExitWorktreeAmbiguous, "worktree_ambiguous")
	if !strings.Contains(err.Error(), flat+" (unknown)") || !strings.Contains(err.Error(), nested+" (orca)") ||
		!strings.Contains(res.Error.Remediation, "lets orca remove --path") || !strings.Contains(res.Error.Remediation, "lets worktree creator --path") {
		t.Errorf("message / remediation: %v / %s", err, res.Error.Remediation)
	}
	for _, p := range []string{flat, nested} {
		if _, serr := os.Stat(p); serr != nil {
			t.Errorf("%s must stay: %v", p, serr)
		}
	}
}
