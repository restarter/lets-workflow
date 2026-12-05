package initcmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// mainSnapshotsBlock is start.md's main-mode snapshot selection, between its marker
// comments (lets-3ksb6 K13).
func mainSnapshotsBlock(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(pluginDir(t), "commands", "start.md"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	a := strings.Index(s, "# main-snapshots:begin")
	b := strings.Index(s, "# main-snapshots:end")
	if a < 0 || b < a {
		t.Fatal("start.md has no # main-snapshots:begin / :end block")
	}
	return s[a : b+len("# main-snapshots:end")]
}

// snapRepo is a git repo at <base>/<dirName> on branch, with .lets/sessions.
func snapRepo(t *testing.T, dirName, branch string) string {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(base, dirName)
	for _, args := range [][]string{
		{"init", "-q", "-b", branch, repo},
		{"-C", repo, "-c", "user.email=t@e", "-c", "user.name=t", "commit", "-q", "--allow-empty", "-m", "i"},
	} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if err := os.MkdirAll(filepath.Join(repo, ".lets", "sessions"), 0o755); err != nil {
		t.Fatal(err)
	}
	return repo
}

// snap writes a snapshot named name with the given ### Claude Session lines (and an
// optional extra section), its mtime age minutes in the past.
func snap(t *testing.T, repo, name string, age int, session []string, extra string) string {
	t.Helper()
	body := "## RESUME 2026-12-01 10:00 - " + name + "\n\n### Claude Session\n" + strings.Join(session, "\n") + "\n- Transcript: `x`\n\n### State\n- (none)\n" + extra
	p := filepath.Join(repo, ".lets", "sessions", name)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	when := time.Now().Add(-time.Duration(age) * time.Minute)
	if err := os.Chtimes(p, when, when); err != nil {
		t.Fatal(err)
	}
	return p
}

func named(n string) string  { return "- Name: `" + n + "`" }
func idLine(s string) string { return "- ID: `" + s + "`" }

// runMainSnapshots runs the block in repo as the model would: {SELF_NAME} substituted,
// CLAUDE_CODE_SESSION_ID set, and a PATH of git's directory plus the system dirs only -
// no lets binary can change the result. It returns the USE and CANDIDATE paths.
func runMainSnapshots(t *testing.T, block, repo, self, sid string) (use, cand []string) {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not on PATH")
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not on PATH")
	}
	cmd := exec.Command(bash, "-c", strings.ReplaceAll(block, "{SELF_NAME}", self))
	cmd.Dir = repo
	cmd.Env = []string{"PATH=" + filepath.Dir(git) + ":/usr/bin:/bin", "HOME=" + t.TempDir(), "CLAUDE_CODE_SESSION_ID=" + sid}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("block: %v\n%s", err, out)
	}
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		switch {
		case strings.HasPrefix(l, "USE "):
			use = append(use, strings.TrimPrefix(l, "USE "))
		case strings.HasPrefix(l, "CANDIDATE "):
			cand = append(cand, strings.TrimPrefix(l, "CANDIDATE "))
		case l == "":
		default:
			t.Errorf("unexpected output line %q", l)
		}
	}
	return use, cand
}

