package initcmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fixContractProblems returns every way the plugin files break the --fix
// contract (lets-lo8ft); an empty result means none. It reads only its
// argument, so TestApplyFixes can feed it in-memory mutants.
func fixContractProblems(f map[string]string) []string {
	var p []string
	add := func(s string) { p = append(p, s) }

	skill := f["skill"]
	if !strings.Contains(skill, "user-invocable: false") {
		add("apply-fixes must be internal (user-invocable: false)")
	}
	if !strings.Contains(sectionSpan(skill, "## Authorization"), "NEVER commit") {
		add("apply-fixes ## Authorization must forbid a commit")
	}
	// lets-x2z9a Task 8: the team edit path. /lets:check --fix and /lets:handoff
	// --fix route the edit to the team implementer as review-round does, and a
	// member may run on a tree dirty only outside the Scope: each pre-existing
	// change is recorded before the send and must be unchanged at ACCEPT.
	step2 := sectionSpan(skill, "## Step 2: Apply")
	for _, c := range applyFixesDirtCases {
		if !strings.Contains(step2, c.needle) {
			add("apply-fixes apply=member: " + c.name)
		}
	}
	if in := sectionSpan(skill, "## Input"); !strings.Contains(in, "[solo]") || strings.Contains(in, "[apply=member ") {
		add("apply-fixes ## Input: callers no longer pass a route - the skill takes [solo] and routes itself (## Who edits)")
	}
	// lets-wtwgh (audit 5-F12): the --fix route is owned once, in apply-fixes ## Who edits.
	who := sectionSpan(skill, "## Who edits")
	if !strings.Contains(who, `Skill(skill: "lets:member-run", args: "op=route command=<source> roles=implementer fallback=inline")`) || !strings.Contains(who, "apply=member "+applyRouteArg) {
		add("apply-fixes ## Who edits must route the implementer and name the route result (apply=member " + applyRouteArg + ")")
	}
	for _, stop := range fixCallerStops {
		if !strings.Contains(who, stop) {
			add("apply-fixes ## Who edits must contain: " + stop)
		}
	}
	if !strings.Contains(who, fixPlanSkip) {
		add("apply-fixes ## Who edits must skip the route only for a plan under the project's .lets/")
	}
	if w, g := strings.Index(skill, "## Who edits\n"), strings.Index(skill, "## Gate 1: verified"); w < 0 || w > g {
		add("apply-fixes: ## Who edits must sit before Gate 1")
	}
	for _, key := range []string{"check", "handoff", "review", "review-round"} {
		if !strings.Contains(f[key], "`apply-fixes` `## Who edits`") {
			add(key + ".md --fix must point at apply-fixes ## Who edits")
		}
		if strings.Contains(f[key], "roles=implementer") || strings.Contains(f[key], "apply=member team=") {
			add(key + ".md: no caller routes the implementer or passes a route for --fix")
		}
	}
	for _, c := range []struct{ key, call string }{
		{"check", "path=<path> [solo]\")`"},
		{"review", "source=review mode=plan path=<plan path> [solo]\")`"},
		{"review", "source=review mode=<local|staged|last-commit|branch|pr|file> base=<BASE> path=<path> [solo]\")`"},
	} {
		if !strings.Contains(f[c.key], c.call) {
			add(c.key + ".md --fix must pass solo to its apply-fixes call: " + c.call)
		}
	}
	for _, c := range applyFixesTeamCases {
		if !strings.Contains(step2, c.needle) {
			add("apply-fixes apply=member under TEAM on: " + c.name)
		}
	}
	if strings.Contains(step2, "-> inline, announced") || strings.Count(step2, "args: \"op=next ")+strings.Count(step2, "args: \"op=spawn ") != 2 {
		add("apply-fixes apply=member: exactly one initial dispatch (op=next for a member route, op=spawn for a spawn route) and no inline fallback")
	}
	// lets-o2ahi: review-round's final pass is authorized by the typed --fix or a
	// live review-loop grant; the list is shown either way.
	auth := sectionSpan(skill, "## Authorization")
	for _, path := range []struct{ name, needle string }{
		{"the typed --fix or a live review-loop grant", "for `/lets:review-round` it is the typed `--fix`, or a live review-loop grant (review-round `## Review-loop grant`) on a round of the task's own PR; the final-pass list is shown either way"},
	} {
		if !strings.Contains(auth, path.needle) {
			add("apply-fixes ## Authorization: the review-round path '" + path.name + "' is missing")
		}
	}
	if !strings.Contains(sectionSpan(skill, "## Input"), "as review-round displayed it") {
		add("apply-fixes Files scope: review-round's list must be the one it displayed")
	}
	if !strings.Contains(sectionSpan(skill, "## Gate 1: verified"), "`UNCLEAR`") {
		add("apply-fixes must keep Gate 1 with the UNCLEAR stop")
	}
	gate2 := sectionSpan(skill, "## Gate 2: nothing to decide")
	for _, need := range []string{"never on a question mark or a keyword", "**In scope**", "**No open question**"} {
		if !strings.Contains(gate2, need) {
			add("apply-fixes Gate 2 must contain " + need)
		}
	}
	if !strings.Contains(sectionSpan(skill, "## Step 1: Decide - before any edit"), "apply NOTHING") {
		add("apply-fixes Step 1 must apply nothing when any finding needs a decision")
	}
	if !strings.Contains(skill, "NEVER text copied from a report") {
		add("apply-fixes must require the Remedy in this session's own words")
	}
	if !strings.Contains(sectionSpan(skill, "## Input"), "**Open items**") {
		add("apply-fixes must turn every open item of the source into a row that stops the run")
	}
	if !strings.Contains(sectionSpan(skill, "## Input"), "`recurring cause`") {
		add("apply-fixes ## Input must make a recurring-cause row an Open item - the owner picks restructure or patch before any edit")
	}
	if !strings.Contains(sectionSpan(skill, "## Input"), "short of `REFUTED`") {
		add("apply-fixes ## Input: a refuted recurring-cause row must stay skipped (Gate 1)")
	}
	if !strings.Contains(skill, "No file is written for it.") || strings.Contains(skill, ".lets/cache/fix-scope-") {
		add("apply-fixes PR scope must come from the reviewed diff in the conversation, never a scratch file")
	}
	if !strings.Contains(f["handoff"], "--fix skipped - HEAD moved while the agent worked") {
		add("handoff.md must skip --fix when HEAD moved while the agent worked")
	}
	if !strings.Contains(sectionSpan(skill, "## Step 2: Apply"), "Never revert") {
		add("apply-fixes Step 2 must never revert an applied edit")
	}

	// lets-wc4oy: the fix design by cause, owned once here.
	if !strings.Contains(f["rules"], "fix per cause at the owning boundary, designed before the first edit") {
		add("lets-rules.md must carry the core rule: review feedback is fixed per cause, designed before the first edit")
	}
	if !strings.Contains(f["check"], "no architect offer") {
		add("check.md must say its --fix design stays inline with no architect offer")
	}
	if g1, d, g2 := strings.Index(skill, "## Gate 1: verified"), strings.Index(skill, "## Design: by cause"), strings.Index(skill, "## Gate 2: nothing to decide"); g1 < 0 || g1 >= d || d >= g2 {
		add("apply-fixes: ## Design: by cause must sit between Gate 1 and Gate 2")
	}
	design := sectionSpan(skill, "## Design: by cause")
	for _, need := range applyFixesDesignNeedles {
		if !strings.Contains(design, need) {
			add("apply-fixes ## Design: by cause must contain: " + need)
		}
	}
	for _, c := range applyFixesDesignOutside {
		if !strings.Contains(sectionSpan(skill, c.section), c.needle) {
			add("apply-fixes " + c.section + " must contain: " + c.needle)
		}
	}

	// lets-o2ahi: /lets:review-round's final pass runs through this skill, behind its own --fix flag
	rr := f["review-round"]
	if n := strings.Count(rr, `Skill(skill: "lets:apply-fixes", args: "source=review-round mode=files`); n != 1 {
		add(fmt.Sprintf("review-round.md must run its final pass through apply-fixes exactly once (source=review-round mode=files), found %d", n))
	}
	if !strings.Contains(rr, "[--fix]") {
		add("review-round.md must offer a --fix flag - the typed flag authorizes its final pass")
	}
	if strings.Contains(rr, `header: "Final pass"`) {
		add("review-round.md must not ask a final-pass card - the typed --fix is the authorization")
	}
	if !strings.Contains(sectionSpan(skill, "## Input"), "`source=review-round`") {
		add("apply-fixes ## Input must map review-round's triage onto the verdicts (`source=review-round`)")
	}
	if !strings.Contains(sectionSpan(skill, "## Step 2: Apply"), "**`apply=member`**") {
		add("apply-fixes Step 2 must hold the apply=member branch")
	}

	for key, calls := range map[string]int{"check": 1, "review": 2, "handoff": 1} {
		body := f[key]
		hint := ""
		if i := strings.Index(body, "argument-hint:"); i >= 0 {
			hint = body[i:]
			if j := strings.Index(hint, "\n"); j >= 0 {
				hint = hint[:j]
			}
		}
		if !strings.Contains(hint, "[--fix]") {
			add(key + ".md: argument-hint must offer [--fix]")
		}
		if n := strings.Count(body, `Skill(skill: "lets:apply-fixes"`); n != calls {
			add(fmt.Sprintf("%s.md must call apply-fixes exactly %d time(s), found %d", key, calls, n))
		}
	}
	for _, key := range []string{"check", "review"} {
		if !strings.Contains(f[key], "--fix edits files - --json has no side effects") {
			add(key + ".md must refuse --fix with --json")
		}
	}
	for _, need := range []string{"`--fix` applies the fixes of a report that comes back", "`--fix` applies a review's findings - an execution brief has none"} {
		if !strings.Contains(f["handoff"], need) {
			add("handoff.md must refuse: " + need)
		}
	}
	if !strings.Contains(f["check"], "## Step 3.5: Verify Findings (--fix only)") {
		add("check.md must verify inline before --fix applies (Step 3.5)")
	}
	if !strings.Contains(f["review"], "the top-K cap does not apply") {
		add("review.md must lift the verify cap under --fix")
	}
	if !strings.Contains(f["rules"], "`--fix` (the reviewed files, never a commit)") {
		add("lets-rules.md must list --fix among the commands with their own code gate")
	}
	for _, need := range []string{"const verification = {", "refuted_findings: refutedFindings", "judged[i] || { f: toVerify[i], votes: [] }"} {
		if !strings.Contains(f["workflow"], need) {
			add("review.workflow.js must return the per-finding verify outcome for --workflow --fix: " + need)
		}
	}
	return p
}

