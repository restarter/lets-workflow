package initcmd

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// delegatedContractProblems returns every way the given plugin files break the
// delegated /lets:execute contract (lets-l6ah9); an empty result means none.
// It reads only its argument, so TestMemberRun can feed it in-memory
// mutants and prove each guard can fail without mutating a repository file.
func delegatedContractProblems(f map[string]string) []string {
	var p []string
	add := func(s string) { p = append(p, s) }

	skill := f["skill"]
	if !strings.Contains(skill, "user-invocable: false") {
		add("member-run must be internal (user-invocable: false)")
	}
	// the predecessor's name, spelled in two parts so this file passes the rename grep gate itself
	predecessor := "implementer" + "-run"
	if strings.Contains(skill, predecessor) {
		add("member-run must never name its predecessor, not even as history (the rename grep gate)")
	}
	spawn := sectionSpan(skill, "## Step 2: Spawn")
	next := sectionSpan(skill, "## Step 3: Next / Correct")
	if strings.Contains(skill, "lets members") {
		add("member-run must call no lets members verb - the caller's record is the record, ListAgents judges liveness (lets-gbfpd)")
	}
	// The role gate: every role_not_allowed line before the Agent call names
	// lets:actor - it is never a member.
	if at := strings.Index(skill, "Agent("); at < 0 {
		add("member-run must contain the Agent call")
	} else {
		lines := 0
		for _, line := range strings.Split(skill[:at], "\n") {
			if !strings.Contains(line, "role_not_allowed") {
				continue
			}
			lines++
			if !strings.Contains(line, "`lets:actor`") {
				add("every role_not_allowed line must name `lets:actor`: " + line)
			}
		}
		if lines == 0 || !strings.Contains(skill, "a shipped `lets:*` agent") {
			add("member-run must refuse a non-member role with role_not_allowed before the Agent call, and allow a shipped `lets:*` agent")
		}
	}
	if spawn == "" || next == "" {
		add("member-run must keep its Step 2: Spawn and Step 3: Next / Correct sections")
	} else {
		call := ""
		agentAt := strings.Index(spawn, "Agent(")
		if agentAt >= 0 {
			call = spawn[agentAt:]
			// the call ends at its own closing line, indented or not
			for i, line := range strings.Split(call, "\n") {
				if i > 0 && strings.TrimSpace(line) == ")" {
					call = strings.Join(strings.Split(call, "\n")[:i], "\n")
					break
				}
			}
		} else {
			add("Step 2 must contain the Agent call")
		}
		if !strings.Contains(call, `subagent_type="{role}"`) {
			add("the Step 2 Agent call must spawn the role it was given")
		}
		for _, field := range []string{"team_name=", "mode=", "isolation="} {
			if strings.Contains(call, field) {
				add("the Step 2 Agent call must not pass " + field)
			}
		}
		ret := ""
		if at := strings.Index(spawn, "Return: "); at >= 0 {
			ret = spawn[at:]
			if end := strings.Index(ret, "\n"); end >= 0 {
				ret = ret[:end]
			}
		}
		if !strings.Contains(ret, "id {agent_id}") || !strings.Contains(ret, "the caller records it") {
			add("the Step 2 Return line must carry the id {agent_id} the Agent call returned, for the caller to record")
		}
		if !strings.Contains(skill, "`<callsign>-<name>` in a team scope") {
			add("member-run must name team-scope agents <callsign>-<name>")
		}
		if strings.Contains(next, "Agent(") {
			add("Step 3: Next / Correct must never spawn")
		}
		send := strings.Index(next, "SendMessage(")
		if send < 0 {
			add("Step 3: Next / Correct must resume the named member with SendMessage")
		}
		if list := strings.Index(next, "\n1. `ListAgents`, before every message.\n"); list < 0 || send < 0 || list > send {
			add("Step 3 must run ListAgents before every SendMessage")
		}
		if !strings.Contains(call, `\nREPORT_FILE: {report-file}"`) {
			add("the Step 2 Agent prompt must carry a REPORT_FILE line")
		}
		if !strings.Contains(next, `\nREPORT_FILE: {report-file}\n`+roundFileNote+`"`) || !strings.Contains(next, "followed by the line `REPORT_FILE: {report-file}` and the line `"+roundFileNote+"`") {
			add("Step 3's NEXT and AMENDMENT must each carry a REPORT_FILE line that replaces any earlier one")
		}
		if !strings.Contains(skill, "`REPORT_WRITTEN` pointer") || !strings.Contains(skill, "report_file_missing") {
			add("member-run must read the report as a REPORT_WRITTEN pointer to a file, and refuse a missing report-file")
		}
		if strings.Count(skill, "SendMessage(") != strings.Count(next, "SendMessage(") {
			add("every SendMessage must live in Step 3, behind its ListAgents")
		}
	}
	for _, absent := range []string{"TeamCreate", "TeamDelete", "TaskCreate", "TaskUpdate", "TaskList", "team_name", "mode="} {
		if strings.Contains(skill, absent) {
			add("member-run must not reference the absent " + absent)
		}
	}

	exec := f["execute"]
	picker := sectionSpan(exec, "## Step 4.5: Choose Execution Mode")
	// lets-20q63: two choices, no question; the writer goes by place unless a flag names it.
	if picker == "" || strings.Contains(picker, "AskUserQuestion(") {
		add("Step 4.5 must ask no run-mode question")
	}
	for _, need := range []string{"`--solo` - this session, in a team worktree too", "**Implementers** in a team worktree", "Both -> REFUSED", "`--auto` with `--implementers` is REFUSED", "**One writer first:** while an implementer of this tree is listed `running`", "Over an unfinished run record `--solo` stops too, with one line (under `--auto` that is a halt)", "The owner says so -> 5-D.7 **Discard the run**.", "an unfinished run record of this task (no `finished_at`) -> **Implementers**", "-> stop before anything starts with one line: `use --gate per-commit`"} {
		if !strings.Contains(picker, need) {
			add("Step 4.5 must pick the writer by flag or place, never two writers: " + need)
		}
	}
	if strings.Contains(exec, `Skill(skill: "lets:team"`) {
		add("execute.md must not route into /lets:team's Agent Teams backend (lets-7dwc1)")
	}
	split := sectionSpan(exec, "## Step 4.6: Split the plan (Implementers only)")
	if !strings.Contains(split, "depends on something learned during the run") {
		add("Step 4.6 must refuse a plan in which a task's execution depends on something learned during the run")
	}

	if !strings.Contains(split, "**Files audit - a GATE.**") || !strings.Contains(split, "when the Files audit fails") {
		add("Step 4.6 must run the Files audit as a gate that refuses delegation")
	}
	for _, need := range []string{"expand `{a,b}` brace sets", "a bare name (no `/`) resolves, in this order: to the directory of the previous path on the same Files line only when the file exists there at BASE or the task creates it there", "else to the repo root when it exists there at BASE or the task creates it there", "else it is unresolvable - a warning, never a refusal", "`Files add:` Amendment lines count as its Files", "Only a FULL path", "resolves ambiguously, is a warning", "never a refusal"} {
		if !strings.Contains(split, need) {
			add("the Files audit must resolve paths before it refuses: " + need)
		}
	}
	if !strings.Contains(split, "**Removed-symbol check - a WARNING only.**") || !strings.Contains(split, "it never refuses delegation") {
		add("Step 4.6 must run the removed-symbol check as a warning only, never a refusal")
	}
	anchor := ""
	if at := strings.Index(split, "**Anchor check against BASE - a WARNING only.**"); at >= 0 {
		anchor = split[at:]
		if end := strings.Index(anchor, "\n\n"); end >= 0 {
			anchor = anchor[:end]
		}
	}
	for _, need := range []string{"`file:line` anchor", "pin counter", "Verify command", "role=lets:explorer", "else this session inline", "listed in the printed launch plan", "adds no gate and no option"} {
		if !strings.Contains(anchor, need) {
			add("the Step 4.6 anchor check must be a warning against BASE naming " + need)
		}
	}
	// lets-mpjhc: the anchor check routes (spawn=no, fallback=inline - nothing is spawned
	// before Start) and reads a member through op=receive; receive's own order (peek,
	// one nudge, collect retry=no) is pinned once, on member-run Step 6.
	if !strings.Contains(anchor, "`Skill(skill: \"lets:member-run\", args: \"op=route command=execute roles=explorer spawn=no fallback=inline\")`") || !strings.Contains(anchor, `args: "op=receive scope=<callsign> `) || !strings.Contains(anchor, "never a retry") {
		add("the Step 4.6 anchor check routes with spawn=no fallback=inline and reads a member explorer with member-run op=receive - never an agent-report retry")
	}
	if !strings.Contains(split, "`CHUNK CHECKS:`") {
		add("Step 4.6 must put the Step 4 CHUNK CHECKS in every brief")
	}
	if !strings.Contains(split, "missing = high") {
		add("Step 4.6 must read a missing Risk as high")
	}
	riskRule := "**Risk:** high|low"
	if !strings.Contains(f["plan"], "**Risk:** {high|low}") || !strings.Contains(f["plan"], "a missing Risk line is read as `high`") {
		add("plan.md's template and quality gates must carry the Risk field (missing = high)")
	}
	for _, fn := range []string{"function planPrompt(", "function planReviewPrompt("} {
		body := f["planWorkflowJS"]
		if at := strings.Index(body, fn); at >= 0 {
			body = body[at:]
			if end := strings.Index(body[len(fn):], "\nfunction "); end >= 0 {
				body = body[:len(fn)+end]
			}
		} else {
			body = ""
		}
		if !strings.Contains(body, riskRule) || !strings.Contains(body, "missing Risk line") {
			add("plan.workflow.js " + fn + " must carry the Risk field (keep-in-sync with plan.md)")
		}
	}
	if !strings.Contains(f["planWorkflowJS"], "KEEP IN SYNC with plan.md") {
		add("plan.workflow.js must mark the Risk rule KEEP IN SYNC with plan.md")
	}
	delegated := sectionSpan(exec, "## Step 5-D: Delegated run (Implementers)")
	if delegated == "" {
		add("execute.md must carry Step 5-D")
	} else {
		start := strings.Index(delegated, "then one line `Start: {the typed command}")
		firstSpawn := strings.Index(delegated, "op=spawn")
		if start < 0 || firstSpawn < 0 || start > firstSpawn {
			add("Step 5-D must print Start before its first spawn")
		}
		if n := strings.Count(delegated, `header: "Review"`); n != 3 {
			add(fmt.Sprintf("Step 5-D must ask exactly 3 Review gates (one per status), found %d", n))
		}
		if n := strings.Count(delegated, `preview: "{the review block}"`); n != 3 {
			add(fmt.Sprintf("each of the 3 Review gates must carry the review block as its first option's preview, found %d", n))
		}
		if !strings.Contains(delegated, "\nCHUNK CHECKS: ") {
			add("the chunk brief template must carry CHUNK CHECKS:")
		}
		for _, need := range []string{`Skill(skill: "lets:member-run"`, "brief-file=", "scope=run-{RUN}", "TaskStop(", "git ls-files --others --exclude-standard", "--untracked-files=all", "git diff HEAD", "git diff --cached --name-only", `args: "approved=review-accept"`, "patch_sha", "**Render review**", "**What is a report.**", "malformed-report", "REPORT_WRITTEN", "missing-report", "READ EVERY REPORT IN FULL", "retry=no", "| `pending` |", "| `review` / `paused` |", "| `committing` |", "AMENDMENT to chunk"} {
			if !strings.Contains(delegated, need) {
				add("Step 5-D must contain " + need)
			}
		}
		if !strings.Contains(delegated, "EMPTY ones included") || !strings.Contains(delegated, "op=peek") {
			add("Step 5-D.5 must peek at the REPORT_FILE on every notification, EMPTY ones included - the final text is not the completion gate")
		}
		if !strings.Contains(delegated, "Never wait for a later `/lets:execute` to notice a stopped agent") {
			add("Step 5-D.5 must nudge once and then record a gap for a stopped agent with no report, in the same session")
		}
	}
	if !strings.Contains(exec, "a replacement never writes an earlier generation's report") {
		add("the replacement brief must name the new generation's round-0 REPORT_FILE as its only REPORT_FILE")
	}
	if !strings.Contains(exec, "rehydration") {
		add("5-D.7 must rehydrate a recorded round whose report file no longer peeks OK, without counting a new report")
	}
	// A nudge is an amendment that changes nothing: implementer.md re-checks for a clean
	// tree on every NEXT, so a nudge sent as op=next blocks a solo implementer on its own chunk.
	if !strings.Contains(exec, `args: "op=correct scope=run-{RUN} name={agent} id={agent_id} correct-file=<that file> report-file={path}")`) || strings.Contains(exec, "brief-file=<that file>") ||
		!strings.Contains(exec, "`member-run` `op=correct` with it as `correct-file=`") || !strings.Contains(exec, "do not re-run Verify unless you have not run it yet") {
		add("the 5-D.5 nudge and the 5-D.7 resend must go through op=correct, never op=next, and say they change nothing in the chunk")
	}
	if !strings.Contains(exec, "only a correction advances `round`") {
		add("5-D.5 must say a nudge or rehydration sent through op=correct keeps the round")
	}
	if !strings.Contains(exec, "Do not re-run Verify and do not change the work.") {
		add("the 5-D.7 rehydration must ask for the same report again, without re-running Verify or changing the work")
	}
	// Owner decision (fix-7): a member-run member is never retried by agent-report.
	who := ""
	if at := strings.Index(exec, "**Who checks.**"); at >= 0 {
		who = exec[at:]
		if end := strings.Index(who, "\n\n"); end >= 0 {
			who = who[:end]
		}
	}
	// lets-mpjhc: the team check routes (fallback=run) and reads every verdict with
	// member-run op=receive; receive's peek / nudge / collect order is pinned on member-run.
	if !strings.Contains(who, "`Skill(skill: \"lets:member-run\", args: \"op=route command=execute roles=explorer,skeptic fallback=run\")`") || !strings.Contains(who, `args: "op=receive scope=<the line's scope> `) || strings.Contains(who, "op=peek") || strings.Contains(who, "op=collect") || !strings.Contains(who, "never retried by agent-report") || strings.Contains(who, "ONE retry") {
		add("the team check must route through op=route (fallback=run) and read each verdict with member-run op=receive - a member-run member is never retried by agent-report")
	}
	if !strings.Contains(who, "`Dismissed: <name>`") || !strings.Contains(who, "`analysts.<role>.dismissed`") || strings.Contains(who, "`ListAgents` lists `<callsign>-") {
		add("the team check must pass dismissed for a member recorded Dismissed: by this lead session or analysts.<role>.dismissed - never a ListAgents name test")
	}
	if !strings.Contains(exec, "read with `op=receive` as the team check reads its members, never retried by agent-report") {
		add("the allowlist architect is a member-run member: read it with op=receive as the team check does, never retried")
	}

	dispatch := between(exec, "### 5-D.4 Dispatch - in plan order", "### 5-D.5 Review")
	spawnAt := strings.Index(dispatch, `args: "op=spawn scope=run-{RUN}`)
	nextAt := strings.Index(dispatch, `args: "op=next scope=run-{RUN}`)
	if spawnAt < 0 || nextAt < 0 || nextAt < spawnAt || !strings.Contains(dispatch, "`impl-{RUN}`") {
		add("5-D.4 must spawn the persistent impl-{RUN} once and hand every later chunk over with op=next")
	}
	if !strings.Contains(dispatch, "The main group's agent is `impl-{RUN}`, in this tree") || soloByDefault.MatchString(exec) {
		add("5-D.4 must name the main group's agent, never a default allocation")
	}
	if !strings.Contains(dispatch, "`agent_gone`") || !strings.Contains(dispatch, "visibly new name") {
		add("an agent_gone on op=next must go to the 5-D.7 replacement under a visibly new name")
	}
	startGate := sectionSpan(exec, "### 5-D.2 Start - the one code-write approval")

	if strings.Contains(exec, "auto-commit low-risk") {
		add("the label auto-commit low-risk must appear nowhere")
	}
	record := sectionSpan(exec, "### 5-D.3 Run record")
	for _, field := range []string{"gate_policy", "risk", "base", "agent_branch", "agent_worktree_path", "picked_sha", "patch_path", "accepted_by", "committed_by", "integrated_source", "allowlist_amendments", "waits_for", "correct_pending", "fixes", "run_base", "known_commits", "finished_at"} {
		if !strings.Contains(record, `"`+field+`":`) {
			add("the run record must list " + field)
		}
	}
	groups := ""
	if at := strings.Index(record, `"groups": [`); at >= 0 {
		groups = record[at:]
		if end := strings.Index(groups, "\n"); end >= 0 {
			groups = groups[:end]
		}
	}
	for _, field := range []string{"agent_id", "dismissed", "team", "to_land"} {
		if !strings.Contains(groups, `"`+field+`":`) {
			add("every group of the run record must carry " + field)
		}
	}
	// lets-huhsd K6, lets-20q63: in a team worktree the main group's agent is the team's implementer -
	// routed before the group's first spawn, recorded with `team`, never dismissed by execute.
	teamImpl := between(exec, "**The team's implementer** (the main group)", "Every call passes `report-file=`")
	if !strings.Contains(teamImpl, "Before the group's first spawn, "+executeTeamImplRoute) || !strings.Contains(teamImpl, "record `agent: <c>-<name>`, `agent_id`, `team: <c>`") {
		add("5-D.4: the team's implementer is routed before the group's first spawn and recorded with team: <c> (lets-huhsd)")
	}
	if !strings.Contains(record, "`team` - the standing team's callsign when the group's agent is the team's `implementer` member") {
		add("the run record must describe the group's team field (lets-huhsd)")
	}
	if !strings.Contains(sectionSpan(exec, "### 5-D.9 Completion"), "A group whose `team` is set is never dismissed here") || !strings.Contains(teamImpl, "Execute never dismisses a team group's member") {
		add("execute never dismisses a team group's member - 5-D.9 and 5-D.4 say so (lets-huhsd)")
	}
	s45 := sectionSpan(exec, "## Step 4.5: Choose Execution Mode")
	if !strings.Contains(s45, "An unknown flag (an old `--team` included) is named in one line and ignored.") || strings.Count(s45, "--team") != 1 {
		add("Step 4.5: the --team alias is removed (lets-xmhby) - an old --team is an unknown flag, named and ignored")
	}
	if strings.Contains(exec, "members_scope") {
		add("the run record must carry no members_scope - no registry scope exists (lets-gbfpd)")
	}
	if !strings.Contains(record, "every later member-run call of that member passes `id={agent_id}`") || !strings.Contains(record, "a member recorded `dismissed` is never messaged") {
		add("the run record must say every member-run call passes id={agent_id} and a dismissed member is never messaged")
	}
	// lets-mpjhc: every member-run call carries its recorded id - implementer AND analyst;
	// only op=spawn (which returns the id) and op=route (no member yet) go without one.
	for _, m := range runMemberCall.FindAllStringSubmatch(exec, -1) {
		switch name, rest := m[2], m[3]; {
		case name == "{agent}" && !strings.Contains(rest, "id={agent_id}"):
			add("every implementer member-run call (op=" + m[1] + ") carries id={agent_id}: " + m[0])
		case name != "{agent}" && !strings.Contains(rest, "id="):
			add("every analyst member-run call (op=" + m[1] + ") carries id={agent_id}: " + m[0])
		}
	}
	if !strings.Contains(exec, "`TaskStop(task_id=<the group's agent_id, else {agent}>)`") {
		add("5-D.6 Stop must stop the group's agent_id, else the name")
	}
	if !strings.Contains(record, "it moves only after the lead's commit") {
		add("integrated_source must move only after the lead's commit")
	}
	if !strings.Contains(record, "missing = high") {
		add("the run record must read a missing Risk as high")
	}
	if bareIntegrated.MatchString(exec) {
		add("execute.md must carry no bare integrated field - integrated_source only")
	}
	review := between(exec, "### 5-D.5 Review - one report at a time", "### 5-D.6 ")
	for _, need := range []string{"compare the correction with the chunk's allowlist", "`## Allowlist addendum`", "`allowlist_amendments[]`", "by: {architect|owner}", "never a fifth option"} {
		if !strings.Contains(review, need) {
			add("the Correct path must route an out-of-allowlist path through the addendum: " + need)
		}
	}
	recovery := sectionSpan(exec, "### 5-D.7 Recovery (a run record exists)")
	for _, need := range []string{"**Liveness comes from the recorded id**", "`ListAgents` only says busy (`running`)", "returns `agent_gone`", "`dismissed`", "never messaged", "`{agent}` not running (its id not listed at all", "otherwise the idle row's path by `id={agent_id}`", "and no `agent_id` is recorded (or a correction by `id={agent_id}` returns `agent_gone`)", "or an `agent_id` recorded (sent by id)"} {
		if !strings.Contains(recovery, need) {
			add("5-D.7 must judge liveness by the recorded id and never message a dismissed member: " + need)
		}
	}
	if strings.Contains(recovery, "SendMessage(") {
		add("5-D.7 must reach a member only through member-run, never a bare SendMessage")
	}

	// parallel shape and isolated groups (Task 10)

	// lets-20q63: parallel by default, with a fallback and a cap.
	for _, need := range []string{"Parallel where the plan allows it.", "**Files-disjoint gate across groups:**", "file-disjoint is not independence", "`one implementer: {why}`", "At most three implementers run at once", "older than 2.45"} {
		if !strings.Contains(split, need) {
			add("Step 4.6 must group chunks behind a files-disjoint gate, with a fallback and a cap: " + need)
		}
	}
	for _, need := range []string{"MODE: {solo | isolated | pipelined}", "CALLER_TOPLEVEL:", "MAIN_ROOT:", "BASE: {base sha}", "carry `MODE: isolated` and no base instruction"} {
		if !strings.Contains(dispatch, need) {
			add("the isolated brief must carry BASE, CALLER_TOPLEVEL and MAIN_ROOT, and a NEXT no base instruction: " + need)
		}
	}
	if !strings.Contains(dispatch, "isolation=worktree name=impl-{RUN}-{group}") {
		add("an isolated group must be spawned through member-run with isolation=worktree")
	}
	integrateAt := strings.Index(review, "lets integrate --from ")
	acceptAt := strings.Index(review, "- **Accept** ->")
	if integrateAt < 0 || acceptAt < 0 || integrateAt > acceptAt || !strings.Contains(review, "first takes its patch back out: `lets integrate --revert --patch {patch_path} --json`") {
		add("an isolated chunk must be integrated through lets integrate before Accept, and reverted on a reject")
	}
	if !strings.Contains(review, "`{since}` is the group's integrated_source, or its base") {
		add("lets integrate --since must read the group's integrated_source")
	}
	completion := sectionSpan(exec, "### 5-D.9 Completion")
	if !strings.Contains(completion, "compare its `integrated_source` with the tip of its `agent_branch`") || !strings.Contains(completion, "only on the user's yes") {
		add("an agent branch and worktree may be removed only when integrated_source is its tip, and only on the user's yes")
	}
	cleanup := between(completion, "**Isolated groups' worktrees.**", "Any mismatch at step 2 or 3")
	if !strings.Contains(cleanup, "record `dismissed: true` and `agent_id: null` in ONE record write, then the call") {
		add("cleanup must record dismissed: true with agent_id: null in one write before the dismiss call")
	}
	dismissAt, removeAt, deleteAt := strings.Index(cleanup, "`op=dismiss` FIRST"), strings.Index(cleanup, "`git worktree remove {agent_worktree_path}`"), strings.Index(cleanup, "`git branch -D {agent_branch}`")
	if dismissAt < 0 || removeAt < dismissAt || deleteAt < removeAt || strings.Count(cleanup, "git rev-parse {agent_branch}") < 2 || !strings.Contains(cleanup, "never with `--force`") || strings.Contains(cleanup, "remove --force") {
		add("cleanup must dismiss first, re-check the tip before the worktree remove and before the branch delete, and never force the remove")
	}
	if !strings.Contains(sectionSpan(exec, "### 5-D.7 Recovery (a run record exists)"), "its group's `to_land`, as **When an implementer is free** says, never the branch tip") {
		add("an isolated replacement must land only the reported commit_sha values, never the branch tip")
	}
	// pipelined run (Task 10b)

	if !strings.Contains(sectionSpan(exec, "## Step 4.7: Launch plan (proposal)"), "the run's commit policy, `pipelined` or `lead`, which the printed plan names") || !strings.Contains(startGate, "for the implementers' LOCAL commits") {
		add("the launch plan must name the commit policy, and the typed command approves the local commits")
	}
	pipe := between(review, "**Pipelined run (`commit_policy: pipelined`) - review by sha.**", "Check the real tree")
	for _, need := range []string{"the review block is `git show {commit_sha}`", "commit them as your mode's row says", "carries the fix's COMMIT MESSAGE", "a commit the record already holds", "at once when this chunk is the one it is on and no report of it is due", "send it when the agent is free, clearing the flag in the write that records `phase: correcting`. Once", "**Accept makes no commit**", "`git revert --no-edit <sha>`", "never a reset"} {
		if !strings.Contains(pipe, need) {
			add("a pipelined chunk must be reviewed by sha, corrected by an ordinary commit once its agent is free, and never reset: " + need)
		}
	}
	// lets-20q63: a free implementer gets one thing, in this order; a hold is named in the split.
	landAt, dueAt, nextChunkAt := strings.Index(pipe, "land every temporary commit in `to_land`"), strings.Index(pipe, "A correction is due for this agent"), strings.Index(pipe, "send the group's next chunk")
	if landAt < 0 || dueAt < landAt || nextChunkAt < dueAt {
		add("a free implementer: land temporary commits, then a due correction, then the next chunk")
	}
	for _, need := range []string{"Free = no report of it is due, its last chunk (if any) is `complete` or recovered (5-D.7), it left nothing uncommitted, and - for the main implementer - the record holds HEAD", "are all `accepted` or have a clean team check", "the correction is a fix task of the plan instead", "the main implementer gets it before any other pending chunk, and no caller task holds it back", "accepting it accepts both"} {
		if !strings.Contains(pipe, need) {
			add("a free implementer is defined once, a hold ends on a check or an Accept, a landed group's fix is a fix chunk: " + need)
		}
	}
	if !strings.Contains(split, "waits for that chunk's clean team check") {
		add("Step 4.6 must name the hold on a Risk: high chunk")
	}
	if !strings.Contains(review, "Record the chunk's `base` again = `git rev-parse HEAD` now") {
		add("an integrated chunk's base must be the tree it lands on")
	}
	if !strings.Contains(review, "A finding marked `recurring cause` is not patched again") {
		add("the chunk-check loop must stop on a recurring cause (lets-20q63)")
	}
	for _, need := range []string{"every stop there that asks nothing", "Every question to the owner from Step 4 on", "no edit, no commit, no agent report and no check command (a test, a lint, a build) in between"} {
		if !strings.Contains(exec, need) {
			add("a stop must never leave the owner untold: " + need)
		}
	}
	// lets-20q63: an interrupted transition goes on to the right next action, not to the nearest one.
	resumed := sectionSpan(exec, "### 5-D.7 Recovery (a run record exists)")
	for _, need := range []string{"| `correcting` | its id not listed `running` | the amendment may never have been sent.", "this round's saved `correct-` file verbatim", "It is not the round's one nudge.", "never straight to a card", "then the Accept dispatch under the run's `gate_policy`", "then the row above for its phase", "record `review`, then the `review` row", "that an unfinished record holds no chunk for -> add it as chunk `f<n>`", "and clear `correct_pending` on the chunk its `Fixes:` names", "or leaves the run (**Discard the run** below)", "or **Discard the run** below."} {
		if !strings.Contains(resumed, need) {
			add("5-D.7 must take an interrupted transition to its next action: " + need)
		}
	}
	if n := strings.Count(resumed, "| `running` / `correcting` |"); n != 1 {
		add(fmt.Sprintf("5-D.7 must take an interrupted transition to its next action: only the busy row holds both running and correcting, found %d", n))
	}
	for _, need := range []string{"**Discard the run** - the one way to leave an unfinished run", "only on the owner's words", "No implementer may be running", "every chunk not `accepted`, with its phase and its open corrections and findings; every commit in `{RUN_BASE}..HEAD` that is neither an accepted chunk's nor in `known_commits`; for each temporary group its branch and worktree, with the commits past its `integrated_source` (none -> its `base`) and what it holds uncommitted; a caller task recorded `running` or `done` without its `[DONE]`; and the uncommitted files here", "otherwise stop: the next typed `/lets:execute` does", "Ask: input - ask in words whether to leave it all as it is", "dismiss the run's own members, never the team's", "Code, commits, branches and worktrees stay"} {
		if !strings.Contains(resumed, need) {
			add("a run is left only through one discard that shows what is open: " + need)
		}
	}
	if !strings.Contains(exec, "added while `.lets/cache/chunk-{TASK_ID}-{RUN}-*` files of an earlier run exist") {
		add("a new run in the same session must never reuse an earlier run's files")
	}
	if !strings.Contains(exec, "every task is `[DONE]` -> an unfinished run record and `--solo` -> Step 4.5 stops; the owner's message names a fix") {
		add("--solo over an unfinished run stops before a named fix, never two writers")
	}
	if !strings.Contains(review, "and empty `check`, `skeptic` and `domain`") {
		add("a correction round must not start with the earlier round's verdicts")
	}
	if !strings.Contains(review, "`tests in {agent}'s worktree: {passed | deferred to Step 5-F | not run}` - they are not run again here") {
		add("a landed chunk's tests must not run twice, nor pass unrun")
	}
	if !strings.Contains(exec, "or a caller task `done`, with any of its") {
		add("a caller task marked done must be marked in the plan too")
	}
	if strings.Count(exec, "lets notify --cwd ") != 1 {
		add("execute.md must notify the owner of a stop, in one place (lets-20q63)")
	}
	isoPipe := between(pipe, "- **Isolated group.**", "- **Correct** ->")
	srcAt := strings.Index(isoPipe, "1. **Check the source commits**")
	intAt := strings.Index(isoPipe, "2. **Integrate**")
	stagedAt := strings.Index(isoPipe, "3. **Check the staged paths**")
	commitAt := strings.Index(isoPipe, "4. **Only then the lead's commit**")
	if srcAt < 0 || intAt < srcAt || stagedAt < intAt || commitAt < stagedAt || strings.Contains(isoPipe, "committed by the lead at once") ||
		!strings.Contains(isoPipe, "no lead commit; a patch already applied comes back out with `lets integrate --revert --patch {patch_path} --json`") {
		add("an isolated pipelined chunk is checked (source commits, then staged paths) before the lead's commit, never committed at once")
	}
	for _, field := range []string{"commit_policy", "commit_sha", "corrections", "review_sha", "accepted_sha"} {
		if !strings.Contains(record, `"`+field+`":`) {
			add("the run record must list " + field)
		}
	}
	for _, key := range []string{"execute", "agent"} {
		for _, bad := range []string{"rebase -i", "branch -r --contains", "--autosquash"} {
			if strings.Contains(f[key], bad) {
				add(key + " must never carry " + bad)
			}
		}
	}
	rows := map[string]string{}
	for _, line := range strings.Split(f["agent"], "\n") {
		for _, mode := range []string{"solo", "isolated", "pipelined"} {
			if strings.HasPrefix(line, "| `"+mode+"` |") {
				rows[mode] = line
			}
		}
	}
	if !strings.Contains(rows["solo"], "NEVER") || !strings.Contains(rows["pipelined"], "an ordinary commit, never `--fixup`") || !strings.Contains(rows["pipelined"], "carries its COMMIT MESSAGE") || !strings.Contains(rows["isolated"], "a correction is a `git commit --fixup=<that sha>`") || !strings.Contains(rows["pipelined"], "NEVER push") || !strings.Contains(rows["pipelined"], "only in this mode and `isolated`") {
		add("implementer.md must commit only in the pipelined and isolated rows - pipelined with an ordinary commit, isolated with --fixup")
	}

	for _, key := range []string{"execute", "agent"} {
		if strings.Contains(f[key], "reset --hard") {
			add(key + " must never carry reset --hard")
		}
	}
	isolated := ""
	for _, line := range strings.Split(f["agent"], "\n") {
		if strings.HasPrefix(line, "| `isolated` |") {
			isolated = line
		}
	}
	switchAt := strings.Index(isolated, "git switch -C")
	for _, check := range []string{"/.claude/worktrees/agent-", "`CALLER_TOPLEVEL`", "`worktree-agent-`", "`git status --porcelain --untracked-files=all`"} {
		if at := strings.Index(isolated, check); at < 0 || switchAt < 0 || at > switchAt {
			add("implementer.md's isolated row must run every guard check before git switch -C: " + check)
		}
	}
	if !strings.Contains(isolated, "Before EVERY commit re-check") || !strings.Contains(isolated, "still equals the path you verified at spawn") || !strings.Contains(isolated, "still the branch you switched at spawn") || !strings.Contains(isolated, "NEVER push") {
		add("implementer.md's isolated row must re-check the toplevel (the path verified at spawn) and the branch before every commit, and never push")
	}
	if step3 := sectionSpan(skill, "## Step 3: Next / Correct"); !strings.Contains(step3, "with `id=` -> send to the id") || !strings.Contains(skill, "puts the `id` where it says `{agent}`") {
		add("member-run must send to the id the caller passes")
	}
	if !strings.Contains(sectionSpan(skill, "## Step 4: Dismiss"), "`TaskStop(task_id=\"{agent}\")` - the `id` when passed") {
		add("member-run must stop a member by the id the caller passes")
	}

	if strings.Contains(exec, predecessor) || strings.Contains(exec, "chunk-file=") {
		add("execute.md must call member-run with brief-file= - not its predecessor, no chunk-file=")
	}

	agent := f["agent"]
	if !strings.Contains(agent, "REPORT_FILE") {
		add("implementer.md must write its report to the REPORT_FILE its brief names")
	}
	status := sectionSpan(agent, "## Status")
	for _, s := range []string{"`complete`", "`deviation-stopped`", "`blocked`"} {
		if !strings.Contains(status, s) {
			add("implementer.md ## Status must define " + s)
		}
	}
	if !strings.Contains(status, "A failing Verify is never `complete`") {
		add("implementer.md must forbid complete with a failing Verify")
	}
	// lets-20q63: a red or unfinished chunk is never committed, tests run once per written
	// chunk, and a deferred test is never reported as passed.
	for _, need := range []string{"**Commit only a `complete` chunk.**", "`deviation-stopped` and `blocked` commit nothing", "when an AMENDMENT then brings the chunk to `complete`, make the chunk's commit", "Write the whole chunk first.", "and run again only what failed; still not matching", "run only the tests and checks it touches", "`Result: deferred` - never as passed"} {
		if !strings.Contains(agent, need) {
			add("implementer.md must state the lets-20q63 rule: " + need)
		}
	}
	if !strings.Contains(agent, "An AMENDMENT that changes nothing (a report nudge, resend or rehydration) means write the report only: no re-run of Verify beyond what its text asks, and in `pipelined` / `isolated` mode no commit and no fixup.") {
		add("implementer.md must treat a report-only amendment (nudge, resend, rehydration) as write-the-report-only: no extra Verify, no commit, no fixup")
	}
	// lets-mpjhc F15: execute's resume nudge asks the implementer to continue - the
	// report-only rule above must not swallow it.
	if !strings.Contains(agent, "The resume nudge (\"You stopped before your report. Continue chunk ... from where you stopped ...\") is not report-only: continue the chunk from where you stopped, then report.") {
		add("implementer.md must say the resume nudge is not report-only - continue the chunk, then report")
	}
	if !strings.Contains(agent, "NEVER run a command in the background") {
		add("implementer.md must forbid background commands - an idle subagent waiting on its own background task hangs the run")
	}
	for _, old := range []string{"parallel team", "spawned exclusively", "TaskUpdate"} {
		if strings.Contains(agent, old) {
			add("implementer.md must no longer carry the team-only " + strconv.Quote(old))
		}
	}

	stale := []string{
		"after its plan-mode approval",
		"inside it the plan-mode approval is the gate",
		"Execute enters native plan mode",
		"its plan-mode approval is the only code-write approval",
		"native plan mode execution with user approval gates. No subagents",
		"**NEVER edit before the plan-mode approval**",
		"EnterPlanMode",
		"ExitPlanMode",
		"native plan mode",
	}
	for _, key := range []string{"rules", "execute", "plan", "planWorkflow", "claude"} {
		for _, s := range stale {
			if strings.Contains(f[key], s) {
				add(key + " still asserts " + strconv.Quote(s) + " - unscoped, it contradicts the delegated Start gate")
			}
		}
	}
	// lets-o2ahi: inline execute has no Fallback block and names plan mode only to say it is not used
	if strings.Contains(f["execute"], "**Fallback:**") {
		add(`execute still asserts "**Fallback:**" - the inline path has no plan-mode fallback`)
	}
	if rest := strings.ReplaceAll(strings.ToLower(f["execute"]), "no plan mode", ""); strings.Contains(rest, "plan mode") {
		add(`execute still asserts "plan mode" - unscoped, it contradicts the typed-command approval`)
	}
	return p
}

