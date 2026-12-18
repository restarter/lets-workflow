package initcmd

import (
	"path/filepath"
	"strings"
	"testing"
)

// lets-3umpq: /lets:execute derives two check lists once in Step 4 - CHUNK CHECKS
// (cheap, the touched files; the only list a chunk brief carries) and FINAL CHECKS
// (project-wide; run once on the final head by Step 5-F, on both paths) - and
// records wall time in Step 6. executeChecksProblems reads only its argument, so
// TestExecuteChecks_Mutants feeds it broken copies.
//
// Re-verify with `-count=1`: Go's test cache does not track files reached via
// ../../../plugins/.

func executeChecksProblems(exec string) []string {
	var p []string
	add := func(s string) { p = append(p, s) }

	// 1. Step 4 derives both lists, project rules first.
	step4 := between(exec, "## Step 4: Plan Validation", "## Step 4.5")
	for _, need := range []string{"CHUNK CHECKS", "FINAL CHECKS", "CLAUDE.md", ".claude/rules/", "CI workflow", "Makefile", "The project's own rules decide first"} {
		if !strings.Contains(step4, need) {
			add("Step 4 must derive the two check lists and carry " + need)
		}
	}

	// 2. A chunk brief never carries a project-wide gate.
	brief := between(exec, "The brief, `.lets/cache/chunk-", "REPORT_FILE: {absolute")
	if !strings.Contains(brief, "\nCHUNK CHECKS: ") {
		add("the chunk brief must carry CHUNK CHECKS:")
	}
	if strings.Contains(brief, "\nFINAL CHECKS:") || strings.Contains(brief, "CI CHECKS") {
		add("a chunk brief must never carry FINAL CHECKS or CI CHECKS - project-wide gates run once in Step 5-F")
	}

	// 3. The final head runs them once, on both paths.
	final := between(exec, "## Step 5-F: Final checks (both paths)", "## Step 5-D")
	if final == "" || !strings.Contains(final, "once") || !strings.Contains(final, "final head") {
		add("Step 5-F must exist and run FINAL CHECKS once on the final head")
	}
	if !strings.Contains(final, "same set") || !strings.Contains(final, "inconclusive") {
		add("Step 5-F must compare failure sets and treat an unrunnable baseline as inconclusive")
	}
	if !strings.Contains(step4, "deferred to 5-F") {
		add("Step 4 must print one deferred to 5-F line per plan check it defers")
	}
	if !strings.Contains(brief, "Never run a FINAL CHECKS command") {
		add("the chunk brief must forbid running a FINAL CHECKS command")
	}
	if !strings.Contains(final, "at `{start}`") || !strings.Contains(final, "worktree add --detach") {
		add("Step 5-F must judge a failure by running the check at {start} in a detached worktree")
	}
	if !strings.Contains(between(exec, "**Fallback:**", "The plan file provides the roadmap"), "Step 5-F") {
		add("the Fallback list must go to Step 5-F after the last task")
	}
	if !strings.Contains(between(exec, "## Step 5: Enter Native Plan Mode", "## Step 5-F"), "\nAfter the last task -> Step 5-F.") {
		add("inline Step 5 must go to Step 5-F after the last task")
	}
	run8 := between(exec, "### 5-D.8 Run review", "### 5-D.9")
	if i, j := strings.Index(run8, "Step 5-F first"), strings.Index(run8, `header: "Run review"`); i < 0 || j < 0 || i > j {
		add("5-D.8 must go to Step 5-F before the Run review gate")
	}
	if !strings.Contains(run8, "once per head") {
		add("5-D.8 must say Step 5-F runs once per head")
	}
	if !strings.Contains(between(exec, "### 5-D.9 Completion", "## Step 6"), "Step 5-F passed") {
		add("5-D.9 must require Step 5-F passed")
	}

	// 4. The old name is gone.
	if strings.Contains(exec, "CI CHECKS") {
		add("execute.md must not carry CI CHECKS - the lists are CHUNK CHECKS and FINAL CHECKS")
	}

	// 5. Times are recorded and reported.
	rec := between(exec, "### 5-D.3 Run record", "### 5-D.4")
	if !strings.Contains(rec, `"started_at"`) || !strings.Contains(rec, `"dispatched_at"`) {
		add("the 5-D.3 run record must hold started_at and dispatched_at")
	}
	step6 := between(exec, "## Step 6: Record Completion", "## Rules")
	if !strings.Contains(step6, "Wall time:") || !strings.Contains(step6, "Final checks:") {
		add("Step 6 must record Wall time: and Final checks:")
	}
	return p
}

