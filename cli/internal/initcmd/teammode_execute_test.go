package initcmd

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// lets-mpjhc / lets-kwd6e: /lets:execute on the id model. The team check and the
// allowlist architect route through member-run op=route (fallback=run), the Step 4.6
// anchor check routes with spawn=no (nothing is spawned before Start), every analyst
// call carries its recorded id, liveness is a send to that id (never "not listed"),
// implementers keep the command's own record-based nudge - with a resume text for a
// stopped implementer - and never go through op=receive. teamModeExecuteProblems
// reads only its argument, so TestTeamModeExecute feeds it mutants.
//
// Re-verify with `-count=1`: Go's test cache does not track files reached via
// ../../../plugins/.

const (
	executeWhoRoute           = "op=route command=execute roles=explorer,skeptic fallback=run"
	executeAnchorRoute        = "op=route command=execute roles=explorer spawn=no fallback=inline"
	oldLivenessRule           = "`{agent}` not listed counts as gone"
	resumeText                = "You stopped before your report. Continue chunk {chunk} from where you stopped - do not redo finished work - then write REPORT_FILE {path}"
	oldSingleNudge            = "or, if you have not finished, write a report saying why"
	stopNeverNudged           = "the owner-ordered 5-D.6 stop - `phase: stopping`, or `blocked` with `reason: stopped` - is never nudged"
	busyNextPending           = "It returns `member_busy` (the implementer is still in a round) -> record the chunk back to `phase: pending`"
	anchorAgentsLoad          = "Read `${CLAUDE_PLUGIN_ROOT}/protocol/agents.md` (`## Team mode`) before this dispatch unless its text is in your current context."
	executeRiskLowRoute       = "per chunk check on a `Risk: high` or unmarked chunk - plus the roster domain roles whose area the chunk touches (**Domain** below) - and `roles=explorer` alone on a `Risk: low` chunk - a route never names a role the chunk does not run"
	executeTeamBusyStop       = "`ROUTE implementer run busy` under `TEAM on` -> stop before Start's first spawn: `implementer busy - wait for its report, or the owner's word to run run-scoped`"
	executeTeamDismissedStop  = "`ROUTE implementer run dismissed` (the owner stopped it) -> stop the same way: `implementer dismissed - /lets:team spawn implementer, or the owner's word to run run-scoped`"
	executeTeamGone           = "Every such send that returns `agent_gone` first appends `Member: <bare name> = gone (lead <session6>)` to the team file `## 7`"
	executeOwnerDomain        = "- **owner** -> Render review and the status gate below, the domain findings shown with the skeptic's (Correct folds them into the fix chunk);"
	executeReplMember         = "a `member <name> <agentId>` line (the owner's `/lets:team spawn implementer` after a Stop already spawned one) -> record it as the new generation (group `agent: <c>-<name>`, `agent_id`) and send the `g{generation}` brief below with `op=next scope=<c> name=<name> id=<agentId>`"
	executeDomainQueued       = "A chunk whose `check`, `skeptic` or `domain.<role>` is `queued` -> send that check now, as 5-D.5 **Who checks** does, in chunk order"
	executeDomainQueuedRecord = "`domain` holds `{<role>: confirmed | <findings> | GAP | queued}`"
	executeDomainReport       = "report path `.lets/cache/run-{TASK_ID}-{RUN}-{chunk}-<role>-n{round}.md`, read with `op=receive`"
	executeTeamAccept         = "- **team** -> every verdict clean (`check: clean`, `skeptic: confirmed` where it ran, every required `domain` verdict `confirmed`) - a pending domain verdict blocks automatic acceptance like a pending skeptic one ->"
	executeDomainCorrect      = "- a domain finding included -> Correct, with the lead writing the AMENDMENT, and the team check - domain roles included - runs again on the next report."
	executeDomainGap          = "A finding the team cannot settle inside the plan - a skeptic or domain finding included - and a domain `GAP` are a deviation: Render review and the `deviation-stopped` gate, now."
	anchorDismissed           = "before every `op=receive` re-read the team file's `## 7` and pass `dismissed` when it now holds a `Dismissed: <name> (lead <session6>)` line for that member"
)

