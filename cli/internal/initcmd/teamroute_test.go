package initcmd

import (
	"path/filepath"
	"strings"
	"testing"
)

// lets-mpjhc / lets-kwd6e: a standing team's members are addressed by the agent id
// each spawn records in the team file's `## 7` (`Member:` lines), the roster
// question lives in team.md Step M6 and is asked once per team (lets-huhsd), M5
// reads a member's round through member-run op=receive, and protocol/agents.md
// `## Team mode` is the caller contract every team-mode dispatch points to.
// teamRouteProblems reads only its argument, so TestTeamRoute feeds it in-memory
// mutants and proves each guard can fail.
//
// Re-verify with `-count=1`: Go's test cache does not track files reached via
// ../../../plugins/.

// teamLineForms are the `## 7` line forms templates/team.md defines; member-run and
// team.md must spell them the same way (Reports: is the template's and team.md's only).
var teamLineForms = []string{
	"`Member: <name> = <agentId> lets:<role> (lead <session6>)`",
	"`Member: <name> = gone (lead <session6>)`",
	"`Dismissed: <name> (lead <session6>)`",
}

const (
	m1Record        = "8. **Record.** Append `Member: <name> = <agentId> lets:<role> (lead <session6>)` to `## 7`"
	m16Address      = "A teammate's address is its agent id - the latest `Member: <name> = <agentId> lets:<role> (lead <session6>)` line in the team file's `## 7`. Re-read `## 7` right before you send"
	m1Joining       = "**Joining mid-task.** The team file's `## 7` names a task whose plan"
	m1PlanReview    = "`Your first round is a PLAN-mode review of <plan path> as <role>: after the STATUS line, write your findings to REPORT_FILE.`"
	m1RowAfterSpawn = "after a SUCCESSFUL spawn (item 8 recorded its `Member:` line), append `| <name> | <role> | lets:<role> | <model> | |` to `## 3`"
	m6Heading       = "### Step M6: Roster question (`members`)"
	m6Unattended    = "the current turn is a `/loop` iteration or a scheduled agent's turn"
	m6LeadOnly      = "append the line `Roster: lead only (<YYYY-MM-DD>)` under the table"
	m6NoMarker      = "The answer spawns nothing and writes no `Members asked:` line"
	m6Question      = `question: "Which roles does team {team} have? Members are spawned when a command first needs them."`
	agentsSpawn     = "A `spawn` line -> `Skill(skill: \"lets:member-run\", args: \"op=spawn scope=<c> name=<name> role=lets:<role> brief-file=<brief> report-file=<path>\")`"
	routeCall       = `Skill(skill: "lets:member-run", args: "op=route`
	oldLiveRule     = "a name is live when `listagents` lists `<c>-<name>`"
)

// lineStarting returns the first line of s that starts with prefix ("" when none).
func lineStarting(s, prefix string) string {
	for _, l := range strings.Split(s, "\n") {
		if strings.HasPrefix(l, prefix) {
			return l
		}
	}
	return ""
}

