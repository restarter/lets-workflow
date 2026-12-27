package initcmd

import (
	"strings"
	"testing"
)

// levelsNeedles pin the gate-levels audit fixes (lets-x2z9a, owner 2026-12-03):
// each is a sentence whose loss changes what asks at a level.
var levelsNeedles = []struct{ key, section, name, needle string }{
	{"core", "\n## Gates\n", "the store push asks outside /lets:done only", "| `close` | tracker `close` or the store push outside a typed `/lets:done` | yes | yes | yes |"},
	{"core", "## AUTO MODE", "an unattended fork acts on the recommendation", "**Soft stop:** an untagged fork, a clear recommendation -> act on it, say so (`strict` or costly to undo: ask)."},
	{"core", "\n## Gates\n", "a command's choice card keeps its row in AUTO MODE", "| `choice` | a command's fork; `minimal` runs its recommendation | yes | yes | no |"},
	{"core", "\n## Gates\n", "a choice asks once after the reversible work", "A gate or a choice stops only its own action: do the reversible work first, then ask once."},
	{"core", "### Response Footer", "the done footer follows done's variant", "| `/lets:done` ran | its Step 9 |"},

	{"execute", "## Step 1: Active Task Detection", "a trunk-mode run goes on at minimal", "an active task on this branch is the owner's trunk-mode pick -> **Continue here**"},
	{"execute", "## Step 4.5", "a typed gate holds on a resumed run", "On a resumed delegated run a typed `--gate` replaces the record's `gate_policy`"},
	{"execute", "## Step 4: Plan Validation", "a reverted chunk is not taken for done", "compare the chunk's tasks with the code at HEAD, never with a commit message - a reverted chunk is not there."},
	{"execute", "## Step 4: Plan Validation", "a check task is not marked unrun", "a task that names no file is never marked here, it runs."},
	{"execute", "- **It stops here** (`per-commit`;", "a session that dies at the card leaves the line", "first add the line `Stopped for review` under the chunk's first task in the plan file"},
	{"execute", "**Progress tracking:**", "a Stop outlives a changed gate", "a chunk marked `Stopped for review` shows its card whatever the gate policy now is"},
	{"execute", "## Step 4.5", "a resume without --gate keeps the owner's stops", "without one the record's `gate_policy` stays"},
	{"execute", "**Progress tracking:**", "a stopped chunk is never taken for done", "`[DONE]` means committed: append it to the `### Task N:` heading of each task of a chunk in the plan file right after the chunk's commit, never before"},
	{"execute", "**Progress tracking:**", "a stopped chunk's diff never rides in the next commit", "Uncommitted changes in files that chunks without `[DONE]` name are the unfinished or stopped work of the first such chunk: finish it, then its checks and its stop above, before any other task"},
	{"execute", "**Under `--auto` (inline runs only", "an unnamed new file halts an --auto run", "nobody can answer unattended, so that commit is a halt: write the `blocked` marker, fire the execute-blocked notify (body = the new paths) and stop, uncommitted."},
	{"execute", "## --auto mode", "an --auto run never waits at a card", "always runs `at-end`, and halts where `--solo` would ask"},
	{"execute", "## Step 4.5", "the owner's stopped diff is not handed to implementers", "else a chunk without `[DONE]` that has a `Stopped for review` line -> this session, said in one line"},
	{"execute", "### 5-D.1 Preconditions", "a stopped diff is not committed as a leftover", "the question names that chunk, and **Run inline instead** is first and recommended"},
	{"execute", "Run every task in plan order, to the end.", "an owner's staged file never replaces the chunk", "Before a commit stage exactly the chunk's files, by name; another path already staged -> Ask: input first"},
	{"execute", "- **It stops here** (`per-commit`;", "the stop shows its card", "then 5-D.5's `complete` Review card, \"This session\" in place of `{agent}`"},
	{"execute", "- **It stops here** (`per-commit`;", "a corrected chunk is checked again", "edit, run the chunk's checks again, show the card again"},
	{"execute", "**Tell the owner the run stopped.**", "an --auto halt is never silent", "Under `--auto` it is never skipped."},
	{"execute", "### 5-D.5 Review", "foreign commits are not adopted", "ask in words whether they are the owner's: yes -> add them to `known_commits` and go on; no -> stop"},
	{"execute", "### 5-D.5 Review", "a landing waits for the main implementer", "1. The main implementer is free -> land every temporary commit in `to_land`, in report order (**Isolated group** below). Never at another moment."},
	{"execute", "### 5-D.5 Review", "a corrected stopped chunk gets its commit", "the AMENDMENT says to finish the chunk and commit it with the brief's COMMIT MESSAGE"},
	{"execute", "### 5-D.5 Review", "a revert needs the owner's yes", "new commits, only on the owner's yes, never a reset"},
	{"execute", "### 5-D.7 Recovery", "a replacement never lands a rejected commit", "Under policy `lead` nothing lands before its Accept"},
	{"execute", "### 5-D.7 Recovery", "an isolated replacement can start", "an isolated replacement's brief gets fresh `BASE:`"},
	{"execute", "### 5-D.7 Recovery", "a diff is kept when no replacement can start", "any answer but `member` or `spawn` -> stop with its remedy and keep the diff"},
	{"execute", "## Step 6: Record Completion", "a revert in words needs the owner's word", "a new commit, on the owner's word"},
	{"execute", "## Step 6: Record Completion", "a gone implementer does not change the writer", "then Step 4.6 and on: a new run with its own Start, still by implementers"},
	{"done", "### Team worktree: promote to Standing knowledge", "team knowledge is proposed, never written", "the strongest (at most 3) are proposed, never written - one line each, `Proposed for .lets/teams/{callsign}.md ## 9:"},
	{"review", "### For PR Mode (github or bitbucket):", "a review comment consults the PR gates", "Ask: gate own-pr-reply / Ask: gate outward - the comment is a public post in the owner's name, published at once. On the task's own PR (its head is this task's branch) it is `own-pr-reply`: it asks at `strict` / `standard`; at `minimal` no question - post it and name it in one line. On any other PR it is `outward` and asks at every level."},
	{"review", "### For PR Mode (github or bitbucket):", "the posting answer is the one approval", "That one answer is the approval - no second question."},
	{"review", "### For PR Mode (github or bitbucket):", "a moved head asks again and never approves", "compare it with the reviewed sha (by prefix: Bitbucket may give a short hash). When it moved, say so with both short shas, ask the posting question again and post nothing on this answer; after a moved head no approve is ever posted"},
	{"review", "### For PR Mode (github or bitbucket):", "inline lines are checked against the fetched diff", "Check against the PR diff fetched in Step 2"},
	{"review", "### For PR Mode (github or bitbucket):", "a pure-deletion hunk gives no inline line", "a `+c,0` hunk covers nothing"},
	{"review", "### For PR Mode (github or bitbucket):", "the re-answer after a moved head is not compared again", "is the approval for the rest and posts without a second compare"},
	{"review", "## Step 8.5: JSON Output", "--json stops before the posting step", "Then STOP - skip Step 9 (Output) and Step 10 (Link to task)."},
	{"team", "### Step M6: Roster question (`members`)", "minimal answers the recommended roster", "3. Ask. A `choice`: at `minimal` the `(Recommended)` option below is the answer"},
}

