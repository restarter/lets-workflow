package initcmd

import (
	"strings"
	"testing"
)

// lets-2w33z: execute.md starts from the task groups a plan names while its own rules decide the
// split, and check.md --plan checks them. planflow_test.go pins the same two literals in plan.md.
func planGroupsProblems(exec, check string) []string {
	var p []string
	for _, lit := range []string{"### Groups", "**Needs:**"} {
		if !strings.Contains(exec, lit) {
			p = append(p, "execute.md does not read "+lit)
		}
	}
	if !strings.Contains(exec, "where they disagree the rules win") {
		p = append(p, "execute.md must keep its own rules above the plan's groups - a wrong list would put two writers on one file")
	}
	for _, need := range []string{
		"lists `after all` is a barrier too, when the run has more than one group: it is sent once every chunk before it is accepted and landed, runs in group `a`, and does not merge the groups whose output it uses",
		"a barrier chunk (Step 4.6 step 2) only when every chunk before it is accepted and landed",
		"- **Barrier chunk** (Step 4.6 step 2: a task listed `after all`, more than one group) -> wait until every chunk before it is accepted and landed, under every commit policy and on a resumed run",
	} {
		if !strings.Contains(exec, need) {
			p = append(p, "execute.md must hold the plan's final task until every group has landed: "+need)
		}
	}
	if !strings.Contains(check, "when the plan has `### Groups`") {
		p = append(p, "check.md --plan [Feasibility] must check the groups")
	}
	return p
}

func TestPlanGroups(t *testing.T) {
	exec, check := readPlugin(t, "commands/execute.md"), readPlugin(t, "commands/check.md")
	for _, p := range planGroupsProblems(exec, check) {
		t.Error(p)
	}
	if len(planGroupsProblems(strings.Replace(exec, "where they disagree the rules win", "follow the list", 1), check)) == 0 {
		t.Error("mutant: an execute.md that obeys the plan's groups was not caught")
	}
	if len(planGroupsProblems(strings.Replace(exec, "and does not merge the groups whose output it uses", "", 1), check)) == 0 {
		t.Error("mutant: an `after all` task that merges the groups was not caught")
	}
}
