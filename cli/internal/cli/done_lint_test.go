package cli_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// lets-0g49b: /lets:done asked GitHub only for a MERGED PR by branch name, so an
// open PR was missed (Step 8 opened a second one) and a branch reused after its
// PR merged was closed unshipped; Bitbucket had no guard at all. The
// Existing-PR Guard asks either forge for every PR of the branch whose head is
// the repository `git push origin` updates, and decides by commits.
// donePRProblems pins what the guard DECIDES - each decision row's condition and
// action cells by its Outcome cell, every state, every page and the push-remote
// identity on both forges, STOP when a lookup fails or comes back incomplete or
// the outcome / PR number changed before the push, the ancestor test against the
// PR's own head, an open PR never re-created or force-pushed, the shipped close,
// the open PR reaching Step 9, no second PR, the trunk skip. Every mutant below
// is a regression of a real lets-0g49b symptom or acceptance criterion, and must
// be caught by its own check. region comes from roles_lint_test.go.

const (
	donePRGuard      = "Existing-PR Guard"
	doneGuardHead    = "\n## Existing-PR Guard\n"
	doneTrunkHead    = "\n## Trunk-mode Routing\n"
	doneStep3Head    = "\n## Step 3: "
	doneShippedHead  = "\n### If the Existing-PR Guard's outcome is `shipped`:"
	doneGitHubFinish = "\n### If $LETS_PR_FLOW == github (PR flow):"
	doneBbFinish     = "\n### If $LETS_PR_FLOW == bitbucket (PR flow):"
	doneStep9Head    = "\n## Step 9: Output\n"
	doneRulesHead    = "\n## Rules\n"
	doneTableHead    = "| PRs of this branch | Outcome | Then |"
	doneRecheck      = "Existing-PR Guard's lookup"
	doneStop         = "STOP before any push"
)

var (
	doneOldGuardNames = []string{"Already-Merged Guard", "merged-PR shortcut"}
	doneAncestorSpan  = regexp.MustCompile("`([^`\n]*--is-ancestor[^`\n]*)`")
	doneNeverCreate   = regexp.MustCompile(`never[^.\n]*create`)
	doneNeverForce    = regexp.MustCompile(`never[^.\n]*--force`)
	// each decision row, keyed by its Outcome cell: what its condition cell must say and
	// must not, and what its Then cell must do
	doneRowNeeds = []struct {
		outcome                     string
		condMust, condNot, thenMust []string
	}{
		{"`open`", []string{"Exactly one open PR", "`{LETS_MERGE_BRANCH}`"}, nil, []string{"never opens a second"}},
		{"stop", []string{"More than one open PR", "another base"}, nil, []string{"Never open a second PR", "never force-push"}},
		{"`shipped`", []string{"merged", "holds HEAD", "`{LETS_MERGE_BRANCH}`"}, []string{"declined", "cannot", "does not hold", "another base"}, nil},
		{"`fresh`", []string{"declined", "another base", "does not hold HEAD", "cannot be resolved"}, nil, nil},
	}
	// each forge's lookup bullet must enumerate completely, in its own terms
	doneComplete = map[string]string{"github": "equal to the limit", "bitbucket": "every page"}
)

// doneRow is one decision row split into its condition and Then cells.
type doneRow struct{ cond, then string }

// doneDecisionRows returns the guard's decision rows - condition (c[1]) and Then
// (c[3]) cells - keyed by the first word of their Outcome cell (c[2]), and those
// keys in table order.
func doneDecisionRows(guard string) (map[string]doneRow, []string) {
	rows, order := map[string]doneRow{}, []string{}
	for _, l := range strings.Split(region(guard, doneTableHead, "\n\n"), "\n") {
		c := strings.Split(l, "|")
		if len(c) < 5 || strings.HasPrefix(strings.TrimSpace(c[2]), "---") {
			continue
		}
		if o := strings.Fields(strings.TrimSpace(c[2])); len(o) > 0 {
			rows[o[0]] = doneRow{cond: c[1], then: c[3]}
			order = append(order, o[0])
		}
	}
	return rows, order
}

// doneParagraph returns the first blank-line-separated paragraph of s holding every needle ("" when none).
func doneParagraph(s string, needles ...string) string {
	for _, p := range strings.Split(s, "\n\n") {
		all := true
		for _, n := range needles {
			if !strings.Contains(p, n) {
				all = false
				break
			}
		}
		if all {
			return p
		}
	}
	return ""
}

// doneLines returns the lines of s that start with prefix (after indentation) and contain sub.
func doneLines(s, prefix, sub string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), prefix) && strings.Contains(l, sub) {
			out = append(out, l)
		}
	}
	return out
}

func doneIndexOf(order []string, s string) int {
	for i, o := range order {
		if o == s {
			return i
		}
	}
	return -1
}

