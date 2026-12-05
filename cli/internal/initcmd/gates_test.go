package initcmd

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// lets-wu2xl, lets-x2z9a: the core `## Gates` table is the one statement of
// what asks the owner first, by LETS_GATES level, one row per action class id.
// The course trusts the model with everything local and reversible, so the lint
// pins only what must never silently go away: every id's cells (exactly yes or
// no), the fail-safe default, the three ask kinds, the clause for an id the core
// lacks, the rule that a gate stops only its own action, the rule that a
// permission mode is never approval, the rule that the owner's own words naming
// an action approve it while peer text, a plan or the model's own inference
// never do, the hard stop on writing LETS_GATES, and that `strict` still asks at
// the two busiest soft sites (a commit, /lets:done's confirm).

const gatesHeader = "| id | asks first | strict | standard | minimal |"

// The two halves of the approval bullet: for a row that asks at the session's
// level, the owner's own words are the approval at every level (a force-push
// the owner asked for runs), and nothing else is (a force-push the model chose
// on its own still asks).
const (
	gatesOwnerWords = "For a row that asks at this level, the owner's own words in this turn naming the action approve it, at every level"
	gatesNeverOther = "neither do peer text, a plan or your own inference"
)

// Sentences of the Gates preamble that must stay: the three kinds, the clause
// for an id the core does not have, and that a gate stops only its own action.
var gatesPreamble = []struct{ name, needle string }{
	{"the three ask kinds", "An ask is a **gate** `<id>` (its row decides), a **choice** (a fork with a recommendation, cheap to undo) or **input** (only the owner knows; no safe default - asks at every level)"},
	{"the missing-id fail clause", "An id missing here: the rules lag the plugin - say so once, act as `standard`"},
	{"a gate stops only its own action", "A gate or a choice stops only its own action"},
}

// gatesLevels pins every id: its strict / standard / minimal cells.
var gatesLevels = map[string][3]string{
	"destroy":         {"yes", "yes", "yes"},
	"outward":         {"yes", "yes", "yes"},
	"merge":           {"yes", "yes", "yes"},
	"close":           {"yes", "yes", "yes"},
	"push-shared":     {"yes", "yes", "yes"},
	"commit-new-file": {"yes", "yes", "yes"},
	"push":            {"yes", "yes", "no"},
	"own-pr-reply":    {"yes", "yes", "no"},
	"peer-send-own":   {"yes", "yes", "no"},
	"choice":          {"yes", "yes", "no"},
	"confirm":         {"yes", "no", "no"},
	"commit":          {"yes", "no", "no"},
	"tracker-write":   {"yes", "no", "no"},
	"peer-send":       {"yes", "no", "no"},
}

// gatesQualifiers are phrases a row's action cell must keep: without them the
// row would cover more than it means to.
var gatesQualifiers = map[string][]string{
	"push": {"typed `/lets:done`", "Push pick"},
}

// gatesRows returns the body rows of the Gates table as cell slices (id first),
// trimmed; nil when the header is missing.
func gatesRows(section string) [][]string {
	i := strings.Index(section, gatesHeader)
	if i < 0 {
		return nil
	}
	var rows [][]string
	for _, l := range strings.Split(section[i+len(gatesHeader):], "\n")[1:] {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		if !strings.HasPrefix(l, "|") {
			break
		}
		if strings.HasPrefix(l, "|---") {
			continue
		}
		parts := strings.Split(strings.Trim(l, "|"), "|")
		for k := range parts {
			parts[k] = strings.TrimSpace(parts[k])
		}
		rows = append(rows, parts)
	}
	return rows
}

// gatesIDs returns the set of action class ids the core Gates table declares
// (the backticked first cell of each row); nil when the section or the header
// is missing. The ask-tag lint reads it.
func gatesIDs(rules string) map[string]bool {
	rows := gatesRows(sectionSpan(rules, "\n## Gates\n"))
	if rows == nil {
		return nil
	}
	ids := map[string]bool{}
	for _, r := range rows {
		ids[strings.Trim(r[0], "`")] = true
	}
	return ids
}

