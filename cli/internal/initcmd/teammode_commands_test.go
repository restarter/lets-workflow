package initcmd

import (
	"path/filepath"
	"strings"
	"testing"
)

// lets-mpjhc: /lets:plan, /lets:opinion and /lets:ask - and /lets:review-round's
// verification (lets-x5zqv) - send a phase to the standing team's members first.
// Every registered dispatch section routes through member-run op=route before it
// names its report files; every consumer reads a member's round with op=receive;
// opinion's challenge goes back to the same member by id and never routes again;
// plan's HARD-GATE allows exactly the team-mode bookkeeping; its --fast paths run no
// one-shot agent but use the team's members (lets-huhsd K23), and the roster's domain
// roles join every panel (K22). teamModeCommandProblems reads only its argument, so
// TestTeamModeCommands feeds it in-memory mutants.
//
// Re-verify with `-count=1`: Go's test cache does not track files reached via
// ../../../plugins/.

const memberRunRoute = `Skill(skill: "lets:member-run", args: "op=route`

const (
	fastExplore           = "### --fast: exploration without one-shot agents"
	fastDesign            = "### --fast: design without one-shot agents"
	fastEval              = "### --fast / Self-evaluation: evaluation without one-shot experts"
	fastOutside           = "outside a team worktree, or with `--solo`, it stays orchestrator-only"
	planDispatchUnion     = "roles=<the picked experts plus the roster's domain roles, bare> fallback=one-shot"
	planSelfEvalRoster    = "In a team worktree the roster's domain roles are routed and collected beside it whatever the answer (`--solo` off)."
	planSkipRoster        = "- **Skip evaluation** -> no one-shot expert. In a team worktree with roster domain roles (not `--solo`) they are routed and collected whatever the answer"
	planCollectArchitects = "When architects were dispatched - one-shot (full mode) or the team's architect (any mode):"
	planCollectExplorers  = "When explorers were dispatched in this run - one-shot (full mode) or the team's explorer (any mode):"
	planCollectExperts    = "When experts or roster domain members were dispatched (one-shot experts: Full panel / Pragmatist only / named; members: any mode):"
	planFastLabel         = "fast mode (no one-shot agents; team: <roles that took part>)"
	planFastRule          = "- **`--fast` skips one-shot subagent dispatch only; in a team worktree its members still take part** -"
	planSelectionJoin     = "/* in a team worktree with roster domain roles: \"Pragmatist + N one-shot experts; {roles} join from the team either way\" */"
	planFastOpening       = "skips the one-shot subagents of the three dispatch phases - **Step 4** (explorer agents), **Step 6** (architect agents), **Step 7** (expert agents). Outside a team worktree (or with `--solo`) it replaces them with orchestrator-only equivalents"
	planFastNudge         = "first - no one-shot agent reviewed the plan; in a team worktree name the members that did (`Built:`).)"
	planSkipInline        = "Dispatch Experts' **Team mode** with no picked expert and `fallback=inline` (a busy or dismissed member never becomes a one-shot expert)"
	planDispatchInline    = "(`fallback=inline` on the Skip / Self-evaluation path, where no one-shot expert runs;"
	opinionUnion          = "roles=<the panel plus the roster's domain roles, bare> fallback=one-shot"
	agentsOneShotHint     = "`<role> ran as a one-shot - /lets:team spawn <role> keeps it for this task`"
)

// teamModeDispatches are the dispatch sections that route, keyed by file, with the
// command= value their route call names and the section that consumes their reports.
var teamModeDispatches = []struct{ key, command, dispatch, consumer string }{
	{"plan", "plan", "### Launch Explorers", "### Synthesize Codebase Map"},
	{"plan", "plan", "### Architect Brief", "### Checkpoint: Architecture Review"},
	{"plan", "plan", "### Dispatch Experts", "### Checkpoint: Evaluation Results"},
	{"opinion", "opinion", "## Step 4: Launch Agents in Parallel", "## Step 4: Launch Agents in Parallel"},
	{"ask", "ask", "## Step 4: Launch Agent", "## Step 5: Present Results"},
	{"review-round", "review-round", "## Step 3: Verify falsifiable claims against code", "## Step 3: Verify falsifiable claims against code"},
}

// firstReportName returns the first op=open / op=add in s, -1 when none.
func firstReportName(s string) int {
	first := -1
	for _, op := range []string{"op=open", "op=add"} {
		if i := strings.Index(s, op); i >= 0 && (first < 0 || i < first) {
			first = i
		}
	}
	return first
}