func donePRProblems(done string) []string {
	const f = "commands/done.md: "
	var bad []string
	guard := region(done, doneGuardHead, "\n## ")
	if guard == "" {
		return []string{f + "no `## " + donePRGuard + "` section"}
	}
	// before Step 3 - so before every gate and every push
	if g, s := strings.Index(done, doneGuardHead), strings.Index(done, doneStep3Head); s < 0 || g > s {
		bad = append(bad, f+"the guard must come before Step 3")
	}
	// (vi) trunk-mode skips it, and the routing table says so under the guard's name
	if first := strings.SplitN(strings.TrimSpace(guard), "\n\n", 2)[0]; !strings.Contains(first, "Skip this entire guard") || !strings.Contains(first, "`$LETS_MERGE_BRANCH`") {
		bad = append(bad, f+"trunk skip: the guard's first paragraph must skip it when HEAD == `$LETS_MERGE_BRANCH`")
	}
	trunk := doneLines(region(done, doneTrunkHead, "\n## "), "-", donePRGuard)
	if len(trunk) == 0 {
		bad = append(bad, f+"trunk skip: Trunk-mode Routing must name the "+donePRGuard)
	}
	for _, l := range trunk {
		if !strings.Contains(l, "**skip**") {
			bad = append(bad, f+"trunk skip: Trunk-mode Routing must skip the guard")
		}
	}
	// (ii) each forge is asked for every state, every page, and only for PRs whose head
	// is the repository `git push origin` updates - a merged-only or truncated lookup
	// misses the open PR; a same-repository flag is relative to the forge's default
	// repository, which can differ from origin
	for _, forge := range []string{"github", "bitbucket"} {
		lines := doneLines(guard, "- `"+forge+"`", "")
		if len(lines) == 0 {
			bad = append(bad, f+"all states: the guard has no "+forge+" lookup")
		}
		for _, l := range lines {
			narrowed := false
			for _, n := range []string{"--state merged", "--state open", "merged only", "OPEN only"} {
				narrowed = narrowed || strings.Contains(l, n)
			}
			asksAll := strings.Contains(l, "all states") || strings.Contains(l, "every state")
			if narrowed || !asksAll {
				bad = append(bad, f+"all states: the "+forge+" lookup must ask for every PR state")
			}
			if !strings.Contains(l, "git push origin") {
				bad = append(bad, f+"same repository: the "+forge+" lookup must keep only PRs whose head is the repository git push origin updates")
			}
			if !strings.Contains(l, "get-url --push origin") {
				bad = append(bad, f+"push url: the "+forge+" lookup must take origin's owner/name from its push URL (git remote get-url --push origin), not the fetch URL")
			}
			if strings.Contains(l, "isCrossRepository") {
				bad = append(bad, f+"push identity: the "+forge+" lookup must bind the head repository to origin, not to the forge's default repository (isCrossRepository)")
			}
			if !strings.Contains(l, doneComplete[forge]) {
				bad = append(bad, f+"complete: the "+forge+" lookup must enumerate every PR ("+doneComplete[forge]+")")
			}
		}
	}
	// (iii) a lookup that ran and failed, came back incomplete or cannot tell a PR's
	// source repository - or origin has more than one push URL - stops; it never reads
	// as "no PR"
	errRows := doneLines(guard, "|", "ran and failed")
	if len(errRows) == 0 {
		bad = append(bad, f+"lookup error: the forge table has no failed-lookup row")
	}
	for _, r := range errRows {
		if !strings.Contains(r, doneStop) || strings.Contains(r, "continue") || !strings.Contains(r, "incomplete") || !strings.Contains(r, "source repository") || !strings.Contains(r, "more than one push URL") {
			bad = append(bad, f+"lookup error: a failed, incomplete or source-unknown lookup, or origin with more than one push URL, must "+doneStop+" and never continue")
		}
	}
	// (iv) commits, not names: holds HEAD is HEAD into the PR head, never the merge-branch
	if doneParagraph(guard, "**holds HEAD**", "--is-ancestor HEAD <pr-head>") == "" {
		bad = append(bad, f+"holds HEAD: its definition must be `--is-ancestor HEAD <pr-head>`")
	}
	for _, m := range doneAncestorSpan.FindAllStringSubmatch(guard, -1) {
		if strings.Contains(m[1], "MERGE_BRANCH") || strings.Contains(m[1], "origin/") {
			bad = append(bad, f+"merge-branch: an ancestor test names the merge branch: "+m[1])
		}
	}
	// (i) each decision row decides what its outcome says; open wins by row order
	rows, order := doneDecisionRows(guard)
	for _, n := range doneRowNeeds {
		row, ok := rows[n.outcome]
		if !ok {
			bad = append(bad, f+"decision: no "+n.outcome+" row")
			continue
		}
		for _, s := range n.condMust {
			if !strings.Contains(row.cond, s) {
				bad = append(bad, f+"decision: the "+n.outcome+" condition must say "+s)
			}
		}
		for _, s := range n.condNot {
			if strings.Contains(row.cond, s) {
				bad = append(bad, f+"decision: the "+n.outcome+" condition must not cover "+s)
			}
		}
		for _, s := range n.thenMust {
			if !strings.Contains(row.then, s) {
				bad = append(bad, f+"decision: the "+n.outcome+" action must say "+s)
			}
		}
	}
	if o, s := doneIndexOf(order, "`open`"), doneIndexOf(order, "`shipped`"); o < 0 || s < 0 || o > s {
		bad = append(bad, f+"decision: the `open` row must come before `shipped` - an open PR wins")
	}
	// (v) Step 8 on both forges: re-check before the first push - same outcome AND same PR
	// number, else STOP; open never re-created or forced
	for _, s := range []struct{ name, head string }{{"github", doneGitHubFinish}, {"bitbucket", doneBbFinish}} {
		sec := region(done, s.head, "\n### ")
		if sec == "" {
			bad = append(bad, f+"Step 8 has no "+s.name+" PR flow")
			continue
		}
		open := doneParagraph(sec, "Outcome `open`")
		if !doneNeverCreate.MatchString(open) {
			bad = append(bad, f+"open creates: Step 8 "+s.name+" must never create a PR on the `open` outcome")
		}
		if !doneNeverForce.MatchString(open) {
			bad = append(bad, f+"force: Step 8 "+s.name+" must never --force the push to an open PR")
		}
		r, p := strings.Index(sec, doneRecheck), strings.Index(sec, "git push")
		if r < 0 || p < 0 || r > p || !strings.Contains(doneParagraph(sec, doneRecheck), doneStop) {
			bad = append(bad, f+"re-check: Step 8 "+s.name+" must repeat the lookup before the first push and "+doneStop+" on a change")
		}
		if !strings.Contains(doneParagraph(sec, doneRecheck), "same PR number") {
			bad = append(bad, f+"re-check identity: Step 8 "+s.name+" must compare the PR number, not only the outcome")
		}
		// a fresh github PR names its base: without --base gh falls back to the repository
		// default, and the guard's next run stops on its own PR as "another base"
		if s.name == "github" {
			creates := doneLines(sec, "gh pr create", "")
			if len(creates) == 0 {
				bad = append(bad, f+"fresh base: Step 8 github has no gh pr create")
			}
			for _, l := range creates {
				if !strings.Contains(l, `--base "{LETS_MERGE_BRANCH}"`) {
					bad = append(bad, f+"fresh base: Step 8 github's gh pr create must name --base \"{LETS_MERGE_BRANCH}\"")
				}
			}
		}
	}
	// (vii) the shipped outcome closes the task in Step 8
	if !strings.Contains(region(done, doneShippedHead, "\n### "), "close task=") {
		bad = append(bad, f+"shipped close: Step 8 must close the task on the `shipped` outcome")
	}
	// (viii) Step 9 acts on the open PR the guard found
	if doneParagraph(region(done, doneStep9Head, "\n## "), "**Which PR.**", donePRGuard, "`open`") == "" {
		bad = append(bad, f+"which PR: Step 9 must say {number} is the open PR the guard found")
	}
	// (ix) no second PR, as a rule
	if len(doneLines(region(done, doneRulesHead, "\n## "), "- **NEVER", "second PR")) == 0 {
		bad = append(bad, f+"rules: Rules must carry a NEVER line against a second PR")
	}
	// (x) one name: the guard's name says its scope
	for _, n := range doneOldGuardNames {
		if strings.Contains(done, n) {
			bad = append(bad, f+"old name: still names "+n)
		}
	}
	return bad
}