// applyFixesDesignNeedles are the clauses of the one fix design (lets-wc4oy).
var applyFixesDesignNeedles = []string{
	"The ONE definition of how review feedback is designed into fixes",
	"remove the cause, or only make this instance pass",
	"never a local patch in its place",
	"A patch the owner explicitly chose",
	"**Row contract** - one row per owning fix",
	"`#` keeps every member number",
	"A consistency-sweep hit that depends on a fix joins its row",
	"two causes whose fixes touch the same lines become one ordered edit",
	"`CONFIRMED` only when every member is",
	"Nothing is re-designed or re-decided here",
	"`source=check` never offers",
	"Ask: choice",
	"(Gate 2 condition 1, 2 or 4)",
	"remedies still your own words",
	"Collect exactly what was dispatched",
	"a `REFUTED` member is dropped and listed with the skipped rows",
	"or a change of approach -> that row needs a decision",
	"a hit no fix explains is a new cause, not a row",
	"op=collect dir={REPORT_DIR} names=<the one-shot name>",
	"`/lets:review-round` Step 3 sends this same prompt",
	"with `apply=member` (`## Who edits` answered `TEAM on`)",
	"op=route command=<source> roles=architect fallback=one-shot",
	"Without it (`TEAM off`, `--solo`): the one-shot below",
}

