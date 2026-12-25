package initcmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// TestScopeBlockLint (lets-0bwje) is a SOFT lint: it guards plugin authors, not the model at
// runtime (the owner's 2026-12-18 17:47 comment). Every agent dispatch carries the SCOPE block
// slot or names why it does not. Run with -count=1: Go's test cache does not track the plugin
// files reached through ../../../plugins/.

// scopeSlotMD / scopeSlotJS mark a dispatch that carries the SCOPE block; an exemption names its reason.
var (
	scopeSlotMD   = regexp.MustCompile(`(?m)^\s*\{scope_block: [a-z+]+\}`) // operative slots only: a line whose trimmed text STARTS with the slot - prose naming it does not count
	scopeSlotJS   = regexp.MustCompile(`\$\{scope[A-Za-z]*\}`)
	scopeExemptMD = regexp.MustCompile(`(?m)^\s*>?\s*SCOPE-EXEMPT: (.*)$`)
	scopeExemptJS = regexp.MustCompile(`(?m)^\s*// SCOPE-EXEMPT: (.*)$`)
	agentCallOpen = regexp.MustCompile(`\bagent\(`)
	namedBuilder  = regexp.MustCompile(`^\s*(\w+)\(`)
	typedLets     = regexp.MustCompile("agentType:\\s*[`'\"]lets:")
)

const scopeExemptMinReason = 12

// proseOnlySlots lists the registered dispatch sections that really have only a PROSE description of
// the agent prompt (the prompt text is built in a sentence, not in a template line), so no line can
// start with the slot. Each must still name `{scope_block: ` somewhere in its text. Never loosen the
// rule for the others: a slot named in prose does not satisfy a section that has a template.
var proseOnlySlots = map[string]string{
	"commands/opinion.md### Step 4.6: Challenge the Leading Option (Adversarial)": "the challenge prompt is described in prose (the critics re-use the Step 4 prompt plus the challenge text)",
}

// typedDispatches is the number of typed lets:* agent() dispatches in the workflow assets, counted
// by a dry run of this scanner on 2026-12-18 (plan 10, review 2, opinion 2, research 1, backlog 1);
// the scan must not go blind silently.
const typedDispatches = 16

// callText returns the text of the agent( call opened at i, up to its matching ")" (paren depth).
func callText(src string, i int) string {
	depth := 0
	for j := i; j < len(src); j++ {
		switch src[j] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return src[i : j+1]
			}
		}
	}
	return src[i:]
}

// jsFuncBody is pure (no *testing.T): the body of `function <name>(` up to the next top-level "\nfunction " or EOF.
func jsFuncBody(src, name string) (string, bool) {
	i := strings.Index(src, "function "+name+"(")
	if i < 0 {
		return "", false
	}
	rest := src[i+1:]
	if j := strings.Index(rest, "\nfunction "); j >= 0 {
		return src[i : i+1+j], true
	}
	return src[i:], true
}

// scopeBlockProblems: md = every reportPhases dispatch span keyed "file#heading"; js = workflow assets by path;
// briefs = region key -> {text, required slot}. Returns the problems and the number of typed JS dispatches seen.
func scopeBlockProblems(md, js map[string]string, briefs map[string][2]string) ([]string, int) {
	var p []string
	typed := 0
	carries := func(where, text string, slot, exempt *regexp.Regexp) {
		if slot.MatchString(text) {
			return
		}
		m := exempt.FindStringSubmatch(text)
		switch {
		case m == nil:
			p = append(p, where+": dispatch carries neither the SCOPE block nor a SCOPE-EXEMPT line")
		case len(strings.TrimSpace(m[1])) < scopeExemptMinReason:
			p = append(p, where+": SCOPE-EXEMPT reason too short")
		}
	}
	for k, text := range md {
		if _, prose := proseOnlySlots[k]; prose && strings.Contains(text, "{scope_block: ") {
			continue
		}
		carries(k, text, scopeSlotMD, scopeExemptMD)
	}
	for path, src := range js {
		for _, loc := range agentCallOpen.FindAllStringIndex(src, -1) {
			call := callText(src, loc[0]+len("agent"))
			if !typedLets.MatchString(call) {
				continue // untyped (research fetcher, backlog cluster): not lets:*, out of scope
			}
			typed++
			b := namedBuilder.FindStringSubmatch(call[1:])
			if b == nil {
				p = append(p, path+": typed agent( dispatch prompt is not a named builder")
				continue
			}
			body, ok := jsFuncBody(src, b[1])
			if !ok {
				p = append(p, path+" "+b[1]+": builder function not found")
				continue
			}
			carries(path+" "+b[1], body, scopeSlotJS, scopeExemptJS)
		}
	}
	for k, v := range briefs {
		if !strings.Contains(v[0], v[1]) {
			p = append(p, k+": brief does not carry "+v[1])
		}
	}
	sort.Strings(p)
	return p, typed
}

