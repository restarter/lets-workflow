package initcmd

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// lets-x2z9a Task 9: every ask in plugin text says which kind it is, so a model
// reading a command knows whether the core `## Gates` row lets it go on at this
// level. The lint polices plugin text only (never agents/, never the rules
// file) - it cannot show that a model stops asking.
//
//   - every `AskUserQuestion(` has an `Ask:` tag on the line directly above its
//     fence;
//   - every other line outside a fence that names `AskUserQuestion` carries a
//     tag on the same line, unless it is one of the lines that only talk about
//     the tool (askTagToolLines);
//   - every prose ask phrase (askTagPhrases) shares its line with a tag;
//   - every `Ask: gate <id>` names an id of the core table (gatesIDs) - checked
//     in every file, allowlisted or not.
//
// The allowlist is a ratchet: it started as every file that held an ask and
// only shrinks, one tagging commit at a time. The four lets-taero files stay on
// it for good (askTagPermanent), and every listed file must still hold an ask.
//
// The run-to-end pin (askTagRunToEnd): on the normal execution and completion
// path of execute, commit, done Steps 2-8 and review-round, every tag is a kind
// whose minimal cell is `no`, except `gate merge`, `gate commit-new-file` and
// `input`. Execute's "Discard it and replace" recovery and its isolated-worktree
// cleanup are `gate destroy`, skipped by name and pinned on their own. Both
// pins skip a file while it is on the allowlist.

// askTagRe is a tag; its group 2 is the gate id when the kind is a gate.
var askTagRe = regexp.MustCompile(`Ask: (gate ([a-z][a-z0-9-]*)|choice|input)\b`)

// askTagGateRe finds every gate tag, valid id or not.
var askTagGateRe = regexp.MustCompile(`Ask: gate (\S+)`)

// askTagPhrases are prose asks: a line holding one must carry a tag.
var askTagPhrases = regexp.MustCompile(`(?i)only on the (owner|user)'s yes|ask in words|user approves|stays? gated|needs the user's request`)

// askTagToolLines are lines that only talk about the tool, never an ask.
var askTagToolLines = []string{
	"If the spec below invokes any deferred tool",  // the deferred-tool header
	"AskUserQuestion strings",                      // the {LETS_FOO} / $LETS_FOO substitution note
	"When a step says ask, load the deferred tool", // the reworded deferred-tool header
	"no AskUserQuestion, no",                       // end.md Output: a step that asks nothing
	"AskUserQuestion follow-through rule",          // start.md: a pointer to core's Rule 7
	"cannot answer an `AskUserQuestion`",           // execute.md: why --auto refuses the trunk soft-gate
	"captures user intent via `AskUserQuestion`",   // worktree.md: what the command is
	"asks no AskUserQuestion gate",                 // check.md: what the command is not
	"captures intent via `AskUserQuestion`",        // statusline.md: what the command is
	"captures user prefs via AskUserQuestion",      // init.md: what the command is
	"## AskUserQuestion Conventions`",              // init.md: a pointer to core's label rule
	"`AskUserQuestion` needs 2-4 options",          // review.md: how the tool takes options
}

// askTagAllow is the ratchet: files not yet tagged. It only shrinks.
var askTagAllow = map[string]bool{
	"commands/update.md":                          true,
	"protocol/peers.md":                           true,
	"skills/orc/SKILL.md":                         true,
	"skills/protocol-orchestrator-offer/SKILL.md": true,
}

// askTagPermanent are the lets-taero files: on the allowlist for good.
var askTagPermanent = []string{
	"commands/update.md",
	"protocol/peers.md",
	"skills/orc/SKILL.md",
	"skills/protocol-orchestrator-offer/SKILL.md",
}

// askTagRunToEnd names the regions of the run-to-end pin: a file and the span
// of it on the normal execution and completion path ("" = the whole file).
var askTagRunToEnd = []struct{ file, from, to string }{
	{"commands/execute.md", "", ""},
	{"skills/commit/SKILL.md", "", ""},
	{"commands/done.md", "\n## Step 2: ", "\n## Step 9: "},
	{"commands/review-round.md", "", ""},
}

// askTagRunToEndKept are the kinds that may still ask on that path.
var askTagRunToEndKept = map[string]bool{"gate merge": true, "gate commit-new-file": true, "input": true}