// applyFixesDesignOutside are the design's hooks in the other sections.
var applyFixesDesignOutside = []struct{ section, needle string }{
	{"## Step 1: Decide - before any edit", "Run Gate 1, then `## Design: by cause`, then Gate 2"},
	{"## Step 3: Report", "`Cause | Owning fix | Findings`"},
	{"## Step 3: Report", "one line per finding"},
	{"## Step 2: Apply", "`op=add dir=<REPORT_DIR>` when the Design opened one"},
	{"## Input", "`{task-id}` below is the task the caller resolved"},
}

// applyRouteArg is the apply=member route result every --fix caller passes (lets-huhsd).
const applyRouteArg = "team=<c> route=<member <name> <agentId> | spawn <name> [respawn]>"

// fixPlanSkip is apply-fixes' plan exemption: only a plan under the project's .lets/ skips the route.
const fixPlanSkip = "`mode=plan` with a `path` under the project's `.lets/` -> no route: the plan is the lead's `.lets/` artefact; any other plan path goes through the route like a code target"

// fixCallerStops are the --fix route's stops under TEAM on - never a silent lead edit (apply-fixes ## Who edits).
var fixCallerStops = []string{
	"| `busy` | stop: `implementer busy - wait for its report, or the owner's word to edit inline`",
	"| `dismissed` | stop: `implementer dismissed - /lets:team spawn implementer, or the owner's word to edit inline`",
	"| `inline not-in-roster` (an older lead-only roster) | stop: `no implementer row in the team file's ## 3 - add it, or the owner's word to edit inline`",
	"the lead edits, announced in one line `fix: inline - <reason>`",
	"a caller never routes or spawns for `--fix` itself",
	"A stop here comes before any gate and edits nothing.",
	// rule 1 and the two edit outcomes, whole lines: the loose needles above match text elsewhere in the section.
	"1. `solo` passed (the caller's `--solo`), or the owner's explicit word in this session to edit inline -> no route; the lead edits, announced in one line `fix: inline - <reason>` (`fix: inline - the owner's word` for the latter).",
	"| `TEAM off` | the lead edits, announced in one line `fix: inline - <reason>` |",
	"| `member` or `spawn` | `apply=member` (below) |",
}

