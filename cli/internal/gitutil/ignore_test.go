package gitutil

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// isolateGitConfig points git at a temp global config and no system config, so the
// host's own excludes cannot leak into a probe. The config names an empty
// core.excludesFile: unset, git falls back to $XDG_CONFIG_HOME/git/ignore
// (~/.config/git/ignore), which GIT_CONFIG_GLOBAL alone does not cover. Returns
// the global config path and its isolated content.
func isolateGitConfig(t *testing.T) (global, content string) {
	t.Helper()
	tmp := t.TempDir()
	excludes := filepath.Join(tmp, "ignore")
	if err := os.WriteFile(excludes, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	global = filepath.Join(tmp, "gitconfig")
	content = "[core]\n\texcludesFile = " + excludes + "\n"
	if err := os.WriteFile(global, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	return global, content
}

// ignoreRepo is a fresh repo with a committer identity.
func ignoreRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	remoteGit(t, dir, "init", "-q", "-b", "main")
	remoteGit(t, dir, "config", "user.email", "t@e")
	remoteGit(t, dir, "config", "user.name", "t")
	return dir
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTracked(t *testing.T) {
	isolateGitConfig(t)
	dir := ignoreRepo(t)
	writeFile(t, filepath.Join(dir, "committed.txt"), "a")
	writeFile(t, filepath.Join(dir, "sub", "inner.txt"), "b")
	remoteGit(t, dir, "add", "committed.txt", "sub/inner.txt")
	remoteGit(t, dir, "commit", "-q", "-m", "base")
	writeFile(t, filepath.Join(dir, "loose.txt"), "c")
	writeFile(t, filepath.Join(dir, "emptydir", "x.txt"), "d")

	ctx := context.Background()
	cases := []struct {
		rel  string
		want bool
	}{
		{"committed.txt", true},
		{"loose.txt", false},
		{"sub", true},
		{"emptydir", false},
	}
	for _, c := range cases {
		got, err := Tracked(ctx, dir, c.rel)
		if err != nil {
			t.Fatalf("Tracked(%q): %v", c.rel, err)
		}
		if got != c.want {
			t.Errorf("Tracked(%q) = %v, want %v", c.rel, got, c.want)
		}
	}

	notRepo := t.TempDir()
	if got, err := Tracked(ctx, notRepo, "x"); err == nil {
		t.Errorf("Tracked outside a repo = %v, nil; want an error", got)
	}
}

func TestIgnored(t *testing.T) {
	global, isolated := isolateGitConfig(t)
	ctx := context.Background()

	check := func(t *testing.T, dir, rel string, want bool) {
		t.Helper()
		got, err := Ignored(ctx, dir, rel)
		if err != nil {
			t.Fatalf("Ignored(%q): %v", rel, err)
		}
		if got != want {
			t.Errorf("Ignored(%q) = %v, want %v", rel, got, want)
		}
	}

	t.Run("gitignore forms", func(t *testing.T) {
		for _, pat := range []string{"x", "/x"} {
			dir := ignoreRepo(t)
			writeFile(t, filepath.Join(dir, ".gitignore"), pat+"\n")
			check(t, dir, "x", true)
		}
		dir := ignoreRepo(t)
		writeFile(t, filepath.Join(dir, ".gitignore"), "d/\n")
		writeFile(t, filepath.Join(dir, "d", "f"), "")
		check(t, dir, "d", true)
		check(t, dir, "d/f", true)
	})

	t.Run("info exclude", func(t *testing.T) {
		dir := ignoreRepo(t)
		writeFile(t, filepath.Join(dir, ".git", "info", "exclude"), "only-excluded\n")
		check(t, dir, "only-excluded", true)
	})

	t.Run("core.excludesFile", func(t *testing.T) {
		excludes := filepath.Join(t.TempDir(), "global-ignore")
		writeFile(t, excludes, "only-global\n")
		writeFile(t, global, "[core]\n\texcludesFile = "+excludes+"\n")
		t.Cleanup(func() { writeFile(t, global, isolated) })
		dir := ignoreRepo(t)
		check(t, dir, "only-global", true)
	})

	t.Run("no pattern", func(t *testing.T) {
		dir := ignoreRepo(t)
		writeFile(t, filepath.Join(dir, ".gitignore"), "other\n")
		check(t, dir, "x", false)
	})

	t.Run("tracked file matching a pattern", func(t *testing.T) {
		dir := ignoreRepo(t)
		writeFile(t, filepath.Join(dir, "x"), "a")
		remoteGit(t, dir, "add", "x")
		remoteGit(t, dir, "commit", "-q", "-m", "base")
		writeFile(t, filepath.Join(dir, ".gitignore"), "x\n")
		check(t, dir, "x", false)
	})

	t.Run("not a repo", func(t *testing.T) {
		if got, err := Ignored(ctx, t.TempDir(), "x"); err == nil {
			t.Errorf("Ignored outside a repo = %v, nil; want an error", got)
		}
	})
}

func TestIgnored_DirPatternBeforeTheDirExists(t *testing.T) {
	isolateGitConfig(t)
	ctx := context.Background()
	const probe = ".worktrees/.lets-ignore-probe"

	for _, tc := range []struct {
		name, file, pattern string
	}{
		{"gitignore dir pattern", ".gitignore", ".worktrees/"},
		{"gitignore anchored dir pattern", ".gitignore", "/.worktrees/"},
		{"info exclude dir pattern", filepath.Join(".git", "info", "exclude"), ".worktrees/"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := ignoreRepo(t)
			writeFile(t, filepath.Join(dir, tc.file), tc.pattern+"\n")
			if _, err := os.Stat(filepath.Join(dir, ".worktrees")); !os.IsNotExist(err) {
				t.Fatalf(".worktrees must not exist on disk: %v", err)
			}
			got, err := Ignored(ctx, dir, probe)
			if err != nil {
				t.Fatalf("Ignored(%q): %v", probe, err)
			}
			if !got {
				t.Errorf("Ignored(%q) with %q in %s = false, want true", probe, tc.pattern, tc.file)
			}
		})
	}
}
