package initcmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestExecuteStep6Record runs execute.md's Step 6 block (lets-ejts9) in a temp repo:
// it records the plan Step 2 loaded, labels an unconfirmed glob, measures the range
// from a named boundary, and never prints a count without one.
func TestExecuteStep6Record(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not on PATH")
	}
	src := readPlugin(t, "commands/execute.md")
	fences := bashFences(region(t, src, "execute.md", "## Step 6: Record Completion", "## Rules"))
	if len(fences) != 1 {
		t.Fatalf("Step 6 holds %d bash fences, want 1", len(fences))
	}
	block := fences[0]

	git := func(t *testing.T, dir string, args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	setup := func(t *testing.T) (dir, base string) {
		dir, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		git(t, dir, "init", "-q", "-b", "feature/lets-x-y")
		c := []string{"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m"}
		git(t, dir, append(c, "base")...)
		base = git(t, dir, "rev-parse", "HEAD")
		git(t, dir, append(c, "one")...)
		git(t, dir, append(c, "two")...)
		for _, d := range []string{".lets/plans", ".lets/sessions"} {
			if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, ".lets/plans/2026-01-01-0000-lets-x-plan.md"), []byte("# p\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		return dir, base
	}
	execStart := ""
	run := func(t *testing.T, dir, planUsed, runBase string) string {
		t.Helper()
		s := strings.NewReplacer("{PLAN_USED}", planUsed, "{RUN_BASE}", runBase, "{LETS_MERGE_BRANCH}", "main", "{EXEC_START}", execStart, "{RUN_TIMES}", "", "{FINAL_RESULTS}", "", "<task-id>", "lets-x").Replace(block)
		cmd := exec.Command("bash", "-c", s)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "TASK_ID=lets-x", "GIT_CONFIG_GLOBAL=/dev/null")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("Step 6 block: %v\n%s", err, out)
		}
		b, err := os.ReadFile(filepath.Join(dir, ".lets/cache/exec-complete-lets-x.md"))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}

	t.Run("plan used and task start", func(t *testing.T) {
		dir, base := setup(t)
		task := "task: lets-x\nstart: " + base + "\n"
		if err := os.WriteFile(filepath.Join(dir, ".lets/sessions/.task-feature-lets-x-y"), []byte(task), 0o600); err != nil {
			t.Fatal(err)
		}
		got := run(t, dir, "/p/$HOME/plan.md", "") // a $ in the path stays literal
		for _, want := range []string{"Plan: /p/$HOME/plan.md\n", "Commits: 2 (since the task start, ", "since the branch created"} {
			if !strings.Contains(got, want) {
				t.Errorf("missing %q in:\n%s", want, got)
			}
		}
	})
	t.Run("no reflog falls back to the plan stamp", func(t *testing.T) {
		dir, _ := setup(t)
		if err := os.RemoveAll(filepath.Join(dir, ".git", "logs")); err != nil {
			t.Fatal(err)
		}
		plans := filepath.Join(dir, ".lets/plans")
		old, err := filepath.Glob(filepath.Join(plans, "*"))
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range old {
			if err := os.Remove(o); err != nil {
				t.Fatal(err)
			}
		}
		const layout = "2006-01-02-1504"
		stamp := time.Now().Add(-2 * time.Hour).Format(layout)
		if err := os.WriteFile(filepath.Join(plans, stamp+"-lets-x-plan.md"), []byte("# p\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		got := run(t, dir, "/p/x.md", "")
		// the stamp has minute precision, so compute the expectation the way the block does
		t0, err := time.ParseInLocation(layout, stamp, time.Local)
		if err != nil {
			t.Fatal(err)
		}
		el := time.Since(t0)
		h, m := int(el.Hours()), int(el.Minutes())%60
		var line string
		for _, l := range strings.Split(got, "\n") {
			if strings.HasPrefix(l, "Wall time: ") {
				line = l
			}
		}
		if !strings.Contains(line, "since the plan start") {
			t.Fatalf("want 'since the plan start' in %q", line)
		}
		ok := false
		for d := 0; d <= 1; d++ { // the minute may tick between the block and this check
			mm := m - d
			hh := h
			if mm < 0 {
				mm += 60
				hh--
			}
			if strings.HasPrefix(line, fmt.Sprintf("Wall time: %dh%dm since", hh, mm)) {
				ok = true
			}
		}
		if !ok {
			t.Errorf("elapsed in %q does not match %dh%dm computed in Go", line, h, m)
		}
	})
	t.Run("merge branch skips the reflog anchor", func(t *testing.T) {
		dir, _ := setup(t)
		git(t, dir, "checkout", "-q", "-b", "main") // trunk mode: the reflog's oldest entry is not the task start
		got := run(t, dir, "/p/x.md", "")
		var line string
		for _, l := range strings.Split(got, "\n") {
			if strings.HasPrefix(l, "Wall time: ") {
				line = l
			}
		}
		if strings.Contains(line, "branch created") || !strings.Contains(line, "since the plan start") {
			t.Errorf("on the merge branch want 'since the plan start', never 'branch created', got %q", line)
		}
	})
	t.Run("no reflog and no plan file fall back to the execute start", func(t *testing.T) {
		dir, _ := setup(t)
		if err := os.RemoveAll(filepath.Join(dir, ".git", "logs")); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(filepath.Join(dir, ".lets/plans/2026-01-01-0000-lets-x-plan.md")); err != nil {
			t.Fatal(err)
		}
		execStart = strconv.FormatInt(time.Now().Add(-90*time.Minute).Unix(), 10)
		defer func() { execStart = "" }()
		got := run(t, dir, "/p/x.md", "")
		var line string
		for _, l := range strings.Split(got, "\n") {
			if strings.HasPrefix(l, "Wall time: ") {
				line = l
			}
		}
		ok := strings.Contains(line, "since the execute start")
		if !(strings.HasPrefix(line, "Wall time: 1h30m ") || strings.HasPrefix(line, "Wall time: 1h29m ") || strings.HasPrefix(line, "Wall time: 1h31m ")) {
			ok = false
		}
		if !ok {
			t.Errorf("want ~1h30m since the execute start, got %q", line)
		}
		if !strings.Contains(got, "Commits: unknown - no task boundary\n") {
			t.Errorf("the Commits line must be unchanged (no boundary) in:\n%s", got)
		}
	})
	t.Run("lost plan is named unconfirmed, run base fallback", func(t *testing.T) {
		dir, base := setup(t)
		got := run(t, dir, "", base)
		for _, want := range []string{"lets-x-plan.md (newest plan for the task, not confirmed as the one that ran)", "Commits: 2 (since the run start (first chunk's base), "} {
			if !strings.Contains(got, want) {
				t.Errorf("missing %q in:\n%s", want, got)
			}
		}
	})
	t.Run("no boundary prints no number", func(t *testing.T) {
		dir, _ := setup(t)
		got := run(t, dir, "/p/x.md", "")
		if !strings.Contains(got, "Commits: unknown - no task boundary\n") {
			t.Errorf("want the no-boundary line in:\n%s", got)
		}
	})
}