func TestDoneExistingPRLint(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "plugins", "lets", "commands", "done.md"))
	if err != nil {
		t.Fatal(err)
	}
	done := string(b)
	for _, p := range donePRProblems(done) {
		t.Error(p)
	}

	// in returns done with edit applied to [from, the next `to` after it) - the whole file when from is "".
	in := func(from, to string, edit func(string) string) string {
		start, end := 0, len(done)
		if from != "" {
			if start = strings.Index(done, from); start < 0 {
				t.Fatalf("mutant region %q is gone - renamed? update this test", from)
			}
			if j := strings.Index(done[start+len(from):], to); j >= 0 {
				end = start + len(from) + j
			}
		}
		seg := done[start:end]
		out := edit(seg)
		if out == seg {
			t.Fatalf("mutant anchor not found in region %q", from)
		}
		return done[:start] + out + done[end:]
	}
	repl := func(old, new string) func(string) string {
		return func(s string) string { return strings.ReplaceAll(s, old, new) }
	}
	dropLine := func(prefix string) func(string) string {
		return func(s string) string {
			var keep []string
			for _, l := range strings.Split(s, "\n") {
				if !strings.HasPrefix(strings.TrimSpace(l), prefix) {
					keep = append(keep, l)
				}
			}
			return strings.Join(keep, "\n")
		}
	}
	// moveAfter moves the line starting with line to just after the line starting with after.
	moveAfter := func(line, after string) func(string) string {
		return func(s string) string {
			var moved string
			var keep []string
			for _, l := range strings.Split(s, "\n") {
				if strings.HasPrefix(l, line) {
					moved = l
					continue
				}
				keep = append(keep, l)
			}
			var out []string
			for _, l := range keep {
				out = append(out, l)
				if strings.HasPrefix(l, after) && moved != "" {
					out = append(out, moved)
				}
			}
			return strings.Join(out, "\n")
		}
	}
	// paraBefore moves the paragraph starting with para to just before the one starting with before.
	paraBefore := func(para, before string) func(string) string {
		return func(s string) string {
			var moved string
			var keep []string
			for _, p := range strings.Split(s, "\n\n") {
				if strings.HasPrefix(p, para) {
					moved = p
					continue
				}
				keep = append(keep, p)
			}
			var out []string
			for _, p := range keep {
				if strings.HasPrefix(p, before) && moved != "" {
					out = append(out, moved)
				}
				out = append(out, p)
			}
			return strings.Join(out, "\n\n")
		}
	}
	const h2, h3 = "\n## ", "\n### "
	shippedRow := "| No open PR; a merged PR into `{LETS_MERGE_BRANCH}` holds HEAD |"
	for _, m := range []struct{ name, src, want string }{
		// (i) the decision table - symptom (b), closing unshipped work, and the second PR
		{"reused branch closed as shipped", in(doneGuardHead, h2, repl(shippedRow, "| No open PR; a merged PR into `{LETS_MERGE_BRANCH}` holds HEAD, or one that does not hold HEAD (new work on a reused branch) |")), "decision: the `shipped` condition must not cover does not hold"},
		{"cannot-tell closed as shipped", in(doneGuardHead, h2, repl(shippedRow, "| No open PR; a merged PR into `{LETS_MERGE_BRANCH}` holds HEAD or its head cannot be resolved |")), "decision: the `shipped` condition must not cover cannot"},
		{"declined closed as shipped", in(doneGuardHead, h2, repl(shippedRow, "| No open PR; a merged or declined PR into `{LETS_MERGE_BRANCH}` holds HEAD |")), "decision: the `shipped` condition must not cover declined"},
		{"shipped accepts any base", in(doneGuardHead, h2, repl(shippedRow, "| No open PR; a merged PR holds HEAD |")), "decision: the `shipped` condition must say `{LETS_MERGE_BRANCH}`"},
		{"shipped by branch name, holds HEAD moved to Then", in(doneGuardHead, h2, repl(shippedRow+" `shipped` #N | Every commit already shipped.", "| No open PR; a merged PR exists | `shipped` #N | Skip the holds HEAD check. Every commit already shipped.")), "decision: the `shipped` condition must say holds HEAD"},
		{"stop row deleted", in(doneGuardHead, h2, dropLine("| More than one open PR")), "decision: no stop row"},
		{"open no longer wins", in(doneGuardHead, h2, moveAfter("| Exactly one open PR", shippedRow)), "an open PR wins"},
		// (ii) symptom (a): the lookup sees only some states
		{"github lookup back to merged-only", in(doneGuardHead, h2, repl("--state all", "--state merged")), "all states: the github lookup"},
		{"bitbucket lookup OPEN-only", in(doneGuardHead, h2, repl("asking for every state (Bitbucket lists only OPEN otherwise)", "asking for OPEN PRs only")), "all states: the bitbucket lookup"},
		{"fork PR counted", in(doneGuardHead, h2, repl(", keeping only those whose head repository is the one `git push origin` updates (`headRepository` `nameWithOwner` equal to the owner/name parsed from `git remote get-url --push origin` - gh may be set to query another repository by default, so never trust a same-repository flag)", "")), "same repository: the github lookup"},
		{"identity bound to the forge default, not origin", in(doneGuardHead, h2, repl("`headRepository` `nameWithOwner` equal to the owner/name parsed from `git remote get-url --push origin`", "`isCrossRepository` false")), "push identity: the github lookup"},
		{"identity from the fetch URL", in(doneGuardHead, h2, repl("owner/name parsed from `git remote get-url --push origin` - gh may be set", "owner/name parsed from `git remote get-url origin` - gh may be set")), "push url: the github lookup"},
		{"github first page only", in(doneGuardHead, h2, repl(" All of them: pass a `--limit` well above the count you expect; a result count equal to the limit may be incomplete.", "")), "complete: the github lookup"},
		{"bitbucket first page only", in(doneGuardHead, h2, repl("following every page (the response's `next` link) until there is none", "reading the first page")), "complete: the bitbucket lookup"},
		// (iii) a failed lookup read as "no PR" - the duplicate path
		{"several push URLs not stopped", in(doneGuardHead, h2, repl(", or origin has more than one push URL |", " |")), "lookup error:"},
		{"failed lookup reads as no PR", in(doneGuardHead, h2, repl(`**STOP before any push:** "Could not get`, `Treat it as no PR and continue: "Could not get`)), "lookup error:"},
		// (iv) commits, not names
		{"holds-HEAD definition reversed", in(doneGuardHead, h2, repl("--is-ancestor HEAD <pr-head>", "--is-ancestor <pr-head> HEAD")), "holds HEAD:"},
		{"compared with the merge branch", in(doneGuardHead, h2, repl("Step 8's plain push decides.", "Step 8's plain push decides. A merged PR also counts when `git merge-base --is-ancestor HEAD origin/{LETS_MERGE_BRANCH}`.")), "merge-branch:"},
		// (v) Step 8: the duplicate PR, a forced push, a stale state
		{"github open path creates", in(doneGitHubFinish, h3, repl("never `gh pr create`", "then `gh pr create` as below")), "open creates: Step 8 github"},
		{"bitbucket open path creates", in(doneBbFinish, h3, repl("never create a PR", "then create a PR as below")), "open creates: Step 8 bitbucket"},
		{"fresh PR into a fixed base", in(doneGitHubFinish, h3, repl(`--base "{LETS_MERGE_BRANCH}"`, "--base main")), "fresh base: Step 8 github"},
		{"fresh PR without a base", in(doneGitHubFinish, h3, repl(`gh pr create --base "{LETS_MERGE_BRANCH}" `, "gh pr create ")), "fresh base: Step 8 github"},
		{"open path force-pushes", in(doneGitHubFinish, h3, repl("never `--force`", "with `--force` when rejected")), "force: Step 8 github"},
		{"re-check after the push", in(doneGitHubFinish, h3, paraBefore("**Re-check before any push.**", "**Outcome `fresh`:**")), "re-check: Step 8 github"},
		{"re-check compares category only", in(doneGitHubFinish, h3, repl("The same outcome and the same PR number as Step 6 confirmed", "The same outcome as Step 6 confirmed")), "re-check identity: Step 8 github"},
		// (vi) trunk-mode
		{"trunk skip dropped", in(doneGuardHead, h2, repl("Skip this entire guard", "Run this guard")), "trunk skip:"},
		// (vii) a shipped branch is never closed
		{"shipped never closes", in(doneShippedHead, h3, repl(`close task=<task-id> reason="Shipped in merged PR #{number}"`, `comment-add task=<task-id> body="Shipped in merged PR #{number}"`)), "shipped close:"},
		// (viii) the open PR's number never reaches Step 9
		{"Step 9 forgets the open PR", in(doneStep9Head, h2, dropLine("**Which PR.**")), "which PR:"},
		// (ix) the rule against a second PR
		{"Rules lost the no-second-PR line", in(doneRulesHead, h2, dropLine("- **NEVER open a second PR")), "rules:"},
		// (x) name and scope disagree again
		{"old name back", in(doneTrunkHead, h2, repl("- "+donePRGuard+": **skip**", "- Already-Merged Guard: **skip**")), "old name:"},
	} {
		got := donePRProblems(m.src)
		caught := false
		for _, p := range got {
			caught = caught || strings.Contains(p, m.want)
		}
		if !caught {
			t.Errorf("mutant %q was not caught by its check %q (got %q)", m.name, m.want, got)
		}
	}
}