// analystCall matches a member-run Skill call (op=next|correct|dismiss) addressed to a
// run analyst or a standing-team member - anything but the implementer {agent}.
var analystCall = regexp.MustCompile(`args: "op=(next|correct|dismiss) scope=(run-\{RUN\}|<callsign>) name=((?:explorer|skeptic|architect)-\{RUN\}|<name>)([^"]*)"`)

// receiveCallName matches every member-run op=receive call in execute.md, capturing the name.
var receiveCallName = regexp.MustCompile(`op=receive scope=[^ "]+ name=([^ "]+)`)

func teamModeExecuteProblems(exec string) []string {
	var p []string
	add := func(s string) { p = append(p, s) }

	// Who checks: route, never a ListAgents name test.
	who := between(exec, "**Who checks.**", "- **CHECK**")
	if !strings.Contains(who, executeWhoRoute) || !strings.Contains(who, "fallback=run") {
		add("execute.md Who checks must route through member-run " + executeWhoRoute)
	}
	if strings.Contains(exec, "`ListAgents` lists `<callsign>-") {
		add("execute.md must carry no ListAgents name test (`ListAgents` lists `<callsign>-...`) - a member is reached by its recorded id")
	}
	// member_busy: a team member line -> the run's own analyst; a run analyst -> queued.
	if !strings.Contains(who, "`member_busy` on a `member` line (something outside this run woke the team member - execute does not own that round) -> send the check to the run's own analyst instead (`fallback=run`)") {
		add("Who checks must send a busy team member's check to the run's own analyst (fallback=run)")
	}
	if !strings.Contains(who, "`member_busy` on a run analyst (pipelined runs and parallel groups can overlap two chunk checks) -> record `queued`") || !strings.Contains(who, "send it when that analyst's current round returns `RECEIVED` or `GAP`") {
		add("Who checks must queue a busy run analyst's check and send it on that analyst's RECEIVED / GAP")
	}

	// lets-huhsd: a `spawn` line (first need, or a gone member respawned) -> the caller spawns the
	// team member with this check's brief, records it, reads it with op=receive; CONTEXT: and the
	// respawned announcement - in Who checks and in the allowlist architect route.
	arch := ""
	for _, l := range strings.Split(exec, "\n") {
		if strings.Contains(l, "op=route command=execute roles=architect fallback=run") {
			arch = l
		}
	}
	// A Risk: low chunk runs no skeptic, so its route asks the explorer alone - a spawn line
	// never names a role the chunk does not run.
	if !strings.Contains(who, executeRiskLowRoute) {
		add("Who checks must route roles=explorer alone on a Risk: low chunk and explorer,skeptic on high or unmarked")
	}
	for name, sec := range map[string]string{"Who checks": who, "the allowlist architect route": arch} {
		if !strings.Contains(sec, "a `spawn` line -> `Skill(skill: \"lets:member-run\", args: \"op=spawn scope=<c> name=<name> role=lets:") && !strings.Contains(sec, "A `spawn` line -> `Skill(skill: \"lets:member-run\", args: \"op=spawn scope=<c> name=<name> role=lets:") {
			add(name + " must spawn the team member on a `spawn` line through member-run op=spawn scope=<c>")
		}
		for _, need := range []string{"`CONTEXT:`", "respawned ", "read its verdict with `op=receive` like a `member` line", "append its `Member:` line to the team file `## 7`"} {
			if !strings.Contains(sec, need) {
				add(name + " must carry, for a `spawn` line, " + need)
			}
		}
	}

	// lets-huhsd K6: the solo group's agent in a team worktree is the team's implementer -
	// routed roles=implementer fallback=run, spawned with CONTEXT:, stopped when busy, a gone
	// member recorded before recovery, and the replacement routed again (a respawn).
	impl := between(exec, "**The team's implementer** (solo shape", "Every call passes `report-file=`")
	for _, need := range []string{
		"op=route command=execute roles=implementer fallback=run",
		"a `spawn` line -> `Skill(skill: \"lets:member-run\", args: \"op=spawn scope=<c> name=<name> role=lets:implementer ",
		"opened by the `CONTEXT:` line of `protocol/agents.md` `## Team mode` item 4",
		"AND append its `Member: <name> = <agentId> lets:implementer (lead <session6>)` line to the team file `## 7`",
		executeTeamBusyStop,
		executeTeamDismissedStop,
		"A `run` line is never read as permission to bypass the writer rule",
		executeTeamGone,
	} {
		if !strings.Contains(impl, need) {
			add("5-D.4 The team's implementer must state " + need)
		}
	}
	if strings.Contains(impl, "op=receive") {
		add("the team's implementer never goes through op=receive - implementers keep the record-based nudge")
	}
	repl := lineStarting(exec, "- **Start a replacement** -> ")
	reroute, respawn, recordAt := strings.Index(repl, "route again, `Skill(skill: \"lets:member-run\", args: \"op=route command=execute roles=implementer fallback=run\")`"), strings.Index(repl, "R3 answers `spawn <name-N> respawn`"), strings.Index(repl, "record the replacement in BOTH the group")
	if reroute < 0 || respawn < reroute || recordAt < respawn || !strings.Contains(repl, "`CONTEXT:` line") || !strings.Contains(repl, "a `Member:` line in the team file `## 7`") {
		add("5-D.7 Start a replacement of a team group must route again, spawn the respawn with CONTEXT:, and record it in the group and a Member: line")
	}
	if !strings.Contains(repl, executeReplMember) {
		add("5-D.7 Start a replacement of a team group must accept a member route line (a member already spawned after a Stop) and send it the g{generation} brief by op=next")
	}
	for _, h := range []string{"It returns `agent_gone` -> a team group first appends its `= gone` line", "An `agent_gone` (the agent is gone; a team group first appends its `= gone` line)"} {
		if !strings.Contains(exec, h) {
			add("every implementer agent_gone handler must record a team group's = gone line first: " + h)
		}
	}
	if !strings.Contains(sectionSpan(exec, "### 5-D.6 Stop while an agent is running"), "append `Dismissed: <bare name> (lead <session6>)` to the team file `## 7`") {
		add("5-D.6: the owner's stop of a team group records Dismissed: in the team file")
	}

	// lets-huhsd K22 (owner option (c)): roster domain roles check a Risk: high chunk in
	// their area beside the skeptic, recorded in domain:, and gate the team acceptance.
	domain := lineStarting(exec, "- **Domain** - ")
	for _, need := range []string{
		"Risk high or missing, in a team worktree (not `--solo`). The lead adds to the route's `roles=` every roster domain role",
		"none relevant -> the route is today's `explorer,skeptic`",
		"Each added role is handled exactly like the skeptic line",
		"a `run` line or `member_busy` -> the run's own `<role>-{RUN}` analyst as for the skeptic",
		executeDomainReport,
		"A `Risk: low` chunk gets no domain check",
		"The accept table gains no row.",
		"(recorded under `analysts.<role>`)",
	} {
		if !strings.Contains(domain, need) {
			add("5-D.5 Domain must state " + need)
		}
	}
	if !strings.Contains(exec, `"skeptic": null, "domain": {}, "accepted_by"`) || !strings.Contains(exec, executeDomainQueuedRecord) {
		add("the run record's chunk must carry domain: {<role>: confirmed | <findings> | GAP}")
	}
	if !strings.Contains(exec, executeOwnerDomain) {
		add("under owner acceptance the domain findings are shown at the Review gate")
	}
	if !strings.Contains(exec, executeDomainQueued) || !strings.Contains(exec, executeDomainQueuedRecord) || !strings.Contains(domain, "`queued` while a busy run analyst holds that check back, as for the skeptic") {
		add("a domain check admits queued like the skeptic's, and 5-D.7 resumes a queued domain.<role> through the ordered dispatch")
	}
	if !strings.Contains(exec, executeTeamAccept) {
		add("the team acceptance must require every domain verdict confirmed")
	}
	if !strings.Contains(exec, executeDomainCorrect) || !strings.Contains(exec, executeDomainGap) {
		add("a correctable domain finding goes to Correct (domain roles re-check), a domain finding the team cannot settle or a domain GAP to the deviation gate")
	}

	// Every analyst call carries an id.
	calls := analystCall.FindAllStringSubmatch(exec, -1)
	if len(calls) == 0 {
		add("execute.md must name its analyst member-run calls")
	}
	for _, m := range calls {
		if !strings.Contains(m[4], " id=") {
			add("every analyst op=" + m[1] + " call carries id=: " + m[0])
		}
	}

	// Step 4.6 anchor check: spawn=no.
	anchor := between(exec, "**Anchor check against BASE - a WARNING only.**", "**Chunk checks.**")
	if !strings.Contains(anchor, executeAnchorRoute) {
		add("the Step 4.6 anchor check must route with spawn=no - nothing is spawned before Start")
	}
	// H1: the anchor check runs before 5-D.4 loads protocol/agents.md - it loads it itself, and
	// never nudges a member the owner dismissed meanwhile.
	if load, route := strings.Index(anchor, anchorAgentsLoad), strings.Index(anchor, executeAnchorRoute); load < 0 || route < load || !strings.Contains(anchor, anchorDismissed) {
		add("the Step 4.6 anchor check must load protocol/agents.md before its route and re-read ## 7 to pass dismissed before every op=receive")
	}

	// Liveness: the recorded id, agent_gone on a send.
	recovery := sectionSpan(exec, "### 5-D.7 Recovery (a run record exists)")
	if strings.Contains(exec, oldLivenessRule) {
		add("execute.md must drop the old rule \"" + oldLivenessRule + "\" - a completed member drops out of ListAgents and still resumes")
	}
	if !strings.Contains(recovery, "a member is gone only when a send to its recorded `agent_id` returns `agent_gone`") {
		add("5-D.7 Liveness must name agent_gone on a send to the recorded id as the gone signal")
	}

	// Implementers: never op=receive; the not-running row's nudge carries the resume text.
	for _, m := range receiveCallName.FindAllStringSubmatch(exec, -1) {
		if strings.HasPrefix(m[1], "impl-") || m[1] == "{agent}" {
			add("no op=receive call may name an implementer - implementers keep the record-based nudge: " + m[0])
		}
	}
	notRunning := lineStarting(recovery, "| `running` / `correcting` | `{agent}` not running")
	idle := lineStarting(recovery, "| `running` / `correcting` | `ListAgents` shows `{agent}` idle")
	if !strings.Contains(notRunning, "\"You stopped before your report. Continue chunk {chunk} from where you stopped") {
		add("5-D.7's not-running implementer row must nudge with the resume text")
	}

	// 5-D.5's one nudge: two texts, and 5-D.7 points to it.
	report := between(exec, "**What is a report.**", "When `{agent}` reports, record")
	if !strings.Contains(report, "**The one nudge**") || !strings.Contains(report, "a claim without an `OK` file -> the write-report text") || !strings.Contains(report, "the implementer not running and no report claimed -> the resume text (\""+resumeText) || strings.Contains(exec, oldSingleNudge) {
		add("5-D.5's one nudge must carry two texts - resume for a not-running implementer with no claim, write-report for a claim - not the single \"if you have not finished\" text")
	}
	if !strings.Contains(idle, "5-D.5's **The one nudge**") || !strings.Contains(notRunning, "5-D.5's **The one nudge**") {
		add("5-D.7's recovery rows (idle, not running) must reuse 5-D.5's one nudge rule")
	}

	// G2: a chunk check is one item - the FIRST member line of each role takes it, so the
	// role-keyed report path stays unique.
	if !strings.Contains(who, "The first `member` line of each role -> `member-run` `op=next scope=<callsign> name=<name> id=<agentId>`") || !strings.Contains(who, "further `member` lines of that role get nothing and are not messaged") || !strings.Contains(exec, "the first `member` line -> the standing team's architect") {
		add("Who checks and the allowlist architect must hand a chunk check to the first member line of each role only")
	}
	// F16: a run analyst whose id no longer resolves is respawned fresh under a new name.
	if !strings.Contains(who, "`agent_gone` on a run analyst's `op=next` (its id no longer resolves - a new lead session) -> record its `agent_id: null`, spawn a fresh one under a new name (`explorer-{RUN}-r2`, `skeptic-{RUN}-r2`") || !strings.Contains(exec, "`agent_gone` on it -> a fresh `architect-{RUN}-r2`") {
		add("a run analyst's agent_gone must respawn a fresh one under a new name - in Who checks and for the allowlist architect")
	}
	// F17: an implementer member_busy puts the chunk back to pending, and a pending NEXT goes first.
	dispatch := between(exec, "### 5-D.4 Dispatch - in plan order", "### 5-D.5 Review")
	pendingFirst, whatReport := strings.Index(exec, "**A pending NEXT first.**"), strings.Index(exec, "**What is a report.**")
	if !strings.Contains(dispatch, busyNextPending) || pendingFirst < 0 || whatReport < pendingFirst || !strings.Contains(recovery, "a chunk set back to `pending` by a `member_busy` NEXT included, sent before any nudge of that agent") {
		add("an implementer member_busy must set the chunk back to pending, and 5-D.5 / 5-D.7 must send a pending NEXT before any nudge logic")
	}
	// The deferred NEXT is a record flag, not context: "pending after a member_busy" survives a compaction.
	if !strings.Contains(exec, `"next_pending": false`) || !strings.Contains(dispatch, "with `next_pending: true`") || !strings.Contains(exec, "while a chunk of its group holds `next_pending: true`") || !strings.Contains(recovery, "only a chunk recorded `next_pending: true`") {
		add("a member_busy NEXT must be recorded as next_pending: true in the run record, and the pending-NEXT rule and the 5-D.7 pending row must key on that flag, never on phase: pending alone")
	}
	// F18: the owner-ordered stop is never nudged - stopping and stopped alike.
	if !strings.Contains(report, stopNeverNudged) || !strings.Contains(notRunning, "The owner-ordered 5-D.6 stop - `phase: stopping`, or `blocked` with `reason: stopped` - is never nudged") {
		add("the one nudge must never reach the owner-ordered 5-D.6 stop - phase: stopping, or blocked with reason: stopped")
	}

	// The run record: analysts with agent_id and dismissed.
	record := sectionSpan(exec, "### 5-D.3 Run record")
	analysts := lineStarting(record, `  "analysts": `)
	for _, role := range []string{"explorer", "skeptic", "architect"} {
		if !strings.Contains(analysts, `"`+role+`": { "agent": "`+role+`-{RUN}", "agent_id": null, "dismissed": false }`) {
			add("the run record must carry analysts." + role + " with agent_id and dismissed")
		}
	}
	return p
}