// TestMemberRun pins the delegated /lets:execute contract on the real
// plugin files, then proves each guard can fail: every mutant breaks one
// invariant in memory and must produce a problem naming it.
func TestMemberRun(t *testing.T) {
	read := func(parts ...string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(append([]string{pluginDir(t)}, parts...)...))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	claude, err := os.ReadFile(filepath.Join(pluginDir(t), "..", "..", "CLAUDE.md"))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"skill":          read("skills", "member-run", "SKILL.md"),
		"execute":        read("commands", "execute.md"),
		"agent":          read("agents", "implementer.md"),
		"rules":          read("rules", "lets-rules.md"),
		"plan":           read("commands", "plan.md"),
		"planWorkflow":   read("commands", "plan-workflow.md"),
		"planWorkflowJS": read("skills", "plan-workflow", "plan.workflow.js"),
		"claude":         string(claude),
	}
	for _, problem := range delegatedContractProblems(files) {
		t.Error(problem)
	}

	// n is strings.Replace's count: 1 for one occurrence, -1 when a mutant must rewrite
	// every occurrence for its guard to see the change.
	mutants := []struct {
		name, key, old, repl, want string
		n                          int
	}{
		{"the run-mode question returns", "execute", "Two choices, no question.", "AskUserQuestion(", "ask no run-mode question", 1},
		{"--solo gives way to the team", "execute", "`--solo` - this session, in a team worktree too", "`--solo` - run-scoped implementers", "pick the writer", 1},
		{"--solo starts over a writer", "execute", "while an implementer of this tree is listed `running`, a run in this session stops", "a run in this session starts", "never two writers", 1},
		{"--solo writes over an unfinished run", "execute", "Over an unfinished run record `--solo` stops too, with one line", "Over an unfinished run record `--solo` goes on, with one line", "never two writers", 1},
		{"--step runs without stops", "execute", "-> stop before anything starts with one line: `use --gate per-commit`", "-> the line adds `use --gate per-commit`", "never two writers", 1},
		{"--solo has no way past a stopped run", "execute", "The owner says so -> 5-D.7 **Discard the run**.", "", "never two writers", 1},
		{"correct spawns", "skill", "SendMessage(", "Agent(", "Correct must", 1},
		{"status after the send", "skill", "1. `ListAgents`, before every message.", "1. Check the member before every message.", "before every SendMessage", 1},
		{"execute back on the old skill", "execute", `Skill(skill: "lets:member-run", args: "op=spawn`, "Skill(skill: \"lets:implementer" + "-run\", args: \"op=spawn", "not its predecessor", 1},
		{"a Review gate is dropped", "execute", `header: "Review"`, `header: "Reviewed"`, "Review gates", 1},
		{"files audit becomes a warning", "execute", "**Files audit - a GATE.**", "**Files audit - a WARNING.**", "Files audit as a gate", 1},
		{"files audit drops bare-name resolution", "execute", "a bare name (no `/`) resolves", "a bare name (no `/`) is refused", "resolve paths before it refuses", 1},
		{"bare name always inherits", "execute", "a bare name (no `/`) resolves, in this order: to the directory of the previous path on the same Files line only when the file exists there at BASE or the task creates it there", "a bare name (no `/`) inherits the directory of the previous path on the same Files line", "resolve paths before it refuses", 1},
		{"unresolvable name refuses", "execute", "resolves ambiguously, is a warning", "resolves ambiguously, refuses delegation", "resolve paths before it refuses", 1},
		{"removed-symbol check refuses", "execute", "it never refuses delegation", "it refuses delegation", "warning only", 1},
		{"anchor check adds an option", "execute", "adds no gate and no option", "adds an option", "anchor check", 1},
		{"brief loses CHUNK CHECKS", "execute", "\nCHUNK CHECKS: ", "\nCHECKS: ", "CHUNK CHECKS:", 1},
		{"plan.workflow.js drops Risk in review", "planWorkflowJS", "every task with a commit point states **Risk:** high|low", "every task with a commit point states a risk", "planReviewPrompt", 1},
		{"plan.md drops the Risk template line", "plan", "**Risk:** {high|low}", "**Risk:** {level}", "Risk field", 1},
		{"dispatch respawns every chunk", "execute", `args: "op=next scope=run-{RUN}`, `args: "op=spawn scope=run-{RUN}`, "op=next", 1},
		{"the team route moves after the spawn", "execute", "Before the group's first spawn, " + executeTeamImplRoute, "After the group's first spawn, " + executeTeamImplRoute, "routed before the group's first spawn", 1},
		{"the team implementer is not recorded with team", "execute", "record `agent: <c>-<name>`, `agent_id`, `team: <c>`", "record `agent: <c>-<name>`", "routed before the group's first spawn", 1},
		{"the record forgets the team field", "execute", "`team` - the standing team's callsign when the group's agent is the team's `implementer` member", "`team` - reserved", "describe the group's team field", 1},
		{"5-D.4 dismisses the team member", "execute", "Execute never dismisses a team group's member", "Execute dismisses a team group's member at the end", "never dismisses a team group's member", 1},
		{"the group drops team", "execute", `"dismissed": false, "team": null, "agent_branch"`, `"dismissed": false, "agent_branch"`, "must carry team", 1},
		{"completion dismisses the team member", "execute", "A group whose `team` is set is never dismissed here", "A group whose `team` is set is dismissed here", "never dismisses a team group's member", 1},
		{"--team alias returns", "execute", "`--implementers` - implementer agents:", "`--implementers` (`--team` is a deprecated alias) - implementer agents:", "the --team alias is removed", 1},
		{"--team returns as a plain flag", "execute", "`--implementers` - implementer agents:", "`--implementers` / `--team` - implementer agents:", "the --team alias is removed", 1},
		{"solo becomes a default allocation", "execute", "The main group's agent is `impl-{RUN}`, in this tree", "By default one implementer works in this tree", "never a default allocation", 1},

		{"record drops dismissed", "execute", `"dismissed": false, `, "", "dismissed", 1},
		{"integrated_source moves on a report", "execute", "it moves only after the lead's commit", "it moves on each report", "only after the lead's commit", 1},
		{"bare integrated field", "execute", `"integrated_source": null`, `"integrated": null`, "bare integrated", 1},
		{"addendum heading dropped", "execute", "`## Allowlist addendum`", "`## Extra paths`", "addendum", -1},
		{"a recorded id is never tried", "execute", "otherwise the idle row's path by `id={agent_id}`", "otherwise", "judge liveness by the recorded id", 1},
		{"dismissed member messaged", "execute", "A member recorded `dismissed` is never messaged.", "A member recorded `dismissed` is asked to report.", "never message a dismissed member", 1},

		{"parallel is opt-in again", "execute", "Parallel where the plan allows it.", "Parallel only on request.", "Parallel where the plan allows it", 1},
		{"an unsplittable plan stops", "execute", "`one implementer: {why}`", "a refusal", "`one implementer: {why}`", 1},
		{"parallel on an old git", "execute", "older than 2.45", "very old", "older than 2.45", 1},
		{"no cap on implementers", "execute", "At most three implementers run at once", "Every group runs at once", "At most three", 1},
		{"isolated brief loses CALLER_TOPLEVEL", "execute", "CALLER_TOPLEVEL: {git rev-parse", "TOPLEVEL: {git rev-parse", "CALLER_TOPLEVEL", 1},
		{"no revert on reject", "execute", "first takes its patch back out: `lets integrate --revert --patch {patch_path}", "first takes its patch back out: `git checkout -- {patch_path}", "reverted on a reject", 1},
		{"cleanup without the tip check", "execute", "compare its `integrated_source` with the tip of its `agent_branch`", "look at its `agent_branch`", "integrated_source is its tip", 1},
		{"guard switches first", "agent", "At spawn only, before any edit,", "At spawn only, first `git switch -C <branch> {BASE}`, then before any edit,", "before git switch -C", 1},
		{"reset --hard creeps in", "agent", "NEVER push.", "NEVER push; git reset --hard on a bad start.", "reset --hard", 1},
		{"step 3 sends by name", "skill", "puts the `id` where it says `{agent}`", "puts the name where it says `{agent}`", "send to the id", 1},
		{"dismiss stops by name", "skill", "`TaskStop(task_id=\"{agent}\")` - the `id` when passed", "`TaskStop(task_id=\"{name}\")`", "stop a member by the id", 1},
		{"next drops the id", "execute", `args: "op=next scope=run-{RUN} name={agent} id={agent_id} brief-file=`, `args: "op=next scope=run-{RUN} name={agent} brief-file=`, "carries id={agent_id}", 1},
		{"an analyst loses its id", "execute", "## Step 6: Record Completion", "`Skill(skill: \"lets:member-run\", args: \"op=next scope=run-{RUN} name=explorer-{RUN} brief-file=b report-file=r\")`\n\n## Step 6: Record Completion", "every analyst member-run call", 1},
		{"role line drops lets:actor", "skill", "`lets:actor` -> stop with `role_not_allowed`", "`lets:x` -> stop with `role_not_allowed`", "role_not_allowed", 1},
		{"the resume nudge is report-only", "agent", " The resume nudge (\"You stopped before your report. Continue chunk ... from where you stopped ...\") is not report-only: continue the chunk from where you stopped, then report.", "", "resume nudge", 1},
		{"return drops the id", "skill", "Return: `spawned {agent} on {model}, id {agent_id}`", "Return: `spawned {agent} on {model}`", "Return line", 1},
		{"dismiss keeps agent_id", "execute", "record `dismissed: true` and `agent_id: null` in ONE record write, then the call", "record `dismissed: true` in ONE record write, then the call", "agent_id: null", 1},
		{"who checks forgets Dismissed", "execute", " - passing `dismissed` when the member is recorded dismissed now (a team member line: a `Dismissed: <name>` line by this lead session in the team file's `## 7. Current task`; a run analyst: `analysts.<role>.dismissed`)", "", "Dismissed:", 1},
		{"stop goes by name only", "execute", "`TaskStop(task_id=<the group's agent_id, else {agent}>)`", "`TaskStop(task_id=\"{agent}\")`", "agent_id, else the name", 1},
		{"member-run calls lets members again", "skill", "## Step 1: Model panel", "```bash\nlets members status --scope {scope} --json\n```\n\n## Step 1: Model panel", "no lets members verb", 1},
		{"cleanup deletes before dismissing", "execute", "1. `member-run` `op=dismiss` FIRST", "1. `member-run` `op=dismiss` last", "dismiss first", 1},
		{"cleanup forces the remove", "execute", "then `git worktree remove {agent_worktree_path}` - plain", "then `git worktree remove --force {agent_worktree_path}` - plain", "dismiss first", 1},
		{"replacement integrates the tip", "execute", "its group's `to_land`, as **When an implementer is free** says, never the branch tip", "the branch tip", "commit_sha", 1},
		{"commit guard only checks the caller", "agent", "still equals the path you verified at spawn", "is not the caller's", "verified at spawn", 1},

		{"review reads the tree", "execute", "the review block is `git show {commit_sha}`", "the review block is `git diff HEAD`", "reviewed by sha", 1},
		{"a stopped chunk's own correction waits forever", "execute", "at once when this chunk is the one it is on", "never at once", "once its agent is free", 1},
		{"a second correction replaces a due report", "execute", "at once when this chunk is the one it is on and no report of it is due", "at once when this chunk is the one it is on", "once its agent is free", 1},
		{"a correction lands in a running round", "execute", "send it when the agent is free, clearing the flag", "send it now, clearing the flag", "once its agent is free", 1},
		{"a recurring cause is patched again", "execute", "is not patched again", "is patched again", "stop on a recurring cause", 1},
		{"a stop without a question is silent", "execute", "every stop there that asks nothing", "no other stop", "never leave the owner untold", 1},
		{"the first solo stop is silent", "execute", "no edit, no commit, no agent report and no check command (a test, a lint, a build) in between", "no agent report and no final check in between", "never leave the owner untold", 1},
		{"a caller task blocks the fix it waits for", "execute", ", and no caller task holds it back", "", "defined once", 1},
		{"a stop before the run is silent", "execute", "Every question to the owner from Step 4 on", "Every question to the owner in Step 5", "never leave the owner untold", 1},
		{"an unsent amendment is nudged", "execute", "| `correcting` | its id not listed `running` | the amendment may never have been sent.", "| `correcting` | its id not listed `running` | as `running`.", "to its next action", 1},
		{"a nudge row takes correcting back", "execute", "| `running` | `ListAgents` shows `{agent}` idle", "| `running` / `correcting` | `ListAgents` shows `{agent}` idle", "to its next action", 1},
		{"a resend loses the amendment", "execute", "this round's saved `correct-` file verbatim", "the resume text", "to its next action", 1},
		{"a recovered review always asks", "execute", "never straight to a card", "straight to the card", "to its next action", 1},
		{"a rehydrated report always asks", "execute", "then the row above for its phase", "then render the review gate from it", "to its next action", 1},
		{"a lost commit always asks", "execute", "record `review`, then the `review` row", "record `review` and show the gate again", "to its next action", 1},
		{"a fix is made twice after a cut-off", "execute", "and clear `correct_pending` on the chunk its `Fixes:` names", "", "to its next action", 1},
		{"a tree the run cannot use is a dead end", "execute", "or **Discard the run** below.", "or nothing.", "to its next action", 1},
		{"unknown commits are a dead end", "execute", ", or leaves the run (**Discard the run** below)", "", "to its next action", 1},
		{"a fix task without a chunk is lost", "execute", "holds no chunk for -> add it as chunk `f<n>`", "holds no chunk for -> ignore it", "to its next action", 1},
		{"a discard hides what is open", "execute", "every commit in `{RUN_BASE}..HEAD` that is neither an accepted chunk's nor in `known_commits`; ", "", "through one discard", 1},
		{"a discard forgets a temporary worktree", "execute", " and what it holds uncommitted; a caller", "; a caller", "through one discard", 1},
		{"a discard ends a review silently", "execute", "Ask: input - ask in words whether to leave it all as it is", "say so", "through one discard", 1},
		{"a discard under a running writer", "execute", "No implementer may be running", "An implementer may be running", "through one discard", 1},
		{"a discard starts the next run", "execute", "otherwise stop: the next typed `/lets:execute` does", "then start", "through one discard", 1},
		{"a new run reads an old report", "execute", "files of an earlier run exist", "files exist or not", "never reuse an earlier run's files", 1},
		{"--solo passes an unfinished run with a fix", "execute", "an unfinished run record and `--solo` -> Step 4.5 stops; ", "", "never two writers", 1},
		{"a discard on the session's own idea", "execute", "only on the owner's words. No", "at any time. No", "through one discard", 1},
		{"a new round keeps old verdicts", "execute", "and empty `check`, `skeptic` and `domain`", "", "earlier round's verdicts", 1},
		{"a landed chunk is tested twice", "execute", "- they are not run again here", "- run them again here", "must not run twice", 1},
		{"an unrun test passes at landing", "execute", "{passed | deferred to Step 5-F | not run}", "passed", "nor pass unrun", 1},
		{"a caller task marked done runs again", "execute", "or a caller task `done`, with any of its", "with any of its", "must be marked in the plan too", 1},
		{"the owner is not told", "execute", "\nlets notify --cwd ", "\ntrue ", "must notify the owner", 1},
		{"any parent passes", "execute", "a commit the record already holds", "any commit", "reviewed by sha", 1},
		{"landing after the next chunk", "execute", "land every temporary commit in `to_land`", "note every temporary commit", "a free implementer", 1},
		{"a stopped chunk counts as free", "execute", "it left nothing uncommitted, and", "and", "defined once", 1},
		{"a fixed chunk never closes", "execute", "accepting it accepts both", "it is accepted alone", "defined once", 1},
		{"a hold never ends on an Accept", "execute", "are all `accepted` or have a clean team check", "all have a clean team check", "defined once", 1},
		{"an integrated chunk keeps its old base", "execute", "Record the chunk's `base` again = `git rev-parse HEAD` now", "Keep the chunk's `base`", "the tree it lands on", 1},
		{"no hold on a risky chunk", "execute", "waits for that chunk's clean team check", "goes on", "must name the hold", 1},
		{"the group loses to_land", "execute", `, "to_land": [] }`, " }", "every group of the run record must carry to_land", 1},
		{"record loses waits_for", "execute", `"waits_for": [], `, "", "waits_for", 1},
		{"record loses review_sha", "execute", `"review_sha": null, `, "", "review_sha", 1},
		{"interactive rebase", "agent", "no amend, no rebase, no reset", "no amend, `git rebase -i` to tidy, no reset", "rebase -i", 1},
		{"autosquash restored", "execute", "5-D.8 passed -> read", "5-D.8 passed -> `git rebase --autosquash --no-autostash {start}`, read", "--autosquash", 1},
		{"pipelined row back on --fixup", "agent", "an ordinary commit, never `--fixup`", "`git commit --fixup=<that sha>`", "pipelined with an ordinary commit", 1},
		{"isolated row loses --fixup", "agent", "a correction is a `git commit --fixup=<that sha>`", "a correction is a new commit", "isolated with --fixup", 1},
		{"amendment loses its message", "execute", "carries the fix's COMMIT MESSAGE", "carries nothing", "corrected by an ordinary commit", 1},
		{"isolated pipelined commits at once", "execute", "4. **Only then the lead's commit**", "0. **Committed by the lead at once**", "before the lead's commit", 1},
		{"execute regains the plan-mode Fallback", "execute", "## Step 5: Run inline\n\n", "## Step 5: Run inline\n\n**Fallback:** If `EnterPlanMode` is unavailable, ask.\n\n", "still asserts", 1},
		{"execute re-enters plan mode", "execute", "## Step 5: Run inline\n\n", "## Step 5: Run inline\n\nCall `EnterPlanMode`.\n\n", "still asserts", 1},
		{"unscoped gate sentence returns", "rules", "`/lets:execute`, `/lets:team run`", "`/lets:execute` (after its plan-mode approval)", "still asserts", 1},
		{"a replacement keeps the old report path", "execute", "a replacement never writes an earlier generation's report", "keep the copied lines", "new generation's round-0 REPORT_FILE", 1},
		{"the final text gates the report again", "execute", "EMPTY ones included", "non-empty ones", "EMPTY ones included", 1},
		{"interim notifications conclude a gap", "execute", "op=peek", "op=collect", "EMPTY ones included", -1},
		{"spawn loses REPORT_FILE", "skill", `\nREPORT_FILE: {report-file}"`, `"`, "REPORT_FILE line", 1},
		{"next keeps an earlier REPORT_FILE", "skill", `\nREPORT_FILE: {report-file}\n` + roundFileNote + `"`, `\nREPORT_FILE: {report-file}"`, "replaces any earlier one", 1},
		{"the note rejoins the REPORT_FILE line", "skill", `\nREPORT_FILE: {report-file}\n` + roundFileNote + `"`, `\nREPORT_FILE: {report-file} - ` + roundFileNote + `"`, "replaces any earlier one", 1},
		{"an unfinished chunk is committed", "agent", "**Commit only a `complete` chunk.**", "**Commit every chunk.**", "Commit only a `complete` chunk", 1},
		{"a stopped chunk is committed", "agent", "`deviation-stopped` and `blocked` commit nothing", "`blocked` commits nothing", "`deviation-stopped` and `blocked` commit nothing", 1},
		{"a corrected chunk stays uncommitted", "agent", "make the chunk's commit with the brief's COMMIT MESSAGE", "report it", "make the chunk's commit", 1},
		{"every test repeats after a repair", "agent", "and run again only what failed; still not matching", "and run it again; still not matching", "run again only what failed", 1},
		{"a correction repeats every test", "agent", "run only the tests and checks it touches", "re-run every Verify of the chunk", "run only the tests and checks it touches", 1},
		{"tests run while editing", "agent", "Write the whole chunk first.", "Test as you go.", "Write the whole chunk first", 1},
		{"a deferred test passes", "agent", "`Result: deferred` - never as passed", "`Result: pass`", "`Result: deferred`", 1},
		{"a report-only amendment commits", "agent", "and in `pipelined` / `isolated` mode no commit and no fixup.", "and in `pipelined` / `isolated` mode a fixup as usual.", "report-only amendment", 1},
		{"the nudge goes back to op=next", "execute", `args: "op=correct scope=run-{RUN} name={agent} id={agent_id} correct-file=<that file> report-file={path}")`, `args: "op=next scope=run-{RUN} name={agent} id={agent_id} brief-file=<that file> report-file={path}")`, "never op=next", 1},
		{"the resend goes back to op=next", "execute", "`member-run` `op=correct` with it as `correct-file=`", "`member-run` `op=next` with it", "never op=next", 1},
		{"a nudge advances the round", "execute", "only a correction advances `round`", "every op=correct advances `round`", "keeps the round", 1},
		{"rehydration re-runs the work", "execute", "Do not re-run Verify and do not change the work.", "", "without re-running Verify", 1},
		{"the team check retries an analyst", "execute", "A member-run member is never retried by agent-report", "A member-run member is retried once by agent-report", "never retried by agent-report", 1},
		{"the team check reads its own way again", "execute", `args: "op=receive scope=<the line's scope> `, `args: "op=peek scope=<the line's scope> `, "read each verdict with member-run op=receive", 1},
		{"the anchor check retries its explorer", "execute", `args: "op=receive scope=<callsign> name=<name> id=<agentId> brief-file=<its brief>`, `args: "op=collect scope=<callsign> name=<name> id=<agentId> brief-file=<its brief>`, "never an agent-report retry", 1},
		{"the anchor check may spawn", "execute", "op=route command=execute roles=explorer spawn=no fallback=inline", "op=route command=execute roles=explorer fallback=run", "never an agent-report retry", 1},
		{"the architect is retried", "execute", "read with `op=receive` as the team check reads its members", "read with `op=collect` as the team check reads its members", "never retried", 1},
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
			mutated[m.key] = strings.Replace(files[m.key], m.old, m.repl, m.n)
			for _, problem := range delegatedContractProblems(mutated) {
				if strings.Contains(problem, m.want) {
					return
				}
			}
			t.Errorf("mutant produced no problem containing %q - that guard cannot fail", m.want)
		})
	}
}