// lets-2jaak / lets-wu2xl: Step 3's "PR only, keep open" must hold on EVERY path
// that closes the task or merges its PR - a guard on the PR path alone let the
// local merge and the trunk path close a task the user kept open. Every `### `
// section of Step 8 and Step 9 that holds a `close task=` block or a
// `gh pr merge` must name the keep-open choice before its first such action.

const (
	doneStep8Head  = "\n## Step 8: Finish Task\n"
	doneKeepOpen   = "PR only, keep open"
	doneMergeLevel = "### Merge by level (github \"After PR\" variants)"
)

// doneKeepOpenMust are the sections that close or merge today; each must be found
// closing or merging, so the lint cannot pass by losing them.
var doneKeepOpenMust = []string{
	"### If HEAD == `$LETS_MERGE_BRANCH` (trunk-mode):",
	"### If the Existing-PR Guard's outcome is `shipped`:",
	"### If $LETS_PR_FLOW == local / fallback (local merge) AND NOT in worktree:",
	"### If $LETS_PR_FLOW == local / fallback (local merge) AND in worktree:",
	doneMergeLevel,
	"### After PR ($LETS_PR_FLOW == github), NOT in worktree:",
	"### After PR ($LETS_PR_FLOW == github), IN worktree:",
}

func doneKeepOpenProblems(done string) []string {
	const f = "commands/done.md: "
	var bad []string
	acting := map[string]bool{}
	// bounded by the next step's heading, not by any "\n## ": Step 8's PR body heredoc
	// carries `## Summary` lines
	for _, s := range []struct{ from, to string }{{doneStep8Head, doneStep9Head}, {doneStep9Head, doneRulesHead}} {
		h2 := s.from
		body := region(done, s.from, s.to)
		if body == "" {
			bad = append(bad, f+"no "+strings.TrimSpace(h2))
			continue
		}
		parts := strings.Split(body, "\n### ")
		for _, sec := range parts[1:] {
			heading := "### " + strings.SplitN(sec, "\n", 2)[0]
			first := -1
			for _, act := range []string{"close task=", "gh pr merge"} {
				if i := strings.Index(sec, act); i >= 0 && (first < 0 || i < first) {
					first = i
				}
			}
			if first < 0 {
				continue
			}
			acting[heading] = true
			if !strings.Contains(sec[:first], doneKeepOpen) {
				bad = append(bad, f+"keep-open: "+heading+" closes or merges without first honouring Step 3's "+doneKeepOpen)
			}
		}
	}
	for _, h := range doneKeepOpenMust {
		if !acting[h] {
			bad = append(bad, f+"keep-open coverage: "+h+" no longer closes or merges - renamed? update doneKeepOpenMust")
		}
	}
	return bad
}

func TestDoneKeepOpenLint(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "plugins", "lets", "commands", "done.md"))
	if err != nil {
		t.Fatal(err)
	}
	done := string(b)
	for _, p := range doneKeepOpenProblems(done) {
		t.Error(p)
	}
	for _, m := range []struct{ name, old, want string }{
		{"local worktree path closes a kept-open task", "After merge - when Step 3 chose **PR only, keep open**, skip the `close` and say the task stays open (the merge was the user's pick; only the close is skipped):\n```lets-tracker\nclose task=<task-id> reason=\"Merged locally from worktree.", "AND in worktree:"},
		{"local path closes a kept-open task", "After merge - when Step 3 chose **PR only, keep open**, skip the `close` and say the task stays open (the merge was the user's pick; only the close is skipped):\n```lets-tracker\nclose task=<task-id> reason=\"Merged locally. Commits", "AND NOT in worktree:"},
		{"trunk closes a kept-open task", "When Step 3 chose **PR only, keep open**, skip the `close` (and the task-state cleanup that follows it) and say the task stays open.\n\n", "(trunk-mode):"},
		{"Merge question ignores keep-open", "When Step 3 chose **PR only, keep open**, nothing here runs: the PR stays open, the task stays open, and one line says so. ", "Merge by level"},
	} {
		t.Run(m.name, func(t *testing.T) {
			if !strings.Contains(done, m.old) {
				t.Fatalf("mutant cannot apply: %q is not in done.md - update the mutant with the text it guards", m.old)
			}
			repl := ""
			if strings.HasPrefix(m.old, "After merge - ") {
				// keep the block, drop only the guard sentence
				repl = "After merge:" + m.old[strings.Index(m.old, "\n```lets-tracker"):]
			}
			for _, p := range doneKeepOpenProblems(strings.Replace(done, m.old, repl, 1)) {
				if strings.Contains(p, "keep-open: ") && strings.Contains(p, m.want) {
					return
				}
			}
			t.Errorf("mutant %q was not caught (want a keep-open problem naming %q)", m.name, m.want)
		})
	}
}

// lets-o2ahi: the PR watch arms only on an option whose label names it. Every
// handler bullet that ends in "Then the **PR watch**" belongs to a label holding
// "watch PR #{number}", and the four PR-open cards each carry such a handler.
var doneWatchHandler = regexp.MustCompile(`(?m)^- \*\*([^*]+)\*\* -> .*Then the \*\*PR watch\*\*`)

