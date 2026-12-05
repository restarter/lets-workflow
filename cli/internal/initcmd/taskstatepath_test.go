package initcmd

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// taskStateBuild matches a shell construction of a task-state path: `.task-` followed
// by a parameter (`${...}` or `$NAME`) or a command substitution `$(...)`.
var taskStateBuild = regexp.MustCompile(`\.task-\$(\{|\(|[A-Za-z_])`)

// resolverGuard accepts the binary's answer only when it is an absolute .task-* path:
// a released binary without the `path` verb prints its help text and exits 0, which
// must never count as a path (lets-pvqlo c7).
const resolverGuard = `&& case "$TASK_FILE" in /*/.task-*)`

// TestTaskStatePathResolver pins K11 (lets-pvqlo): plugin markdown never builds a
// task-state path by hand. Every line that does is the fallback of a
// `lets worktree task-state path` call on the same line, after `||`, so a shared
// store's repository key applies whenever the binary is there. Prose mentions of
// `.task-<slug>` carry no `$` and are not code; there is no allowlist.
func TestTaskStatePathResolver(t *testing.T) {
	root := pluginDir(t)
	var checked int
	var resolverLines []string
	defer func() { runResolverLines(t, resolverLines) }()
	for _, sub := range []string{"commands", "skills", "protocol"} {
		err := filepath.WalkDir(filepath.Join(root, sub), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".md") {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for i, line := range strings.Split(string(data), "\n") {
				if !strings.Contains(line, "$") {
					continue
				}
				loc := taskStateBuild.FindStringIndex(line)
				if loc == nil {
					continue
				}
				checked++
				call := strings.Index(line, "$(lets worktree task-state path")
				guard := strings.Index(line, resolverGuard)
				or := strings.Index(line, "||")
				if call < 0 || guard < call || or < guard || loc[0] < or {
					rel, _ := filepath.Rel(root, path)
					t.Errorf("%s:%d builds a task-state path outside the guarded resolver's fallback - use `TASK_FILE=$(lets worktree task-state path 2>/dev/null)%s TASK_FILE=\"...\"`:\n  %s", rel, i+1, resolverGuard+" ;; *) false ;; esac ||", strings.TrimSpace(line))
				}
				resolverLines = append(resolverLines, strings.TrimSpace(line))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if checked == 0 {
		t.Fatal("no task-state path construction found - the scan is broken")
	}
}

// runResolverLines runs every resolver line the scan found (those whose fallback needs
// no git) with a hermetic PATH: a stub `lets` that prints help text and exits 0 (a
// released binary without the verb), one that prints an absolute .task- path, and
// none at all. Only the new binary's answer replaces the plain fallback.
func runResolverLines(t *testing.T, lines []string) {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not on PATH")
	}
	const keyed = "/store/.lets/sessions/.task-repo-0123abcd~feature-x"
	stubs := map[string]string{
		"old binary (help, exit 0)": "#!/bin/sh\necho \"Read or write this branch's task-state file (.lets/sessions/.task-<branch-slug>)\"\necho\necho 'Usage:'\nexit 0\n",
		"new binary":                "#!/bin/sh\necho '" + keyed + "'\n",
		"no binary":                 "",
	}
	ran := 0
	for _, line := range lines {
		if strings.Contains(line, "$(git") {
			continue // the fallback itself shells out to git; the form check above covers it
		}
		ran++
		for name, stub := range stubs {
			dir := t.TempDir()
			if stub != "" {
				if err := os.WriteFile(filepath.Join(dir, "lets"), []byte(stub), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command(bash, "-c", line+"\nprintf '%s' \"$TASK_FILE\"")
			cmd.Env = []string{"PATH=" + dir, "LETS_PROJECT_ROOT=/p", "BRANCH_SLUG=feature-x", "SLUG=feature-x", "REF_FILE=/p/ref.txt"}
			out, err := cmd.Output()
			if err != nil {
				t.Errorf("%s: %q: %v", name, line, err)
				continue
			}
			want := "/p/.lets/sessions/.task-feature-x"
			if name == "new binary" {
				want = keyed
			}
			if string(out) != want {
				t.Errorf("%s: TASK_FILE = %q, want %q\n  line: %s", name, out, want, line)
			}
		}
	}
	if ran == 0 {
		t.Error("no resolver line was run")
	}
}
