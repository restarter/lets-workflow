package initcmd

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// lets-x2z9a: a grant pre-answers gate rows the owner already answered, so the
// list of grants is closed. grantsProblems pins it on the plugin text:
//   - every `approved=` value anywhere in plugin text is one of the four the
//     commit skill accepts (three grants and the non-grant `plan-files`);
//   - the core Grants bullet holds exactly the four grant names, and each names
//     only rows of the core table that are not yes / yes / yes (no grant may
//     cover a row that asks at every level);
//   - commit Step 4 runs the new-file check before any grant and keeps its four
//     sources of a named file, so a grant never commits a file nobody named;
//   - /lets:execute passes the run grant only for straight-through and auto, the
//     fallback included, and plan-files for step-by-step.
//
// It reads only its argument, so TestGrants feeds it in-memory mutants.

var grantsApprovedValues = map[string]bool{"run": true, "plan-files": true, "review-accept": true, "review-loop": true}

var grantsNames = []string{"review-accept", "review-loop", "run", "standing"}

var (
	grantsApprovedRe = regexp.MustCompile("approved=([a-z][a-z-]*)")
	grantsStartRe    = regexp.MustCompile("`([a-z][a-z-]*)` \\(")
	grantsNextRe     = regexp.MustCompile("; `[a-z][a-z-]*` \\(")
	grantsTickRe     = regexp.MustCompile("`([^`]+)`")
)

// commit Step 4: the new-file check comes first, then the grant; four sources
// name a new file, and any other one asks at every level.
const (
	grantsNewFileFirst = "1. **New files first, on their own.**"
	grantsGrantStep    = "2. **Then the commit question by level, which a grant pre-answers.** `approved=run`, `approved=review-accept` or `approved=review-loop` -> no question"
)

var grantsNewFileCases = []struct{ name, needle string }{
	{"a plan-named file", "a `Create:` line of the approved plan's tasks being committed, with `approved=plan-files` or `approved=run`"},
	{"an owner-named file", "the owner's own message in this conversation asking to create it"},
	{"an owner-named file counts at strict too", "the owner's own message in this conversation asking to create it (by path, or unambiguously by name) - at every level, `strict` included"},
	{"the owner's words naming the commit approve it at strict", "At `strict` the owner's own words in this turn naming this commit (\"commit this\", \"commit the fix\") approve it: no question, `strict` included - the question stays when either the commit or a new file is not named."},
	{"a card-approved file", "`/lets:done` Step 2's **Commit first** card that listed it"},
	{"a review-accepted file", "a chunk accepted through `approved=review-accept`"},
	{"a team-accepted file is named only by the plan or an architect / owner addendum", "under team acceptance only the plan's `Create:` paths and allowlist addenda `by: architect` / `by: owner`"},
	{"a genuinely unnamed file", "Any other new file asks at every level (`gate commit-new-file`), whatever the grant"},
}

// execute: which value each mode passes, the fallback included.
var grantsExecuteCases = []struct{ name, section, needle string }{
	{"--auto passes run", "", "commit at each plan commit point through `Skill(skill: \"lets:commit\", args: \"approved=run\")` WITHOUT re-asking - the `run` grant"},
	{"straight-through passes run", "**Handle response (sets the mode that Step 5 obeys):**", "- **Straight-through** -> Step 5 (native plan mode); after the plan-mode approval, implement all tasks with NO per-task pause and commit at each plan commit point through `Skill(skill: \"lets:commit\", args: \"approved=run\")`"},
	{"step-by-step passes plan-files", "**Handle response (sets the mode that Step 5 obeys):**", "- **Step-by-step** -> Step 5 (native plan mode); after the plan-mode approval, implement one task, pause for user review before the next, and commit through `Skill(skill: \"lets:commit\", args: \"approved=plan-files\")`"},
	{"fallback straight-through / auto (strict too) passes run", "**Fallback:**", "straight-through or auto -> `Skill(skill: \"lets:commit\", args: \"approved=run\")` (the `run` grant: no commit question at any level, `strict` included)"},
	{"a team-accepted deviation test file still asks", "", "Under `accepted_by: team`, a new path of the chunk (untracked, or a staged addition) that is neither in the plan's `Create:` lines nor an allowlist addendum `by: architect` / `by: owner` - a `by: deviation` test file included - was named by nobody: before staging, Ask: gate commit-new-file"},
	{"pipelined / isolated: the owner answers before the implementer commits the file", "", "In a `pipelined` run or an isolated group the path arrives uncommitted (`Path added: <path> (uncommitted - awaiting the owner)`): the implementer commits nothing outside its allowlist, so before any amendment, Ask: gate commit-new-file"},
	{"pipelined: no move-on while the path waits", "", "A report whose `**Deviation (resolved)**` names an uncommitted path does not move on: the owner's answer above comes first."},
	{"the owner's yes re-records the path as by: owner", "", "yes -> persist each such path as `by: owner` - its plan `## Allowlist addendum` line and its `allowlist_amendments[]` entry, as the pipelined / isolated path does - then go on"},
	{"an owner-accepted file does not ask", "", "Under `accepted_by: owner` the owner's Accept saw the patch, so its new files are named."},
	{"fallback step-by-step passes plan-files", "**Fallback:**", "step-by-step -> `Skill(skill: \"lets:commit\", args: \"approved=plan-files\")` (no grant: it confirms each commit at `strict`)"},
}