func levelsProblems(f map[string]string) []string {
	var p []string
	for _, n := range levelsNeedles {
		if !strings.Contains(sectionSpan(f[n.key], n.section), n.needle) {
			p = append(p, n.key+" "+n.section+": "+n.name)
		}
	}
	return p
}

func TestGateLevels(t *testing.T) {
	f := map[string]string{
		"core":    readPlugin(t, "rules/lets-rules.md"),
		"execute": readPlugin(t, "commands/execute.md"),
		"done":    readPlugin(t, "commands/done.md"),
		"review":  readPlugin(t, "commands/review.md"),
		"team":    readPlugin(t, "commands/team.md"),
	}
	for _, problem := range levelsProblems(f) {
		t.Error(problem)
	}
	for _, n := range levelsNeedles {
		g := map[string]string{}
		for k, v := range f {
			g[k] = v
		}
		g[n.key] = strings.Replace(f[n.key], n.needle, "", 1)
		if len(levelsProblems(g)) == 0 {
			t.Errorf("mutant %q passed the check", n.name)
		}
	}
	semantic := []struct{ name, key, old, new string }{
		{"another PR posts without asking", "review", "On any other PR it is `outward` and asks at every level.", "On any other PR post without asking."},
		{"an --auto halt commits anyway", "execute", "and stop, uncommitted.", "and commit anyway."},
		{"the owner's own edits pick the writer", "execute", "that has a `Stopped for review` line -> this session", "that has uncommitted changes or a `Stopped for review` line -> this session"},
		{"the soft stop lifts command cards", "core", "an untagged fork, a clear recommendation", "any fork, a clear recommendation"},
	}
	for _, m := range semantic {
		if !strings.Contains(f[m.key], m.old) {
			t.Fatalf("mutant %q: anchor %q is gone from %s", m.name, m.old, m.key)
		}
		g := map[string]string{}
		for k, v := range f {
			g[k] = v
		}
		g[m.key] = strings.Replace(f[m.key], m.old, m.new, 1)
		if len(levelsProblems(g)) == 0 {
			t.Errorf("mutant %q passed the check", m.name)
		}
	}
}