func TestExecuteChecks(t *testing.T) {
	for _, problem := range executeChecksProblems(readPlugin(t, filepath.Join("commands", "execute.md"))) {
		t.Error(problem)
	}
}

// TestExecuteChecks_Mutants proves each guard of executeChecksProblems can fail.
func TestExecuteChecks_Mutants(t *testing.T) {
	exec := readPlugin(t, filepath.Join("commands", "execute.md"))
	mutants := []struct{ name, old, repl, want string }{
		{"the brief gains FINAL CHECKS", "Never run a FINAL CHECKS command", "FINAL CHECKS:\nmake lint\nNever run a FINAL CHECKS command", "never carry FINAL CHECKS"},
		{"the brief drops the FINAL CHECKS prohibition", "Never run a FINAL CHECKS command", "Run what you like", "forbid running a FINAL CHECKS command"},
		{"Step 5-F drops the same-set rule", "the head's failures are the same set as the baseline's", "the head's failures name no new path", "compare failure sets"},
		{"Step 5-F drops inconclusive", "is inconclusive -> treated", "is ignored -> treated", "compare failure sets"},
		{"Step 4 drops the deferred line", "Print ONE line per deferred item - `deferred to 5-F: <command> from Task N` or `deferred to 5-F: <command> from the Verify of chunk M` -", "Say nothing -", "deferred to 5-F"},
		{"inline Step 5 drops its Step 5-F call", "After the last task -> Step 5-F.", "After the last task.", "inline Step 5 must go to Step 5-F"},
		{"5-D.8 drops its Step 5-F call", "Step 5-F first (once per head); it returns to this section's Run review gate.", "the run review.", "5-D.8 must go to Step 5-F"},
		{"the rules-first sentence is dropped", "The project's own rules decide first", "The CI files decide first", "The project's own rules decide first"},
		{"CI CHECKS is reintroduced", "Never run a FINAL CHECKS command", "CI CHECKS: make test\nNever run a FINAL CHECKS command", "CI CHECKS"},
		{"Step 5-F restores the path-only rule", "judged by running that same check once at `{start}` in a temporary detached worktree (`git worktree add --detach", "its output names only paths this run did not change (`git diff --name-only", "judge a failure by running the check at {start}"},
		{"the Fallback list drops Step 5-F", "6. After the last task -> Step 5-F,", "6. After the last task,", "Fallback list must go to Step 5-F"},
		{"5-D.8 drops once per head", "Step 5-F first (once per head)", "Step 5-F first", "once per head"},
		{"5-D.9 drops Step 5-F passed", "Step 5-F passed, ", "", "5-D.9 must require Step 5-F"},
		{"the record drops dispatched_at", `"dispatched_at": null, `, "", "started_at and dispatched_at"},
		{"Step 6 drops Wall time", "\nWall time: ", "\nElapsed: ", "Wall time:"},
	}
	for _, m := range mutants {
		t.Run(m.name, func(t *testing.T) {
			if !strings.Contains(exec, m.old) {
				t.Fatalf("mutant cannot apply: %q not found in execute.md", m.old)
			}
			got := executeChecksProblems(strings.Replace(exec, m.old, m.repl, 1))
			for _, pr := range got {
				if strings.Contains(pr, m.want) {
					return
				}
			}
			t.Errorf("mutant %q: want a problem containing %q, got %q", m.name, m.want, got)
		})
	}
}