// grantsBullet returns the core `- **Grants**` line.
func grantsBullet(rules string) string {
	for _, l := range strings.Split(sectionSpan(rules, "\n## Gates\n"), "\n") {
		if strings.HasPrefix(l, "- **Grants**") {
			return l
		}
	}
	return ""
}

// grantsParse returns each grant of the bullet with the backticked tokens after
// its `->`. A grant starts at a backticked name followed by " (", its paren is
// balanced, and its covered ids run to the next "; `name` (" or the line's end.
func grantsParse(bullet string) map[string][]string {
	out := map[string][]string{}
	rest := bullet
	for {
		loc := grantsStartRe.FindStringSubmatchIndex(rest)
		if loc == nil {
			return out
		}
		name := rest[loc[2]:loc[3]]
		i, depth := loc[1]-1, 0
		for ; i < len(rest); i++ {
			if rest[i] == '(' {
				depth++
			} else if rest[i] == ')' {
				depth--
				if depth == 0 {
					break
				}
			}
		}
		if i >= len(rest) {
			return out
		}
		tail := rest[i+1:]
		if !strings.HasPrefix(tail, " -> ") {
			rest = tail
			continue
		}
		end := len(tail)
		if n := grantsNextRe.FindStringIndex(tail); n != nil {
			end = n[0]
		}
		var ids []string
		for _, m := range grantsTickRe.FindAllStringSubmatch(tail[:end], -1) {
			ids = append(ids, m[1])
		}
		out[name] = ids
		rest = tail[end:]
	}
}