var doneWatchLabel = regexp.MustCompile(`label: "[^"]*watch PR #\{number\}"`)

func doneWatchProblems(done string) []string {
	const f = "commands/done.md: "
	var bad []string
	n := 0
	for _, m := range doneWatchHandler.FindAllStringSubmatch(done, -1) {
		n++
		if !strings.Contains(m[1], "watch PR #{number}") {
			bad = append(bad, f+"PR watch: the handler of "+strconv.Quote(m[1])+" arms the watch, but its label does not name it")
		}
	}
	if n != 4 {
		bad = append(bad, f+"PR watch: want 4 watch handlers (one per PR-open card), found "+strconv.Itoa(n))
	}
	if labels := doneWatchLabel.FindAllString(done, -1); len(labels) != 4 {
		bad = append(bad, f+"PR watch: want 4 card labels naming \"watch PR #{number}\" (one per PR-open card), found "+strconv.Itoa(len(labels)))
	}
	para := region(done, "**PR watch (the PR stays open).**", "**`--end`")
	for _, need := range []string{
		"**Stay here + watch PR #{number}** pick arms the watch of `/lets:review-round` on PR #{number}",
		"Plain **Stay on branch** / **Stay here** arm nothing",
	} {
		if !strings.Contains(para, need) {
			bad = append(bad, f+"PR watch: the central paragraph must state "+strconv.Quote(need))
		}
	}
	return bad
}

func TestDoneWatchLint(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "plugins", "lets", "commands", "done.md"))
	if err != nil {
		t.Fatal(err)
	}
	done := string(b)
	for _, p := range doneWatchProblems(done) {
		t.Error(p)
	}
	for _, m := range []struct{ name, old, repl, want string }{
		{"the plain Stay handler arms the watch", "- **Stay on branch** -> stay on current branch, no checkout. User continues working freely.\n", "- **Stay on branch** -> stay on current branch, no checkout. User continues working freely. Then the **PR watch** (Step 9).\n", "does not name it"},
		{"the paragraph arms the watch on a plain Stay", "pick arms the watch of `/lets:review-round` on PR #{number}", "pick or a plain **Stay on branch** arms the watch of `/lets:review-round` on PR #{number}", "central paragraph must state"},
		{"a card loses its watch option", "      { label: \"Stay here + watch PR #{number}\", description: \"Stay and watch PR #{number} for comments and checks (a background poll every 5 min; questions go out as plain text)\" },\n", "", "want 4 card labels"},
		{"a watch handler is dropped", "- **Stay here + watch PR #{number}** -> stay in worktree. User continues working. Then the **PR watch** (Step 9).\n", "- **Stay here + watch PR #{number}** -> stay in worktree. User continues working.\n", "want 4 watch handlers"},
	} {
		t.Run(m.name, func(t *testing.T) {
			if !strings.Contains(done, m.old) {
				t.Fatalf("mutant cannot apply: %q is not in done.md - update the mutant with the text it guards", m.old)
			}
			for _, p := range doneWatchProblems(strings.Replace(done, m.old, m.repl, 1)) {
				if strings.Contains(p, m.want) {
					return
				}
			}
			t.Errorf("mutant %q was not caught (want a PR watch problem naming %q)", m.name, m.want)
		})
	}
}

// lets-o2ahi: "Next task" is not an option of the four PR-open Next-step cards;
// the two not-in-worktree variants print `Next task: /lets:start` in the same
// turn, directly before the card. The closed-task cards keep the option.
const (
	doneNextLine   = "Next task: `/lets:start`"
	doneNextOption = `label: "Next task"`
)

func doneNextTaskProblems(done string) []string {
	const f = "commands/done.md: "
	var bad []string
	ghN, ghW := "### After PR ($LETS_PR_FLOW == github), NOT in worktree:", "### After PR ($LETS_PR_FLOW == github), IN worktree:"
	bbN, bbW := "### After PR ($LETS_PR_FLOW == bitbucket), NOT in worktree:", "### After PR ($LETS_PR_FLOW == bitbucket), IN worktree:"
	lmN, lmW := "### After local merge ($LETS_PR_FLOW == local / fallback), NOT in worktree:", "### After local merge ($LETS_PR_FLOW == local / fallback), IN worktree:"
	trunk := "### After trunk-mode finish (HEAD == `$LETS_MERGE_BRANCH`):"
	for _, c := range []struct {
		name, from, to string
		line           bool
	}{
		{"github, not in worktree", ghN, ghW, true},
		{"github, in worktree", ghW, bbN, false},
		{"bitbucket, not in worktree", bbN, bbW, true},
		{"bitbucket, in worktree", bbW, lmN, false},
	} {
		sec := region(done, c.from, c.to)
		if sec == "" {
			bad = append(bad, f+"Next task: no section "+c.name)
			continue
		}
		if strings.Contains(sec, doneNextOption) {
			bad = append(bad, f+"Next task: the PR-open card ("+c.name+") must not carry a Next task option")
		}
		if c.line {
			i, j := strings.Index(sec, doneNextLine), strings.Index(sec, "AskUserQuestion(")
			if i < 0 || j < 0 || i > j {
				bad = append(bad, f+"Next task: the PR-open card ("+c.name+") must print the Next task line before the card")
			}
		}
	}
	for _, c := range []struct{ name, from, to string }{
		{"trunk-mode finish", trunk, "### Ping offer"},
		{"local merge, not in worktree", lmN, lmW},
	} {
		if !strings.Contains(region(done, c.from, c.to), doneNextOption) {
			bad = append(bad, f+"Next task: the closed-task card ("+c.name+") must keep its Next task option")
		}
	}
	return bad
}

func TestDoneNextTaskLint(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "plugins", "lets", "commands", "done.md"))
	if err != nil {
		t.Fatal(err)
	}
	done := string(b)
	for _, p := range doneNextTaskProblems(done) {
		t.Error(p)
	}
	for _, m := range []struct{ name, old, repl, want string }{
		{"a PR-open card regains the Next task option", "      { label: \"Stay on branch\", description: \"Stay on the feature branch; nothing is watched\" },\n      { label: \"End session\", description: \"Switch to {LETS_MERGE_BRANCH}, run /lets:end\" }", "      { label: \"Stay on branch\", description: \"Stay on the feature branch; nothing is watched\" },\n      { label: \"Next task\", description: \"x\" },\n      { label: \"End session\", description: \"Switch to {LETS_MERGE_BRANCH}, run /lets:end\" }", "must not carry a Next task option"},
		{"a closed-task card loses Next task", "      { label: \"Next task\", description: \"Pick and claim another task via take-task skill\" },\n", "", "must keep its Next task option"},
		{"the line under a PR-open card is removed", "Next task: `/lets:start` (after the branch switch to {LETS_MERGE_BRANCH}) - printed in the same turn, directly before the card - not an option.\n\n", "", "must print the Next task line"},
	} {
		t.Run(m.name, func(t *testing.T) {
			if !strings.Contains(done, m.old) {
				t.Fatalf("mutant cannot apply: %q is not in done.md - update the mutant with the text it guards", m.old)
			}
			for _, p := range doneNextTaskProblems(strings.Replace(done, m.old, m.repl, 1)) {
				if strings.Contains(p, m.want) {
					return
				}
			}
			t.Errorf("mutant %q was not caught (want a Next task problem naming %q)", m.name, m.want)
		})
	}
}