func teamRouteProblems(f map[string]string) []string {
	var p []string
	add := func(s string) { p = append(p, s) }
	team := f["team"]

	// M1: the spawn is recorded by id, after the call.
	m1 := sectionSpan(team, "### Step M1: One Member (`spawn <role> [name]`)")
	spawn, record := strings.Index(m1, `Skill(skill: "lets:member-run", args: "op=spawn `), strings.Index(m1, m1Record)
	if spawn < 0 || record < spawn || !strings.Contains(m1, "the agentId from member-run's return") {
		add("team.md M1 must record `Member: <name> = <agentId> lets:<role> (lead <session6>)` in ## 7 after the spawn, with the id member-run returned")
	}
	if !strings.Contains(between(m1, "6. **Brief.**", "7. **Spawn.**"), m16Address) {
		add("team.md M1.6 brief must name the latest Member: line in ## 7 as a teammate's address, re-read before a send")
	}

	// lets-huhsd K24: a member spawned mid-task reviews the plan in its spawn brief (no
	// second send), and the typed spawn of a new role writes its roster row on success.
	item6, item7 := strings.Index(m1, "6. **Brief.**"), strings.Index(m1, "7. **Spawn.**")
	join := strings.Index(m1, m1Joining)
	if join < 0 || item6 < 0 || item7 < 0 || join < item6 || join > item7 || !strings.Contains(m1, m1PlanReview) || !strings.Contains(m1, "no question, no second send") {
		add("team.md M1 item 6 must carry Joining mid-task (a PLAN-mode review in the spawn brief, no second send) before item 7 Spawn")
	}
	if join >= 0 && item7 > join && strings.Contains(m1[join:item7], "op=next") {
		add("team.md M1 Joining mid-task sends nothing with op=next - the spawn round is busy")
	}
	item9 := lineStarting(m1, "9. **New role.**")
	if !strings.Contains(item9, m1RowAfterSpawn) || !strings.Contains(item9, "no question") || strings.Contains(item9, "only on the lead's OK") || !strings.Contains(item9, "A refused or failed spawn (`role_not_allowed`, an error) writes no row.") {
		add("team.md M1 item 9 must append the roster row after a SUCCESSFUL spawn, with no question, and write no row on a failed spawn")
	}
	if strings.Contains(team, "Available roles") || !strings.Contains(lineStarting(m1, "1. **Role.**"), "the roles of `protocol/roles.md` `## Team flow`") {
		add("team.md M1 item 1 must point at protocol/roles.md ## Team flow, not the deleted Available roles")
	}

	// M5: op=receive only.
	m5 := sectionSpan(team, "### Step M5: Member reports")
	if !strings.Contains(m5, `Skill(skill: "lets:member-run", args: "op=receive `) || strings.Contains(m5, "op=peek") || strings.Contains(m5, "op=collect") {
		add("team.md M5 must read a member's round through member-run op=receive, with no op=peek / op=collect of its own")
	}

	// M6 (lets-huhsd): the roster question - once per team, spawns nothing, writes no Members asked:.
	m6 := sectionSpan(team, m6Heading)
	chosen, unattended, ask := lineStarting(m6, "1. The team file's `## 3. Roster` holds a row besides `lead`, or a `Roster: lead only` line"), lineStarting(m6, "2. Unattended turn"), lineStarting(m6, "3. Ask.")
	if chosen == "" || !strings.Contains(chosen, "ask nothing") || strings.Index(m6, chosen) > strings.Index(m6, "AskUserQuestion(") {
		add("team.md M6 must ask nothing once the roster is chosen (a member row or a Roster: lead only line) - checked BEFORE asking")
	}
	if !strings.Contains(unattended, m6Unattended) || !strings.Contains(unattended, "ask nothing, write nothing") || !strings.Contains(unattended, "`ROSTER skipped unattended`") {
		add("team.md M6: an unattended current turn asks and writes nothing and answers ROSTER skipped unattended")
	}
	if !strings.Contains(ask, "at `minimal` the `(Recommended)` option below is the answer") || !strings.Contains(m6, m6Question) || !strings.Contains(m6, `header: "Roster"`) || !strings.Contains(m6, "Ask: choice\n```") {
		add("team.md M6 must ask the roster question as a choice (header Roster; minimal answers the Recommended option)")
	}
	for _, label := range []string{`label: "Core roles (Recommended)"`, `label: "Core + roles I name"`, `label: "Lead only"`} {
		if !strings.Contains(m6, label) {
			add("team.md M6 roster question must offer " + label)
		}
	}
	if !strings.Contains(m6, m6LeadOnly) || !strings.Contains(m6, m6NoMarker) || strings.Contains(m6, "append `Members asked:") || strings.Contains(m6, `args: "spawn`) {
		add("team.md M6: the answer writes rows or the Roster: lead only line, spawns nothing and writes no Members asked: line")
	}
	if strings.Contains(m6, routeCall) || !strings.Contains(m6, "It never calls `op=route` and spawns nothing") {
		add("team.md M6 never calls member-run op=route and spawns nothing")
	}
	if strings.Contains(team, "members restore") || strings.Contains(team, "Members question") {
		add("team.md: members restore and the Members question are gone (lets-huhsd)")
	}
	if !strings.Contains(sectionSpan(team, "### Step M2: The Whole Roster (`spawn --roster`)"), "No candidate -> spawn nothing and ask nothing") {
		add("team.md M2 must spawn and ask nothing when no roster member is a candidate")
	}
	if l := lineStarting(team, "- `members` -> Step M6"); !strings.Contains(l, "`/lets:start` calls it; not offered in the picker") {
		add("team.md Step 1 must route members to Step M6, called by /lets:start only")
	}
	if !strings.Contains(sectionSpan(team, "### Step M3: Table"), "the table only, no LETS box") {
		add("team.md M3 must render the table without a box when called by another command")
	}

	// The line forms: defined once in the template, spelled the same by member-run and team.md.
	tmpl7 := sectionSpan(f["tmpl"], "\n## 7. Current task\n")
	for _, form := range append(append([]string{}, teamLineForms...), "`Reports: <dir> (lead <session6>)`") {
		if !strings.Contains(tmpl7, form) {
			add("templates/team.md ## 7 must define the line form " + form)
		}
	}
	for _, form := range teamLineForms {
		for _, key := range []string{"member-run", "team"} {
			if !strings.Contains(f[key], form) {
				add(key + " must use the team-file line form " + form + " exactly as templates/team.md defines it")
			}
		}
	}

	// The old liveness rule is gone everywhere.
	for _, key := range []string{"team", "start", "take"} {
		norm := strings.ToLower(strings.ReplaceAll(f[key], "**", ""))
		if strings.Contains(norm, oldLiveRule) || strings.Contains(f[key], "`ListAgents` lists `<c>-<name>`") {
			add(key + ": the old rule \"a name is live when `ListAgents` lists `<c>-<name>`\" must be gone - a member is reachable by its recorded id")
		}
	}

	// protocol/agents.md ## Team mode: the caller contract.
	mode := sectionSpan(f["agents"], "\n## Team mode\n")
	item := func(n string) string { return lineStarting(mode, n+". ") }
	if i1 := item("1"); !strings.HasPrefix(i1, "1. Before a phase's `op=open` / `op=add`: `"+routeCall) {
		add("agents.md ## Team mode item 1 must route before the phase's op=open / op=add")
	}
	if i2 := item("2"); !strings.Contains(i2, "the first member dispatch of a role `{role}`, the next `{role}-2`") || !strings.Contains(i2, "Two members of one role never share a report file") || !strings.Contains(i2, "per `member` or `spawn` line (a member dispatch)") {
		add("agents.md ## Team mode item 2 must give two members of one role distinct report names ({role}, {role}-2)")
	}
	i4 := item("4")
	if !strings.HasPrefix(i4, "4. Before ANY send to a member id this run already holds - a later phase, opinion's challenge - re-read `## 7`: a `Dismissed:` or `= gone` line for it now -> its items go to the fallback") {
		add("agents.md ## Team mode item 4 must re-read ## 7 before any send to an id the run already holds (opinion's challenge included) and drop a dismissed or gone member to the fallback")
	}
	if send, before := strings.Index(i4, `args: "op=next scope=<c> name=<name> id=<agentId> `), strings.Index(i4, "- and every spawn BEFORE the phase's fallback Task calls, then make the Task calls as today, in one message."); send < 0 || before < send {
		add("agents.md ## Team mode item 4 must send every member brief BEFORE the phase's fallback Task calls")
	}
	if !strings.Contains(item("3"), "One brief per `member` or `spawn` line (a member dispatch)") {
		add("agents.md ## Team mode item 3 must write a brief for a `spawn` line too")
	}
	if !strings.Contains(i4, agentsSpawn) || !strings.Contains(i4, "`CONTEXT: team file <path> (## 7), plan <path or none>, last <role> report <path or none>`") || !strings.Contains(i4, "`respawned <role> - the previous one is gone`") {
		add("agents.md ## Team mode item 4 must spawn on a `spawn` line through op=spawn scope=<c>, open the spawn brief with CONTEXT: and announce a respawn")
	}
	if i6 := item("6"); !strings.HasPrefix(i6, "6. Only fallback `ROUTE` lines are announced") || strings.Contains(i6, "spawning") {
		add("agents.md ## Team mode item 6 must announce fallback lines only, with no `spawning` reason")
	}
	if !strings.Contains(item("5"), "before EVERY `op=receive` re-read the team file's `## 7` and pass `dismissed`") {
		add("agents.md ## Team mode item 5 must re-read ## 7 and pass dismissed before every op=receive")
	}
	if !strings.Contains(item("7"), "`--workflow` -> no route; in a team worktree print once `team worktree - --workflow runs its own agents, not the team's`") {
		add("agents.md ## Team mode must keep the --workflow line")
	}
	return p
}

