//go:build unix

package worktreecmd_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/restarter/lets-workflow/cli/internal/worktreecmd"
	"github.com/restarter/lets-workflow/cli/internal/wtcreator"
)

func creatorRepo(t *testing.T) (repo, wt string) {
	t.Helper()
	repo = initRepo(t)
	wt = filepath.Join(realTempDir(t), "wt")
	runIn(t, repo, "git", "worktree", "add", "-q", "-b", "wt", wt)
	return repo, wt
}

func TestCreator_ReadSetConflict(t *testing.T) {
	repo, wt := creatorRepo(t)
	ctx := context.Background()
	res, err := worktreecmd.Creator(ctx, repo, worktreecmd.CreatorOptions{Path: wt})
	if err != nil || !res.OK || res.Creator.Creator != "unknown" || res.Creator.Recorded || res.Subcommand != "creator" {
		t.Fatalf("read unknown: %+v, %v", res.Creator, err)
	}
	// From inside the worktree, with a relative path.
	res, err = worktreecmd.Creator(ctx, wt, worktreecmd.CreatorOptions{Path: wt, Set: "go"})
	if err != nil || res.Creator.Creator != "go" || !res.Creator.Recorded {
		t.Fatalf("set go: %+v, %v", res.Creator, err)
	}
	if res, err = worktreecmd.Creator(ctx, repo, worktreecmd.CreatorOptions{Path: wt, Set: "go"}); err != nil || !res.OK {
		t.Errorf("same value is a no-op: %v", err)
	}
	res, err = worktreecmd.Creator(ctx, repo, worktreecmd.CreatorOptions{Path: wt, Set: "orca"})
	if worktreecmd.ExitCode(err) != worktreecmd.ExitCreatorConflict || res.Error.Kind != "creator_conflict" || res.Creator.Creator != "go" {
		t.Errorf("conflict: %+v, %v", res.Creator, err)
	}
	if v, _ := wtcreator.Of(wt); v != "go" {
		t.Errorf("a conflict writes nothing: %q", v)
	}
	if _, err := worktreecmd.Creator(ctx, repo, worktreecmd.CreatorOptions{Path: wt, Set: "unknown"}); worktreecmd.ExitCode(err) != worktreecmd.ExitUsage {
		t.Errorf("--set unknown is usage: %v", err)
	}
}

func TestCreator_InvalidFile(t *testing.T) {
	repo, wt := creatorRepo(t)
	f := wtcreator.File(wt)
	if err := os.WriteFile(f, []byte("garbage\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := worktreecmd.Creator(context.Background(), repo, worktreecmd.CreatorOptions{Path: wt})
	if err != nil || res.Creator.Creator != "unknown" || res.Creator.Recorded || !stepsContain(res.Steps, "holds neither go nor orca") {
		t.Errorf("read invalid: %+v %+v, %v", res.Creator, res.Steps, err)
	}
	res, err = worktreecmd.Creator(context.Background(), repo, worktreecmd.CreatorOptions{Path: wt, Set: "go"})
	if worktreecmd.ExitCode(err) != worktreecmd.ExitCreatorUnreadable || !strings.Contains(res.Error.Message, f) || !strings.Contains(res.Error.Remediation, "fix or delete") {
		t.Errorf("set over invalid: %+v, %v", res.Error, err)
	}
	if b, _ := os.ReadFile(f); string(b) != "garbage\n" {
		t.Errorf("never overwritten: %q", b)
	}
}

func TestCreator_NotALinkedWorktree(t *testing.T) {
	repo, _ := creatorRepo(t)
	_, otherWt := creatorRepo(t)
	for name, p := range map[string]string{
		"main checkout":       repo,
		"unregistered dir":    realTempDir(t),
		"other repo worktree": otherWt,
		"missing --path":      "",
	} {
		res, err := worktreecmd.Creator(context.Background(), repo, worktreecmd.CreatorOptions{Path: p, Set: "go"})
		if worktreecmd.ExitCode(err) != worktreecmd.ExitUsage {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if p != "" && res.Error.Kind != "not_a_linked_worktree" {
			t.Errorf("%s: kind %s", name, res.Error.Kind)
		}
	}
	if v, _ := wtcreator.Of(otherWt); v != "unknown" {
		t.Errorf("another repository's worktree got a record: %q", v)
	}
}