func teamModeCommandProblems(f map[string]string) []string {
	var p []string
	add := func(s string) { p = append(p, s) }

	for _, d := range teamModeDispatches {
		sec := sectionSpan(f[d.key], d.dispatch)
		route, names := strings.Index(sec, memberRunRoute+" command="+d.command+" "), firstReportName(sec)
		if route < 0 || names < 0 || route > names {
			add(d.key + ".md " + d.dispatch + " must route (" + memberRunRoute + " command=" + d.command + ") before its op=open / op=add")
		}
		if !strings.Contains(sectionSpan(f[d.key], d.consumer), "`op=receive`") {
			add(d.key + ".md " + d.consumer + " must read each member with op=receive")
		}
	}

	// opinion Step 4.6: the same member by id, never a new route; busy -> a one-shot.
	challenge := sectionSpan(f["opinion"], "## Step 4.6: Challenge the Leading Option (Adversarial)")
	if !strings.Contains(challenge, `Skill(skill: "lets:member-run", args: "op=next scope=<c> name=<name> id=<agentId> `) || !strings.Contains(challenge, "report name `{role}-challenge`") {
		add("opinion.md Step 4.6 must send a member's challenge to the same member by op=next ... id=, report name {role}-challenge")
	}
	if !strings.Contains(challenge, "`member_busy` -> that challenge goes to a one-shot of the role, announced `{role}: one-shot - the member is busy`") || !strings.Contains(challenge, "`{role}: one-shot - the member was dismissed`") {
		add("opinion.md Step 4.6 must name its member_busy one-shot and its dismissed-or-gone one-shot")
	}
	if strings.Contains(challenge, memberRunRoute) {
		add("opinion.md Step 4.6 must not call op=route - the challenge reuses Step 4's member while it is reachable")
	}
	if !strings.Contains(challenge, "each member critic with `op=receive`") {
		add("opinion.md Step 4.6 must read each member critic with op=receive")
	}

	// plan.md HARD-GATE: exactly the team-mode bookkeeping, never a repository file.
	gate := lineStarting(f["plan"], "**HARD-GATE:")
	for _, need := range []string{"No files are modified except .lets/plans/", ".lets/reports/", "`.lets/cache/route-*`", "`.lets/cache/routes-*`", "`.lets/cache/nudge-*`", "`.lets/cache/member-*`", "`## 3` rows", "`## 7` lines", "`## 8` GAP lines", "never a repository file"} {
		if !strings.Contains(gate, need) {
			add("plan.md HARD-GATE must name " + need)
		}
	}

	// lets-huhsd K23: plan.md --fast runs no one-shot agent; in a team worktree its
	// sections route to the team's members, outside one (or --solo) it stays orchestrator-only.
	for _, h := range []string{"## --fast mode", fastExplore, fastDesign, fastEval} {
		sec := sectionSpan(f["plan"], h)
		if sec == "" {
			add("plan.md lost its " + h + " section")
			continue
		}
		if !strings.Contains(sec, fastOutside) {
			add("plan.md " + h + " must say: " + fastOutside)
		}
		if h != "## --fast mode" && !strings.Contains(sec, memberRunRoute+" command=plan") {
			add("plan.md " + h + " must route to the team's members (op=route command=plan)")
		}
	}
	for _, old := range []string{"### --fast: orchestrator-only exploration", "### --fast: orchestrator-only design", "### --fast / Self-evaluation: orchestrator-only evaluation"} {
		if strings.Contains(f["plan"], old) {
			add("plan.md still carries the old heading " + old)
		}
	}
	// K22: the roster's domain roles join plan's evaluation whatever the Expert Selection answer.
	for _, need := range []string{planDispatchUnion, planSelfEvalRoster, planSkipRoster, planCollectArchitects, planCollectExplorers, planCollectExperts, planFastLabel, planFastRule} {
		if !strings.Contains(f["plan"], need) {
			add("plan.md must state " + need)
		}
	}
	if !strings.Contains(sectionSpan(f["plan"], "### Checkpoint: Expert Selection"), planSelectionJoin) {
		add("plan.md Expert Selection must name the roster's domain roles as joining in the recommended option")
	}
	if !strings.Contains(sectionSpan(f["plan"], "## --fast mode"), planFastOpening) || strings.Contains(f["plan"], "skips the three subagent-dispatch phases") {
		add("plan.md ## --fast mode must open with one-shot subagents only - orchestrator-only outside a team worktree")
	}
	if !strings.Contains(f["plan"], planFastNudge) || strings.Contains(f["plan"], "the plan didn't get agent review") {
		add("plan.md Plan Ready's fast-mode nudge must say no one-shot agent reviewed the plan and name the members that did")
	}
	if !strings.Contains(f["plan"], planSkipInline) || !strings.Contains(sectionSpan(f["plan"], "### Dispatch Experts"), planDispatchInline) {
		add("plan.md Skip evaluation must route the roster's domain roles with fallback=inline - never a one-shot expert")
	}
	if !strings.Contains(f["opinion"], opinionUnion) {
		add("opinion.md Step 4 must route the panel plus the roster's domain roles")
	}
	if !strings.Contains(f["ask"], "The expert named is a role; a roster member of that role answers first.") {
		add("ask.md must say a roster member of the named role answers first")
	}
	mode := sectionSpan(f["agents"], "\n## Team mode\n")
	if item := lineStarting(mode, "8. **Roster domain roles.**"); !strings.Contains(item, "announced in one line `<roles> join from the team`") || !strings.Contains(item, agentsOneShotHint) || !strings.Contains(item, "`--solo` skips it.") {
		add("agents.md ## Team mode item 8 must add the roster's domain roles (join from the team) and hint a one-shot role: " + agentsOneShotHint)
	}
	return p
}