// askTagDestroySites are skipped by the run-to-end pin by name and pinned here:
// each region of execute.md must carry its `gate destroy` tag, and the cleanup
// must say what minimal does.
var askTagDestroySites = []struct{ name, from, to string }{
	{"the Discard recovery asks at every level", "- **Discard it and replace**", "\n- **Keep it and stop**"},
	{"the isolated cleanup asks at strict / standard", "**Isolated groups' worktrees.**", "\n## Step 6: "},
}

const askTagCleanupMinimal = "At `minimal` the completion does not stop on this question: it skips the cleanup, finishes the run, and reports each kept worktree and branch"

// askTagHasAsk reports whether a file holds an ask: it names the tool or a
// prose ask phrase.
func askTagHasAsk(s string) bool {
	return strings.Contains(s, "AskUserQuestion") || askTagPhrases.MatchString(s)
}

func askTagIsFence(line string) bool {
	return strings.HasPrefix(strings.TrimSpace(line), "```")
}

// askTagFileProblems lints one file's tags.
func askTagFileProblems(rel, s string, ids map[string]bool, allowed bool) []string {
	var bad []string
	lines := strings.Split(s, "\n")
	inFence, fenceAt := false, -1
	for i, l := range lines {
		for _, m := range askTagGateRe.FindAllStringSubmatch(l, -1) {
			id := strings.TrimRight(m[1], ".,;:)`")
			if !ids[id] {
				bad = append(bad, rel+":"+strconv.Itoa(i+1)+": `Ask: gate "+id+"` names no row of the core `## Gates` table")
			}
		}
		if askTagIsFence(l) {
			if !inFence {
				fenceAt = i
			}
			inFence = !inFence
			continue
		}
		if allowed {
			continue
		}
		if inFence {
			if strings.Contains(l, "AskUserQuestion(") && (fenceAt == 0 || !askTagRe.MatchString(lines[fenceAt-1])) {
				bad = append(bad, rel+":"+strconv.Itoa(i+1)+": `AskUserQuestion(` with no `Ask:` tag on the line directly above its fence")
			}
			continue
		}
		tagged := askTagRe.MatchString(l)
		if strings.Contains(l, "AskUserQuestion") && !tagged && !askTagToolLine(l) {
			bad = append(bad, rel+":"+strconv.Itoa(i+1)+": a prose line naming `AskUserQuestion` with no `Ask:` tag on it")
		}
		if askTagPhrases.MatchString(l) && !tagged {
			bad = append(bad, rel+":"+strconv.Itoa(i+1)+": a prose ask with no `Ask:` tag on its line")
		}
	}
	return bad
}

func askTagToolLine(l string) bool {
	for _, t := range askTagToolLines {
		if strings.Contains(l, t) {
			return true
		}
	}
	return false
}

// askTagProblems lints every file of the scope (rel path -> text) against the
// core rules' id table.
func askTagProblems(files map[string]string, rules string) []string {
	ids := gatesIDs(rules)
	var bad []string
	if ids == nil {
		return []string{"lets-rules.md: no `## Gates` table - the tag lint has no ids to check"}
	}
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		bad = append(bad, askTagFileProblems(n, files[n], ids, askTagAllow[n])...)
	}
	// the ratchet: a listed file still holds an ask, and the permanent ones stay listed
	for _, n := range sortedKeys(askTagAllow) {
		s, ok := files[n]
		if !ok {
			bad = append(bad, "asktag allowlist: "+n+" does not exist - drop it")
			continue
		}
		if !askTagHasAsk(s) {
			bad = append(bad, "asktag allowlist: "+n+" holds no ask any more - drop it from the allowlist")
		}
	}
	return append(bad, askTagAllowProblems(askTagAllow)...)
}

// askTagAllowProblems pins the finished ratchet: the allowlist is exactly the
// four lets-taero files - a fifth entry, or a missing one, fails.
func askTagAllowProblems(allow map[string]bool) []string {
	var bad []string
	perm := map[string]bool{}
	for _, n := range askTagPermanent {
		perm[n] = true
		if !allow[n] {
			bad = append(bad, "asktag allowlist: "+n+" is a lets-taero file - it stays on the allowlist")
		}
	}
	for _, n := range sortedKeys(allow) {
		if !perm[n] {
			bad = append(bad, "asktag allowlist: "+n+" is not a lets-taero file - the migration is done, the allowlist holds exactly the four permanent files; tag the file instead")
		}
	}
	return bad
}