// lets-wu2xl (Codex round 1): a `gh pr merge` can queue a PR, arm auto-merge or
// fail. Every merge in Step 8 / Step 9 must be followed by the MERGED
// state check before the task is closed.
//
// lets-x2z9a: merging into the merge branch is owner-only at every level (the
// core `merge` row is yes / yes / yes). "Merge by level" runs no merge command
// of its own - standard and minimal both get the Merge question, strict the
// variant's card - and the local merge and the trunk push go through Step 6's
// card at every level; Step 8 runs them only after that answer.

const (
	doneCommentsFirst = "**Comments first (the task's own PR).**"
	doneCommentsSet   = "every comment whose id is not in the last review round's recorded `indexed:` set"
	doneMergeCmd      = "gh pr merge {number} "
	doneMergeHandler  = "gh pr merge {number} {merge-method} --delete-branch"
	doneMergeMethod   = "**Merge method (every merge handler).**"
	doneMergeFallback = "Nothing stated -> `--merge`"
	doneMainGuarded   = "if [ \"$MAIN_CURRENT\" = \"{LETS_MERGE_BRANCH}\" ]; then\n  git -C \"$MAIN_ROOT\" merge \"$BRANCH\"\nelse"
	doneMainStop      = "`MAIN_NOT_ON_MERGE_BRANCH` -> STOP"
	doneMergeCard     = "{ label: \"Merge & close\""
	doneMergedCheck   = "`state` is `MERGED`"
	doneMergeTag      = "Ask: gate merge\n```\nAskUserQuestion("
	doneMergeAskAll   = "- `standard` / `minimal` -> \"Merge & close\" is its own question (`merge` asks at every level)"
	doneStep6Head     = "\n## Step 6: Confirm with User\n"
	doneStep7Head     = "\n## Step 7: "
	doneStep6Merge    = "Trunk-mode and local merge put commits into `{LETS_MERGE_BRANCH}`, so their card below is the Merge question and asks at every level"
	doneStep8Guard    = "Runs only after the owner answered Step 6's Merge question with **Finish**"
	doneStep6Trunk    = "\n### If HEAD == `$LETS_MERGE_BRANCH` (trunk-mode):"
	doneStep6Local    = "\n### If $LETS_PR_FLOW == local (or any unrecognized value):"
	doneStep8Trunk    = "\n### If HEAD == `$LETS_MERGE_BRANCH` (trunk-mode):"
	doneStep8Local    = "\n### If $LETS_PR_FLOW == local / fallback (local merge) AND NOT in worktree:"
	doneStep8LocalWt  = "\n### If $LETS_PR_FLOW == local / fallback (local merge) AND in worktree:"
)

// doneMainSwitch catches a switch of the main checkout from a worktree.
var doneMainSwitch = regexp.MustCompile(`git -C\s+"?\$MAIN_ROOT"?\s+(checkout|switch)`)

// doneMergeMust are the sections that merge today; each must still be found merging.
var doneMergeMust = []string{
	"### After PR ($LETS_PR_FLOW == github), NOT in worktree:",
	"### After PR ($LETS_PR_FLOW == github), IN worktree:",
}

func doneMergeProblems(done string) []string {
	const f = "commands/done.md: "
	var bad []string
	merging := map[string]bool{}
	for _, s := range []struct{ from, to string }{{doneStep8Head, doneStep9Head}, {doneStep9Head, doneRulesHead}} {
		parts := strings.Split(region(done, s.from, s.to), "\n### ")
		for _, sec := range parts[1:] {
			heading := "### " + strings.SplitN(sec, "\n", 2)[0]
			rest := sec
			for {
				i := strings.Index(rest, doneMergeCmd)
				if i < 0 {
					break
				}
				merging[heading] = true
				if !strings.HasPrefix(rest[i:], doneMergeHandler) {
					bad = append(bad, f+"merge method: "+heading+" hardcodes a gh pr merge method - use {merge-method}")
				}
				after := rest[i+len(doneMergeCmd):]
				end := len(after)
				for _, c := range []string{"close task=", "close the task"} {
					if j := strings.Index(after, c); j >= 0 && j < end {
						end = j
					}
				}
				if !strings.Contains(after[:end], doneMergedCheck) {
					bad = append(bad, f+"merged check: "+heading+" closes after `gh pr merge` without "+doneMergedCheck)
				}
				rest = after
			}
		}
	}
	for _, h := range doneMergeMust {
		if !merging[h] {
			bad = append(bad, f+"merge coverage: "+h+" no longer merges - renamed? update doneMergeMust")
		}
	}
	level := region(done, "\n"+doneMergeLevel, "\n### ")
	if strings.Contains(level, doneMergeCmd) {
		bad = append(bad, f+"merge owner-only: "+doneMergeLevel+" runs a `gh pr merge` of its own - a merge runs only in the variant's handler, after the owner's answer")
	}
	if !strings.Contains(level, doneMergeAskAll) || !strings.Contains(level, doneMergeTag) {
		bad = append(bad, f+"merge owner-only: "+doneMergeLevel+" must ask the Merge question (tagged `Ask: gate merge`) at standard and minimal")
	}
	if strings.Contains(level, "- `minimal` -> no question") {
		bad = append(bad, f+"merge owner-only: "+doneMergeLevel+" merges at minimal without a question")
	}
	if n := strings.Count(done, doneMergeCmd); n != 2 || strings.Count(done, doneMergeHandler) != 2 {
		bad = append(bad, f+"merge method: done.md must hold exactly the 2 handler merges ("+doneMergeHandler+"), found "+strconv.Itoa(n)+" `gh pr merge {number} ` commands")
	}
	if !strings.Contains(level, doneMergeMethod) || !strings.Contains(doneParagraph(level, doneMergeMethod), doneMergeFallback) {
		bad = append(bad, f+"merge method: "+doneMergeLevel+" must resolve {merge-method} from the project's instructions, else --merge")
	}
	if pre := strings.Split(region(done, doneStep9Head, doneRulesHead), "\n### ")[0]; strings.Contains(pre, doneMergeCmd) {
		bad = append(bad, f+"merge owner-only: the Step 9 preamble runs a `gh pr merge` outside every handler")
	}
	cards := 0
	for _, line := range strings.Split(done, "\n") {
		if strings.Contains(line, doneMergeCard) {
			cards++
			if !strings.Contains(line, "({merge-method})") {
				bad = append(bad, f+"merge method: a Merge & close option does not name {merge-method} before the owner answers")
			}
		}
	}
	if cards != 3 {
		bad = append(bad, f+"merge method: expected 3 Merge & close options, found "+strconv.Itoa(cards))
	}
	// lets-x2z9a Task 8: the own PR's comments are read before any ready line or merge question
	if c, m := strings.Index(done, doneCommentsFirst), strings.Index(done, "\n"+doneMergeLevel); c < 0 || m < 0 || c > m {
		bad = append(bad, f+"comments first: "+doneCommentsFirst+" must come before "+doneMergeLevel)
	}
	if !strings.Contains(doneParagraph(done, doneCommentsFirst), doneCommentsSet) {
		bad = append(bad, f+"comments first: new comments are those outside the last round's recorded set - "+doneCommentsSet)
	}
	step6 := region(done, doneStep6Head, doneStep7Head)
	byLevel := doneParagraph(step6, "**By level.**")
	if !strings.Contains(byLevel, doneStep6Merge) {
		bad = append(bad, f+"merge owner-only: Step 6 must ask the trunk / local card at every level")
	}
	if i := strings.Index(byLevel, "`{LETS_GATES}` is `strict`"); i >= 0 {
		for _, n := range []string{"local merge + close", "Merging locally", "Pushing to {LETS_MERGE_BRANCH}"} {
			if strings.Contains(byLevel[:i], n) {
				bad = append(bad, f+"merge owner-only: Step 6 lets standard / minimal run the trunk push or local merge without a question ("+n+")")
			}
		}
	}
	for _, h := range []string{doneStep6Trunk, doneStep6Local} {
		if !strings.Contains(region(step6, h, "\n### "), doneMergeTag) {
			bad = append(bad, f+"merge owner-only: Step 6"+h+" card must be tagged `Ask: gate merge`")
		}
	}
	step8 := region(done, doneStep8Head, doneStep9Head)
	for _, h := range []string{doneStep8Trunk, doneStep8Local, doneStep8LocalWt} {
		if !strings.Contains(region(step8, h, "\n### "), doneStep8Guard) {
			bad = append(bad, f+"merge owner-only: Step 8"+h+" must run only after Step 6's Merge question")
		}
	}
	wt := region(step8, doneStep8LocalWt, "\n### ")
	stopAt, closeAt := strings.Index(wt, doneMainStop), strings.Index(wt, "close task=")
	if !strings.Contains(wt, doneMainGuarded) || doneMainSwitch.MatchString(wt) || stopAt < 0 || closeAt < 0 || stopAt > closeAt {
		bad = append(bad, f+"main checkout: the worktree local merge runs only when the main checkout is on the merge branch, never switches it, and stops before the close otherwise")
	}
	return bad
}