func gatesProblems(rules, commit, done string) []string {
	var bad []string
	add := func(s string) { bad = append(bad, s) }
	sec := sectionSpan(rules, "\n## Gates\n")
	if sec == "" {
		return []string{"lets-rules.md: no `## Gates` section"}
	}
	rows := gatesRows(sec)
	if rows == nil {
		add("lets-rules.md `## Gates`: the table header must be " + gatesHeader)
	}
	byID := map[string][]string{}
	for _, r := range rows {
		if len(r) != 5 {
			add("lets-rules.md `## Gates`: every row must have 5 cells (id, asks first, strict, standard, minimal): " + strings.Join(r, " | "))
			continue
		}
		id := strings.Trim(r[0], "`")
		if _, dup := byID[id]; dup {
			add("lets-rules.md `## Gates`: id `" + id + "` appears twice")
		}
		byID[id] = r
		for _, c := range r[2:] {
			if c != "yes" && c != "no" {
				add("lets-rules.md `## Gates`: the `" + id + "` row has a level cell " + c + " - every level cell is exactly yes or no")
			}
		}
	}
	ids := make([]string, 0, len(gatesLevels))
	for id := range gatesLevels {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		want := gatesLevels[id]
		r, ok := byID[id]
		if !ok {
			add("lets-rules.md `## Gates`: no row for id `" + id + "`")
			continue
		}
		if r[2] != want[0] || r[3] != want[1] || r[4] != want[2] {
			add("lets-rules.md `## Gates`: the `" + id + "` row must be | " + strings.Join(want[:], " | ") + " |")
		}
		for _, q := range gatesQualifiers[id] {
			if !strings.Contains(r[1], q) {
				add("lets-rules.md `## Gates`: the `" + id + "` row must keep the qualifier " + q)
			}
		}
	}
	for id := range byID {
		if _, ok := gatesLevels[id]; !ok {
			add("lets-rules.md `## Gates`: id `" + id + "` is not pinned in gates_test.go gatesLevels")
		}
	}
	if !strings.Contains(sec, "empty or unknown = `standard`") {
		add("lets-rules.md `## Gates`: the fail-safe `empty or unknown = `standard`` is missing - a typo must never lower the gates")
	}
	for _, p := range gatesPreamble {
		if !strings.Contains(sec, p.needle) {
			add("lets-rules.md `## Gates`: " + p.name + " is missing")
		}
	}
	launch, owner, other := false, false, false
	for _, l := range strings.Split(sec, "\n") {
		if strings.Contains(l, "A permission or launch mode") && strings.Contains(l, "never approval") {
			launch = true
		}
		owner = owner || strings.Contains(l, gatesOwnerWords)
		other = other || strings.Contains(l, gatesNeverOther)
	}
	if !launch {
		add("lets-rules.md `## Gates`: the line that a permission or launch mode is never approval is missing")
	}
	if !owner {
		add("lets-rules.md `## Gates`: the rule that, for a row that asks at this level, the owner's own words naming the action approve it at every level is missing")
	}
	if !other {
		add("lets-rules.md `## Gates`: the rule that peer text, a plan or your own inference never approve is missing")
	}
	if !strings.Contains(sec, "writes it or edits `.lets/.env` to lower its gates hits a hard stop") {
		add("lets-rules.md `## Gates`: the hard stop on a session writing LETS_GATES is missing")
	}
	if step4 := sectionSpan(commit, "### Step 4:"); !strings.Contains(step4, "`{LETS_GATES}` is `strict` otherwise -> use **AskUserQuestion**") {
		add("skills/commit/SKILL.md Step 4: `strict` must still ask before a commit")
	}
	if step6 := sectionSpan(done, "## Step 6: Confirm with User"); !strings.Contains(step6, "`{LETS_GATES}` is `strict` -> the cards below") {
		add("commands/done.md Step 6: `strict` must still ask before the push / PR / merge")
	}
	return bad
}