// roundFileNote is its own line after the REPORT_FILE line of every NEXT and AMENDMENT
// (the REPORT_FILE line carries only the path): the member holds the earlier rounds'
// lines in its context, so the newest must say it wins.
const roundFileNote = "This round's report file; it replaces any earlier REPORT_FILE."

// executeTeamImplRoute is the solo group's team route (lets-huhsd K6).
const executeTeamImplRoute = "`Skill(skill: \"lets:member-run\", args: \"op=route command=execute roles=implementer fallback=run\")`"

// runMemberCall matches a member-run call template of the execute run's scope:
// op, member name, and the rest of its args.
var runMemberCall = regexp.MustCompile(`args: "op=(next|correct|dismiss) scope=run-\{RUN\} name=([^ "]+)([^"]*)"`)

// memberRunCall matches a member-run Skill call's args, or a member-run op
// written in prose with its role; roleModelPin matches a model named by value in one.
var (
	memberRunCall = regexp.MustCompile("(args: \"op=[^\"]*\"|`op=[^`]*role=[^`]*`|`role=[^`]*`)")
	roleModelPin  = regexp.MustCompile(`model=(opus|fable|sonnet|haiku)\b`)
)

// between returns the text from the heading from up to the heading to - a
// section whose fenced templates hold headings of their own, which sectionSpan
// would end at; "" when either is missing or out of order.
func between(s, from, to string) string {
	a := strings.Index(s, from)
	if a < 0 {
		return ""
	}
	b := strings.Index(s[a:], to)
	if b < 0 {
		return ""
	}
	return s[a : a+b]
}

