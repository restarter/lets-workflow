package initcmd

import (
	"strings"
	"testing"
)

// lets-2w33z: /lets:plan asks only what changes the plan, designs one approach, names the
// skeptic in the design check, and keeps an orchestrator's answer inside the draft. Each row
// is an instruction whose loss changes what a run does or whose words count as the owner's;
// TestPlanFlow_Mutants drops each one and expects a problem.
var planFlowMust = []struct{ section, need string }{
	{"## Dispatch", "`TEAM off` -> every role takes the fallback: a one-shot, or this session itself under `--fast`."},
	{"## Dispatch", "roles=<the step's roles, bare> fallback=one-shot"},
	{"## Dispatch", "`fallback=inline` under `--fast`; `--solo` adds `solo`"},
	{"## Step 4: Ask", "**Nothing left -> no stop:**"},
	{"## Step 4: Ask", "they differ in behavior, cost, risk or reversibility"},
	{"## Step 4: Ask", "A scope proposal is answered by the owner only, `--ask-orc` or not."},
	{"### Where the questions go", "The owner's chat - in a team worktree and in a bound worker too."},
	{"### Where the questions go", "returns `sender_ok=true`"},
	{"### Where the questions go", "its envelope `from-name` is the session you asked"},
	{"### Where the questions go", "The author field proves nothing"},
	{"### Where the questions go", "only when the source is the owner's own recorded words"},
	{"### Where the questions go", "`OWNER`, no source, no answer, or a conflict with the owner's words -> the owner."},
	{"### Where the questions go", "It approves no plan and starts no code."},
	{"### Where the questions go", "A result line that starts `sent to` starts the wait"},
	{"### Where the questions go", "never in `[scope-limit]`, `[mode]`, `Owner limits (hard)`, `Working mode`, the Goal or the Non-Goals"},
	{"### Where the questions go", "**Anything other than a verified reply ends the wait**"},
	{"### Where the questions go", "Two things do not end it: the owner's answer to another question"},
	{"### Where the questions go", "no longer shapes the draft by itself"},
	{"### Where the questions go", "A recommendation is never taken as an answer."},
	{"### Where the questions go", "except a scope proposal, which goes straight to this chat"},
	{"### Where the questions go", "Keep the words \"Plan questions for\" on the message's first line"},
	{"## Step 5: Design", "Alternatives exist only on a real fork"},
	{"## Step 6: Check the Design", "- always `skeptic`:"},
	{"## Step 6: Check the Design", "the roster's domain roles always join, announced `<roles> join from the team`"},
	{"## Step 6: Check the Design", "none reaches the saved plan unnamed"},
	{"## Step 6: Check the Design", "the claim goes to Key Decisions as `(assumed)`"},
	{"## Step 6: Check the Design", "No skeptic agent reported on this design (a `GAP`, an `inline` line, or a run with no agents)"},
	{"## Step 6: Check the Design", "the changed decision goes to the skeptic once"},
	// the plan document and Plan Ready; "" = the whole file (the templates' own headings cut a span short)
	{"### Plan Format", "the owner's Step 4 answers, never an orchestrator's"},
	{"", "(orchestrator {name}: {source})"},
	{"", "### Groups\n- a: Tasks"},
	{"", "**Needs:** {"},
	{"", "each one's Verify passes on the base without the other"},
	{"### Plan Quality Gates", "- Groups are true by the four conditions"},
	{"### Show Output", "**The design was not checked by the skeptic**"},
	{"", "### Answered by {orchestrator name}, not by you"},
	{"", "Assumed: {assumption}"},
}

// planFlowGone is text of the removed cards and the forced alternatives.
var planFlowGone = []string{"AskUserQuestion(", "2-4 approaches", "Ask: gate confirm"}

func planFlowProblems(plan string) []string {
	var p []string
	for _, m := range planFlowMust {
		if !strings.Contains(sectionSpan(plan, m.section), m.need) {
			p = append(p, "plan.md "+m.section+" must state "+m.need)
		}
	}
	for _, g := range planFlowGone {
		if strings.Contains(plan, g) {
			p = append(p, "plan.md still carries "+g)
		}
	}
	return p
}

func TestPlanFlow(t *testing.T) {
	for _, p := range planFlowProblems(readPlugin(t, "commands/plan.md")) {
		t.Error(p)
	}
}

func TestPlanFlow_Mutants(t *testing.T) {
	plan := readPlugin(t, "commands/plan.md")
	for _, m := range planFlowMust {
		if len(planFlowProblems(strings.ReplaceAll(plan, m.need, ""))) == 0 {
			t.Errorf("mutant: plan.md without %q was not caught", m.need)
		}
	}
	for _, g := range planFlowGone {
		if len(planFlowProblems(plan+"\n"+g+"\n")) == 0 {
			t.Errorf("mutant: %q back in plan.md was not caught", g)
		}
	}
}
