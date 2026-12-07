package initcmd

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseLegacyYaml(t *testing.T) {
	tests := []struct {
		name string
		body string
		want Prefs
	}{
		{"empty", ``, Prefs{Language: "English", MergeBranch: "main", PRFlow: "local", Tracker: "beads"}},
		{"all keys", "language: Ukrainian\nmerge-branch: develop\ngithub: true\n", Prefs{Language: "Ukrainian", MergeBranch: "develop", PRFlow: "github", Tracker: "beads"}},
		{"github false", "github: false\n", Prefs{Language: "English", MergeBranch: "main", PRFlow: "local", Tracker: "beads"}},
		{"github bitbucket", "github: bitbucket\n", Prefs{Language: "English", MergeBranch: "main", PRFlow: "bitbucket", Tracker: "beads"}},
		{"with inline comments", "language: English # default\nmerge-branch: main\n", Prefs{Language: "English", MergeBranch: "main", PRFlow: "local", Tracker: "beads"}},
		{"unsafe value rejected", "language: foo;rm -rf /\n", Prefs{Language: "English", MergeBranch: "main", PRFlow: "local", Tracker: "beads"}},
		{"CRLF line endings", "language: Ukrainian\r\nmerge-branch: develop\r\n", Prefs{Language: "Ukrainian", MergeBranch: "develop", PRFlow: "local", Tracker: "beads"}},
		{"UTF-8 BOM prefix", "\xEF\xBB\xBFlanguage: English\nmerge-branch: main\n", Prefs{Language: "English", MergeBranch: "main", PRFlow: "local", Tracker: "beads"}},
		{"BOM + CRLF", "\xEF\xBB\xBFlanguage: Ukrainian\r\n", Prefs{Language: "Ukrainian", MergeBranch: "main", PRFlow: "local", Tracker: "beads"}},
		{"trailing whitespace + comment", "github: true   # use github\n", Prefs{Language: "English", MergeBranch: "main", PRFlow: "github", Tracker: "beads"}},
		{"single-quoted value", "language: 'English'\n", Prefs{Language: "English", MergeBranch: "main", PRFlow: "local", Tracker: "beads"}},
		{"double-quoted value", `language: "English"` + "\n", Prefs{Language: "English", MergeBranch: "main", PRFlow: "local", Tracker: "beads"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseLegacyYaml([]byte(tt.body))
			if err != nil {
				t.Fatalf("err: %v", err)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestParseLegacyYaml_RefusesBlockScalar(t *testing.T) {
	for _, body := range []string{
		"language: |\n  Multi\n  Line\n",
		"language: >\n  Folded\n  Line\n",
		"merge-branch: |\n  block\n",
		"github: >\n  folded\n",
	} {
		t.Run(body[:len(body)-1], func(t *testing.T) {
			_, err := parseLegacyYaml([]byte(body))
			if err == nil || !strings.Contains(err.Error(), "block scalar") {
				t.Errorf("expected block scalar error for %q, got %v", body, err)
			}
		})
	}
}

func TestMigrateStatuslineSh_DeletesShim(t *testing.T) {
	tmp := t.TempDir()
	letsDir := filepath.Join(tmp, ".lets")
	if err := os.MkdirAll(letsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	shimPath := filepath.Join(letsDir, "statusline.sh")
	if err := os.WriteFile(shimPath, embeddedStatuslineShim, 0o755); err != nil {
		t.Fatal(err)
	}
	msg, err := MigrateStatuslineSh(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, "removed") {
		t.Errorf("msg = %q, want 'removed'", msg)
	}
	if _, err := os.Stat(shimPath); !os.IsNotExist(err) {
		t.Errorf("shim still present")
	}
}

func TestMigrateStatuslineSh_DeletesLegacyBash(t *testing.T) {
	// Closes B12 from the 2026-05-08 review: legacy bash branch of
	// MigrateStatuslineSh was untested. Without this guard, a future tightening
	// of detectStatuslineSh's size/marker heuristics could silently flip
	// legacy-bash files to StatuslineForeign, causing migration to no-op
	// while users stay on broken bash.
	tmp := t.TempDir()
	letsDir := filepath.Join(tmp, ".lets")
	if err := os.MkdirAll(letsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	shimPath := filepath.Join(letsDir, "statusline.sh")
	// Reuses makeLegacyBash from state_test.go (same package).
	if err := os.WriteFile(shimPath, makeLegacyBash(), 0o755); err != nil {
		t.Fatal(err)
	}
	msg, err := MigrateStatuslineSh(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, "removed") {
		t.Errorf("msg = %q, want 'removed' for legacy bash", msg)
	}
	if _, err := os.Stat(shimPath); !os.IsNotExist(err) {
		t.Errorf("legacy bash shim still present (migration should have deleted)")
	}
}

func TestMigrateStatuslineSh_PreservesForeign(t *testing.T) {
	tmp := t.TempDir()
	letsDir := filepath.Join(tmp, ".lets")
	if err := os.MkdirAll(letsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	shimPath := filepath.Join(letsDir, "statusline.sh")
	custom := []byte("#!/bin/bash\necho 'my custom thing'\n")
	if err := os.WriteFile(shimPath, custom, 0o755); err != nil {
		t.Fatal(err)
	}
	msg, err := MigrateStatuslineSh(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, "customized") {
		t.Errorf("msg = %q, want 'customized'", msg)
	}
	if _, err := os.Stat(shimPath); err != nil {
		t.Errorf("foreign script lost: %v", err)
	}
}

func TestMigrateYamlToEnv(t *testing.T) {
	tmp := t.TempDir()
	letsDir := filepath.Join(tmp, ".lets")
	if err := os.MkdirAll(letsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	yamlPath := filepath.Join(letsDir, "config.yaml")
	if err := os.WriteFile(yamlPath, []byte("language: Ukrainian\nmerge-branch: main\ngithub: false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	msg, did, err := MigrateYamlToEnv(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if !did {
		t.Errorf("expected migration, did=false")
	}
	if !strings.Contains(msg, "deleted") {
		t.Errorf("msg = %q, want to mention 'deleted'", msg)
	}
	envData, err := os.ReadFile(filepath.Join(letsDir, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(envData), "LETS_LANGUAGE=Ukrainian") {
		t.Errorf(".env missing LETS_LANGUAGE=Ukrainian")
	}
	if _, err := os.Stat(yamlPath); !os.IsNotExist(err) {
		t.Errorf("yaml not deleted after migration")
	}
	if _, err := os.Stat(yamlPath + ".deprecated"); !os.IsNotExist(err) {
		t.Errorf(".deprecated file should not be created (we delete outright)")
	}
}

func TestMigrateYamlToEnv_OrphanCleanupWhenEnvExists(t *testing.T) {
	// When .env and config.yaml coexist (mixed-state install), the orphan
	// yaml is deleted, .env left untouched. did=true so caller renders this
	// as a migration-related action (StepMigrate).
	tmp := t.TempDir()
	letsDir := filepath.Join(tmp, ".lets")
	if err := os.MkdirAll(letsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	envPath := filepath.Join(letsDir, ".env")
	envContent := "LETS_LANGUAGE=English\n# already here\n"
	if err := os.WriteFile(envPath, []byte(envContent), 0o644); err != nil {
		t.Fatal(err)
	}
	yamlPath := filepath.Join(letsDir, "config.yaml")
	if err := os.WriteFile(yamlPath, []byte("language: Ukrainian\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	msg, did, err := MigrateYamlToEnv(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if !did {
		t.Errorf("did=false; orphan cleanup should signal did=true so it renders as StepMigrate")
	}
	if !strings.Contains(msg, "superseded") {
		t.Errorf("msg = %q, want mention of 'superseded'", msg)
	}
	if _, err := os.Stat(yamlPath); !os.IsNotExist(err) {
		t.Errorf("orphan yaml not removed")
	}
	// .env untouched
	got, _ := os.ReadFile(envPath)
	if string(got) != envContent {
		t.Errorf(".env modified during orphan cleanup:\n got:  %q\n want: %q", got, envContent)
	}
}

func TestEnsureGitignore_AppendMissing(t *testing.T) {
	tmp := t.TempDir()
	gitignore := filepath.Join(tmp, ".gitignore")
	if err := os.WriteFile(gitignore, []byte("node_modules/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := EnsureGitignore(context.Background(), tmp, []string{".lets/", ".beads/", ".worktrees/", "node_modules/"}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(gitignore)
	for _, entry := range []string{"node_modules/", ".lets/", ".beads/", ".worktrees/"} {
		if !strings.Contains(string(data), entry) {
			t.Errorf("missing %q", entry)
		}
	}
	// Idempotent
	if _, err := EnsureGitignore(context.Background(), tmp, []string{".lets/"}); err != nil {
		t.Fatal(err)
	}
	data2, _ := os.ReadFile(gitignore)
	if strings.Count(string(data2), ".lets/") != 1 {
		t.Errorf("idempotency broken, count = %d", strings.Count(string(data2), ".lets/"))
	}
}

func TestEnsureGitignore_CreatesFromScratch(t *testing.T) {
	// Closes S16 from the 2026-05-08 review: the absent-file path of
	// EnsureGitignore (most common case for `lets init` on a fresh repo!)
	// was uncovered. Coverage was 91.7%, missing exactly this branch.
	tmp := t.TempDir()
	gitignore := filepath.Join(tmp, ".gitignore")
	if _, err := os.Stat(gitignore); !os.IsNotExist(err) {
		t.Fatalf("test setup invariant violated: .gitignore should not exist yet")
	}

	if _, err := EnsureGitignore(context.Background(), tmp, []string{".lets/", ".beads/", ".worktrees/"}); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(gitignore)
	if err != nil {
		t.Fatalf(".gitignore not created: %v", err)
	}
	for _, want := range []string{".lets/", ".beads/", ".worktrees/"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("missing %q in fresh .gitignore: %s", want, data)
		}
	}
}

func TestEnsureGitignore_SkipsCommentedEntries(t *testing.T) {
	// A commented-out entry should NOT block re-adding the real entry.
	tmp := t.TempDir()
	gitignore := filepath.Join(tmp, ".gitignore")
	if err := os.WriteFile(gitignore, []byte("# .lets/\nnode_modules/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := EnsureGitignore(context.Background(), tmp, []string{".lets/"}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(gitignore)
	// .lets/ should appear as both `# .lets/` (comment) and `.lets/` (real entry)
	if strings.Count(string(data), ".lets/") != 2 {
		t.Errorf("expected commented + real entry (count=2), got %d:\n%s", strings.Count(string(data), ".lets/"), data)
	}
}

// giIsolate points git at a temp global config and no system config, so the
// host's own excludes cannot decide what a test repo ignores. core.excludesFile
// names an empty file: unset, git falls back to $XDG_CONFIG_HOME/git/ignore
// (~/.config/git/ignore), which GIT_CONFIG_GLOBAL does not cover.
func giIsolate(t *testing.T) {
	t.Helper()
	tmp := t.TempDir()
	excludes := filepath.Join(tmp, "ignore")
	if err := os.WriteFile(excludes, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	global := filepath.Join(tmp, "gitconfig")
	if err := os.WriteFile(global, []byte("[core]\n\texcludesFile = "+excludes+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
}

// giGit runs git in dir with a fixed identity; t.Fatal on failure.
func giGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	full := append([]string{"-C", dir, "-c", "user.email=t@e", "-c", "user.name=t"}, args...)
	if out, err := exec.Command("git", full...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// giRepo is a fresh repo under an isolated git config.
func giRepo(t *testing.T) string {
	t.Helper()
	giIsolate(t)
	dir := t.TempDir()
	giGit(t, dir, "init", "-q")
	return dir
}

func giWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestEnsureGitignore_AlreadyIgnoredByGit(t *testing.T) {
	dir := giRepo(t)
	body := "/.worktrees/\n"
	giWrite(t, filepath.Join(dir, ".gitignore"), body)
	giWrite(t, filepath.Join(dir, ".git", "info", "exclude"), ".lets\n")
	if err := os.MkdirAll(filepath.Join(dir, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	r, err := EnsureGitignore(context.Background(), dir, []string{".worktrees/", ".lets/"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Added) != 0 || len(r.Tracked) != 0 || r.GitignoreTracked {
		t.Errorf("result = %+v, want nothing added or tracked", r)
	}
	got, _ := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if string(got) != body {
		t.Errorf(".gitignore changed:\n got:  %q\n want: %q", got, body)
	}
	if s := r.Summary(); s != ".gitignore: entries already ignored by git" {
		t.Errorf("Summary() = %q", s)
	}
	if w := r.Warnings(); len(w) != 0 {
		t.Errorf("Warnings() = %q, want none", w)
	}
}

// Git is authoritative: an exact line negated later does not count as present.
func TestEnsureGitignore_NegatedLineIsNotPresent(t *testing.T) {
	dir := giRepo(t)
	giWrite(t, filepath.Join(dir, ".gitignore"), ".mcp.json\n!.mcp.json\n")
	r, err := EnsureGitignore(context.Background(), dir, []string{".mcp.json"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(r.Added, ",") != ".mcp.json" {
		t.Errorf("Added = %q, want [.mcp.json]", r.Added)
	}
	if s := r.Summary(); s != ".gitignore: added .mcp.json" {
		t.Errorf("Summary() = %q", s)
	}
}

func TestEnsureGitignore_TrackedEntryNotAdded(t *testing.T) {
	dir := giRepo(t)
	giWrite(t, filepath.Join(dir, ".mcp.json"), "{}\n")
	giGit(t, dir, "add", ".mcp.json")
	giGit(t, dir, "commit", "-q", "-m", "base")
	r, err := EnsureGitignore(context.Background(), dir, []string{".mcp.json"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(r.Tracked, ",") != ".mcp.json" {
		t.Errorf("Tracked = %q, want [.mcp.json]", r.Tracked)
	}
	if len(r.Added) != 0 {
		t.Errorf("Added = %q, want none", r.Added)
	}
	if _, err := os.Stat(filepath.Join(dir, ".gitignore")); !os.IsNotExist(err) {
		t.Errorf(".gitignore written for a tracked entry (stat err %v)", err)
	}
	want := ".mcp.json is tracked by git - not added to .gitignore (it can hold a tracker token: keep secrets out of it)"
	if w := r.Warnings(); len(w) != 1 || w[0] != want {
		t.Errorf("Warnings() = %q, want [%q]", w, want)
	}
}

// A tracked FILE entry other than .mcp.json gets the warn without the token
// clause, and the warn fires even when an ignore line for it already exists.
func TestEnsureGitignore_TrackedEntryWithLineStillWarns(t *testing.T) {
	dir := giRepo(t)
	giWrite(t, filepath.Join(dir, "local.env"), "x")
	giGit(t, dir, "add", "local.env")
	giGit(t, dir, "commit", "-q", "-m", "base")
	giWrite(t, filepath.Join(dir, ".git", "info", "exclude"), "local.env\n")
	r, err := EnsureGitignore(context.Background(), dir, []string{"local.env"})
	if err != nil {
		t.Fatal(err)
	}
	want := "local.env is tracked by git - not added to .gitignore"
	if w := r.Warnings(); len(w) != 1 || w[0] != want {
		t.Errorf("Warnings() = %q, want [%q]", w, want)
	}
}

// lets-ga2s4 F1: a directory holding a tracked file is not a tracked entry.
// `.lets/` is added when git does not ignore it and skipped when it does; no
// "is tracked by git" warn either way.
func TestEnsureGitignore_DirWithTrackedFileIsNotTracked(t *testing.T) {
	setup := func(t *testing.T) string {
		dir := giRepo(t)
		giWrite(t, filepath.Join(dir, ".lets", "keep.txt"), "x")
		giGit(t, dir, "add", ".lets/keep.txt")
		giGit(t, dir, "commit", "-q", "-m", "base")
		return dir
	}
	t.Run("not ignored - added", func(t *testing.T) {
		dir := setup(t)
		r, err := EnsureGitignore(context.Background(), dir, []string{".lets/"})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Join(r.Added, ",") != ".lets/" || len(r.Tracked) != 0 {
			t.Errorf("result = %+v, want .lets/ added, nothing tracked", r)
		}
		for _, w := range r.Warnings() {
			if strings.Contains(w, "is tracked by git") {
				t.Errorf("tracked warn for a directory: %q", w)
			}
		}
	})
	t.Run("already ignored - skipped", func(t *testing.T) {
		dir := setup(t)
		giWrite(t, filepath.Join(dir, ".git", "info", "exclude"), ".lets/\n")
		r, err := EnsureGitignore(context.Background(), dir, []string{".lets/"})
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Added) != 0 || len(r.Tracked) != 0 || len(r.Warnings()) != 0 {
			t.Errorf("result = %+v warnings %q, want nothing", r, r.Warnings())
		}
	})
	t.Run("entry without a slash - not tracked", func(t *testing.T) {
		dir := setup(t)
		r, err := EnsureGitignore(context.Background(), dir, []string{".lets"})
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Tracked) != 0 || strings.Join(r.Added, ",") != ".lets" {
			t.Errorf("result = %+v, want .lets added, nothing tracked", r)
		}
	})
	t.Run("a tracked .mcp.json file is still tracked", func(t *testing.T) {
		dir := setup(t)
		giWrite(t, filepath.Join(dir, ".mcp.json"), "{}")
		giGit(t, dir, "add", ".mcp.json")
		giGit(t, dir, "commit", "-q", "-m", "mcp")
		r, err := EnsureGitignore(context.Background(), dir, []string{".lets/", ".mcp.json"})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Join(r.Tracked, ",") != ".mcp.json" || strings.Join(r.Added, ",") != ".lets/" {
			t.Errorf("result = %+v, want .mcp.json tracked and .lets/ added", r)
		}
	})
}

func TestEnsureGitignore_ReportsTrackedGitignore(t *testing.T) {
	dir := giRepo(t)
	giWrite(t, filepath.Join(dir, ".gitignore"), "node_modules/\n")
	giGit(t, dir, "add", ".gitignore")
	giGit(t, dir, "commit", "-q", "-m", "base")
	r, err := EnsureGitignore(context.Background(), dir, []string{".lets/", ".worktrees/"})
	if err != nil {
		t.Fatal(err)
	}
	if !r.GitignoreTracked {
		t.Error("GitignoreTracked = false, want true")
	}
	if strings.Join(r.Added, ",") != ".lets/,.worktrees/" {
		t.Errorf("Added = %q", r.Added)
	}
	want := ".gitignore changed (added .lets/, .worktrees/) - git tracks it: commit it"
	if w := r.Warnings(); len(w) != 1 || w[0] != want {
		t.Errorf("Warnings() = %q, want [%q]", w, want)
	}
}

// An untracked .gitignore gets no commit nudge.
func TestEnsureGitignore_UntrackedGitignoreNoNudge(t *testing.T) {
	dir := giRepo(t)
	r, err := EnsureGitignore(context.Background(), dir, []string{".lets/"})
	if err != nil {
		t.Fatal(err)
	}
	if r.GitignoreTracked || len(r.Warnings()) != 0 {
		t.Errorf("result = %+v, warnings %q; want no nudge", r, r.Warnings())
	}
}

func TestEnsureGitignore_NotARepoFallsBackToLines(t *testing.T) {
	giIsolate(t)
	tmp := t.TempDir()
	gitignore := filepath.Join(tmp, ".gitignore")
	giWrite(t, gitignore, ".lets/\n")
	r, err := EnsureGitignore(context.Background(), tmp, []string{".lets/", ".worktrees/"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(r.Added, ",") != ".worktrees/" || len(r.Tracked) != 0 || r.GitignoreTracked {
		t.Errorf("result = %+v, want Added [.worktrees/] only", r)
	}
	got, _ := os.ReadFile(gitignore)
	if string(got) != ".lets/\n.worktrees/\n" {
		t.Errorf(".gitignore = %q", got)
	}
}

// A directory entry is probed through a child path: a pattern that ignores the
// directory's contents but not the directory path itself (`.worktrees/?*`)
// counts as present.
func TestEnsureGitignore_DirEntryProbesAChild(t *testing.T) {
	dir := giRepo(t)
	body := ".worktrees/?*\n"
	giWrite(t, filepath.Join(dir, ".gitignore"), body)
	r, err := EnsureGitignore(context.Background(), dir, []string{".worktrees/"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Added) != 0 {
		t.Errorf("Added = %q, want none", r.Added)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, ".gitignore")); string(got) != body {
		t.Errorf(".gitignore changed: %q", got)
	}
}

// The commit nudge needs added lines: a tracked .gitignore that was not changed
// gets none.
func TestGitignoreResult_NoNudgeWithoutAdded(t *testing.T) {
	if w := (GitignoreResult{GitignoreTracked: true}).Warnings(); len(w) != 0 {
		t.Errorf("Warnings() = %q, want none", w)
	}
}