// soloByDefault matches the solo shape worded as a fixed default - 4.7 applies no
// allocation by default, so no other step may state one.
var soloByDefault = regexp.MustCompile(`(?i)(by default,? (one|a single) implementer|default is (one|a single) implementer)`)

// bareIntegrated matches a record field named integrated rather than integrated_source.
var bareIntegrated = regexp.MustCompile("(\"integrated\"\\s*:|`integrated`)")

// fixedAllocation matches a hardcoded implementer count - the launch plan is
// reasoned per plan, never a fixed rule.
var fixedAllocation = regexp.MustCompile(`(?i)\b(always|every run uses|by default)\s+(\d+|one|two|three|a single)\s+implementers?\b`)

// launchPlanProblems returns every way execute.md breaks the Step 4.7 launch
// plan contract (lets-7dwc1); an empty result means none.
func launchPlanProblems(exec string) []string {
	var p []string
	add := func(s string) { p = append(p, s) }

	const heading = "## Step 4.7: Launch plan (proposal)"
	split := strings.Index(exec, "## Step 4.6: Split the plan (Implementers only)")
	launch := strings.Index(exec, heading)
	start := strings.Index(exec, "### 5-D.2 Start")
	if split < 0 || launch < 0 || start < 0 || split > launch || launch > start {
		add("Step 4.7 must exist between Step 4.6 and the 5-D.2 Start gate")
	}
	lp := sectionSpan(exec, heading)
	for _, choice := range []struct{ name, row string }{
		{"Implementers", "| Implementers | how many, each by its name, and the blocks or chunks each one owns"},
		{"Isolation", "| Isolation | which implementers run isolated"},
		{"Model", "| Model | the model of the implementers spawned in this run: the owner's word, else the `model` cell of the team's implementer row, else `sonnet`"},
		{"Integration order", "| Integration order | the order"},
		{"Pipelined", "| Pipelined | whether"},
		{"Gate policy", "| Gate policy | the level's default"},
	} {
		if !strings.Contains(lp, choice.row) {
			add("the launch plan must name " + choice.name)
		}
	}
	if !strings.Contains(lp, "each with a one-line reason") || !strings.Contains(lp, "| Why ") {
		add("every launch plan choice must carry a one-line reason")
	}
	// each policy with its meaning - the level-default mapping names policies too
	for _, policy := range []string{"`per-commit`", "`high-only`", "`at-end`"} {
		if !strings.Contains(lp, policy+" (") {
			add("the launch plan's gate policy must name " + policy)
		}
	}
	if !strings.Contains(lp, "the level's default (`{LETS_GATES}`: `strict` -> `per-commit`, `standard` / `minimal` -> `at-end`)") {
		add("the launch plan's gate policy must propose the level's default")
	}
	for _, need := range []string{"Risk", "Files audit", "file-disjoint", "dependencies"} {
		if !strings.Contains(lp, need) {
			add("the launch plan must reason from " + need)
		}
	}
	if !strings.Contains(lp, "**The owner's words win.**") {
		add("the launch plan must follow what the owner asked for in words")
	}
	if !strings.Contains(lp, "`pipelined` under `at-end` and `high-only`, `lead` under `per-commit`") {
		add("the launch plan must state the default commit policy per gate policy (lets-20q63)")
	}
	if !strings.Contains(lp, "not a fixed rule") || fixedAllocation.MatchString(lp) {
		add("the launch plan must be reasoned per plan - no fixed allocation rule")
	}
	if !strings.Contains(lp, "Nothing is spawned before Start.") {
		add("nothing may spawn before Start")
	}
	if !strings.Contains(sectionSpan(exec, "## Step 4.5: Choose Execution Mode"), "Step 4.6, Step 4.7, then Step 5-D") {
		add("the Implementers route must pass through Step 4.7")
	}
	return p
}