// askTagRunToEndProblems applies the run-to-end pin and the destroy pins.
func askTagRunToEndProblems(files map[string]string, rules string, allow map[string]bool) []string {
	minimal := map[string]string{}
	for _, r := range gatesRows(sectionSpan(rules, "\n## Gates\n")) {
		if len(r) == 5 {
			minimal[strings.Trim(r[0], "`")] = r[4]
		}
	}
	var bad []string
	exec := files["commands/execute.md"]
	for _, region := range askTagRunToEnd {
		if allow[region.file] {
			continue
		}
		s := files[region.file]
		if region.from != "" {
			s = askTagBetween(s, region.from, region.to)
		}
		if region.file == "commands/execute.md" {
			for _, d := range askTagDestroySites {
				s = strings.Replace(s, askTagBetween(exec, d.from, d.to), "", 1)
			}
		}
		for _, l := range strings.Split(s, "\n") {
			for _, m := range askTagRe.FindAllStringSubmatch(l, -1) {
				kind := m[1]
				if askTagRunToEndKept[kind] {
					continue
				}
				// the run-to-end promise is the task's own PR: `outward` beside
				// `own-pr-reply` on one tag line is the other-PR branch of that card
				if kind == "gate outward" && strings.Contains(l, "Ask: gate own-pr-reply") {
					continue
				}
				id := kind
				if m[2] != "" {
					id = m[2]
				}
				if minimal[id] != "no" {
					bad = append(bad, "run-to-end: "+region.file+" tags `"+kind+"` on the normal path, a row that still asks at minimal")
				}
			}
		}
	}
	if !allow["commands/execute.md"] {
		for _, d := range askTagDestroySites {
			if !strings.Contains(askTagBetween(exec, d.from, d.to), "Ask: gate destroy") {
				bad = append(bad, "run-to-end: execute.md - "+d.name+" (`Ask: gate destroy`)")
			}
		}
		if !strings.Contains(askTagBetween(exec, askTagDestroySites[1].from, askTagDestroySites[1].to), askTagCleanupMinimal) {
			bad = append(bad, "run-to-end: execute.md - the isolated cleanup is skipped and reported at minimal")
		}
	}
	return bad
}