func teamModeCommandFiles(t *testing.T) map[string]string {
	t.Helper()
	return map[string]string{
		"plan":         readPlugin(t, filepath.Join("commands", "plan.md")),
		"opinion":      readPlugin(t, filepath.Join("commands", "opinion.md")),
		"ask":          readPlugin(t, filepath.Join("commands", "ask.md")),
		"review-round": readPlugin(t, filepath.Join("commands", "review-round.md")),
		"agents":       readPlugin(t, filepath.Join("protocol", "agents.md")),
	}
}

func TestTeamModeCommands(t *testing.T) {
	for _, problem := range teamModeCommandProblems(teamModeCommandFiles(t)) {
		t.Error(problem)
	}
}

// TestTeamModeCommands_Mutants proves each guard of teamModeCommandProblems can fail.
func TestTeamModeCommands_Mutants(t *testing.T) {
	files := teamModeCommandFiles(t)
	// lets-huhsd: per-section --fast pins - the orchestrator-only sentence dropped inside each
	// renamed section, and each old heading reintroduced.
	for _, h := range []string{fastExplore, fastDesign, fastEval} {
		sec := sectionSpan(files["plan"], h)
		mutated := map[string]string{}
		for k, v := range files {
			mutated[k] = v
		}
		mutated["plan"] = strings.Replace(files["plan"], sec, strings.ReplaceAll(sec, fastOutside, "it is orchestrator-only"), 1)
		found := false
		for _, p := range teamModeCommandProblems(mutated) {
			if strings.Contains(p, "plan.md "+h+" must say") {
				found = true
			}
		}
		if !found {
			t.Errorf("mutant: %s without %q must fail", h, fastOutside)
		}
	}
	for _, old := range []string{"### --fast: orchestrator-only exploration", "### --fast / Self-evaluation: orchestrator-only evaluation"} {
		mutated := map[string]string{}
		for k, v := range files {
			mutated[k] = v
		}
		mutated["plan"] = files["plan"] + "\n" + old + "\n"
		found := false
		for _, p := range teamModeCommandProblems(mutated) {
			if strings.Contains(p, "old heading "+old) {
				found = true
			}
		}
		if !found {
			t.Errorf("mutant: the old heading %q back must fail", old)
		}
	}
	mutants := []struct{ name, key, old, repl, want string }{
		{"opinion Step 4 loses its route", "opinion", memberRunRoute + " command=opinion ", "`Skill(skill: \"lets:member-run\", args: \"op=skip command=opinion ", "Step 4: Launch Agents in Parallel must route"},
		{"plan routes after op=add", "plan", "**Team mode** (`protocol/agents.md` `## Team mode`): `" + memberRunRoute + " command=plan roles=architect", "Name them first with op=add. **Team mode** (`protocol/agents.md` `## Team mode`): `" + memberRunRoute + " command=plan roles=architect", "Architect Brief must route"},
		{"4.6 calls op=route", "opinion", "**Team mode challenge:** ", "**Team mode challenge:** `" + memberRunRoute + " command=opinion roles=x fallback=one-shot\")` first. ", "must not call op=route"},
		{"4.6 respawns instead of op=next", "opinion", `Skill(skill: "lets:member-run", args: "op=next scope=<c> name=<name> id=<agentId> `, `Skill(skill: "lets:member-run", args: "op=spawn scope=<c> name=<name> `, "same member by op=next"},
		{"4.6 loses its busy one-shot", "opinion", "`member_busy` -> that challenge goes to a one-shot of the role, announced `{role}: one-shot - the member is busy`", "`member_busy` -> wait", "member_busy one-shot"},
		{"ask Step 5 drops op=receive", "ask", ", or for a member `op=receive`", "", "Present Results must read each member"},
		{"HARD-GATE drops routes-*", "plan", ", `.lets/cache/routes-*` (member-run's routes copy at a spawn)", "", "`.lets/cache/routes-*`"},
		{"HARD-GATE allows repository files", "plan", " - never a repository file.", ".", "never a repository file"},
		{"--fast exploration loses its route", "plan", memberRunRoute + " command=plan roles=explorer fallback=inline\")` (`--solo` adds `solo`): a `member` or `spawn` line -> the team's explorer maps", "the lead maps", fastExplore + " must route"},
		{"--fast design loses its route", "plan", memberRunRoute + " command=plan roles=architect fallback=inline\")`", "the lead designs", fastDesign + " must route"},
		{"--fast evaluation loses its route", "plan", memberRunRoute + " command=plan roles=<the roster's domain roles, bare> fallback=inline\")`", "the lead evaluates", fastEval + " must route"},
		{"--fast mode always orchestrator-only", "plan", "(a member may be spawned on first need); " + fastOutside + ".", "(a member may be spawned on first need).", "## --fast mode must say"},
		{"old heading back", "plan", fastDesign, "### --fast: orchestrator-only design", "old heading"},
		{"dispatch without the roster", "plan", planDispatchUnion, "roles=<the picked experts, bare> fallback=one-shot", planDispatchUnion},
		{"Self-evaluation drops the roster", "plan", planSelfEvalRoster, "", planSelfEvalRoster},
		{"Skip drops the roster", "plan", planSkipRoster, "- **Skip evaluation** -> proceed directly to Step 9", "Skip evaluation"},
		{"architect collect only in full mode", "plan", planCollectArchitects, "When architects were dispatched (full mode, not `--fast`):", "When architects were dispatched"},
		{"explorer collect only in full mode", "plan", planCollectExplorers, "When explorers were dispatched in this run (full mode):", "When explorers were dispatched"},
		{"expert collect excludes members", "plan", planCollectExperts, "When experts were dispatched (Full panel / Pragmatist only / named experts - not `--fast`, Self-evaluation or Skip):", "roster domain members"},
		{"fast label without the team", "plan", planFastLabel, "fast mode (orchestrator-only)", "fast mode (no one-shot agents"},
		{"fast rule skips the members", "plan", planFastRule, "- **`--fast` skips Steps 4/6/7 subagent dispatch only** -", "members still take part"},
		{"Expert Selection forgets the roster", "plan", planSelectionJoin, "", "Expert Selection must name"},
		{"--fast opening back to agent-free", "plan", planFastOpening, "skips the three subagent-dispatch phases - **Step 4** (explorer agents), **Step 6** (architect agents), **Step 7** (expert agents) - and replaces them with orchestrator-only equivalents", "must open with one-shot subagents only"},
		{"fast nudge back to no agent review", "plan", planFastNudge, "first - the plan didn't get agent review.)", "fast-mode nudge"},
		{"Skip falls back to one-shot experts", "plan", planSkipInline, "Dispatch Experts' **Team mode** with no picked expert", "Skip evaluation must route"},
		{"Dispatch forgets the Skip fallback", "plan", planDispatchInline, "(", "Skip evaluation must route"},
		{"opinion panel without the roster", "opinion", opinionUnion, "roles=<the panel, bare> fallback=one-shot", "opinion.md Step 4 must route the panel plus"},
		{"ask loses the role sentence", "ask", "The expert named is a role; a roster member of that role answers first.", "", "ask.md must say"},
		{"item 8 loses the one-shot hint", "agents", agentsOneShotHint, "nothing", "item 8"},
		{"item 8 not announced", "agents", "announced in one line `<roles> join from the team`", "silently", "item 8"},
		{"item 8 ignores --solo", "agents", "`--solo` skips it.", "", "item 8"},
		{"review-round Step 3 loses its route", "review-round", memberRunRoute + " command=review-round ", `Skill(skill: "lets:member-run", args: "op=skip command=review-round `, "Step 3: Verify falsifiable claims against code must route"},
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
			for _, problem := range teamModeCommandProblems(mutated) {
				if strings.Contains(problem, m.want) {
					return
				}
			}
			t.Errorf("mutant produced no problem containing %q - that guard cannot fail", m.want)
		})
	}
}