// TestExecuteLaunchPlan pins the Step 4.7 launch plan on the real execute.md,
// then proves each guard can fail on an in-memory mutant.
func TestExecuteLaunchPlan(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(pluginDir(t), "commands", "execute.md"))
	if err != nil {
		t.Fatal(err)
	}
	exec := string(b)
	for _, problem := range launchPlanProblems(exec) {
		t.Error(problem)
	}

	mutants := []struct{ name, old, repl, want string }{
		{"launch plan moves after Start", "## Step 4.7: Launch plan (proposal)", "## Step 4.8: Launch plan (proposal)", "between Step 4.6"},
		{"integration order dropped", "| Integration order | the order", "| Order | the order", "Integration order"},
		{"reasons dropped", "each with a one-line reason", "each with a value", "one-line reason"},
		{"at-end policy dropped", "or `at-end` (", "or `after` (", "`at-end`"},
		{"launch plan ignores the level", "`standard` / `minimal` -> `at-end`)", "`standard` / `minimal` -> `per-commit`)", "level's default"},
		{"fixed allocation creeps in", "This is reasoning about THIS plan, not a fixed rule", "Always two implementers, not a fixed rule", "no fixed allocation"},
		{"the owner's words are ignored", "**The owner's words win.**", "**Note.**", "asked for in words"},
		{"pipelined is opt-in again", "`pipelined` under `at-end` and `high-only`, `lead` under `per-commit`", "`lead` unless asked", "default commit policy"},
		{"the model is asked again", "else `sonnet`", "else the member-run panel", "must name Model"},
		{"spawn before Start", "Nothing is spawned before Start.", "Spawn when ready.", "nothing may spawn"},
	}
	for _, m := range mutants {
		t.Run(m.name, func(t *testing.T) {
			if !strings.Contains(exec, m.old) {
				t.Fatalf("mutant cannot apply: %q is not in execute.md - update the mutant with the text it guards", m.old)
			}
			for _, problem := range launchPlanProblems(strings.Replace(exec, m.old, m.repl, 1)) {
				if strings.Contains(problem, m.want) {
					return
				}
			}
			t.Errorf("mutant produced no problem containing %q - that guard cannot fail", m.want)
		})
	}
}

