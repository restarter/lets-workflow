//go:build unix

package peerscmd

import (
	"fmt"
	"io"
	"strings"

	"github.com/restarter/lets-workflow/cli/internal/peername"
)

// RenderWho prints the peer table for a human.
func RenderWho(w io.Writer, res *WhoResult) {
	if len(res.Peers) == 0 {
		fmt.Fprintln(w, "no live peers")
	}
	for _, p := range res.Peers {
		kind := "-"
		if p.Orchestrator {
			kind = "orchestrator"
		}
		var marks []string
		if p.Scope != "" {
			marks = append(marks, "scope="+p.Scope)
		}
		if p.Standing {
			marks = append(marks, "standing")
		}
		if p.Orc != "" {
			marks = append(marks, "orc="+p.Orc)
		}
		if p.Duplicate {
			marks = append(marks, "duplicate_name")
		}
		if p.Relation != "" && p.Relation != relSame {
			marks = append(marks, "relation="+p.Relation)
		}
		if !p.InRepo && p.RepoRoot != "" {
			marks = append(marks, "repo="+peername.RepoSlug(p.RepoRoot))
		}
		marks = append(marks, orcaMarks(p.Surface, p.OrcaState)...)
		fmt.Fprintf(w, "%-12s %-24s %-8s %-8s %s\n", kind, nonEmpty(p.Name, "(no name)"), p.Session6, p.Alive, strings.Join(nonEmptyList(append([]string{p.Task, p.Branch}, marks...)...), " "))
	}
	for _, n := range res.NotRunning {
		fmt.Fprintf(w, "not running  %s  open its session and write one line in it%s\n", n.Name, strings.Join(append([]string{""}, orcaMarks(n.Surface, n.OrcaState)...), "  "))
	}
	if res.Orca != nil && res.Orca.Status != "ok" {
		fmt.Fprintln(w, strings.TrimSpace("orca: "+res.Orca.Status+" "+res.Orca.Detail))
	}
	for _, d := range res.Degraded {
		fmt.Fprintf(w, "degraded %s: %s %s\n", d.Source, d.Reason, d.Detail)
	}
}

// orcaMarks are Orca's view of a session, when it added one.
func orcaMarks(surface, state string) []string {
	var marks []string
	if surface != "" {
		marks = append(marks, "surface="+surface)
	}
	if state != "" {
		marks = append(marks, "orca="+state)
	}
	return marks
}

func nonEmptyList(vals ...string) []string {
	var out []string
	for _, v := range vals {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}