func TestDoneMergeLint(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "plugins", "lets", "commands", "done.md"))
	if err != nil {
		t.Fatal(err)
	}
	done := string(b)
	for _, p := range doneMergeProblems(done) {
		t.Error(p)
	}
	for _, m := range []struct{ name, old, repl, want string }{
		{"comments no longer read first", doneCommentsFirst, "**Comments later.**", "comments first"},
		{"comments first uses the push time", doneCommentsSet, "every comment newer than the push", "outside the last round's recorded set"},
		{"minimal auto-merge restored", doneMergeAskAll, "- `minimal` -> no question: run `gh pr merge {number} --squash --delete-branch --match-head-commit <checked-sha>` once CI is green.\n- `standard` -> \"Merge & close\" is its own question", "merge owner-only"},
		{"the Merge question untagged", "\nAsk: gate merge\n```\nAskUserQuestion(\n  questions=[{\n    question: \"Merge PR #{number}", "\n```\nAskUserQuestion(\n  questions=[{\n    question: \"Merge PR #{number}", "Merge question (tagged"},
		{"Step 6 local merge free at standard", doneStep6Merge, "Local merge needs no question", "trunk / local card at every level"},
		{"Step 6 no-question line merges locally", "the typed `/lets:done` is the approval for the push + PR.", "the typed `/lets:done` is the approval for the push + PR, or the local merge + close.", "without a question (local merge + close)"},
		{"trunk card untagged", "### If HEAD == `$LETS_MERGE_BRANCH` (trunk-mode):\n\nAsk: gate merge\n", "### If HEAD == `$LETS_MERGE_BRANCH` (trunk-mode):\n\n", "(trunk-mode): card must be tagged"},
		{"local card untagged", "### If $LETS_PR_FLOW == local (or any unrecognized value):\n\nAsk: gate merge\n", "### If $LETS_PR_FLOW == local (or any unrecognized value):\n\n", "unrecognized value): card must be tagged"},
		{"Step 8 local merge without the answer", "AND NOT in worktree:\n\n" + doneStep8Guard, "AND NOT in worktree:\n\n", "AND NOT in worktree: must run only after"},
		{"Step 8 trunk push without the answer", "No PR, no merge, no branch deletion. " + doneStep8Guard, "No PR, no merge, no branch deletion. ", "(trunk-mode): must run only after"},
		{"github handler closes without the MERGED check", "only when `state` is `MERGED` go on to step 3. Queued, not merged, or the merge failed (conflicts, checks not passed) -> say so (`queued in the merge queue` / `merge did not complete`) and inform the user, the task stays open, no checkout", "go on to step 3", "NOT in worktree:"},
		{"worktree handler closes without the MERGED check", "only when `state` is `MERGED` go on to step 3. Queued, not merged, or the merge failed (conflicts, checks not passed) -> say so (`queued in the merge queue` / `merge did not complete`) and inform the user, the task stays open, no cleanup reminder", "go on to step 3", "IN worktree:"},
		{"a handler hardcodes squash", doneMergeHandler, "gh pr merge {number} --squash --delete-branch", "hardcodes a gh pr merge method"},
		{"the fallback becomes squash", doneMergeFallback, "Nothing stated -> `--squash`", "else --merge"},
		{"a card hides the method", "description: \"Merge PR #{number} ({merge-method}), close task\" }", "description: \"Merge PR #{number}, close task\" }", "does not name {merge-method}"},
		{"the preamble merges", "**PR watch (the PR stays open).**", "Run `gh pr merge {number} --merge --delete-branch` first. **PR watch (the PR stays open).**", "Step 9 preamble"},
		{"the guard is inverted", "if [ \"$MAIN_CURRENT\" = \"{LETS_MERGE_BRANCH}\" ]; then", "if [ \"$MAIN_CURRENT\" != \"{LETS_MERGE_BRANCH}\" ]; then", "main checkout"},
		{"the main checkout is switched", "  echo \"MAIN_NOT_ON_MERGE_BRANCH", "  git -C \"$MAIN_ROOT\" switch {LETS_MERGE_BRANCH}\n  echo \"MAIN_NOT_ON_MERGE_BRANCH", "main checkout"},
		{"no stop before the close", doneMainStop, "`MAIN_NOT_ON_MERGE_BRANCH` -> note it", "main checkout"},
		{"a merge in the Step 8 preamble", "## Step 8: Finish Task\n\n### Worktree Detection", "## Step 8: Finish Task\n\nRun `gh pr merge {number} --merge --delete-branch` first.\n\n### Worktree Detection", "exactly the 2 handler merges"},
	} {
		t.Run(m.name, func(t *testing.T) {
			if !strings.Contains(done, m.old) {
				t.Fatalf("mutant cannot apply: %q is not in done.md - update the mutant with the text it guards", m.old)
			}
			for _, p := range doneMergeProblems(strings.Replace(done, m.old, m.repl, 1)) {
				if strings.Contains(p, m.want) {
					return
				}
			}
			t.Errorf("mutant %q was not caught (want a problem naming %q)", m.name, m.want)
		})
	}
}