// gatePolicyProblems returns every way execute.md breaks the delegated gate
// policy contract (lets-7dwc1); an empty result means none.
func gatePolicyProblems(exec string) []string {
	var p []string
	add := func(s string) { p = append(p, s) }

	picker := sectionSpan(exec, "## Step 4.5: Choose Execution Mode")
	if !strings.Contains(picker, "`--gate <per-commit|high-only|at-end>`") || !strings.Contains(picker, "under `--auto` any `--gate` value other than `at-end` is REFUSED") {
		add("--gate must name the three values and be refused under --auto unless at-end")
	}
	if n := strings.Count(exec, "| gate_policy | risk |"); n != 1 {
		add(fmt.Sprintf("the gate policy must dispatch from exactly one table, found %d", n))
	}
	review := between(exec, "### 5-D.5 Review - one report at a time", "### 5-D.6 ")
	if !strings.Contains(review, "**Accept dispatch - the ONE table.**") {
		add("the dispatch table must live in 5-D.5")
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(review, "\n") {
		cells := strings.Split(line, "|")
		if len(cells) != 9 {
			continue
		}
		policy := strings.TrimSpace(cells[1])
		name := ""
		for _, v := range []string{"per-commit", "high-only", "at-end"} {
			if strings.HasPrefix(policy, "`"+v+"`") {
				name = v
			}
		}
		if name == "" {
			continue
		}
		seen[name] = true
		risk, check, skeptic := strings.TrimSpace(cells[2]), strings.TrimSpace(cells[3]), strings.TrimSpace(cells[4])
		if check != "yes" {
			add("the CHECK must run in every row, not in " + name + " / " + risk)
		}
		if (strings.Contains(risk, "high") || risk == "any") && !strings.HasPrefix(skeptic, "yes") {
			add("the skeptic must run on Risk high or missing in every policy, not in " + name + " / " + risk)
		}
		if strings.Contains(policy, "(default)") {
			add("no row of the dispatch table may be marked (default) - the level picks it: " + name)
		}
	}
	if !strings.Contains(review, "Default: `per-commit` at `strict`, `at-end` at `standard` / `minimal`; `--gate` overrides.") {
		add("the default policy line must map strict to per-commit and standard / minimal to at-end, with --gate overriding")
	}
	for _, v := range []string{"per-commit", "high-only", "at-end"} {
		if !seen[v] {
			add("the dispatch table must carry a row for " + v)
		}
	}
	for _, need := range []string{"a new policy is a new row, never a new code path", "The skeptic runs whenever Risk is high or missing, in every policy.", "**Hard stops and deviations halt at once in every policy**, `at-end` included"} {
		if !strings.Contains(review, need) {
			add("5-D.5 must state: " + need)
		}
	}
	for _, call := range memberRunCall.FindAllString(exec, -1) {
		if roleModelPin.MatchString(call) {
			add("a member-run call pins a model by name - roles inherit the session model; only the implementer's panel-chosen model=<m> is passed: " + call)
		}
	}
	team := between(review, "**Who checks.**", "- **CHECK**")
	if strings.Contains(exec, "`worktree.team`") {
		add("the team check must read the info envelope's top-level team field, never worktree.team")
	}
	for _, need := range []string{"the top-level `team` field set", "op=route command=execute roles=explorer,skeptic fallback=run", "`explorer-{RUN}` / `skeptic-{RUN}`"} {
		if !strings.Contains(team, need) {
			add("in a team worktree the team check must route through member-run op=route (fallback=run) before the run's own explorer / skeptic: " + need)
		}
	}
	const guardian = "### 5-D.8 Scope guardian (`at-end` and `high-only`)"
	if at := strings.Index(exec, guardian); at < 0 || at > strings.Index(exec, "### 5-D.9 Completion") {
		add("the 5-D.8 scope guardian must precede the 5-D.9 Completion")
	}
	if !strings.Contains(sectionSpan(exec, guardian), "**An open REQUIRED scope proposal stops here.**") {
		add("5-D.8 must stop on an open REQUIRED scope proposal")
	}
	// lets-20q63: a printed summary, no Accept card; the record outlives the run for a correction.
	summary := between(exec, "## Step 6: Record Completion", "```bash")
	for _, need := range []string{"**Final summary (both writers).** Print, ask nothing:", "is never shown as clean", "**A correction in words** after it.", "first add the fix to the plan as `### Task F<n>: {the fix}` - after the last open `### Task F<n>`, else above the first task without `[DONE]`, else last", "A typed `--gate` applies from here on, for every writer", "Ask: gate commit-new-file first (under `--auto` that is a halt)", "neither the original plan nor the owner named -> Ask: gate commit-new-file first", "whoever writes them", "its `fixes` = the chunk its `Fixes:` names", "a new run with its own Start", "nothing here pushes", "\nHead: {short sha}\nCommits:\n", "\nDeviations: ", "\nFinal checks: ", "\nOpen points: "} {
		if !strings.Contains(summary, need) {
			add("Step 6 must print the final summary for both writers: " + need)
		}
	}
	if !strings.Contains(exec, "A `[DONE]` caller task is recorded `state: done`") {
		add("a caller task done before the run must not hold it")
	}
	if !strings.Contains(exec, "show it in the table with Owner `done`, and never dispatch or run it.") {
		add("the split must never dispatch a [DONE] task again")
	}
	if !strings.Contains(exec, "otherwise delete the record and go on as if there were none") {
		add("a finished run's record is deleted by the next /lets:execute, not by completion")
	}
	record := sectionSpan(exec, "### 5-D.3 Run record")
	for _, need := range []string{`"gate_policy": "at-end"`, "the resolved value the typed command approved", "`accepted_by` is `owner` or `team`", `"committed_by":`} {
		if !strings.Contains(record, need) {
			add("the run record must hold " + need)
		}
	}
	if !strings.Contains(sectionSpan(exec, "### 5-D.2 Start - the one code-write approval"), "explicit, recorded approval for the lead's commits") {
		add("the typed command must be the owner's recorded approval for the lead's commits")
	}
	return p
}

// TestExecuteGatePolicy pins the gate policy of a delegated run on the real
// execute.md, then proves each guard can fail on an in-memory mutant.
func TestExecuteGatePolicy(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(pluginDir(t), "commands", "execute.md"))
	if err != nil {
		t.Fatal(err)
	}
	exec := string(b)
	for _, problem := range gatePolicyProblems(exec) {
		t.Error(problem)
	}

	mutants := []struct{ name, old, repl, want string }{
		{"--gate allowed under --auto", "under `--auto` any `--gate` value other than `at-end` is REFUSED", "under `--auto` any value is accepted", "refused under --auto"},
		{"second dispatch table", "**Accept dispatch - the ONE table.**", "| gate_policy | risk |\n**Accept dispatch - the ONE table.**", "exactly one table"},
		{"skeptic skipped for at-end high", "| `at-end` | high / missing | yes | yes |", "| `at-end` | high / missing | yes | no |", "skeptic must run"},
		{"CHECK skipped", "| `high-only` | low | yes | no |", "| `high-only` | low | no | no |", "CHECK must run"},
		{"standard default loses at-end", "Default: `per-commit` at `strict`, `at-end` at `standard` / `minimal`;", "Default: `per-commit` at `strict`, `per-commit` at `standard` / `minimal`;", "default policy line"},
		{"strict default loses per-commit", "Default: `per-commit` at `strict`", "Default: `at-end` at `strict`", "default policy line"},
		{"a row marked default returns", "| `per-commit` | any |", "| `per-commit` (default) | any |", "marked (default)"},
		{"record keeps a fixed default", `"gate_policy": "at-end"`, `"gate_policy": "per-commit"`, "the run record must hold"},
		{"at-end no longer halts", "**Hard stops and deviations halt at once in every policy**", "**Deviations wait for the run review**", "Hard stops"},
		{"scope guardian dropped", "### 5-D.8 Scope guardian (`at-end` and `high-only`)", "### 5-D.8 Wrap-up", "5-D.8 scope guardian"},
		{"a REQUIRED proposal slips by", "**An open REQUIRED scope proposal stops here.**", "**Proposals go on.**", "REQUIRED scope proposal"},
		{"a gap looks clean", "is never shown as clean.", "is listed last.", "print the final summary"},
		{"a session names its own new file", "Ask: gate commit-new-file first (under `--auto` that is a halt)", "it is named now", "print the final summary"},
		{"a late fix belongs to no task", "first add the fix to the plan as `### Task F<n>: {the fix}`", "edit here", "print the final summary"},
		{"a delegated late fix stays out of the plan", "whoever writes them", "in a run of this session", "print the final summary"},
		{"a second late fix takes the first one's work", "after the last open `### Task F<n>`, else above", "above", "print the final summary"},
		{"a late fix runs after what needs it", "above the first task without `[DONE]`, else last", "last", "print the final summary"},
		{"a late fix ignores a typed gate", "A typed `--gate` applies from here on, for every writer", "The gate stays", "print the final summary"},
		{"a fix chunk loses its link", "its `fixes` = the chunk its `Fixes:` names", "its own risk", "print the final summary"},
		{"a late fix has nobody to send to", "a new run with its own Start", "send it", "print the final summary"},
		{"the summary loses its form", "\nOpen points: ", "\nNotes: ", "print the final summary"},
		{"a finished caller task holds the run", "A `[DONE]` caller task is recorded `state: done`", "A `[DONE]` caller task stays `pending`", "must not hold it"},
		{"a finished chunk is dispatched again", "and never dispatch or run it.", "and dispatch it.", "never dispatch a [DONE] task again"},
		{"the record blocks the next run", "otherwise delete the record and go on as if there were none", "otherwise resume it", "a finished run's record"},
		{"extension point lost", "a new policy is a new row, never a new code path", "a new policy gets its own step", "new row"},
		{"skeptic pinned to a model", "`role=lets:skeptic`", "`role=lets:skeptic model=opus`", "pins a model"},
		{"team read from worktree.team", "the top-level `team` field set", "`worktree.team` set", "top-level team"},
		{"team explorer not reused", "op=route command=execute roles=explorer,skeptic fallback=run", "op=spawn scope=run-{RUN}", "op=route"},
		{"accepted_by loses team", "`accepted_by` is `owner` or `team`", "`accepted_by` is `owner`", "accepted_by"},
	}
	for _, m := range mutants {
		t.Run(m.name, func(t *testing.T) {
			if !strings.Contains(exec, m.old) {
				t.Fatalf("mutant cannot apply: %q is not in execute.md - update the mutant with the text it guards", m.old)
			}
			for _, problem := range gatePolicyProblems(strings.Replace(exec, m.old, m.repl, 1)) {
				if strings.Contains(problem, m.want) {
					return
				}
			}
			t.Errorf("mutant produced no problem containing %q - that guard cannot fail", m.want)
		})
	}
}