func teamRouteFiles(t *testing.T) map[string]string {
	t.Helper()
	return map[string]string{
		"team":       readPlugin(t, filepath.Join("commands", "team.md")),
		"start":      readPlugin(t, filepath.Join("commands", "start.md")),
		"take":       readPlugin(t, filepath.Join("skills", "take-task", "SKILL.md")),
		"tmpl":       readPlugin(t, filepath.Join("templates", "team.md")),
		"member-run": readPlugin(t, filepath.Join("skills", "member-run", "SKILL.md")),
		"agents":     readPlugin(t, filepath.Join("protocol", "agents.md")),
	}
}

func TestTeamRoute(t *testing.T) {
	for _, problem := range teamRouteProblems(teamRouteFiles(t)) {
		t.Error(problem)
	}
}

// TestTeamRoute_Mutants proves each guard of teamRouteProblems can fail.
func TestTeamRoute_Mutants(t *testing.T) {
	files := teamRouteFiles(t)
	mutants := []struct{ name, key, old, repl, want string }{
		{"M1 row back to the lead's OK", "team", m1RowAfterSpawn + " and say so in one line - the typed `/lets:team spawn <role>` is the owner's word; no question.", "after the spawn, show the row and ask the lead in words; append it only on the lead's OK.", "after a SUCCESSFUL spawn"},
		{"M1 joining dropped", "team", "(" + m1Joining, "(", "Joining mid-task"},
		{"M1 joining sends a NEXT", "team", "Nothing follows the spawn as a separate message", "Then send the review with `op=next`", "sends nothing with op=next"},
		{"M1 failed spawn writes the row", "team", "A refused or failed spawn (`role_not_allowed`, an error) writes no row.", "", "write no row on a failed spawn"},
		{"M1 role list back to Available roles", "team", "the roles of `protocol/roles.md` `## Team flow`", "the team file's Available roles", "not the deleted Available roles"},
		{"M1 drops the Record item", "team", m1Record + ", the agentId from member-run's return and `<role>` the spawned role.\n9. ", "8. ", "record `Member:"},
		{"M6 calls op=route", "team", "It never calls `op=route` and spawns nothing:", "It never calls `op=route` and spawns nothing: " + routeCall + ` command=team roles=x fallback=inline")`, "never calls member-run op=route"},
		{"M6 writes a Members asked: marker", "team", m6NoMarker, "After the answer append `Members asked: (lead <session6>)` to `## 7`", "writes no Members asked:"},
		{"M6 spawns the preset", "team", m6LeadOnly, m6LeadOnly + "; then `Skill(skill: \"lets:team\", args: \"spawn <role>\")`", "spawns nothing"},
		{"M6 asks a chosen roster again", "team", "or a `Roster: lead only` line -> ask nothing;", "or a `Roster: lead only` line -> ask again;", "ask nothing once the roster is chosen"},
		{"item 4 loses the spawn", "agents", agentsSpawn, "A `spawn` line -> skip it", "item 4 must spawn"},
		{"item 6 announces spawning", "agents", "`not-live`, `dismissed`).", "`not-live`, `spawning`).", "item 6 must announce fallback"},
		{"M5 restores its own peek", "team", "On EVERY notification from a member - a message, an idle notification, a completion, empty ones included: ", "On EVERY notification from a member - a message, an idle notification, a completion, empty ones included: `Skill(skill: \"lets:agent-report\", args: \"op=peek dir=<Reports dir> names=<its current round file>\")`, then ", "no op=peek / op=collect of its own"},
		{"M1.6 loses the address sentence", "team", m16Address, "Re-read `## 7` right before you send", "teammate's address"},
		{"unattended loses the current turn", "team", m6Unattended, "this /lets:start runs as a `/loop` iteration or a scheduled agent's turn", "unattended current turn"},
		{"item 2 allocates {role} twice", "agents", "the next `{role}-2`, `{role}-3`, ...,", "the next `{role}` again,", "distinct report names"},
		{"item 4 drops the re-read", "agents", " - re-read `## 7`: a `Dismissed:` or `= gone` line for it now -> its items go to the fallback, announced.", ".", "item 4 must re-read"},
		{"item 4 sends after the Task calls", "agents", "- and every spawn BEFORE the phase's fallback Task calls, then make the Task calls as today, in one message.", "- after the phase's fallback Task calls, made as today in one message.", "BEFORE the phase's fallback Task calls"},
		{"item 5 drops the re-read", "agents", "before EVERY `op=receive` re-read the team file's `## 7` and pass `dismissed`", "pass `dismissed`", "before every op=receive"},
		{"item 1 routes after op=open", "agents", "1. Before a phase's `op=open` / `op=add`: ", "1. After a phase's `op=open` / `op=add`: ", "route before"},
		{"the --workflow line dropped", "agents", "7. `--workflow` -> no route;", "7. `--workflow` -> routes too;", "--workflow line"},
		{"the old live rule back in M0", "team", "A name is **reachable** when", "A name is **live** when `ListAgents` lists `<c>-<name>`. A name is **reachable** when", "old rule"},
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
			for _, problem := range teamRouteProblems(mutated) {
				if strings.Contains(problem, m.want) {
					return
				}
			}
			t.Errorf("mutant produced no problem containing %q - that guard cannot fail", m.want)
		})
	}
}