func samePaths(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func TestMainModeSnapshotSelection(t *testing.T) {
	block := mainSnapshotsBlock(t)
	const s1, s2, s9 = "aaaaaaaa-0000-4000-8000-000000000001", "aaaaaaaa-0000-4000-8000-000000000002", "aaaaaaaa-0000-4000-8000-000000000009"

	t.Run("each orchestrator its own; a new session of the same name", func(t *testing.T) {
		repo := snapRepo(t, "repo", "main")
		a := snap(t, repo, "2026-12-01-0900-main-aaa111-snapshot.md", 60, []string{idLine(s1), named("MAIN-PWA")}, "")
		b1 := snap(t, repo, "2026-12-01-1000-main-bbb111-snapshot.md", 30, []string{idLine(s2), named("MAIN-PWA-LIC")}, "")
		b2 := snap(t, repo, "2026-12-01-1010-main-bbb222-snapshot.md", 20, []string{idLine(s2), named("MAIN-PWA-LIC")}, "")
		b3 := snap(t, repo, "2026-12-01-1020-main-bbb333-snapshot-v2.md", 10, []string{idLine(s2), named("MAIN-PWA-LIC")}, "")
		// MAIN-PWA's name outside ### Claude Session never counts
		snap(t, repo, "2026-12-01-1030-main-bbb444-snapshot.md", 5, []string{idLine(s2), named("MAIN-PWA-LIC")}, "\n### Peers\n"+named("MAIN-PWA")+"\n")
		if use, _ := runMainSnapshots(t, block, repo, "MAIN-PWA", s9); !samePaths(use, []string{a}) {
			t.Errorf("A in a new session: USE %v, want [%s]", use, a)
		}
		use, _ := runMainSnapshots(t, block, repo, "MAIN-PWA-LIC", s2)
		if len(use) != 3 || use[1] != b3 || use[2] != b2 || strings.Contains(strings.Join(use, " "), b1) {
			t.Errorf("B: USE %v, want its newest 3 (bbb444, %s, %s)", use, b3, b2)
		}
	})

	t.Run("another branch and task snapshots are never selected", func(t *testing.T) {
		repo := snapRepo(t, "repo", "main")
		mine := snap(t, repo, "2026-12-01-0900-main-abc123-snapshot.md", 60, []string{idLine(s1), named("MAIN-PWA")}, "")
		snap(t, repo, "2026-12-01-1000-main-maintenance-abc123-snapshot.md", 10, []string{idLine(s1), named("MAIN-PWA")}, "")
		snap(t, repo, "2026-12-01-1001-lets-x-snapshot.md", 5, []string{idLine(s1), named("MAIN-PWA")}, "")
		use, cand := runMainSnapshots(t, block, repo, "MAIN-PWA", s9)
		if !samePaths(use, []string{mine}) || len(cand) != 0 {
			t.Errorf("USE %v CANDIDATE %v, want only %s", use, cand, mine)
		}
	})

	t.Run("old files without a Name are candidates only", func(t *testing.T) {
		repo := snapRepo(t, "repo", "main")
		old1 := snap(t, repo, "2026-11-01-0900-main-01d111-snapshot.md", 60, []string{idLine(s1)}, "")
		old2 := snap(t, repo, "2026-11-02-0900-main-01d222-snapshot.md", 30, []string{idLine(s2)}, "")
		use, cand := runMainSnapshots(t, block, repo, "MAIN-PWA", s9)
		if len(use) != 0 || !samePaths(cand, []string{old2, old1}) {
			t.Errorf("USE %v CANDIDATE %v, want no USE and [%s %s]", use, cand, old2, old1)
		}
	})

	t.Run("an empty SELF_NAME matches by the full ID", func(t *testing.T) {
		repo := snapRepo(t, "repo", "main")
		mine := snap(t, repo, "2026-12-01-0900-main-abc111-snapshot.md", 60, []string{idLine(s1)}, "")
		snap(t, repo, "2026-12-01-1000-main-abc222-snapshot.md", 10, []string{idLine(s2), "- Name: ``"}, "")
		use, cand := runMainSnapshots(t, block, repo, "", s1)
		if !samePaths(use, []string{mine}) {
			t.Errorf("USE %v (CANDIDATE %v), want [%s]", use, cand, mine)
		}
		use, cand = runMainSnapshots(t, block, repo, "", s9)
		if len(use) != 0 || len(cand) != 2 {
			t.Errorf("no name, no ID match: USE %v CANDIDATE %v, want candidates only", use, cand)
		}
	})

	t.Run("a root with a space and a dotted merge branch", func(t *testing.T) {
		repo := snapRepo(t, "my repo", "release-1.2")
		mine := snap(t, repo, "2026-12-01-0900-release-1.2-abc111-snapshot.md", 60, []string{idLine(s1), named("MAIN-PWA")}, "")
		snap(t, repo, "2026-12-01-1000-release-1x2-abc222-snapshot.md", 10, []string{idLine(s1), named("MAIN-PWA")}, "")
		use, cand := runMainSnapshots(t, block, repo, "MAIN-PWA", s9)
		if !samePaths(use, []string{mine}) || len(cand) != 0 {
			t.Errorf("USE %v CANDIDATE %v, want only %s (release-1x2 is another branch)", use, cand, mine)
		}
	})
}