// applyFixesTeamCases are apply=member's TEAM on branches: one initial dispatch by route,
// and a stop - nothing edited - wherever today's run fell back to inline.
var applyFixesTeamCases = []struct{ name, needle string }{
	{"every branch that cannot send stops, nothing edited", "every branch below that cannot hand the rows to the member STOPS with its reason and remedy - nothing is edited, never a silent inline run"},
	{"inline only on the owner's word", "Inline under `TEAM on` only on the owner's explicit word in this session"},
	{"a dirty Scope path stops", "no brief goes out and the run stops, nothing is edited"},
	{"a member route sends op=next", "`member <name> <agentId>` -> `Skill(skill: \"lets:member-run\", args: \"op=next scope=<team> name=<name> id=<agentId> "},
	{"a spawn route sends op=spawn", "`spawn <name>` -> `Skill(skill: \"lets:member-run\", args: \"op=spawn scope=<team> name=<name> role=lets:implementer "},
	{"a spawn brief opens with CONTEXT:", "for a `spawn` route its first line is the `CONTEXT:` line of `protocol/agents.md` `## Team mode` item 4"},
	{"a respawn is announced", "a `respawn` route is announced `respawned implementer - the previous one is gone`"},
	{"member_busy edits nothing", "`member_busy` on the send -> stop, nothing is edited"},
	{"agent_gone edits nothing", "`agent_gone` on the send -> record `Member: <name> = gone (lead <session6>)` (as member-run asks) and stop, nothing is edited"},
	{"a failed report stops, no inline retry", "a `deviation-stopped` report after the send -> stop with the reason and the report path, the changes kept - nothing is reverted, never an inline retry"},
}

// applyFixesDirtCases are the three tree states before an apply=member send.
var applyFixesDirtCases = []struct{ name, needle string }{
	{"pre-existing changes are recorded before the send", "record each pre-existing change - path and content hash"},
	{"a dirty Scope file blocks the send", "A pre-existing change to a Scope path blocks the send - the member would stop on it: no brief goes out"},
	{"unrelated pre-existing dirt is kept and listed", "Changes only outside the Scope are kept as they are: the brief lists them under `PRE-EXISTING:`"},
	{"unrelated dirt kept unchanged is accepted", "every recorded pre-existing change unchanged (same path, same content hash, same staged state); beyond them nothing newly staged and only Scope paths changed"},
	{"unrelated dirt modified by the member stops the run", "a recorded pre-existing change that moved, a newly staged path or a path outside the Scope list stops the run - name it, nothing is reverted"},
}

