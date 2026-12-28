package initcmd

import (
	"strings"
	"testing"
)

// lets-2w33z: the contracts /lets:plan's design check relies on. The skeptic evaluates a whole
// design in PLAN mode and returns the caller's schema in a workflow; a read-only member without a
// report never stops the caller, the writer still does; a member with no item gets no brief. A
// check the owner was promised, or relies on, that did not happen is said, never passed over.
var planContracts = []struct{ file, section, need string }{
	{"agents/skeptic.md", "### PLAN (a design before it becomes a plan)", "Report one verdict block per numbered item"},
	{"agents/skeptic.md", "### PLAN (a design before it becomes a plan)", "Inside a workflow return the CALLER's schema, not VERDICT"},
	{"agents/skeptic.md", "", "(PLAN mode excepted - it returns the caller's schema)"},
	{"agents/skeptic.md", "", "(CHECK and PLAN modes excepted)"},
	{"skills/member-run/SKILL.md", "## Fallbacks", "the caller goes on by its own GAP rule, with no dismiss and no replacement"},
	{"skills/member-run/SKILL.md", "## Fallbacks", "The standing team's `implementer` (`scope=<callsign>`) -> report the failure (`GAP`, the brief it ignored) and stop."},
	{"skills/apply-fixes/SKILL.md", "## Design: by cause", "so apply NOTHING - print the Design table and `Fix: nothing applied - the architect did not report ({state})`"},
	{"commands/plan-workflow.md", "## Step 4: On completion", "the FIRST line of the output is `The design was not checked by any expert`"},
	{"protocol/agents.md", "\n## Team mode\n", "No items, no brief: a line left without an item gets no report name, no brief, no send and no spawn."},
	{"skills/member-run/SKILL.md", "## Fallbacks", "standing or run-scoped -> return the `GAP`"},
	{"skills/member-run/SKILL.md", "## Fallbacks", "a caller without one says in its output that this check did not happen"},
	{"agents/skeptic.md", "### PLAN (a design before it becomes a plan)", "a refuted or UNVERIFIABLE decision (naming the missing evidence)"},
	{"protocol/agents.md", "\n## Team mode\n", "round-robin over a role's `member` and `spawn` lines in route order"},
}

func planContractProblems(read func(string) string) []string {
	var p []string
	for _, c := range planContracts {
		if !strings.Contains(sectionSpan(read(c.file), c.section), c.need) {
			p = append(p, c.file+" "+strings.TrimSpace(c.section)+" must state "+c.need)
		}
	}
	return p
}

func TestPlanContracts(t *testing.T) {
	read := func(f string) string { return readPlugin(t, f) }
	for _, p := range planContractProblems(read) {
		t.Error(p)
	}
	for _, c := range planContracts {
		if len(planContractProblems(func(f string) string { return strings.ReplaceAll(read(f), c.need, "") })) == 0 {
			t.Errorf("mutant: %s without %q was not caught", c.file, c.need)
		}
	}
}