// askTagBetween returns s from `from` up to the next `to` ("" when from is absent).
func askTagBetween(s, from, to string) string {
	i := strings.Index(s, from)
	if i < 0 {
		return ""
	}
	rest := s[i:]
	if j := strings.Index(rest[len(from):], to); j >= 0 {
		return rest[:len(from)+j]
	}
	return rest
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func askTagScope(t *testing.T) (map[string]string, string) {
	t.Helper()
	root := pluginDir(t)
	files := map[string]string{}
	for _, dir := range []string{"commands", "skills", "protocol"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(p string, d fs.DirEntry, err error) error {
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
	}
	rules, err := os.ReadFile(filepath.Join(root, "rules", "lets-rules.md"))
	if err != nil {
		t.Fatal(err)
	}
	return files, string(rules)
}

func TestAskTagLint(t *testing.T) {
	files, rules := askTagScope(t)
	if len(files) < 30 {
		t.Fatalf("asktag scope holds %d files - the walk found too little to lint", len(files))
	}
	for _, p := range askTagProblems(files, rules) {
		t.Error(p)
	}
	for _, p := range askTagRunToEndProblems(files, rules, askTagAllow) {
		t.Error(p)
	}
	for _, n := range askTagPermanent {
		if !askTagHasAsk(files[n]) {
			t.Errorf("asktag: permanent %s holds no ask any more - drop it from the allowlist and askTagPermanent", n)
		}
	}
}

// TestAskTagLint_Mutants proves each guard can fail. A fixture file outside
// the allowlist carries tagged and untagged asks.
func TestAskTagLint_Mutants(t *testing.T) {
	_, rules := askTagScope(t)
	const clean = "# Fixture\n\n> **IMPORTANT:** If the spec below invokes any deferred tool (e.g. `AskUserQuestion`), you MUST load and call it.\n\nAsk: gate push\n```\nAskUserQuestion(\n  questions=[]\n)\n```\n\nAsk: choice - 2+ viable approaches -> `AskUserQuestion` with the recommendation.\n\nAsk: input - ask in words which path holds the secret.\n"
	fixture := func(s string) map[string]string {
		return map[string]string{"commands/zz-fixture.md": s}
	}
	if p := askTagFileProblems("commands/zz-fixture.md", clean, gatesIDs(rules), false); len(p) != 0 {
		t.Fatalf("the clean fixture must pass, got %v", p)
	}
	for _, m := range []struct{ name, old, repl, want string }{
		{"an untagged fenced ask", "Ask: gate push\n```", "```", "no `Ask:` tag on the line directly above its fence"},
		{"a blank line between tag and fence", "Ask: gate push\n```", "Ask: gate push\n\n```", "no `Ask:` tag on the line directly above its fence"},
		{"an untagged prose AskUserQuestion line", "Ask: choice - 2+ viable approaches", "2+ viable approaches", "a prose line naming `AskUserQuestion`"},
		{"an untagged prose ask phrase", "Ask: input - ask in words", "Then ask in words", "a prose ask with no `Ask:` tag"},
		{"an unknown gate id", "Ask: gate push", "Ask: gate shove", "`Ask: gate shove` names no row"},
	} {
		t.Run(m.name, func(t *testing.T) {
			if !strings.Contains(clean, m.old) {
				t.Fatalf("mutant cannot apply: %q", m.old)
			}
			for _, p := range askTagProblems(fixture(strings.Replace(clean, m.old, m.repl, 1)), rules) {
				if strings.Contains(p, m.want) {
					return
				}
			}
			t.Errorf("mutant %q was not caught (want %q)", m.name, m.want)
		})
	}

	// an unknown id is caught in an allowlisted file too
	if p := askTagFileProblems("commands/done.md", "Ask: gate shove\n", gatesIDs(rules), true); len(p) != 1 {
		t.Errorf("an unknown gate id in an allowlisted file must fail, got %v", p)
	}
	// the finished ratchet: a fifth entry fails, so does a dropped permanent one
	grown := map[string]bool{"commands/done.md": true}
	for _, n := range askTagPermanent {
		grown[n] = true
	}
	if !askTagContains(askTagAllowProblems(grown), "commands/done.md is not a lets-taero file") {
		t.Error("a fifth allowlist entry must fail")
	}
	shrunk := map[string]bool{}
	for _, n := range askTagPermanent[1:] {
		shrunk[n] = true
	}
	if !askTagContains(askTagAllowProblems(shrunk), askTagPermanent[0]+" is a lets-taero file") {
		t.Error("a dropped permanent allowlist entry must fail")
	}
	// a listed file with no ask must leave the allowlist
	if p := askTagProblems(map[string]string{"commands/update.md": "no asks here"}, rules); !askTagContains(p, "commands/update.md holds no ask any more") {
		t.Errorf("an allowlisted file with no ask must be reported, got %v", p)
	}
}

// TestAskTagRunToEnd_Mutants runs the run-to-end pin on fixtures with an empty
// allowlist, so it can fail while the real files are still listed.
func TestAskTagRunToEnd_Mutants(t *testing.T) {
	_, rules := askTagScope(t)
	none := map[string]bool{}
	exec := "Ask: choice\n```\nAskUserQuestion(\n```\nAsk: input\n- **Discard it and replace** -> Ask: gate destroy - ask in words.\n- **Keep it and stop** -> nothing.\n**Isolated groups' worktrees.** Equal -> Ask: gate destroy - it asks at every level.\n\n" + askTagCleanupMinimal + ".\n\n## Step 6: Record\n"
	files := map[string]string{
		"commands/execute.md":      exec,
		"skills/commit/SKILL.md":   "Ask: gate commit\nAsk: gate commit-new-file\n",
		"commands/done.md":         "## Step 1: x\nAsk: gate destroy\n## Step 2: y\nAsk: gate merge\n## Step 9: z\nAsk: gate outward\n",
		"commands/review-round.md": "Ask: choice\nAsk: gate own-pr-reply / Ask: gate outward\n",
	}
	if p := askTagRunToEndProblems(files, rules, none); len(p) != 0 {
		t.Fatalf("the clean run-to-end fixture must pass, got %v", p)
	}
	for _, m := range []struct{ name, file, old, repl, want string }{
		{"a shared push on the commit path", "skills/commit/SKILL.md", "Ask: gate commit\n", "Ask: gate push-shared\nAsk: gate commit\n", "skills/commit/SKILL.md tags `gate push-shared`"},
		{"an outward ask in done Steps 2-8", "commands/done.md", "Ask: gate merge", "Ask: gate outward", "commands/done.md tags `gate outward`"},
		{"an outward ask alone on the review-round path", "commands/review-round.md", "Ask: gate own-pr-reply / Ask: gate outward", "Ask: gate outward", "commands/review-round.md tags `gate outward`"},
		{"a destroy ask on the review-round path", "commands/review-round.md", "Ask: choice", "Ask: gate destroy", "commands/review-round.md tags `gate destroy`"},
		{"the Discard recovery untagged", "commands/execute.md", "-> Ask: gate destroy - ask in words.", "-> ask in words.", "the Discard recovery asks at every level"},
		{"the cleanup untagged", "commands/execute.md", "Equal -> Ask: gate destroy - it asks", "Equal -> it asks", "the isolated cleanup asks at strict / standard"},
		{"the cleanup asks at minimal", "commands/execute.md", askTagCleanupMinimal, "At `minimal` it asks too", "skipped and reported at minimal"},
		{"a destroy ask elsewhere on the execute path", "commands/execute.md", "Ask: input\n", "Ask: gate destroy\n", "commands/execute.md tags `gate destroy`"},
	} {
		t.Run(m.name, func(t *testing.T) {
			if !strings.Contains(files[m.file], m.old) {
				t.Fatalf("mutant cannot apply: %q is not in %s", m.old, m.file)
			}
			mutated := map[string]string{}
			for k, v := range files {
				mutated[k] = v
			}
			mutated[m.file] = strings.Replace(files[m.file], m.old, m.repl, 1)
			if !askTagContains(askTagRunToEndProblems(mutated, rules, none), m.want) {
				t.Errorf("mutant %q was not caught (want %q)", m.name, m.want)
			}
		})
	}
}

func askTagContains(ps []string, want string) bool {
	for _, p := range ps {
		if strings.Contains(p, want) {
			return true
		}
	}
	return false
}

// askTagSharedCards are the cards one fence serves for several kinds: the tag
// line declares every branch, so a reader that resolves the gate from the tag
// alone never skips the branch that asks at more levels.
var askTagSharedCards = []struct{ file, tags, question string }{
	{"commands/github-pr.md", "Ask: gate push / Ask: gate push-shared / Ask: gate outward", "Fixes ready. How to proceed?"},
	{"commands/done.md", "Ask: gate confirm / Ask: gate commit-new-file", "You have uncommitted changes. What to do?"},
	{"skills/commit/SKILL.md", "Ask: gate commit / Ask: gate commit-new-file", "Commit with this message?"},
}

func askTagSharedCardProblems(files map[string]string) []string {
	var bad []string
	for _, c := range askTagSharedCards {
		if !strings.Contains(files[c.file], "\n"+c.tags+"\n```\nAskUserQuestion(\n  questions=[{\n    question: \""+c.question+"\"") {
			bad = append(bad, c.file+": the card \""+c.question+"\" must carry `"+c.tags+"`")
		}
	}
	return bad
}

func TestAskTagSharedCards(t *testing.T) {
	files, _ := askTagScope(t)
	for _, p := range askTagSharedCardProblems(files) {
		t.Error(p)
	}
	for _, c := range askTagSharedCards {
		tags := strings.Split(c.tags, " / ")
		for i, tag := range tags {
			rest := append(append([]string{}, tags[:i]...), tags[i+1:]...)
			mutated := map[string]string{}
			for k, v := range files {
				mutated[k] = v
			}
			mutated[c.file] = strings.Replace(files[c.file], "\n"+c.tags+"\n```", "\n"+strings.Join(rest, " / ")+"\n```", 1)
			if mutated[c.file] == files[c.file] {
				t.Fatalf("mutant cannot apply: %s has no `%s` line", c.file, c.tags)
			}
			if !askTagContains(askTagSharedCardProblems(mutated), c.question) {
				t.Errorf("%s: dropping `%s` was not caught", c.file, tag)
			}
		}
	}
}
