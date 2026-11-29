package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// lets-x2z9a: /lets:end's Settle card holds two branches with two kinds - the
// routine picks are a `choice`, its Push option on the merge branch or another
// task's branch is `gate push-shared` (every level) - and its tag line declares
// both, with the sentence that says which branch is which.
const (
	endSettleTag   = "Ask: choice / Ask: gate push-shared\n```\nAskUserQuestion("
	endSettleKinds = "the routine Settle picks are a `choice`; its Push option on `{LETS_MERGE_BRANCH}` or another task's branch is `gate push-shared` (asks at every level)"
)

func endSettleProblems(end string) []string {
	var bad []string
	if !strings.Contains(end, endSettleTag) {
		bad = append(bad, "end.md Settle card must carry `Ask: choice / Ask: gate push-shared`")
	}
	if !strings.Contains(end, endSettleKinds) {
		bad = append(bad, "end.md Settle card must say which branch is which kind")
	}
	return bad
}

func TestEndSettleTags(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "plugins", "lets", "commands", "end.md"))
	if err != nil {
		t.Fatal(err)
	}
	end := string(b)
	for _, p := range endSettleProblems(end) {
		t.Error(p)
	}
	for _, m := range []struct{ name, old, repl, want string }{
		{"the shared-push branch untagged", "Ask: choice / Ask: gate push-shared\n", "Ask: choice\n", "Ask: choice / Ask: gate push-shared"},
		{"the branches are not named", endSettleKinds, "the card is a choice", "which branch is which"},
	} {
		if !strings.Contains(end, m.old) {
			t.Fatalf("mutant %q cannot apply: %q is not in end.md", m.name, m.old)
		}
		found := false
		for _, p := range endSettleProblems(strings.Replace(end, m.old, m.repl, 1)) {
			found = found || strings.Contains(p, m.want)
		}
		if !found {
			t.Errorf("mutant %q was not caught (want %q)", m.name, m.want)
		}
	}
}