// TestApplyFixes pins the --fix contract on the real plugin files, then proves
// each guard can fail: every mutant breaks one invariant in memory.
func TestApplyFixes(t *testing.T) {
	read := func(parts ...string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(append([]string{pluginDir(t)}, parts...)...))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	files := map[string]string{
		"skill":        read("skills", "apply-fixes", "SKILL.md"),
		"check":        read("commands", "check.md"),
		"review":       read("commands", "review.md"),
		"handoff":      read("commands", "handoff.md"),
		"rules":        read("rules", "lets-rules.md"),
		"workflow":     read("skills", "review-workflow", "review.workflow.js"),
		"review-round": read("commands", "review-round.md"),
	}
	for _, problem := range fixContractProblems(files) {
		t.Error(problem)
	}

	mutants := []struct{ name, key, old, repl, want string }{
		{"skill becomes user-facing", "skill", "user-invocable: false", "user-invocable: true", "internal"},
		{"skill may commit", "skill", "NEVER commit", "may commit", "forbid a commit"},
		{"review loses the plan fix", "review", `Skill(skill: "lets:apply-fixes", args: "source=review mode=plan`, `Skill(skill: "lets:other", args: "source=review mode=plan`, "exactly 2"},
		{"check applies with --json", "check", "--fix edits files - --json has no side effects", "x", "refuse --fix with --json"},
		{"handoff fixes an execution", "handoff", "an execution brief has none", "x", "must refuse"},
		{"rules drop the gate", "rules", "`--fix` (the reviewed files, never a commit)", "`--fix` (the reviewed files)", "own code gate"},
		{"workflow returns counts only", "workflow", "refuted_findings: refutedFindings", "", "per-finding verify outcome"},
		{"open items stop nothing", "skill", "**Open items**", "Open items", "open item"},
		{"handoff ignores a moved HEAD", "handoff", "--fix skipped - HEAD moved while the agent worked", "x", "HEAD moved"},
		{"review-round edits outside apply-fixes", "review-round", `Skill(skill: "lets:apply-fixes", args: "source=review-round mode=files`, `Skill(skill: "lets:other", args: "source=review-round mode=files`, "exactly once"},
		{"review-round loses --fix", "review-round", "[--fix] ", "", "must offer a --fix flag"},
		{"review-round grows its card back", "review-round", "## Step 6: Final edit pass - ONE batch, at the very end\n", "## Step 6: Final edit pass - ONE batch, at the very end\nheader: \"Final pass\"\n", "must not ask a final-pass card"},
		{"skill loses the review-round verdicts", "skill", "`source=review-round`", "`source=other`", "source=review-round"},
		{"recurring cause stops nothing", "skill", "`recurring cause`", "recurring cause", "recurring-cause row an Open item"},
		{"recurring cause un-skips a refuted row", "skill", "short of `REFUTED`", "short of nothing", "a refuted recurring-cause row must stay skipped"},
		{"skill loses apply=member", "skill", "**`apply=member`**", "apply=member", "apply=member branch"},
		{"Apply mandatory on every path", "skill", "for `/lets:review-round` it is the typed `--fix`, or a live review-loop grant (review-round `## Review-loop grant`) on a round of the task's own PR; the final-pass list is shown either way", "for `/lets:review-round` it is the owner's Apply", "the typed --fix or a live review-loop grant"},
		{"minimal returns as a no-flag trigger", "skill", "it is the typed `--fix`, or a live review-loop grant", "it is the typed `--fix`, or at `minimal` with no flag, or a live review-loop grant", "the typed --fix or a live review-loop grant"},
		{"a dirty Scope file is sent anyway", "skill", "A pre-existing change to a Scope path blocks the send - the member would stop on it: no brief goes out", "A pre-existing change to a Scope path is sent along", "a dirty Scope file blocks the send"},
		{"unrelated dirt is reverted", "skill", "Changes only outside the Scope are kept as they are", "Changes only outside the Scope are reverted", "unrelated pre-existing dirt is kept"},
		{"ACCEPT ignores the recorded changes", "skill", "every recorded pre-existing change unchanged (same path, same content hash, same staged state); ", "", "unrelated dirt kept unchanged is accepted"},
		{"a moved pre-existing change passes", "skill", "a recorded pre-existing change that moved, a newly staged path", "a newly staged path", "unrelated dirt modified by the member stops the run"},
		{"busy row edits instead of stopping", "skill", "| `busy` | stop: ", "| `busy` | the lead edits: ", "apply-fixes ## Who edits must contain"},
		{"dismissed row edits instead of stopping", "skill", "| `dismissed` | stop: ", "| `dismissed` | the lead edits: ", "apply-fixes ## Who edits must contain"},
		{"not-in-roster row edits instead of stopping", "skill", "(an older lead-only roster) | stop: ", "(an older lead-only roster) | the lead edits: ", "apply-fixes ## Who edits must contain"},
		{"solo rule asks instead", "skill", "to edit inline -> no route", "to edit inline -> ask", "apply-fixes ## Who edits must contain: 1. `solo` passed"},
		{"TEAM off row stops", "skill", "| `TEAM off` | the lead edits", "| `TEAM off` | stop:", "apply-fixes ## Who edits must contain: | `TEAM off` |"},
		{"member or spawn row edits inline", "skill", "| `apply=member` (below) |", "| the lead edits |", "apply-fixes ## Who edits must contain: | `member` or `spawn` |"},
		{"review code-mode call drops solo", "review", "path=<path> [solo]\")`", "path=<path>\")`", "review.md --fix must pass solo to its apply-fixes call: source=review mode=<local"},
		{"Input takes a route again", "skill", "[solo]", "[apply=member x]", "callers no longer pass a route"},
		{"plan skip for any path", "skill", fixPlanSkip, "`mode=plan` -> no route", "skip the route only for a plan under the project's .lets/"},
		{"check drops solo", "check", "path=<path> [solo]\")`", "path=<path>\")`", "check.md --fix must pass solo"},
		{"review plan call drops solo", "review", "source=review mode=plan path=<plan path> [solo]\")`", "source=review mode=plan path=<plan path>\")`", "review.md --fix must pass solo"},
		{"review loses the Who edits pointer", "review", "`apply-fixes` `## Who edits`", "apply-fixes", "review.md --fix must point at apply-fixes ## Who edits"},
		{"handoff loses the Who edits pointer", "handoff", "`apply-fixes` `## Who edits`", "apply-fixes", "handoff.md --fix must point at apply-fixes ## Who edits"},
		{"review-round loses the Who edits pointer", "review-round", "`apply-fixes` `## Who edits`", "apply-fixes", "review-round.md --fix must point at apply-fixes ## Who edits"},
		{"member_busy falls back inline", "skill", "`member_busy` on the send -> stop, nothing is edited", "`member_busy` on the send -> inline, announced", "member_busy edits nothing"},
		{"a spawn route is sent as op=next", "skill", "`spawn <name>` -> `Skill(skill: \"lets:member-run\", args: \"op=spawn ", "`spawn <name>` -> `Skill(skill: \"lets:member-run\", args: \"op=next ", "a spawn route sends op=spawn"},
		{"spawn brief without CONTEXT:", "skill", "its first line is the `CONTEXT:` line", "its first line is the task line", "CONTEXT:"},
		{"a failed report retried inline", "skill", "nothing is reverted, never an inline retry", "then inline", "no inline retry"},
		{"rules drop the per-cause line", "rules", "fix per cause at the owning boundary, designed before the first edit", "x", "core rule"},
		{"check offers the architect too", "check", "no architect offer", "an architect offer", "no architect offer"},
		{"architect routed without apply=member", "skill", "with `apply=member` (`## Who edits` answered `TEAM on`)", "In a team worktree", "with `apply=member` (`## Who edits` answered `TEAM on`)"},
		{"architect route call dropped", "skill", "op=route command=<source> roles=architect fallback=one-shot", "x", "op=route command=<source> roles=architect fallback=one-shot"},
		{"Step 2 forgets the opened report dir", "skill", "`op=add dir=<REPORT_DIR>` when the Design opened one", "x", "`op=add dir=<REPORT_DIR>` when the Design opened one"},
		{"design loses the crutch test", "skill", "remove the cause, or only make this instance pass", "x", "remove the cause, or only make this instance pass"},
		{"design allows a local patch", "skill", "never a local patch in its place", "x", "never a local patch in its place"},
		{"a row is confirmed on any member", "skill", "`CONFIRMED` only when every member is", "`CONFIRMED` when any member is", "`CONFIRMED` only when every member is"},
		{"rows lose member numbers", "skill", "`#` keeps every member number", "x", "`#` keeps every member number"},
		{"review-round is re-designed here", "skill", "Nothing is re-designed or re-decided here", "x", "Nothing is re-designed or re-decided here"},
		{"check offers the architect", "skill", "`source=check` never offers", "x", "`source=check` never offers"},
		{"offer loses its ask tag", "skill", "Ask: choice", "x", "Ask: choice"},
		{"design adds a new stop", "skill", "(Gate 2 condition 1, 2 or 4)", "(a new stop)", "(Gate 2 condition 1, 2 or 4)"},
		{"remedies copied from the architect", "skill", "remedies still your own words", "x", "remedies still your own words"},
		{"architect collect is fixed again", "skill", "op=collect dir={REPORT_DIR} names=<the one-shot name>", "op=collect dir={REPORT_DIR} names=architect-fix", "op=collect dir={REPORT_DIR} names=<the one-shot name>"},
		{"a refuted member is kept", "skill", "a `REFUTED` member is dropped and listed with the skipped rows", "a `REFUTED` member is kept in the row", "a `REFUTED` member is dropped and listed with the skipped rows"},
		{"a change of approach is applied", "skill", "or a change of approach -> that row needs a decision", "or a change of approach is applied", "or a change of approach -> that row needs a decision"},
		{"a sweep hit becomes its own row again", "skill", "a hit no fix explains is a new cause, not a row", "a hit no fix explains is a row of its own", "a hit no fix explains is a new cause, not a row"},
		{"design loses its owner line", "skill", "The ONE definition of how review feedback is designed into fixes", "x", "The ONE definition of how review feedback is designed into fixes"},
		{"row contract lost", "skill", "**Row contract** - one row per owning fix", "x", "**Row contract** - one row per owning fix"},
		{"sweep hits stop joining", "skill", "A consistency-sweep hit that depends on a fix joins its row", "x", "A consistency-sweep hit that depends on a fix joins its row"},
		{"same-line causes stay two edits", "skill", "two causes whose fixes touch the same lines become one ordered edit", "x", "two causes whose fixes touch the same lines become one ordered edit"},
		{"owner's patch is re-tested", "skill", "A patch the owner explicitly chose", "x", "A patch the owner explicitly chose"},
		{"architect brief diverges", "skill", "`/lets:review-round` Step 3 sends this same prompt", "x", "`/lets:review-round` Step 3 sends this same prompt"},
		{"Step 1 runs both gates only", "skill", "Run Gate 1, then `## Design: by cause`, then Gate 2", "Run both gates", "Run Gate 1, then `## Design: by cause`, then Gate 2"},
		{"report merges findings", "skill", "one line per finding", "x", "one line per finding"},
		{"task-id has no source", "skill", "`{task-id}` below is the task the caller resolved", "x", "`{task-id}` below is the task the caller resolved"},
		{"Files scope ignores the display", "skill", "as review-round displayed it", "as the owner approved it", "Files scope"},
	}
	// lets-huhsd: every TEAM on branch of apply=member, every caller stop, every caller's
	// route call and route result - each dropped (everywhere in its file) must be caught.
	type drop struct{ name, key, old, repl, want string }
	var drops []drop
	for _, c := range applyFixesTeamCases {
		drops = append(drops, drop{"apply=member loses: " + c.name, "skill", c.needle, "", "apply-fixes apply=member under TEAM on: " + c.name})
	}
	for _, stop := range fixCallerStops {
		drops = append(drops, drop{"Who edits loses stop: " + stop, "skill", stop, "", "apply-fixes ## Who edits must contain: " + stop})
	}
	for _, key := range []string{"check", "review", "handoff", "review-round"} {
		drops = append(drops, drop{key + " routes the implementer again", key, "`apply-fixes` `## Who edits`", "`apply-fixes` `## Who edits` - `Skill(skill: \"lets:member-run\", args: \"op=route command=" + key + " roles=implementer fallback=inline\")`", key + ".md: no caller routes the implementer"})
	}
	drops = append(drops,
		drop{"apply=member falls back inline again", "skill", "`member_busy` on the send -> stop, nothing is edited", "`member_busy` on the send -> inline, announced", "no inline fallback"},
		drop{"report drops the Design table", "skill", "`Cause | Owning fix | Findings`", "x", "`Cause | Owning fix | Findings`"},
		drop{"apply=member sends twice", "skill", "Then read it with `op=receive`", "Then `Skill(skill: \"lets:member-run\", args: \"op=next scope=<team> name=<name>\")`. Then read it with `op=receive`", "exactly one initial dispatch"},
	)
	t.Run("Who edits moves after Gate 1", func(t *testing.T) {
		sk := files["skill"]
		a, b := strings.Index(sk, "## Who edits\n"), strings.Index(sk, "## Gate 1: verified\n")
		c := strings.Index(sk, "## Design: by cause\n")
		if a < 0 || b < a || c < b {
			t.Fatal("mutant cannot apply: section anchors not in order")
		}
		mutated := make(map[string]string, len(files))
		for k, v := range files {
			mutated[k] = v
		}
		mutated["skill"] = sk[:a] + sk[b:c] + sk[a:b] + sk[c:]
		for _, problem := range fixContractProblems(mutated) {
			if strings.Contains(problem, "must sit before Gate 1") {
				return
			}
		}
		t.Error("moving Who edits after Gate 1 produced no ordering problem")
	})
	t.Run("Design moves after Gate 2", func(t *testing.T) {
		sk := files["skill"]
		a, b := strings.Index(sk, "## Design: by cause\n"), strings.Index(sk, "## Gate 2: nothing to decide\n")
		c := strings.Index(sk, "## Step 1: Decide - before any edit")
		if a < 0 || b < a || c < b {
			t.Fatal("mutant cannot apply: section anchors not in order")
		}
		mutated := make(map[string]string, len(files))
		for k, v := range files {
			mutated[k] = v
		}
		mutated["skill"] = sk[:a] + sk[b:c] + sk[a:b] + sk[c:]
		for _, problem := range fixContractProblems(mutated) {
			if strings.Contains(problem, "between Gate 1 and Gate 2") {
				return
			}
		}
		t.Error("reordering Design after Gate 2 produced no ordering problem")
	})
	for _, m := range drops {
		t.Run(m.name, func(t *testing.T) {
			if !strings.Contains(files[m.key], m.old) {
				t.Fatalf("mutant cannot apply: %q is not in %s", m.old, m.key)
			}
			mutated := make(map[string]string, len(files))
			for k, v := range files {
				mutated[k] = v
			}
			mutated[m.key] = strings.ReplaceAll(files[m.key], m.old, m.repl)
			for _, problem := range fixContractProblems(mutated) {
				if strings.Contains(problem, m.want) {
					return
				}
			}
			t.Errorf("mutant %q produced no problem containing %q", m.name, m.want)
		})
	}
	for _, m := range mutants {
		t.Run(m.name, func(t *testing.T) {
			if !strings.Contains(files[m.key], m.old) {
				t.Fatalf("mutant cannot apply: %q is not in %s - update the mutant with the text it guards", m.old, m.key)
			}
			mutated := make(map[string]string, len(files))
			for k, v := range files {
				mutated[k] = v
			}
			mutated[m.key] = strings.Replace(files[m.key], m.old, m.repl, 1)
			for _, problem := range fixContractProblems(mutated) {
				if strings.Contains(problem, m.want) {
					return
				}
			}
			t.Errorf("mutant produced no problem containing %q - that guard cannot fail", m.want)
		})
	}
}