func TestTeamModeExecute(t *testing.T) {
	for _, problem := range teamModeExecuteProblems(readPlugin(t, filepath.Join("commands", "execute.md"))) {
		t.Error(problem)
	}
}

// TestTeamModeExecute_Mutants proves each guard of teamModeExecuteProblems can fail.
func TestTeamModeExecute_Mutants(t *testing.T) {
	exec := readPlugin(t, filepath.Join("commands", "execute.md"))
	mutants := []struct{ name, old, repl, want string }{
		{"Who checks routes the skeptic on Risk low", executeRiskLowRoute, "per chunk check", "roles=explorer alone on a Risk: low chunk"},
		{"a dismissed team implementer falls back run-scoped", executeTeamDismissedStop, "`ROUTE implementer run dismissed` -> today's `impl-{RUN}`", "dismissed"},
		{"a busy team implementer falls back run-scoped", executeTeamBusyStop, "`ROUTE implementer run busy` -> today's `impl-{RUN}`", "busy"},
		{"the team spawn brief loses CONTEXT:", "opened by the `CONTEXT:` line of `protocol/agents.md` `## Team mode` item 4 (a `respawn` line", "opened by the task line (a `respawn` line", "CONTEXT:"},
		{"a gone team member is not recorded", executeTeamGone, "Every such send that returns `agent_gone`", "agent_gone"},
		{"the team replacement is a run-scoped impl", "A group whose `team` is set: route again,", "A group whose `team` is set: spawn `impl-{RUN}-r{generation}`,", "Start a replacement of a team group"},
		{"the team implementer read with op=receive", "and send each chunk with `op=next scope=<c> name=<name> id=<agentId>`;", "and read each chunk with `op=receive scope=<c> name=<name> id=<agentId>`;", "never goes through op=receive"},
		{"team acceptance ignores domain verdicts", executeTeamAccept, "- **team** -> both verdicts clean (`check: clean`, and `skeptic: confirmed` where it ran) ->", "every domain verdict"},
		{"a domain finding is never corrected", executeDomainCorrect, "-> Correct, with the lead writing the AMENDMENT, and the team check runs again on the next report.", "correctable domain finding"},
		{"a domain GAP is accepted", executeDomainGap, "A finding the team cannot settle inside the plan is a deviation: Render review and the `deviation-stopped` gate, now.", "domain GAP"},
		{"domain report path loses the role", executeDomainReport, "report path `.lets/cache/run-{TASK_ID}-{RUN}-{chunk}-domain-n{round}.md`, read with `op=receive`", "5-D.5 Domain must state"},
		{"low-risk chunks get domain checks", "A `Risk: low` chunk gets no domain check", "A `Risk: low` chunk gets a domain check too", "5-D.5 Domain must state"},
		{"owner gate hides domain findings", executeOwnerDomain, "- **owner** -> Render review and the status gate below;", "domain findings are shown"},
		{"domain analyst unrecorded", "(recorded under `analysts.<role>`)", "", "5-D.5 Domain must state"},
		{"the replacement rejects a member line", "; " + executeReplMember, "", "accept a member route line"},
		{"recovery forgets a queued domain check", executeDomainQueued, "A chunk whose `check` or `skeptic` is `queued` -> send that check now, as 5-D.5 **Who checks** does, in chunk order", "queued domain.<role>"},
		{"the domain record never queues", executeDomainQueuedRecord, "`domain` holds `{<role>: confirmed | <findings> | GAP}`", "queued domain.<role>"},
		{"the record drops domain", `"skeptic": null, "domain": {}, "accepted_by"`, `"skeptic": null, "accepted_by"`, "domain: {<role>"},
		{"Who checks drops the spawn line", "A `spawn` line -> `Skill(skill: \"lets:member-run\", args: \"op=spawn scope=<c>", "A `spawn` line -> `Skill(skill: \"lets:member-run\", args: \"op=next scope=<c>", "Who checks must spawn"},
		{"the architect route drops CONTEXT:", "the spawn brief opens with the `CONTEXT:` line", "the spawn brief opens with the context line", "allowlist architect route must carry, for a `spawn` line, `CONTEXT:`"},
		{"Who checks loses its route", executeWhoRoute, "op=next scope=<callsign> name=explorer", "Who checks must route"},
		{"the listing test returns", "**Who checks.** ", "**Who checks.** The standing member when `ListAgents` lists `<callsign>-<name>`. ", "ListAgents name test"},
		{"the skeptic-{RUN} call loses its id", `name=skeptic-{RUN} id={agent_id} brief-file=`, `name=skeptic-{RUN} brief-file=`, "carries id="},
		{"the anchor check drops spawn=no", executeAnchorRoute, "op=route command=execute roles=explorer fallback=inline", "spawn=no"},
		{"the old liveness rule returns", "**Liveness comes from the recorded id**", "**Liveness comes from `ListAgents`**: " + oldLivenessRule + ". **Liveness comes from the recorded id**", "drop the old rule"},
		{"agent_gone no longer the gone signal", "a member is gone only when a send to its recorded `agent_id` returns `agent_gone`", "a member is gone when it is not listed", "agent_gone on a send"},
		{"an implementer goes through op=receive", "| `stopping` | - | 5-D.6 again |", "| `stopping` | - | `Skill(skill: \"lets:member-run\", args: \"op=receive scope=run-{RUN} name=impl-{RUN} id={agent_id} brief-file=b report-file=r\")` |", "no op=receive call may name an implementer"},
		{"the not-running row loses the resume text", "(\"You stopped before your report. Continue chunk {chunk} from where you stopped - do not redo finished work - then write REPORT_FILE {path} ...\")", "(the write-report text)", "resume text"},
		{"the single nudge text returns", "write your report to REPORT_FILE {path} and send REPORT_WRITTEN. This changes nothing in the chunk;", "write your report to REPORT_FILE {path} and send REPORT_WRITTEN, " + oldSingleNudge + ". This changes nothing in the chunk;", "two texts"},
		{"5-D.7 restates instead of pointing", "otherwise 5-D.5's **The one nudge** - its text", "otherwise the one-nudge rule - its text", "reuse 5-D.5's one nudge"},
		{"the run record drops analysts", `  "analysts": {`, `  "helpers": {`, "analysts.explorer"},
		{"a team member line is queued", "-> send the check to the run's own analyst instead (`fallback=run`)", "-> record `queued` for it", "busy team member's check"},
		{"the anchor check drops the agents.md load", anchorAgentsLoad + " ", "", "load protocol/agents.md"},
		{"the anchor check drops dismissed", " - " + anchorDismissed + " (`## Team mode` item 5)", "", "pass dismissed"},
		{"every member line takes the check", "The first `member` line of each role ->", "Every `member` line ->", "first member line"},
		{"a gone run analyst is not respawned", "`agent_gone` on a run analyst's `op=next`", "`agent_gone` on any op=next", "respawn a fresh one"},
		{"member_busy only ends the turn", busyNextPending, "It returns `member_busy` (the implementer is still in a round) -> end the turn", "set the chunk back to pending"},
		{"a stopping round is nudged", stopNeverNudged, "the owner-ordered 5-D.6 stop (`reason: stopped`) is never nudged", "never reach the owner-ordered"},
		{"the deferred NEXT is not recorded", "while a chunk of its group holds `next_pending: true`", "while a chunk of its group is `pending` after a `member_busy`", "next_pending: true in the run record"},
		{"Who checks respawn not announced", "a `respawn` line is announced `respawned <role> - the previous one is gone`", "a `respawn` line is quiet", "Who checks must carry, for a `spawn` line, respawned"},
		{"architect respawn not announced", "and a `respawn` line is announced `respawned architect - the previous one is gone`", "and a `respawn` line is quiet", "architect route must carry, for a `spawn` line, respawned"},
		{"Who checks spawn not read by op=receive", "read its verdict with `op=receive` like a `member` line, and treat it as that role", "read its verdict yourself, and treat it as that role", "Who checks must carry, for a `spawn` line, read its verdict"},
		{"architect spawn not read by op=receive", "read its verdict with `op=receive` like a `member` line, and treat it as the architect", "read its verdict yourself, and treat it as the architect", "architect route must carry, for a `spawn` line, read its verdict"},
		{"Who checks spawn not recorded", "`, append its `Member:` line to the team file `## 7`, read its verdict with `op=receive` like a `member` line, and treat it as that role", "`, read its verdict with `op=receive` like a `member` line, and treat it as that role", "Who checks must carry, for a `spawn` line, append its `Member:` line"},
		{"architect spawn not recorded", "`, append its `Member:` line to the team file `## 7`, read its verdict with `op=receive` like a `member` line, and treat it as the architect", "`, read its verdict with `op=receive` like a `member` line, and treat it as the architect", "architect route must carry, for a `spawn` line, append its `Member:` line"},
		{"architect spawn line dropped", "; a `spawn` line -> `Skill(skill: \"lets:member-run\", args: \"op=spawn scope=<c> name=<name> role=lets:architect", "; a `spawn` line -> `Skill(skill: \"lets:member-run\", args: \"op=next scope=<c> name=<name> role=lets:architect", "architect route must spawn"},
		{"Who checks spawn brief loses CONTEXT:", "The spawn brief opens with the `CONTEXT:` line of `protocol/agents.md` `## Team mode` item 4; a `respawn` line", "The spawn brief opens with the task; a `respawn` line", "Who checks must carry, for a `spawn` line, `CONTEXT:`"},
		{"team implementer not routed", "Before the group's first spawn, `Skill(skill: \"lets:member-run\", args: \"op=route command=execute roles=implementer fallback=run\")`", "Before the group's first spawn, `impl-{RUN}`", "op=route command=execute roles=implementer fallback=run"},
		{"team implementer spawn line dropped", "- a `spawn` line -> `Skill(skill: \"lets:member-run\", args: \"op=spawn scope=<c> name=<name> role=lets:implementer ", "- a `spawn` line -> `impl-{RUN}` ", "op=spawn scope=<c> name=<name> role=lets:implementer"},
		{"team implementer spawn not recorded", "AND append its `Member: <name> = <agentId> lets:implementer (lead <session6>)` line to the team file `## 7`", "only", "AND append its `Member:"},
		{"a run line bypasses the writer rule", "A `run` line is never read as permission to bypass the writer rule", "A `run` line runs run-scoped", "never read as permission"},
		{"replacement not a respawn", "R3 answers `spawn <name-N> respawn`", "R3 answers anything", "Start a replacement of a team group must route again"},
		{"replacement brief loses CONTEXT:", "opened by its `CONTEXT:` line", "opened by the task line", "Start a replacement of a team group must route again"},
		{"replacement not recorded in the team file", "and a `Member:` line in the team file `## 7`", "only", "Start a replacement of a team group must route again"},
		{"5-D.6 stop not recorded Dismissed:", "append `Dismissed: <bare name> (lead <session6>)` to the team file `## 7`", "say so", "records Dismissed: in the team file"},
		{"Domain bullet loses its trigger", "Risk high or missing, in a team worktree (not `--solo`). The lead adds to the route", "Always. The lead adds to the route", "5-D.5 Domain must state"},
		{"Domain bullet loses the none-relevant rule", "none relevant -> the route is today's `explorer,skeptic`", "none relevant -> no route", "5-D.5 Domain must state"},
		{"Domain role not handled like the skeptic", "Each added role is handled exactly like the skeptic line", "Each added role is a one-shot", "5-D.5 Domain must state"},
		{"Domain busy role not run-scoped", "a `run` line or `member_busy` -> the run's own `<role>-{RUN}` analyst as for the skeptic", "a `run` line or `member_busy` -> skip it", "5-D.5 Domain must state"},
		{"Domain adds an accept row", "The accept table gains no row.", "The accept table gains a domain row.", "5-D.5 Domain must state"},
		{"Domain never queues", "`queued` while a busy run analyst holds that check back, as for the skeptic", "dropped while a run analyst is busy", "queued domain.<role>"},
		{"a busy run analyst is not queued", "-> record `queued` as that check's value", "-> drop that check", "queue a busy run analyst's check"},
	}
	// lets-huhsd: a literal that appears in several handlers is dropped everywhere.
	for _, m := range []struct{ name, old, want string }{
		{"agent_gone handlers forget the gone line", "It returns `agent_gone` -> a team group first appends its `= gone` line", "record a team group's = gone line first"},
		{"the nudge handler forgets the gone line", "An `agent_gone` (the agent is gone; a team group first appends its `= gone` line)", "record a team group's = gone line first"},
	} {
		t.Run(m.name, func(t *testing.T) {
			if !strings.Contains(exec, m.old) {
				t.Fatalf("mutant cannot apply: %q is not in execute.md", m.old)
			}
			for _, problem := range teamModeExecuteProblems(strings.ReplaceAll(exec, m.old, "")) {
				if strings.Contains(problem, m.want) {
					return
				}
			}
			t.Errorf("mutant %q produced no problem containing %q", m.name, m.want)
		})
	}
	for _, m := range mutants {
		t.Run(m.name, func(t *testing.T) {
			if !strings.Contains(exec, m.old) {
				t.Fatalf("mutant cannot apply: %q is not in execute.md - update the mutant with the text it guards", m.old)
			}
			for _, problem := range teamModeExecuteProblems(strings.Replace(exec, m.old, m.repl, 1)) {
				if strings.Contains(problem, m.want) {
					return
				}
			}
			t.Errorf("mutant produced no problem containing %q - that guard cannot fail", m.want)
		})
	}
}