func grantsProblems(f map[string]string) []string {
	var bad []string
	add := func(s string) { bad = append(bad, s) }

	// 1. every approved= value in plugin text is one of the four
	keys := make([]string, 0, len(f))
	for k := range f {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		for _, m := range grantsApprovedRe.FindAllStringSubmatch(f[k], -1) {
			if !grantsApprovedValues[m[1]] {
				add(k + ": `approved=" + m[1] + "` is not one of the four values the commit skill accepts (run, plan-files, review-accept, review-loop)")
			}
		}
	}

	// 2. the core Grants bullet: exactly four grants, none over a yes/yes/yes row
	rules := f["rules/lets-rules.md"]
	bullet := grantsBullet(rules)
	if bullet == "" {
		add("lets-rules.md `## Gates`: the `- **Grants**` bullet is missing")
	} else {
		grants := grantsParse(bullet)
		got := make([]string, 0, len(grants))
		for g := range grants {
			got = append(got, g)
		}
		sort.Strings(got)
		if strings.Join(got, ",") != strings.Join(grantsNames, ",") {
			add("lets-rules.md Grants: the closed list must be exactly " + strings.Join(grantsNames, ", ") + ", found " + strings.Join(got, ", "))
		}
		rows := map[string][]string{}
		for _, r := range gatesRows(sectionSpan(rules, "\n## Gates\n")) {
			if len(r) == 5 {
				rows[strings.Trim(r[0], "`")] = r
			}
		}
		for _, g := range got {
			if len(grants[g]) == 0 {
				add("lets-rules.md Grants: `" + g + "` names no row")
			}
			for _, id := range grants[g] {
				if id == "strict" || id == "standard" || id == "minimal" {
					continue
				}
				r, ok := rows[id]
				if !ok {
					add("lets-rules.md Grants: `" + g + "` names `" + id + "`, which is not a row of the table")
					continue
				}
				if r[2] == "yes" && r[3] == "yes" && r[4] == "yes" {
					add("lets-rules.md Grants: `" + g + "` covers `" + id + "`, a row that asks at every level")
				}
			}
		}
	}

	// 3. commit Step 4: new files first, then the grant; the four sources
	step4 := sectionSpan(f["skills/commit/SKILL.md"], "### Step 4:")
	i, j := strings.Index(step4, grantsNewFileFirst), strings.Index(step4, grantsGrantStep)
	if i < 0 || j < 0 || i > j {
		add("skills/commit/SKILL.md Step 4: the new-file check must run first, on its own, before any grant pre-answers the commit question")
	}
	for _, c := range grantsNewFileCases {
		if !strings.Contains(step4, c.needle) {
			add("skills/commit/SKILL.md Step 4: " + c.name + " - missing: " + c.needle)
		}
	}
	if !strings.Contains(sectionSpan(f["skills/commit/SKILL.md"], "## Arguments"), "These are the four accepted values") {
		add("skills/commit/SKILL.md Arguments: the four accepted values must be stated as a closed list")
	}

	// 4. execute: who passes what
	exe := f["commands/execute.md"]
	for _, c := range grantsExecuteCases {
		hay := exe
		if c.section != "" {
			k := strings.Index(exe, c.section)
			if k < 0 {
				add("commands/execute.md: " + c.name + " - section " + c.section + " missing")
				continue
			}
			hay = exe[k:]
			if e := strings.Index(hay[len(c.section):], "\n## "); e >= 0 {
				hay = hay[:len(c.section)+e]
			}
		}
		if !strings.Contains(hay, c.needle) {
			add("commands/execute.md: " + c.name)
		}
	}
	return bad
}