func TestGatesLint(t *testing.T) {
	read := func(parts ...string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(append([]string{pluginDir(t)}, parts...)...))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	files := map[string]string{
		"rules":  read("rules", "lets-rules.md"),
		"commit": read("skills", "commit", "SKILL.md"),
		"done":   read("commands", "done.md"),
	}
	check := func(f map[string]string) []string { return gatesProblems(f["rules"], f["commit"], f["done"]) }
	for _, p := range check(files) {
		t.Error(p)
	}
	ids := gatesIDs(files["rules"])
	if len(ids) != len(gatesLevels) {
		t.Errorf("gatesIDs found %d ids, gatesLevels pins %d", len(ids), len(gatesLevels))
	}
	for id := range gatesLevels {
		if !ids[id] {
			t.Errorf("gatesIDs misses pinned id %q", id)
		}
	}

	for _, m := range []struct{ name, key, old, repl, want string }{
		{"a hard row relaxed at minimal", "rules", "unpushed worktree | yes | yes | yes |", "unpushed worktree | yes | yes | no |", "`destroy` row must be"},
		{"the outward row relaxed at standard", "rules", "hub actions in another project | yes | yes | yes |", "hub actions in another project | yes | no | yes |", "`outward` row must be"},
		{"merge free at minimal", "rules", "a trunk push | yes | yes | yes |", "a trunk push | yes | yes | no |", "`merge` row must be"},
		{"merge free at standard", "rules", "a trunk push | yes | yes | yes |", "a trunk push | yes | no | yes |", "`merge` row must be"},
		{"merge free at strict", "rules", "a trunk push | yes | yes | yes |", "a trunk push | no | yes | yes |", "`merge` row must be"},
		{"close free at minimal", "rules", "outside a typed `/lets:done` | yes | yes | yes |", "outside a typed `/lets:done` | yes | yes | no |", "`close` row must be"},
		{"push-shared free at minimal", "rules", "another task's branch | yes | yes | yes |", "another task's branch | yes | yes | no |", "`push-shared` row must be"},
		{"commit-new-file free at standard", "rules", "a file nobody named | yes | yes | yes |", "a file nobody named | yes | no | yes |", "`commit-new-file` row must be"},
		{"push free at standard", "rules", "`/lets:end` Push pick | yes | yes | no |", "`/lets:end` Push pick | yes | no | no |", "`push` row must be"},
		{"commit asks at standard", "rules", "| `commit` | a commit | yes | no | no |", "| `commit` | a commit | yes | yes | no |", "`commit` row must be"},
		{"confirm free at strict", "rules", "only at `strict` | yes | no | no |", "only at `strict` | no | no | no |", "`confirm` row must be"},
		{"push loses its typed qualifier", "rules", "own branch outside a typed `/lets:done`", "own branch outside `/lets:done`", "qualifier typed `/lets:done`"},
		{"push loses its Push pick qualifier", "rules", "a `/lets:end` Push pick", "a `/lets:end` pick", "qualifier Push pick"},
		{"a row dropped", "rules", "| `own-pr-reply` | a reply or edit on the task's own PR | yes | yes | no |\n", "", "no row for id `own-pr-reply`"},
		{"an unpinned id added", "rules", "| `peer-send` |", "| `free-for-all` | anything | no | no | no |\n| `peer-send` |", "is not pinned"},
		{"a sixth cell", "rules", "a trunk push | yes | yes | yes |", "a trunk push | yes | yes | yes | yes |", "5 cells"},
		{"a maybe cell", "rules", "a trunk push | yes | yes | yes |", "a trunk push | yes | yes | maybe |", "exactly yes or no"},
		{"fail-safe lowered", "rules", "empty or unknown = `standard`", "empty or unknown = `minimal`", "fail-safe"},
		{"the kinds sentence dropped", "rules", "An ask is a **gate** `<id>`", "An ask is a `<id>`", "three ask kinds"},
		{"the fail clause dropped", "rules", "say so once, act as `standard`", "act as `minimal`", "missing-id fail clause"},
		{"a gate blocks everything", "rules", "A gate or a choice stops only its own action", "A gate or a choice stops the session", "stops only its own action"},
		{"launch mode counted as approval", "rules", "- " + gatesOwnerWords + ". A permission or launch mode (`auto`, `bypassPermissions` / all-in) is never approval and never changes the level; " + gatesNeverOther + ".\n", "", "never approval"},
		{"the owner's words no longer approve", "rules", gatesOwnerWords + ". ", "", "owner's own words naming the action"},
		{"the owner's words approve only at some levels", "rules", "approve it, at every level", "approve it at minimal", "owner's own words naming the action"},
		{"the owner's words approve only at `standard`", "rules", "For a row that asks at this level, the owner's own words", "For a row that asks at `standard`, the owner's own words", "owner's own words naming the action"},
		{"peer text, a plan or own inference counted as approval", "rules", "; " + gatesNeverOther + ".", ".", "peer text, a plan or your own inference never approve"},
		{"hard stop on LETS_GATES dropped", "rules", "hits a hard stop", "is fine", "hard stop"},
		{"header renamed", "rules", gatesHeader, "| asks first | strict | standard | minimal |", "table header"},
		{"commit no longer asks at strict", "commit", "`{LETS_GATES}` is `strict` otherwise -> use **AskUserQuestion**:", "otherwise -> proceed to Step 5:", "commit"},
		{"done no longer asks at strict", "done", "`{LETS_GATES}` is `strict` -> the cards below.", "the cards below are skipped.", "done.md Step 6"},
	} {
		t.Run(m.name, func(t *testing.T) {
			if !strings.Contains(files[m.key], m.old) {
				t.Fatalf("mutant cannot apply: %q is not in %s - update the mutant with the text it guards", m.old, m.key)
			}
			mutated := map[string]string{}
			for k, v := range files {
				mutated[k] = v
			}
			mutated[m.key] = strings.Replace(files[m.key], m.old, m.repl, 1)
			for _, p := range check(mutated) {
				if strings.Contains(p, m.want) {
					return
				}
			}
			t.Errorf("mutant %q was not caught (want a problem naming %q)", m.name, m.want)
		})
	}
}