// scopeInputs gathers the lint's inputs from the plugin tree.
func scopeInputs(t *testing.T) (files, js map[string]string, md map[string]string, briefs map[string][2]string) {
	t.Helper()
	files = loadPluginMarkdown(t)
	md = map[string]string{}
	for _, ph := range reportPhases {
		if _, ok := dispatchExempt[ph.file]; ok {
			continue
		}
		span := sectionSpan(files[ph.file], ph.dispatch)
		if span == "" {
			t.Fatalf("%s: dispatch section %q not found - renamed? update reportPhases", ph.file, ph.dispatch)
		}
		md[ph.file+"#"+ph.dispatch] = span
	}
	js = map[string]string{}
	paths, err := filepath.Glob(filepath.Join(pluginDir(t), "skills", "*", "*.js"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) < 5 {
		t.Fatalf("found %d workflow assets, want >= 5 - glob broken?", len(paths))
	}
	for _, path := range paths {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		js[filepath.ToSlash(strings.TrimPrefix(path, pluginDir(t)+string(filepath.Separator)))] = string(b)
	}
	// Brief regions hold `## ` / `### ` headings inside fences, so they are cut with Index, not sectionSpan.
	exec := readPlugin(t, "commands/execute.md")
	i, j := strings.Index(exec, "The brief, `.lets/cache/chunk-"), strings.Index(exec, "In an isolated brief")
	if i < 0 || j < i {
		t.Fatal("commands/execute.md: chunk brief region not found - renamed? update this guard")
	}
	agents := readPlugin(t, "protocol/agents.md")
	k := strings.Index(agents, "## Team mode")
	if k < 0 {
		t.Fatal("protocol/agents.md: ## Team mode not found")
	}
	briefs = map[string][2]string{
		"commands/execute.md chunk brief": {exec[i:j], "{scope_block: build}"},
		"protocol/agents.md Team mode":    {agents[k:], "SCOPE block"},
	}
	return files, js, md, briefs
}

func TestScopeBlockLint(t *testing.T) {
	_, js, md, briefs := scopeInputs(t)
	problems, typed := scopeBlockProblems(md, js, briefs)
	for _, p := range problems {
		t.Error(p)
	}
	if typed != typedDispatches {
		t.Errorf("scanned %d typed lets:* workflow dispatches, want %d - the scanner went blind or a dispatch was added (update typedDispatches deliberately)", typed, typedDispatches)
	}
}

// TestPlanLookupByTask (lets-mj6cz) runs the two plan lookups: a known task id finds only its own
// plan, never the plan of the task the checked-out branch is named for.
func TestPlanLookupByTask(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not on PATH")
	}
	for _, file := range []string{"commands/review.md", "skills/scope-block/SKILL.md"} {
		block := ""
		for _, f := range bashFences(readPlugin(t, file)) {
			if strings.Contains(f, "PLAN CANDIDATE:") {
				block = f
				break
			}
		}
		if block == "" {
			t.Fatalf("%s: no bash block prints PLAN CANDIDATE:", file)
		}
		for _, c := range []struct {
			name, id, pr string
			planB        bool
			child        bool // the only other plan belongs to lets-b.1
			want         string
		}{
			{"task B without a plan", "lets-b", "no", false, false, ""},
			{"task B with a plan", "lets-b", "no", true, false, "2026-01-01-0000-lets-b-plan.md"},
			{"no id on the branch of A", "", "no", false, false, "2026-01-01-0000-lets-a-fix-plan.md"},
			{"PR without an id", "", "yes", false, false, ""},
			{"task B, a plan of B.1 only", "lets-b", "no", false, true, ""},
		} {
			if c.pr == "yes" && file != "commands/review.md" {
				continue // scope-block: its caller passes plan=none there
			}
			t.Run(file+"/"+c.name, func(t *testing.T) {
				dir, err := filepath.EvalSymlinks(t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				if out, err := exec.Command("git", "init", "-q", "-b", "feature/lets-a-fix", dir).CombinedOutput(); err != nil {
					t.Fatalf("git init: %v %s", err, out)
				}
				plans := filepath.Join(dir, ".lets", "plans")
				if err := os.MkdirAll(plans, 0o755); err != nil {
					t.Fatal(err)
				}
				names := []string{"2026-01-01-0000-lets-a-fix-plan.md"}
				if c.planB {
					names = append(names, "2026-01-01-0000-lets-b-plan.md")
				}
				if c.child {
					names = append(names, "2026-01-01-0000-lets-b.1-plan.md")
				}
				for _, n := range names {
					if err := os.WriteFile(filepath.Join(plans, n), []byte("# p\n"), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				cmd := exec.Command("bash", "-c", strings.NewReplacer("{LETS_MERGE_BRANCH}", "main", "{task-id}", c.id, "{PR mode: yes | no}", c.pr).Replace(block))
				cmd.Dir = dir
				out, _ := cmd.CombinedOutput() // the block's last test exits 1 when no plan is found
				got := strings.TrimSpace(string(out))
				want := ""
				if c.want != "" {
					want = "PLAN CANDIDATE: " + filepath.Join(plans, c.want)
				}
				if got != want {
					t.Errorf("got %q, want %q", got, want)
				}
			})
		}
	}
}

// TestPlanLookupGuards: every plan lookup matches the whole task id and uses the branch name only
// when no id is known.
func TestPlanLookupGuards(t *testing.T) {
	for _, file := range []string{"commands/review.md", "commands/check.md", "commands/execute.md", "skills/scope-block/SKILL.md"} {
		src := readPlugin(t, file)
		for _, bad := range []string{`"{task-id}"*.md`, `"${TASK_ID}"*.md`, `[ -z "$PLAN" ] && PLAN=$(ls`, `[ -z "$PLAN" ] && [ -n "$SLUG" ]`, `[ -z "$G" ] && [ -n "$SLUG" ]`} {
			if strings.Contains(src, bad) {
				t.Errorf("%s: %s can pick another task's plan", file, bad)
			}
		}
	}
}

// TestScopeAskRule (lets-mj6cz): the ask rule lives in scope-block, and both planners write the Goal
// it reads from the description plus the comments.
func TestScopeAskRule(t *testing.T) {
	for file, needs := range map[string][]string{
		"skills/scope-block/SKILL.md":           {"otherwise the plan's Goal when a plan exists, else the task description", "It names another task -> not this plan", "No task id known -> nothing to compare", "every newer comment that changes what is asked", "the caller's `task=` when the line names it (a plan can cover several tasks)", "it passes detect-task's id gate first", "VERDICT (review, plan review, check) = over the defects only"},
		"commands/review.md":                    {"`## Inputs` item 5", "the checked-out branch is not the PR's", "pass `spec=task plan=auto` with the id - the one the user named (`--spec <task-id>` or **Other**)", "**Whose plan it is:** found by the lookup"},
		"commands/handoff.md":                   {"`## Inputs` item 5", "plan=<the Step 3 plan, else auto; none for another branch's PR with no id>", "**Whose plan it is**, before any fact is taken from it", "run Step 4's `detect-task` call first"},
		"commands/check.md":                     {"**Whose plan it is:** found by the lookup", "[ pr=yes in PR mode]"},
		"commands/done.md":                      {"the newest one whose `**Task:**` line names this task"},
		"commands/execute.md":                   {"It names another task -> never execute it"},
		"commands/plan.md":                      {"every comment that changes what is asked (the rule of scope-block `## Inputs` item 5"},
		"commands/plan-workflow.md":             {"the comments that change what is asked (read them all; the rule of scope-block `## Inputs` item 5"},
		"skills/plan-workflow/plan.workflow.js": {"`**Goal:**\\` line that restates GOAL"},
	} {
		src := readPlugin(t, file)
		for _, need := range needs {
			if !strings.Contains(src, need) {
				t.Errorf("%s: lost %q", file, need)
			}
		}
	}
}

// TestFindingClassRules (lets-mj6cz): the class and verdict rules, and the old wording they replaced.
func TestFindingClassRules(t *testing.T) {
	for _, c := range []struct {
		file       string
		has, hasnt []string
	}{
		{"skills/scope-block/SKILL.md", []string{
			"with a concrete failing case, wherever it lands;",        // the judge line
			"breaks something, wherever it lands: a concrete failing", // the class table
			"never move a finding with a concrete failing case out of DEFECT",
		}, []string{"wrong inside the scope"}},
		{"commands/check.md", []string{"The verdict is over the defects only"}, []string{"makes it at least `[!] REVIEW`"}},
		{"commands/handoff.md", nil, []string{"lets:pragmatist"}},
		{"commands/review-round.md", []string{"only the owner's word turns one into a `defer`", "{scope_block: fact}"}, []string{"trigger `owner, end of round`"}},
		{"agents/pragmatist.md", []string{"Other unrequested work is a RECOMMENDED removal"}, []string{"work beyond the SCOPE or an owner limit"}},
	} {
		src := readPlugin(t, c.file)
		for _, s := range c.has {
			if !strings.Contains(src, s) {
				t.Errorf("%s: lost %q", c.file, s)
			}
		}
		for _, s := range c.hasnt {
			if strings.Contains(src, s) {
				t.Errorf("%s: carries %q again", c.file, s)
			}
		}
	}
}

// TestScopeBlockLint_Mutants proves each assertion can fail.
func TestScopeBlockLint_Mutants(t *testing.T) {
	files, js, md, briefs := scopeInputs(t)
	review := "commands/review.md#" + "## Step 5: Launch Selected Agents (Parallel)"
	for _, m := range []struct {
		name, kind, key, old, repl, want string
	}{
		{"review reviewer template loses its slot (keep-in-sync note stays)", "mdline", review, "{scope_block: judge}", "", "carries neither"},
		{"opinion step 4.6 loses its prose slot", "md", "commands/opinion.md#" + "## Step 4.6: Challenge the Leading Option (Adversarial)", "{scope_block: ", "{scope_x: ", "carries neither"},
		{"backlog phase 1 reason too short", "md", "commands/backlog.md#### Phase 1: Explorer - Gather Context", "SCOPE-EXEMPT: backlog-wide scouting - no single task", "SCOPE-EXEMPT: x", "reason too short"},
		{"review.workflow reviewPrompt loses slot", "js", "skills/review-workflow/review.workflow.js", "${scopeText}${prContextBlock}", "${prContextBlock}", "carries neither"},
		{"plan.workflow planPrompt loses slot", "jsfn", "skills/plan-workflow/plan.workflow.js|planPrompt", "${scopeText}", "", "carries neither"},
		{"opinion.workflow challengePrompt loses slot", "jsfn", "skills/opinion-workflow/opinion.workflow.js|challengePrompt", "${scopeText}", "", "carries neither"},
		{"unnamed typed dispatch", "jsappend", "skills/review-workflow/review.workflow.js", "", "\nagent(`ultrathink`, {agentType: 'lets:x'})\n", "not a named builder"},
		{"team M1 loses its exemption", "md", "commands/team.md#" + "### Step M1: One Member (`spawn <role> [name]`)", "SCOPE-EXEMPT:", "SCOPE-EXPECT:", "carries neither"},
		{"agents.md item 3 loses SCOPE block", "brief", "protocol/agents.md Team mode", "SCOPE block", "scope text", "does not carry SCOPE block"},
	} {
		md2, js2, br2 := cloneStr(md), cloneStr(js), cloneBriefs(briefs)
		apply := func(text string) string {
			if m.old != "" && !strings.Contains(text, m.old) {
				t.Fatalf("%s: mutant cannot apply - %q not found", m.name, m.old)
			}
			return strings.ReplaceAll(text, m.old, m.repl)
		}
		switch m.kind {
		case "md":
			if _, ok := md2[m.key]; !ok {
				t.Fatalf("%s: mutant cannot apply - span %q not found", m.name, m.key)
			}
			md2[m.key] = apply(md2[m.key])
		case "mdline":
			// remove ONLY the operative slot lines (a line that starts with the slot); prose that names it stays
			if _, ok := md2[m.key]; !ok {
				t.Fatalf("%s: mutant cannot apply - span %q not found", m.name, m.key)
			}
			lines := strings.Split(md2[m.key], "\n")
			removed := 0
			for i, l := range lines {
				if strings.HasPrefix(strings.TrimSpace(l), m.old) {
					lines[i] = ""
					removed++
				}
			}
			if removed == 0 || !strings.Contains(md2[m.key], "`"+m.old+"`") {
				t.Fatalf("%s: mutant must remove a slot line and leave the prose note (removed %d)", m.name, removed)
			}
			md2[m.key] = strings.Join(lines, "\n")
		case "js":
			js2[m.key] = apply(js2[m.key])
		case "jsfn":
			parts := strings.SplitN(m.key, "|", 2)
			src := js2[parts[0]]
			body, ok := jsFuncBody(src, parts[1])
			if !ok {
				t.Fatalf("%s: mutant cannot apply - function %q not found", m.name, parts[1])
			}
			js2[parts[0]] = strings.Replace(src, body, apply(body), 1)
		case "jsappend":
			js2[m.key] += strings.ReplaceAll(m.repl, "\\n", "\n")
		case "brief":
			v, ok := br2[m.key]
			if !ok {
				t.Fatalf("%s: mutant cannot apply - brief %q not found", m.name, m.key)
			}
			br2[m.key] = [2]string{apply(v[0]), v[1]}
		}
		got, _ := scopeBlockProblems(md2, js2, br2)
		if !strings.Contains(strings.Join(got, "\n"), m.want) {
			t.Errorf("mutant %q: want a problem containing %q, got %q", m.name, m.want, got)
		}
	}
	_ = files
}

func cloneStr(m map[string]string) map[string]string {
	o := make(map[string]string, len(m))
	for k, v := range m {
		o[k] = v
	}
	return o
}

func cloneBriefs(m map[string][2]string) map[string][2]string {
	o := make(map[string][2]string, len(m))
	for k, v := range m {
		o[k] = v
	}
	return o
}