func TestGrants(t *testing.T) {
	root := pluginDir(t)
	files := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || (!strings.HasSuffix(p, ".md") && !strings.HasSuffix(p, ".js")) {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		files[filepath.ToSlash(rel)] = string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, must := range []string{"rules/lets-rules.md", "skills/commit/SKILL.md", "commands/execute.md"} {
		if _, ok := files[must]; !ok {
			t.Fatalf("%s not found - the grants lint would cover nothing", must)
		}
	}
	for _, p := range grantsProblems(files) {
		t.Error(p)
	}

	mutants := []struct{ name, key, old, repl, want string }{
		{"an unknown approved= value", "commands/execute.md", `args: "approved=run")` + "` WITHOUT re-asking - the", `args: "approved=everything")` + "` WITHOUT re-asking - the", "`approved=everything` is not one of the four"},
		{"a fifth grant", "rules/lets-rules.md", "; `standing` (", "; `skip-all` (any panel) -> `confirm`; `standing` (", "closed list must be exactly"},
		{"a grant over merge", "rules/lets-rules.md", "-> `peer-send` at `strict`", "-> `merge`", "covers `merge`, a row that asks at every level"},
		{"a grant over a missing row", "rules/lets-rules.md", "-> `peer-send` at `strict`", "-> `anything`", "not a row of the table"},
		{"the grant before the new-file check", "skills/commit/SKILL.md", grantsNewFileFirst, "3. **New files last.**", "new-file check must run first"},
		{"a plan-named file loses its source", "skills/commit/SKILL.md", "with `approved=plan-files` or `approved=run`;", "with `approved=plan-files`;", "a plan-named file"},
		{"an owner-named file loses its source", "skills/commit/SKILL.md", "the owner's own message in this conversation asking to create it", "the owner's message", "an owner-named file"},
		{"an owner-named file asks at strict", "skills/commit/SKILL.md", "- at every level, `strict` included (core `## Gates`", ", at `standard` / `minimal` (core `## Gates`", "counts at strict too"},
		{"strict asks despite the owner's words", "skills/commit/SKILL.md", " At `strict` the owner's own words in this turn naming this commit", " At `strict` it asks even when the owner's words name this commit", "naming the commit approve it at strict"},
		{"a card-approved file loses its source", "skills/commit/SKILL.md", "`/lets:done` Step 2's **Commit first** card that listed it", "a card", "a card-approved file"},
		{"a grant commits an unnamed file", "skills/commit/SKILL.md", "Any other new file asks at every level (`gate commit-new-file`), whatever the grant", "Any other new file asks unless a grant is set", "a genuinely unnamed file"},
		{"the closed list opened", "skills/commit/SKILL.md", "These are the four accepted values", "These are some accepted values", "closed list"},
		{"straight-through loses the run grant", "commands/execute.md", "with NO per-task pause and commit at each plan commit point through `Skill(skill: \"lets:commit\", args: \"approved=run\")`", "with NO per-task pause and commit at each plan commit point through `Skill(skill: \"lets:commit\", args: \"approved=plan-files\")`", "straight-through passes run"},
		{"step-by-step gets the run grant", "commands/execute.md", "pause for user review before the next, and commit through `Skill(skill: \"lets:commit\", args: \"approved=plan-files\")`", "pause for user review before the next, and commit through `Skill(skill: \"lets:commit\", args: \"approved=run\")`", "step-by-step passes plan-files"},
		{"a team-accepted deviation file commits unasked", "commands/execute.md", " - a `by: deviation` test file included - was named by nobody: before staging, Ask: gate commit-new-file", " - a `by: deviation` test file included - is committed", "a team-accepted deviation test file still asks"},
		{"a plan Create file asks", "commands/execute.md", "that is neither in the plan's `Create:` lines nor an allowlist addendum", "that is not an allowlist addendum", "a team-accepted deviation test file still asks"},
		{"pipelined commits the file before the owner", "commands/execute.md", "the implementer commits nothing outside its allowlist, so before any amendment, Ask: gate commit-new-file", "the implementer commits it", "pipelined / isolated: the owner answers"},
		{"pipelined moves on past a waiting path", "commands/execute.md", " A report whose `**Deviation (resolved)**` names an uncommitted path does not move on: the owner's answer above comes first.", "", "no move-on while the path waits"},
		{"the owner's yes keeps by: deviation", "commands/execute.md", "yes -> persist each such path as `by: owner` - its plan `## Allowlist addendum` line and its `allowlist_amendments[]` entry, as the pipelined / isolated path does - then go on", "yes -> go on", "re-records the path as by: owner"},
		{"an owner-accepted file asks again", "commands/execute.md", "Under `accepted_by: owner` the owner's Accept saw the patch, so its new files are named.", "Under `accepted_by: owner` its new files ask too.", "an owner-accepted file does not ask"},
		{"review-accept names every team-accepted file", "skills/commit/SKILL.md", "under team acceptance only the plan's `Create:` paths and allowlist addenda `by: architect` / `by: owner`", "under team acceptance every file", "a team-accepted file is named only"},
		{"fallback strict auto asks again", "commands/execute.md", "no commit question at any level, `strict` included", "no commit question below `strict`", "fallback straight-through / auto"},
		{"fallback step-by-step gets the run grant", "commands/execute.md", "step-by-step -> `Skill(skill: \"lets:commit\", args: \"approved=plan-files\")` (no grant", "step-by-step -> `Skill(skill: \"lets:commit\", args: \"approved=run\")` (no grant", "fallback step-by-step passes plan-files"},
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
			for _, p := range grantsProblems(mutated) {
				if strings.Contains(p, m.want) {
					return
				}
			}
			t.Errorf("mutant %q was not caught (want a problem naming %q)", m.name, m.want)
		})
	}

	// the parser reads the four grants with the rows they name
	got := grantsParse(grantsBullet(files["rules/lets-rules.md"]))
	if strings.Join(got["review-loop"], ",") != "commit,push,own-pr-reply,choice" {
		t.Errorf("grantsParse: review-loop covers %v, want commit, push, own-pr-reply, choice", got["review-loop"])
	}
	if strings.Join(got["standing"], ",") != "peer-send,strict" {
		t.Errorf("grantsParse: standing covers %v, want peer-send at strict", got["standing"])
	}
}