// lets-x2z9a Task 7: the narrowed deviation stop. execute.md and the implementer
// say what core's deviation stop says - own failures, moved anchors and a test
// file a Verify needs are fixed, noted as **Deviation** and the run continues;
// only a change of approach the team cannot settle stops. The one path a
// deviation adds is that test file: it enters the chunk's allowlist through the
// addendum, every check reads the one amended allowlist, and any other path is
// still refused. The isolated cleanup is `gate destroy` at every level; minimal
// skips it and reports what it kept.
var deviationNeedles = []struct{ key, section, name, needle string }{
	{"rules", "", "core says fix, note, continue", "Own failures, moved anchors, an unplanned test file a Verify needs: fix, write a `**Deviation:**` note, continue - at every level."},
	{"execute", "", "execute Step 5 fixes and notes", "**Not a stop, at any level** (the core rules' deviation stop): your own failures"},
	{"execute", "", "execute Step 5 stops only on an unsettled approach", "A deviation is a change of the plan's approach the team cannot settle"},
	{"execute", "", "the brief names the one self-added path", "The one path you may add yourself is a test file a Verify needs: name it in your report's **Deviation (resolved)** block."},
	{"execute", "", "the brief skeleton carries the resolved block", "**Deviation (resolved)** (complete only, when you fixed a deviation yourself) - Differed / Done / Path added"},
	{"execute", "", "a resolved test file is amended into the allowlist", "that path is a test file the chunk's Verify runs (the one path the core deviation stop lets an executor add) -> before any check below, append `- {chunk}: {path} - by: deviation - {what differed}` under the plan file's `## Allowlist addendum`"},
	{"execute", "", "the amendment asks nobody", "add the path to its `allowlist` - no architect and no owner question"},
	{"execute", "", "every check reads the one amended allowlist", "Every check of the chunk then reads that ONE amended allowlist: the tree check and Accept staging, the pipelined source-commit check, the isolated source-commit and staged-path checks, a Correct and 5-D.7 Recovery."},
	{"execute", "", "an unrelated path is still refused", "Any other path - not a test file, or one no Verify of the chunk runs - is not added: it stays outside the allowlist and is refused."},
	{"execute", "", "pipelined commits read the amended allowlist", "Every file they touch must be in the chunk's allowlist (the amended one - a resolved deviation's test file included)"},
	{"execute", "", "isolated source commits read the amended allowlist", "every changed path is in the chunk's amended allowlist"},
	{"execute", "", "isolated staged paths read the amended allowlist", "every one inside the amended allowlist, nothing else changed"},
	{"execute", "", "the tree check reads the amended allowlist", "every listed path must be in the chunk's (amended) allowlist"},
	{"execute", "", "Accept stages the amended allowlist", "stage exactly the chunk's amended allowlist paths"},
	{"execute", "", "recovery reads the amended allowlist", "lists only paths of the chunk's amended allowlist"},
	{"execute", "### 5-D.9 Completion", "cleanup is gate destroy at every level", "Equal -> Ask: gate destroy - it asks at every level, in words, naming the branch and the worktree; only on the user's yes"},
	{"execute", "### 5-D.9 Completion", "completion keeps the worktrees and reports them", "asks nothing: it keeps the worktree and the branch, and the summary names each with the commands that remove it"},
	{"agent", "", "the implementer fixes, notes, continues", "**Fix, note, continue** (the core rules' deviation stop, at every level)"},
	{"agent", "", "the implementer adds only the test file", "The test file is the ONLY path you may add yourself."},
	{"agent", "", "pipelined / isolated: the implementer never commits the test file", "**In `pipelined` / `isolated` mode never commit it:** commit only the paths YOU MAY WRITE ONLY lists, leave the test file uncommitted in the tree"},
	{"agent", "", "the test file is committed only after an owner-approved amendment", "An AMENDMENT that names the path as owner-approved adds it to YOU MAY WRITE ONLY; only then commit it - in `pipelined` mode as a new commit with the AMENDMENT's COMMIT MESSAGE"},
	{"agent", "", "the implementer stops only on an unsettled approach", "A **deviation** is a change of the plan's APPROACH you cannot settle inside the chunk"},
	{"agent", "", "the implementer may write the test file", "plus a test file your Verify needs (named in your report's `**Deviation (resolved)**` block) - no other path."},
	{"agent", "## Status", "complete allows the resolved test file", "only allowed files were touched (plus a test file your Verify needs, named in `**Deviation (resolved)**`)"},
	{"agent", "", "the template has the resolved block for complete", "**Deviation (resolved)** (only for a `complete` report that fixed a deviation itself; omit otherwise)"},
	{"agent", "", "deviation-stopped keeps its options", "- Options: {each option and what it would change - you do not pick one}"},
}

