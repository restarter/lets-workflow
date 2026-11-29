//go:build unix

package peerscmd

import "testing"

func TestRelationOf(t *testing.T) {
	p := repoInfo{main: "/w/p", lets: "/w/p/.lets"}
	for _, c := range []struct {
		name      string
		caller    repoInfo
		row       repoInfo
		want      string
		tier      int
		inThisRep bool
	}{
		{"same", p, p, relSame, 1, true},
		{"nested caller sees its parent", repoInfo{main: "/w/p/code/n", lets: "/w/p/code/n/.lets"}, p, relParent, 2, false},
		{"parent caller sees a nested repo", p, repoInfo{main: "/w/p/code/n"}, relNested, 2, false},
		{"a deeper ancestor is still the parent", repoInfo{main: "/w/p/a/b/n"}, p, relParent, 2, false},
		{"shared .lets", repoInfo{main: "/x/n", lets: "/w/p/.lets"}, p, relSharedLets, 1, true},
		{"sibling nested repos are unrelated", repoInfo{main: "/w/p/code/a"}, repoInfo{main: "/w/p/code/b"}, relNone, 0, false},
		{"a name prefix is not a parent", repoInfo{main: "/w/p2"}, p, relNone, 0, false},
		{"unrelated", p, repoInfo{main: "/elsewhere/u", lets: "/elsewhere/u/.lets"}, relNone, 0, false},
		{"a session outside any repo", p, repoInfo{}, relNone, 0, false},
		{"two non-LETS repos never share an empty .lets", repoInfo{main: "/a"}, repoInfo{main: "/b"}, relNone, 0, false},
	} {
		got := relationOf(c.caller, c.row)
		if got != c.want || tierOf(got) != c.tier || inRepo(got) != c.inThisRep {
			t.Errorf("%s: relation %s tier %d inRepo %v, want %s %d %v", c.name, got, tierOf(got), inRepo(got), c.want, c.tier, c.inThisRep)
		}
	}
}
