package initcmd

import (
	"os"
	"os/exec"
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

	// lets-20q63: a run cut off before Step 5-F settled is never called done.
	if !strings.Contains(step4, "no `Final checks: settled on <sha>` line whose sha is HEAD -> Step 5-F") || !strings.Contains(exec, "add `Final checks: settled on {short sha}` to the plan file, above its closing REMINDER line") {
		add("an all-[DONE] plan without settled final checks must go to Step 5-F")
	}

	if !strings.Contains(step4, "A fix that comes later writes its own lines before its work starts") {
		add("a late fix must defer its own tests by name, or they never run")
	}
	if !strings.Contains(exec, "append `[DONE]` to its heading in the plan file; a caller task whose every command is deferred counts as run") {
		add("a caller task that has run must be marked in the plan")
	}
	if !strings.Contains(exec, "add it to the plan as a fix task, `**Risk:** high` (Step 6 **A correction in words**)") {
		add("a final-check fix of this session must be a task of the plan")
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
	if !strings.Contains(final, "every test command deferred from a task or chunk (the plan's `Deferred:` lines)") || !strings.Contains(step4, "`Deferred: <command>`") || !strings.Contains(final, "the deferred tests included") {
		add("Step 5-F must run every test --tests-at-end deferred (lets-20q63)")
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
	if strings.Contains(exec, "**Start commit:**") || !strings.Contains(final, "never `HEAD`") {
		add("the baseline must come from the Step 5-F block, never from HEAD")
	}
	rm, wt := strings.Index(final, `git worktree remove --force "$W"`), strings.Index(final, `git worktree add --detach "$W"`)
	if rm < 0 || wt < 0 || rm > wt || !strings.Contains(final, "baseline-{TASK_ID}-{RUN}") {
		add("Step 5-F must name the baseline worktree by task and run, and remove a leftover before adding it")
	}
	if !strings.Contains(final, "the paths the fix names, chosen by the lead") {
		add("a final-check fix chunk's allowlist must be the paths the fix names")
	}
	if !strings.Contains(between(exec, "## Step 5: Run inline", "## Step 5-F"), "\nAfter the last task -> Step 5-F.") {
		add("inline Step 5 must go to Step 5-F after the last task")
	}
	if !strings.Contains(between(exec, "### 5-D.4 Dispatch", "### 5-D.5"), "under every gate policy -> Step 5-F.") {
		add("5-D.4 must send every gate policy to Step 5-F when no item is left")
	}
	if !strings.Contains(between(exec, "### 5-D.8 Scope guardian", "### 5-D.9"), "Reached from Step 5-F") {
		add("5-D.8 must be reached from Step 5-F")
	}
	if !strings.Contains(between(exec, "### 5-D.9 Completion", "## Step 6"), "Step 5-F settled (every check passes or is pre-existing)") {
		add("5-D.9 must require Step 5-F settled")
	}
	if !strings.Contains(between(exec, "### 5-D.3 Run record", "### 5-D.4"), `"final": { "head": null`) {
		add("the 5-D.3 run record must hold the final checks' result")
	}
	if !strings.Contains(final, "emptied first whenever `head` changes") {
		add("Step 5-F must empty the recorded results when the head changes")
	}
	if !strings.Contains(between(exec, "### 5-D.7 Recovery", "### 5-D.8"), "none is `failed`, do not run them again") {
		add("5-D.7 must skip Step 5-F only on a settled result for this head")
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

// TestExecuteBaseline runs Step 5-F's baseline block: it must never print a commit that holds the
// run's own work, also after a rebase made take-task reset start: to HEAD.
func TestExecuteBaseline(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not on PATH")
	}
	src := readPlugin(t, filepath.Join("commands", "execute.md"))
	fences := bashFences(region(t, src, "execute.md", "## Step 5-F: Final checks (both paths)", "## Step 5-D"))
	if len(fences) == 0 || !strings.Contains(fences[0], "BASELINE:") {
		t.Fatal("Step 5-F must open with the bash block that prints BASELINE:")
	}
	for _, c := range []struct {
		name, branch string
		commits      int    // run commits on top of the base
		start        string // task-state start: "base", "first" (the first run commit), "head", "orphan" (a run commit outside HEAD's history, as after a rebase) or ""
		footer       bool   // the run's commits carry Task: lets-x.1
		old          bool   // an earlier life of the task was committed before the base
		other        bool   // a look-alike id (lets-xa1) was committed before the base, after the plan
		plan         string // the plan this run executes; "" = the dated default, "none" = no longer known
		lets         bool   // the stub lets answers "worktree base"
		want         string // "base" or "none"
	}{
		{"feature branch, start reset to HEAD", "feature/lets-x-y", 2, "head", false, false, false, "", true, "base"},
		{"feature branch, no task state", "feature/lets-x-y", 2, "", false, false, false, "", true, "base"},
		{"feature branch without commits", "feature/lets-x-y", 0, "base", false, false, false, "", true, "none"},
		{"feature branch, no base resolved", "feature/lets-x-y", 2, "base", false, false, false, "", false, "none"},
		{"merge branch, older start", "main", 2, "base", false, false, false, "", true, "base"},
		{"merge branch, start reset to HEAD", "main", 2, "head", false, false, false, "", true, "none"},
		{"merge branch, no start", "main", 2, "", false, false, false, "", true, "none"},
		{"merge branch, start reset between run commits", "main", 2, "first", true, false, false, "", true, "base"},
		{"merge branch, start reset to HEAD, Task footers", "main", 2, "head", true, false, false, "", true, "base"},
		{"merge branch, reopened task", "main", 2, "base", true, true, false, "", true, "base"},
		{"merge branch, reopened task, start reset", "main", 2, "head", true, true, false, "", true, "base"},
		{"merge branch, start outside HEAD's history", "main", 2, "orphan", true, false, false, "", true, "base"},
		{"merge branch, no start, Task footers", "main", 2, "", true, false, false, "", true, "base"},
		{"merge branch, look-alike task id", "main", 2, "base", true, false, true, "", true, "base"},
		{"merge branch, start reset, plan without a date", "main", 2, "first", true, false, false, "/p/.lets/plans/lets-x.md", true, "base"},
		{"merge branch, start reset, plan unknown", "main", 2, "first", true, false, false, "none", true, "base"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			when := "2026-01-01T00:00:00Z" // before the plan's date, 2026-01-15
			git := func(args ...string) string {
				cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
				cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE="+when, "GIT_COMMITTER_DATE="+when)
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("git %v: %v %s", args, err, out)
				}
				return strings.TrimSpace(string(out))
			}
			git("init", "-q", "-b", "main")
			if c.old {
				git("commit", "-q", "--allow-empty", "-m", "root")
				git("commit", "-q", "--allow-empty", "-m", "old\n\nTask: lets-x.1")
			}
			if c.other {
				when = "2026-01-20T00:00:00Z"
				git("commit", "-q", "--allow-empty", "-m", "root")
				git("commit", "-q", "--allow-empty", "-m", "other\n\nTask: lets-xa1")
			}
			git("commit", "-q", "--allow-empty", "-m", "base")
			shas := map[string]string{"base": git("rev-parse", "HEAD"), "none": "none"}
			if c.branch != "main" {
				git("checkout", "-q", "-b", c.branch)
			}
			when = "2026-02-01T00:00:00Z"
			msg := "run"
			if c.footer {
				msg = "run\n\nTask: lets-x.1"
			}
			if c.start == "orphan" {
				git("checkout", "-q", "-b", "before-rebase")
				git("commit", "-q", "--allow-empty", "-m", msg)
				shas["orphan"] = git("rev-parse", "HEAD")
				git("checkout", "-q", c.branch)
				git("commit", "-q", "--allow-empty", "-m", "main moved on")
				shas["base"] = git("rev-parse", "HEAD")
			}
			for i := range c.commits {
				git("commit", "-q", "--allow-empty", "-m", msg)
				if i == 0 {
					shas["first"] = git("rev-parse", "HEAD")
				}
			}
			shas["head"] = git("rev-parse", "HEAD")
			if c.start != "" {
				state := filepath.Join(dir, ".lets", "sessions")
				if err := os.MkdirAll(state, 0o755); err != nil {
					t.Fatal(err)
				}
				f := filepath.Join(state, ".task-"+strings.ReplaceAll(c.branch, "/", "-"))
				if err := os.WriteFile(f, []byte("task: lets-x\nstart: "+shas[c.start]+"\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			// The remote choice is Go's (internal/gitutil); a stub stands in for the binary.
			bin := t.TempDir()
			stub := "#!/bin/sh\nexit 1\n"
			if c.lets {
				stub = "#!/bin/sh\n[ \"$*\" = 'worktree base --json' ] || exit 1\nprintf '{\\n  \"sha\": \"" + shas["base"] + "\",\\n  \"fetched\": true\\n}\\n'\n"
			}
			if err := os.WriteFile(filepath.Join(bin, "lets"), []byte(stub), 0o755); err != nil {
				t.Fatal(err)
			}
			plan := c.plan
			switch plan {
			case "":
				plan = "/p/.lets/plans/2026-01-15-0000-lets-x-plan.md"
			case "none":
				plan = ""
			}
			cmd := exec.Command("bash", "-c", strings.NewReplacer("{LETS_MERGE_BRANCH}", "main", "{TASK_ID}", "lets-x.1", "{PLAN_USED}", plan).Replace(fences[0]))
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("baseline block: %v\n%s", err, out)
			}
			if got, want := strings.TrimSpace(string(out)), "BASELINE: "+shas[c.want]; got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}

// TestExecuteChecks_Mutants proves each guard of executeChecksProblems can fail.
func TestExecuteChecks_Mutants(t *testing.T) {
	exec := readPlugin(t, filepath.Join("commands", "execute.md"))
	mutants := []struct{ name, old, repl, want string }{
		{"the brief gains FINAL CHECKS", "Never run a FINAL CHECKS command", "FINAL CHECKS:\nmake lint\nNever run a FINAL CHECKS command", "never carry FINAL CHECKS"},
		{"the brief drops the FINAL CHECKS prohibition", "Never run a FINAL CHECKS command", "Run what you like", "forbid running a FINAL CHECKS command"},
		{"deferred tests never run", "every test command deferred from a task or chunk", "nothing else", "must run every test --tests-at-end deferred"},
		{"deferred tests skip the re-run", "the deferred tests included", "once more", "must run every test --tests-at-end deferred"},
		{"Step 5-F drops the same-set rule", "the head's failures are the same set as the baseline's", "the head's failures name no new path", "compare failure sets"},
		{"a late fix's test is never run", "A fix that comes later writes its own lines before its work starts", "A fix that comes later defers its tests", "must defer its own tests"},
		{"a caller task runs twice", "append `[DONE]` to its heading in the plan file; a caller task", "go on; a caller task", "must be marked in the plan"},
		{"a check fix belongs to no task", "add it to the plan as a fix task, ", "fix it here, ", "must be a task of the plan"},
		{"an unchecked run is called done", "line whose sha is HEAD -> Step 5-F", "line -> Step 5-F", "without settled final checks"},
		{"Step 5-F drops inconclusive", "is inconclusive -> treated", "is ignored -> treated", "compare failure sets"},
		{"Step 4 drops the deferred line", "Print ONE line per deferred item - `deferred to 5-F: <command> from Task N` -", "Say nothing -", "deferred to 5-F"},
		{"inline Step 5 drops its Step 5-F call", "After the last task -> Step 5-F.", "After the last task.", "inline Step 5 must go to Step 5-F"},
		{"5-D.4 drops its Step 5-F route", "under every gate policy -> Step 5-F.", "-> 5-D.8.", "5-D.4 must send every gate policy"},
		{"5-D.8 loses its entry", "Reached from Step 5-F, before completion:", "Before completion:", "5-D.8 must be reached from Step 5-F"},
		{"the record drops the final result", "  \"final\": { \"head\": null, \"results\": [], \"attempts\": {} },\n", "", "hold the final checks' result"},
		{"stale results survive a new head", ", emptied first whenever `head` changes", "", "empty the recorded results"},
		{"recovery skips a failed check", " and none is `failed`, do not run them again", ", do not run them again", "only on a settled result"},
		{"the rules-first sentence is dropped", "The project's own rules decide first", "The CI files decide first", "The project's own rules decide first"},
		{"CI CHECKS is reintroduced", "Never run a FINAL CHECKS command", "CI CHECKS: make test\nNever run a FINAL CHECKS command", "CI CHECKS"},
		{"Step 5-F restores the path-only rule", "judged by running that same check once at `{start}` in the baseline worktree", "its output names only paths this run did not change", "judge a failure by running the check at {start}"},
		{"a leftover baseline worktree stays", "git worktree remove --force \"$W\" 2>/dev/null", "true", "remove a leftover"},
		{"concurrent runs share a worktree", "baseline-{TASK_ID}-{RUN}", "baseline", "by task and run"},
		{"the allowlist is the failing paths", "the paths the fix names, chosen by the lead", "the paths the failure names", "allowlist must be"},
		{"the baseline returns to HEAD", "and never `HEAD`: a resumed", "or `HEAD`: a resumed", "never from HEAD"},
		{"inline Step 5 drops Step 5-F", "\nAfter the last task -> Step 5-F.", "\nAfter the last task.", "inline Step 5 must go to Step 5-F"},
		{"5-D.9 drops Step 5-F settled", "Step 5-F settled (every check passes or is pre-existing), ", "", "5-D.9 must require Step 5-F"},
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
