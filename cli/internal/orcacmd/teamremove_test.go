//go:build unix

package orcacmd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/restarter/lets-workflow/cli/internal/gitutil"
	"github.com/restarter/lets-workflow/cli/internal/wtcreator"
)

// orcaTeam is a team worktree Orca created and lists, on team_snake at origin/main,
// named by the repo's team file .lets/teams/snake.md; its rm callback runs `git
// worktree remove` and drops the ps row at that path.
func orcaTeam(t *testing.T) (teamRepo, *fakeTeamOrca, string) {
	t.Helper()
	r := newTeamRepo(t)
	f := &fakeTeamOrca{}
	p := r.orcaAdd(t, f, "team_snake", "team_snake", "origin/main", true)
	gitT(t, p, "branch", "--set-upstream-to=origin/main")
	writeTeamFile(t, r.repo, p, gitT(t, p, "rev-parse", "--absolute-git-dir"))
	recordOrca(t, p)
	f.rm = func(args []string) (string, bool) {
		gitT(t, r.repo, "worktree", "remove", p)
		f.rows = slices.DeleteFunc(f.rows, func(row string) bool { return strings.Contains(row, `"path":"`+p+`"`) })
		return `{"ok":true}`, false
	}
	return r, r.fake(t, f), p
}

// writeTeamFile writes repo's .lets/teams/snake.md claiming worktree wt with git_dir gd.
func writeTeamFile(t *testing.T, repo, wt, gd string) {
	t.Helper()
	dir := filepath.Join(repo, ".lets", "teams")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf("---\nteam: %q\nworktree: %q\ngit_dir: %q\n---\n", "snake", wt, gd)
	if err := os.WriteFile(filepath.Join(dir, "snake.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// rmPaths are the path: targets of every `orca worktree rm` call.
func rmPaths(f *fakeTeamOrca) []string {
	var out []string
	for _, c := range *f.calls {
		if len(c.args) > 3 && c.args[0] == "worktree" && c.args[1] == "rm" {
			out = append(out, strings.TrimPrefix(c.args[3], "path:"))
		}
	}
	return out
}

// lets-t5nom: repository B has its own team_snake, listed FIRST by Orca; A's
// team-remove targets only A's path (the nets run there: B is dirty, A is clean).
func TestTeamRemove_ForeignRepoSameCallsign(t *testing.T) {
	r, f, p := orcaTeam(t)
	b := newTeamRepo(t)
	bp := filepath.Join(b.ws, "team_snake")
	gitT(t, b.repo, "worktree", "add", "-q", "-b", "team_snake", bp, "origin/main")
	if err := os.WriteFile(filepath.Join(bp, "dirty.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.rows = append([]string{orcaRowJSON("B", bp, "team_snake", "team_snake", false)}, f.rows...)
	res, err := teamRemove(r)
	if err != nil || res.Team.State != TeamRemoved || res.Team.Path != p {
		t.Fatalf("remove: %+v, %v", res.Team, err)
	}
	if got := rmPaths(f); len(got) != 1 || got[0] != p {
		t.Errorf("rm targets %q, want only A's %s", got, p)
	}
	if _, serr := os.Stat(bp); serr != nil {
		t.Error("B's worktree must stay")
	}

	// A's own row absent: B's row of the same name is never the target.
	r2, f2, _ := orcaTeam(t)
	f2.rows = []string{orcaRowJSON("B", bp, "team_snake", "team_snake", false)}
	_, err = teamRemove(r2)
	wantExit(t, err, ExitNotListed, "not_listed")
	if len(rmPaths(f2)) != 0 {
		t.Error("not_listed must reach no rm")
	}
}

func TestTeamRemove_SwitchedBranchFoundByPath(t *testing.T) {
	r, f, p := orcaTeam(t)
	f.rows = []string{orcaRowJSON("A", p, "feature/x", "SNAKE Team", false)}
	res, err := teamRemove(r)
	if err != nil || res.Team.State != TeamRemoved || res.Team.Branch != "feature/x" {
		t.Fatalf("found by the team file path: %+v, %v", res.Team, err)
	}
}

func TestTeamRemove_TeamFilePathNotRegistered(t *testing.T) {
	r, f, _ := orcaTeam(t)
	b := newTeamRepo(t)
	bp := filepath.Join(b.ws, "team_snake")
	gitT(t, b.repo, "worktree", "add", "-q", "-b", "team_snake", bp, "origin/main")
	writeTeamFile(t, r.repo, bp, gitT(t, bp, "rev-parse", "--absolute-git-dir"))
	recordOrca(t, bp)
	f.rows = append(f.rows, orcaRowJSON("", bp, "team_snake", "team_snake", false))
	_, err := teamRemove(r)
	wantExit(t, err, ExitNotListed, "not_listed")
	if !strings.Contains(err.Error(), "git registers no worktree") || f.count("worktree rm") != 0 {
		t.Errorf("a path git does not register for this repo is never removed: %v", err)
	}
}

func TestTeamRemove_ReusedPathDifferentGitDir(t *testing.T) {
	r, f, p := orcaTeam(t)
	writeTeamFile(t, r.repo, p, filepath.Join(r.repo, ".git", "worktrees", "team_snake_old"))
	res, err := teamRemove(r)
	wantExit(t, err, ExitTeamFileStale, "team_file_stale")
	if len(*f.calls) != 0 || res.Team.State != TeamRefused {
		t.Errorf("a replacement worktree reaches no Orca call: %+v, calls %d", res.Team, len(*f.calls))
	}
	if _, serr := os.Stat(p); serr != nil {
		t.Error("the worktree stays")
	}
}

func TestTeamRemove_NoTeamFileNotListed(t *testing.T) {
	r, f, _ := orcaTeam(t)
	if err := os.Remove(filepath.Join(r.repo, ".lets", "teams", "snake.md")); err != nil {
		t.Fatal(err)
	}
	_, err := teamRemove(r)
	wantExit(t, err, ExitNotListed, "not_listed")
	if len(*f.calls) != 0 {
		t.Error("no team file reaches no Orca call")
	}
}

func teamRemove(r teamRepo) (*TeamRemoveResult, error) {
	return TeamRemove(context.Background(), TeamRemoveOptions{Repo: r.repo, Name: "team_snake"})
}

func TestTeamRemove_Argv(t *testing.T) {
	r, f, p := orcaTeam(t)
	res, err := teamRemove(r)
	if err != nil || res.Team.State != TeamRemoved {
		t.Fatalf("remove: %+v, %v", res.Team, err)
	}
	want := []string{"worktree", "rm", "--worktree", "path:" + p, "--run-hooks", "--json"}
	for _, c := range *f.calls {
		if len(c.args) > 1 && c.args[1] == "rm" {
			if !slices.Equal(c.args, want) {
				t.Errorf("argv = %q\nwant  %q", c.args, want)
			}
			if slices.Contains(c.args, "--force") || slices.Contains(c.args, "--allow-failed-archive-hook") {
				t.Error("team-remove is never forced and never waives the archive hook")
			}
		}
	}
}

func TestTeamRemove_RefusesNonTeamName(t *testing.T) {
	r, f, _ := orcaTeam(t)
	_, err := TeamRemove(context.Background(), TeamRemoveOptions{Repo: r.repo, Name: "snake"})
	wantExit(t, err, ExitUsage, "name_invalid")
	if len(*f.calls) != 0 {
		t.Error("a refused name reached Orca")
	}
}

func TestTeamRemove_OrcaAbsentNotAttempted(t *testing.T) {
	r, f, p := orcaTeam(t)
	lookOrca = func() (string, bool) { return "", false }
	res, err := teamRemove(r)
	if err != nil || res.Team.State != TeamRemoveNotAttempted || res.Team.Attempted || f.count("worktree rm") != 0 {
		t.Errorf("orca absent: %+v, %v", res.Team, err)
	}
	if _, serr := os.Stat(p); serr != nil {
		t.Error("Go never removes an Orca worktree")
	}
}

func TestTeamRemove_NotListed(t *testing.T) {
	r, f, _ := orcaTeam(t)
	f.rows = nil
	_, err := teamRemove(r)
	wantExit(t, err, ExitNotListed, "not_listed")
}

func TestTeamRemove_DirtyRefusedNoRm(t *testing.T) {
	r, f, p := orcaTeam(t)
	if err := os.WriteFile(filepath.Join(p, "tracked.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitT(t, p, "add", "tracked.txt")
	_, err := teamRemove(r)
	wantExit(t, err, ExitDirtyWorktree, "dirty_worktree")
	if f.count("worktree rm") != 0 {
		t.Error("a dirty worktree reached rm")
	}
}

func TestTeamRemove_UntrackedRefusedNoRm(t *testing.T) {
	r, f, p := orcaTeam(t)
	if err := os.WriteFile(filepath.Join(p, "new.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := teamRemove(r)
	wantExit(t, err, ExitDirtyWorktree, "dirty_worktree")
	if !strings.Contains(err.Error(), "new.txt") || f.count("worktree rm") != 0 {
		t.Errorf("the untracked path must be named and no rm run: %v", err)
	}
}

func TestTeamRemove_UnpushedRefusedNoRm(t *testing.T) {
	r, f, p := orcaTeam(t)
	gitT(t, p, "-c", "user.email=t@e", "-c", "user.name=t", "commit", "-q", "--allow-empty", "-m", "local work")
	_, err := teamRemove(r)
	wantExit(t, err, ExitUnpushedCommits, "unpushed_commits")
	if !strings.Contains(err.Error(), "not_pushed") || f.count("worktree rm") != 0 {
		t.Errorf("the state must be named and no rm run: %v", err)
	}
}

func TestTeamRemove_UnverifiedRefusedNoRm(t *testing.T) {
	r, f, _ := orcaTeam(t)
	orig := remoteCheck
	remoteCheck = func(context.Context, string, string, time.Duration) (string, string, string, error) {
		return gitutil.RemoteUnverified, "", "", nil
	}
	t.Cleanup(func() { remoteCheck = orig })
	_, err := teamRemove(r)
	wantExit(t, err, ExitUnpushedCommits, "unpushed_commits")
	if !strings.Contains(err.Error(), "unverified") || f.count("worktree rm") != 0 {
		t.Errorf("unverified is refused like unpushed: %v", err)
	}
}

func TestTeamRemove_ArchiveHookFailedSurfaced(t *testing.T) {
	r, f, p := orcaTeam(t)
	f.rm = func([]string) (string, bool) {
		return `{"ok":false,"error":{"code":"worktree_archive_hook_failed","message":"hook exited 1: port still bound"}}`, true
	}
	res, err := teamRemove(r)
	wantExit(t, err, ExitArchiveHookFailed, "archive_hook_failed")
	if !strings.Contains(err.Error(), "port still bound") || f.count("worktree rm") != 1 || res.Team.State != TeamArchiveHookFailed {
		t.Errorf("the hook output is shown and rm is not retried: %v (rm calls %d)", err, f.count("worktree rm"))
	}
	if _, serr := os.Stat(p); serr != nil {
		t.Error("the worktree stays after a failed archive hook")
	}
}

func TestTeamRemove_RemovedConfirmedByGitAndPs(t *testing.T) {
	r, _, p := orcaTeam(t)
	res, err := teamRemove(r)
	if err != nil || res.Team.State != TeamRemoved || !res.Team.Attempted {
		t.Fatalf("remove: %+v, %v", res.Team, err)
	}
	if strings.Contains(gitT(t, r.repo, "worktree", "list", "--porcelain"), p) {
		t.Error("git still lists the removed worktree")
	}
}

func TestTeamRemove_StillListedAmbiguous(t *testing.T) {
	r, f, _ := orcaTeam(t)
	f.rm = func([]string) (string, bool) { return `{"ok":true}`, false } // claims success, removes nothing
	res, err := teamRemove(r)
	wantExit(t, err, ExitRemoveAmbiguous, "remove_ambiguous")
	if !strings.Contains(err.Error(), "git still lists") || !strings.Contains(err.Error(), "Orca still lists") || res.Team.State != TeamRemoveAmbiguous || f.count("worktree rm") != 1 {
		t.Errorf("ambiguous names both sides, no retry: %v", err)
	}
}

func recordOrca(t *testing.T, wt string) {
	t.Helper()
	if err := wtcreator.Record(wt, wtcreator.Orca); err != nil {
		t.Fatal(err)
	}
}

// orcaRemove runs `lets orca remove --path p` for r.
func orcaRemove(r teamRepo, p string) (*TeamRemoveResult, error) {
	return Remove(context.Background(), RemoveOptions{Repo: r.repo, Path: p})
}

func TestOrcaRemove_RemovesByPath(t *testing.T) {
	r, f, p := orcaTeam(t)
	res, err := orcaRemove(r, p)
	if err != nil || res.Team.State != TeamRemoved || res.Subcommand != "remove" {
		t.Fatalf("remove: %+v, %v", res.Team, err)
	}
	if got := rmPaths(f); len(got) != 1 || got[0] != p {
		t.Errorf("rm targets %q, want %s", got, p)
	}
}

// lets-t5nom K6: the Orca core refuses a go record and an unknown one before any
// Orca call, so nothing is ever removed on the wrong route.
func TestOrcaRemove_GoRecordRefused(t *testing.T) {
	r := newTeamRepo(t)
	f := &fakeTeamOrca{}
	p := r.orcaAdd(t, f, "wt_go", "wt_go", "origin/main", true)
	r.fake(t, f)
	if err := wtcreator.Record(p, wtcreator.Go); err != nil {
		t.Fatal(err)
	}
	res, err := orcaRemove(r, p)
	wantExit(t, err, ExitGoCreated, "go_created")
	if len(*f.calls) != 0 || res.Team.State != TeamRefused || !strings.Contains(res.Error.Remediation, "/lets:worktree remove") {
		t.Errorf("go record: %+v %+v, calls %d", res.Team, res.Error, len(*f.calls))
	}
	if _, serr := os.Stat(p); serr != nil {
		t.Error("the worktree stays")
	}
}

func TestOrcaRemove_UnknownRefused(t *testing.T) {
	r := newTeamRepo(t)
	f := &fakeTeamOrca{}
	p := r.orcaAdd(t, f, "wt_x", "wt_x", "origin/main", true)
	r.fake(t, f)
	res, err := orcaRemove(r, p)
	wantExit(t, err, ExitCreatorUnknown, "creator_unknown")
	if len(*f.calls) != 0 || !strings.Contains(res.Error.Remediation, "lets worktree creator --path "+p+" --set go|orca") {
		t.Errorf("unknown: %+v, calls %d", res.Error, len(*f.calls))
	}

	// The team route refuses it too.
	r2, f2, p2 := orcaTeam(t)
	if err := os.Remove(wtcreator.File(p2)); err != nil {
		t.Fatal(err)
	}
	_, err = teamRemove(r2)
	wantExit(t, err, ExitCreatorUnknown, "creator_unknown")
	if len(*f2.calls) != 0 {
		t.Error("team-remove with no record reached Orca")
	}
}

// As Task 1: another repository's row listed first is never the target; a path git
// does not register for this repository is not_listed.
func TestOrcaRemove_ForeignRepoRow(t *testing.T) {
	r, f, p := orcaTeam(t)
	b := newTeamRepo(t)
	bp := filepath.Join(b.ws, "team_snake")
	gitT(t, b.repo, "worktree", "add", "-q", "-b", "team_snake", bp, "origin/main")
	recordOrca(t, bp)
	f.rows = append([]string{orcaRowJSON("B", bp, "team_snake", "team_snake", false)}, f.rows...)

	_, err := orcaRemove(r, bp)
	wantExit(t, err, ExitNotListed, "not_listed")
	if len(rmPaths(f)) != 0 {
		t.Error("B's worktree reached rm from A")
	}
	res, err := orcaRemove(r, p)
	if err != nil || res.Team.State != TeamRemoved {
		t.Fatalf("A's own: %+v, %v", res.Team, err)
	}
	if got := rmPaths(f); len(got) != 1 || got[0] != p {
		t.Errorf("rm targets %q, want only %s", got, p)
	}
	if _, serr := os.Stat(bp); serr != nil {
		t.Error("B's worktree must stay")
	}
}

func TestOrcaRemove_PathRequired(t *testing.T) {
	r := newTeamRepo(t)
	_, err := Remove(context.Background(), RemoveOptions{Repo: r.repo})
	wantExit(t, err, ExitUsage, "usage")
}