func deviationProblems(f map[string]string) []string {
	var bad []string
	for _, n := range deviationNeedles {
		hay := f[n.key]
		if n.section != "" {
			hay = sectionSpan(hay, n.section)
		}
		if !strings.Contains(hay, n.needle) {
			bad = append(bad, "deviation stop: "+n.name)
		}
	}
	return bad
}

// deviationSampleReport is a `complete` report that fixed a deviation itself, in
// the implementer's template shape.
const deviationSampleReport = "### Chunk: c1\n\n**Status:** `complete`\n\n**Files changed**\n- `cli/x.go` - the change\n- `cli/x_test.go` - the test its Verify needs\n\n**Deviation (resolved)**\n- Differed: the Verify ran a test file the plan did not list\n- Done: created it\n- Path added: `cli/x_test.go`\n\nREPORT-END\n"

func TestMemberRunDeviation(t *testing.T) {
	read := func(parts ...string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(append([]string{pluginDir(t)}, parts...)...))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	files := map[string]string{
		"execute": read("commands", "execute.md"),
		"agent":   read("agents", "implementer.md"),
		"rules":   read("rules", "lets-rules.md"),
	}
	for _, p := range deviationProblems(files) {
		t.Error(p)
	}

	// a complete report carrying the resolved block: its Status line decides
	// (execute 5-D.5), and the block names the path the lead amends in
	statusLine := regexp.MustCompile("(?m)^\\*\\*Status:\\*\\* `([a-z-]+)`")
	if m := statusLine.FindStringSubmatch(deviationSampleReport); m == nil || m[1] != "complete" {
		t.Errorf("sample report: status %v, want complete", m)
	}
	resolved := sectionSpan(deviationSampleReport, "**Deviation (resolved)**")
	if !strings.Contains(resolved, "Path added: `cli/x_test.go`") {
		t.Errorf("sample report: the resolved block must name the added path, got %q", resolved)
	}
	if !strings.Contains(files["execute"], "`status` and `reason` come from its **Status** line") {
		t.Error("execute 5-D.5 must read a report's status from its Status line, so a complete report with a resolved block stays complete")
	}

	mutants := []struct{ name, key, old, repl, want string }{
		{"core-blind execute stops on every failure", "execute", "**Not a stop, at any level** (the core rules' deviation stop): your own failures", "Every failure stops: your own failures", "execute Step 5 fixes and notes"},
		{"any path is amended in", "execute", "that path is a test file the chunk's Verify runs (the one path the core deviation stop lets an executor add)", "that path is anything the agent added", "a resolved test file is amended into the allowlist"},
		{"the amendment asks the owner", "execute", "no architect and no owner question", "after the owner's yes", "the amendment asks nobody"},
		{"an unrelated path is accepted", "execute", "it stays outside the allowlist and is refused.", "it is amended in too.", "an unrelated path is still refused"},
		{"isolated checks ignore the amendment", "execute", "every changed path is in the chunk's amended allowlist", "every changed path is in the chunk's allowlist", "isolated source commits read the amended allowlist"},
		{"Accept stages the original list", "execute", "stage exactly the chunk's amended allowlist paths", "stage exactly the chunk's allowlist paths", "Accept stages the amended allowlist"},
		{"completion removes the worktree unasked", "execute", "it keeps the worktree and the branch, and the summary names each", "it removes the worktree and the branch, and the summary names each", "completion keeps the worktrees"},
		{"cleanup asks only at strict", "execute", "Equal -> Ask: gate destroy - it asks at every level,", "Equal -> it asks at `strict` only:", "cleanup is gate destroy at every level"},
		{"pipelined implementer commits the test file", "agent", "**In `pipelined` / `isolated` mode never commit it:**", "**In `pipelined` / `isolated` mode commit it with the chunk:**", "never commits the test file"},
		{"the test file committed without the owner", "agent", "An AMENDMENT that names the path as owner-approved adds it to YOU MAY WRITE ONLY; only then commit it", "Commit it at once", "only after an owner-approved amendment"},
		{"the implementer adds any path", "agent", "The test file is the ONLY path you may add yourself.", "You may add any path you need.", "the implementer adds only the test file"},
		{"the template loses the resolved block", "agent", "**Deviation (resolved)** (only for a `complete` report that fixed a deviation itself; omit otherwise)", "", "the template has the resolved block"},
		{"deviation-stopped picks an option", "agent", "- Options: {each option and what it would change - you do not pick one}", "- Options: {the option you picked}", "deviation-stopped keeps its options"},
	}
	for _, m := range mutants {
		t.Run(m.name, func(t *testing.T) {
			if !strings.Contains(files[m.key], m.old) {
				t.Fatalf("mutant cannot apply: %q is not in %s - update the mutant with the text it guards", m.old, m.key)
			}
			mutated := map[string]string{}
			for k, v := range files {
				mutated[k] = v
			}
			mutated[m.key] = strings.Replace(files[m.key], m.old, m.repl, 1)
			for _, p := range deviationProblems(mutated) {
				if strings.Contains(p, m.want) {
					return
				}
			}
			t.Errorf("mutant %q was not caught (want a problem naming %q)", m.name, m.want)
		})
	}
}

// lets-x2z9a Task 8, lets-20q63: Start is a printed statement for every
// /lets:execute the owner typed; member-run documents its fallbacks; a solo
// implementer goes on over a tree dirty only outside its brief.
var typedStartNeedles = []struct{ key, section, name, needle string }{
	{"execute", "### 5-D.2 Start - the one code-write approval", "only the owner's typed command starts a run", "One that came from a peer, an agent, a plan or a file is not an approval: say so and stop."},
	{"execute", "### 5-D.2 Start - the one code-write approval", "the launch plan is printed with the resolved gate policy", "Print the Step 4.7 launch plan, the Step 4.6 split table and its warnings, then one line `Start: {the typed command} - launching as shown, gate policy {gate_policy} ({fixed by --gate | kept from the finished run | the level's default})`"},
	{"execute", "### 5-D.2 Start - the one code-write approval", "the record names the typed command as the approval", "`approval` = the typed command. It is the owner's explicit, recorded approval for the lead's commits"},
	{"execute", "### 5-D.2 Start - the one code-write approval", "per-commit still reviews each commit", "Under `per-commit` the Review gate still comes before every commit on the task branch."},
	{"execute", "### 5-D.3 Run record", "approval holds the typed command", "`approval` is the typed command verbatim"},
	{"skill", "## Fallbacks", "a member that ignores its brief falls back to a background implementer", "run the SAME brief through an unnamed background implementer"},
	{"skill", "## Fallbacks", "a background agent resumes by its id", "**Resume a background agent** by `SendMessage` to the id its `Agent` call returned"},
	{"skill", "## Fallbacks", "planted defects have one owner per file", "one owner per file - two members never plant into or fix the same file at once; plants in a shared file run one after another"},
	{"agent", "## Process", "a tree dirty with brief files still blocks", "A listed path your brief lets you write (YOU MAY WRITE ONLY) -> `Status: blocked` (\"tree not clean at start\")"},
	{"agent", "## Process", "a tree dirty only outside the brief goes on", "Listed paths that are all outside the brief AND named on the brief's `PRE-EXISTING:` line -> another writer's work: note them, never edit, stage or commit them, and go on."},
}

func typedStartProblems(f map[string]string) []string {
	var bad []string
	for _, n := range typedStartNeedles {
		if !strings.Contains(sectionSpan(f[n.key], n.section), n.needle) {
			bad = append(bad, "typed start / members: "+n.name)
		}
	}
	if strings.Contains(sectionSpan(f["execute"], "### 5-D.2 Start - the one code-write approval"), "AskUserQuestion(") {
		bad = append(bad, "typed start / members: Start is printed and asks nothing")
	}
	return bad
}

func TestExecuteTypedStart(t *testing.T) {
	read := func(parts ...string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(append([]string{pluginDir(t)}, parts...)...))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	files := map[string]string{
		"execute": read("commands", "execute.md"),
		"skill":   read("skills", "member-run", "SKILL.md"),
		"agent":   read("agents", "implementer.md"),
	}
	for _, p := range typedStartProblems(files) {
		t.Error(p)
	}
	mutants := []struct{ name, key, old, repl, want string }{
		{"a peer's command starts a run", "execute", "is not an approval: say so and stop.", "starts the run too.", "only the owner's typed command"},
		{"typed run prints nothing", "execute", "Print the Step 4.7 launch plan, the Step 4.6 split table and its warnings, then one line", "Then one line", "the launch plan is printed"},
		{"record forgets the typed approval", "execute", "`approval` = the typed command. It is", "no approval. It is", "names the typed command"},
		{"typed per-commit skips reviews", "execute", "Under `per-commit` the Review gate still comes before every commit on the task branch.", "Under `per-commit` commits need no review.", "per-commit still reviews"},
		{"the typed path asks a card", "execute", "and spawn. No question:", "and ask.\n\n```\nAskUserQuestion(\n```\n\nNo question:", "asks nothing"},
		{"no background fallback", "skill", "run the SAME brief through an unnamed background implementer", "give up", "background implementer"},
		{"two planters share a file", "skill", "one owner per file - two members never plant into or fix the same file at once", "any member may plant into any file", "one owner per file"},
		{"brief files no longer block", "agent", "A listed path your brief lets you write (YOU MAY WRITE ONLY) -> `Status: blocked`", "A listed path your brief lets you write -> note it", "brief files still blocks"},
		{"any dirt is fine", "agent", "Listed paths that are all outside the brief AND named on the brief's `PRE-EXISTING:` line", "Any listed path", "only outside the brief goes on"},
	}
	for _, m := range mutants {
		t.Run(m.name, func(t *testing.T) {
			if !strings.Contains(files[m.key], m.old) {
				t.Fatalf("mutant cannot apply: %q is not in %s - update the mutant with the text it guards", m.old, m.key)
			}
			mutated := map[string]string{}
			for k, v := range files {
				mutated[k] = v
			}
			mutated[m.key] = strings.Replace(files[m.key], m.old, m.repl, 1)
			for _, p := range typedStartProblems(mutated) {
				if strings.Contains(p, m.want) {
					return
				}
			}
			t.Errorf("mutant %q was not caught (want a problem naming %q)", m.name, m.want)
		})
	}
}