// lets-huhsd K7 / K8 / K14: /lets:done re-reads the task's newer comments before the
// scope checklist (every session), sends the team's orchestrator one branch summary
// in a team worktree (it replaces the Ping offer), and the team promote step proposes
// the close-out entry for ## 8.
const (
	doneNewerComments   = "**Newer comments first.** Read the task's comments (`comment-list`) posted after its latest plan file"
	doneCommentListCall = "```lets-tracker\ncomment-list task=<task-id>"
	doneSummaryHead     = "\n### Branch summary (team worktree)\n"
	donePingHead        = "\n### Ping offer (every \"After PR\" variant below)\n"
	doneSummaryTell     = "`Skill(skill: \"lets:orc\", args: \"verb=tell target=\\\"<target.name>\\\" footer=none text=<summary>\")`"
	doneSummaryWhen     = "Only when `lets worktree info --json` reports a `team`, the Existing-PR Guard outcome is `fresh` or `open`, the PR exists, AUTO MODE is off"
	donePingSkipped     = "(skipped in a team worktree when the Branch summary ran)"
	doneCloseOut        = "`Proposed for .lets/teams/{callsign}.md ## 8: - {YYYY-MM-DD} - close-out {task-id}: worked {..}; hurt {..}; LETS idea {..}`"
	doneCloseOutStrict  = "the close-out entry as the first option, then at most 2 candidate facts"
	doneCloseOutOption  = "{ label: \"Close-out {task-id}\","
)

func doneTeamFlowProblems(done string) []string {
	var p []string
	add := func(s string) { p = append(p, s) }
	step3 := region(done, doneStep3Head, "\n## Step 4")
	nc, list, checklist := strings.Index(step3, doneNewerComments), strings.Index(step3, doneCommentListCall), strings.Index(step3, "Compare the task description against actual changes:")
	if nc < 0 || list < nc || checklist < list {
		add("done.md Step 3 must read the newer comments (Newer comments first, a comment-list block) before the scope checklist")
	}
	summary := region(done, doneSummaryHead, "\n### ")
	s, ping := strings.Index(done, doneSummaryHead), strings.Index(done, donePingHead)
	if summary == "" || s < 0 || ping < s {
		add("done.md must carry ### Branch summary (team worktree) before ### Ping offer")
	}
	if !strings.Contains(summary, "Ask: gate peer-send\n") || strings.Contains(summary, "peer-send-own") || !strings.Contains(summary, "Ask: gate peer-send - the owner's typed `/lets:done`") {
		add("the branch summary is the requested peer send (Ask: gate peer-send, never peer-send-own)")
	}
	if !strings.Contains(summary, doneSummaryTell) || !strings.Contains(summary, doneSummaryWhen) || !strings.Contains(summary, "It replaces the Ping offer below.") {
		add("the branch summary sends one orc verb=tell to the bound / single orchestrator, only in a team worktree with a fresh / open PR, and replaces the Ping offer")
	}
	if !strings.Contains(summary, "- **Send** -> the `verb=tell` call above") || !strings.Contains(summary, `question: "Send the branch summary to {target.name}?"`) {
		add("the branch summary's strict card asks Send / Skip and Send runs the verb=tell call")
	}
	if !strings.Contains(region(done, donePingHead, "\n### "), donePingSkipped) {
		add("the Ping offer is skipped in a team worktree when the Branch summary ran")
	}
	promote := region(done, "\n### Team worktree: promote to Standing knowledge\n", "\n### ")
	if !strings.Contains(promote, doneCloseOut) || !strings.Contains(promote, doneCloseOutStrict) || !strings.Contains(promote, doneCloseOutOption) {
		add("the team promote step proposes the close-out entry for ## 8 - a proposed line, or the strict card's first option with at most 2 facts")
	}
	return p
}

func TestDoneTeamFlowLint(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "plugins", "lets", "commands", "done.md"))
	if err != nil {
		t.Fatal(err)
	}
	done := string(b)
	for _, p := range doneTeamFlowProblems(done) {
		t.Error(p)
	}
	for _, m := range []struct{ name, old, repl, want string }{
		{"comments not read", doneNewerComments, "**Comments.**", "newer comments"},
		{"comment-list block dropped", doneCommentListCall, "```lets-tracker\nshow task=<task-id>", "newer comments"},
		{"summary after the Ping offer", doneSummaryHead, "\n### Branch digest\n", "before ### Ping offer"},
		{"summary self-started", "Ask: gate peer-send\n```", "Ask: gate peer-send-own\n```", "never peer-send-own"},
		{"summary pings instead of telling", doneSummaryTell, "`Skill(skill: \"lets:orc\", args: \"verb=ping footer=none text=<summary>\")`", "one orc verb=tell"},
		{"summary outside a team worktree", doneSummaryWhen, "Always", "one orc verb=tell"},
		{"summary request sentence dropped", "Ask: gate peer-send - the owner's typed `/lets:done`", "Ask: gate peer-send - optional", "never peer-send-own"},
		{"summary keeps the Ping offer", "It replaces the Ping offer below.", "The Ping offer below also runs.", "one orc verb=tell"},
		{"strict card loses its question", `question: "Send the branch summary to {target.name}?"`, `question: "Ping?"`, "Send runs the verb=tell"},
		{"Send does nothing", "- **Send** -> the `verb=tell` call above", "- **Send** -> nothing", "Send runs the verb=tell"},
		{"Ping offer still runs after the summary", donePingSkipped, "", "Ping offer is skipped"},
		{"no close-out proposal", doneCloseOut, "`Proposed for ## 8`", "close-out entry"},
		{"strict card loses the close-out option", doneCloseOutOption, "{ label: \"{fact 0}\",", "close-out entry"},
		{"strict card offers 3 facts beside the close-out", doneCloseOutStrict, "the close-out entry as the first option, then at most 3 candidate facts", "close-out entry"},
	} {
		t.Run(m.name, func(t *testing.T) {
			if !strings.Contains(done, m.old) {
				t.Fatalf("mutant cannot apply: %q is not in done.md - update the mutant with the text it guards", m.old)
			}
			for _, p := range doneTeamFlowProblems(strings.Replace(done, m.old, m.repl, 1)) {
				if strings.Contains(p, m.want) {
					return
				}
			}
			t.Errorf("mutant %q was not caught (want a problem naming %q)", m.name, m.want)
		})
	}
}
