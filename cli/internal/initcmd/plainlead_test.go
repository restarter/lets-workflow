package initcmd

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// lets-eolec: a standing team's lead is a plain Claude Code session - launched
// `{agent_command} --name '<lead_name>' '/lets:start'`, never `--agent lets:lead`,
// so the default system prompt and native memory stay. agents/lead.md is
// retired; what a member or a briefed agent needs to know about the lead, and the
// lead's whole procedure, live in protocol/roles.md `## Team flow`; the team
// template's lead paragraph is only a pointer to it (lets-huhsd).
//
// Re-verify with `-count=1`: Go's test cache does not track files reached via
// ../../../plugins/.

const retiredLeadAgent = "--agent lets:lead"

// plainLeadScanExt are the text files the no-`--agent lets:lead` scan reads; a
// built binary (cli/lets) or a lockfile is never a source of instructions.
var plainLeadScanExt = map[string]bool{".md": true, ".go": true, ".js": true, ".json": true, ".jsonl": true, ".yml": true, ".yaml": true, ".sh": true, ".txt": true}

func TestPlainLead_NoLeadAgentLaunch(t *testing.T) {
	root := filepath.Dir(filepath.Dir(pluginDir(t)))
	var hits []string
	for _, dir := range []string{"plugins", "cli"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "testdata" {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.HasSuffix(p, "_test.go") || !plainLeadScanExt[filepath.Ext(p)] {
				return nil
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(root, p)
			for i, l := range strings.Split(string(b), "\n") {
				if strings.Contains(l, retiredLeadAgent) {
					hits = append(hits, filepath.ToSlash(rel)+":"+strconv.Itoa(i+1))
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	// CHANGELOG: only the unreleased section - a released entry is history.
	b, err := os.ReadFile(filepath.Join(root, "CHANGELOG.md"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sectionSpan(string(b), "## [Unreleased]"), retiredLeadAgent) {
		hits = append(hits, "CHANGELOG.md [Unreleased]")
	}
	for _, h := range hits {
		t.Errorf("%s names %q - the lead launches as a plain session (lets-eolec)", h, retiredLeadAgent)
	}
}

func TestPlainLead_AgentFileRetired(t *testing.T) {
	p := filepath.Join(pluginDir(t), "agents", "lead.md")
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Errorf("plugins/lets/agents/lead.md must not exist - the lead is a plain session, not a session agent (lets-eolec); stat err=%v", err)
	}
}

// rolesTeamFlowRequired are the literals `## Team flow` must carry (lets-huhsd).
var rolesTeamFlowRequired = []string{
	"only writer",
	"the lead edits no repository file",
	"section 6 paragraph, written by an older LETS, is history",
	"never at `/lets:start`",
	"runs every git write",
	"in a pipelined `/lets:execute` run the implementer commits its own chunks locally",
	"| any domain role |",
	"respawned on first need",
	"without being a choice",
	"starts the code by typing `/lets:execute`",
	"stops at an open PR - the merge is the owner's",
}

// rolesTeamFlowStaleMandate is the old approval sentence (lets-taero Step 8.2): the
// lead runs to an open PR as far as LETS_GATES allows, not "the start of code always".
const rolesTeamFlowStaleMandate = "the plan and the start of code always"

const (
	rolesTeamFlowForbidden = "better move"
	rolesFastDispatch      = "`/lets:plan --fast` outside a team worktree"
)

// rolesSectionProblems validates protocol/roles.md's `## Team flow` and `## Who
// dispatches`; it reads only its argument, so TestPlainLead_RolesSection feeds it
// in-memory mutants.
func rolesSectionProblems(roles string) []string {
	var p []string
	sec := sectionSpan(roles, "\n## Team flow\n")
	if sec == "" {
		return []string{"protocol/roles.md must carry `## Team flow` - the one source of a standing team's procedure (lets-huhsd)"}
	}
	for _, s := range rolesTeamFlowRequired {
		if !strings.Contains(sec, s) {
			p = append(p, fmt.Sprintf("protocol/roles.md `## Team flow` lacks %q", s))
		}
	}
	if strings.Contains(sec, rolesTeamFlowForbidden) {
		p = append(p, fmt.Sprintf("protocol/roles.md `## Team flow` must not carry %q - the implementer is the team's only writer (lets-huhsd)", rolesTeamFlowForbidden))
	}
	if strings.Contains(sec, rolesTeamFlowStaleMandate) {
		p = append(p, fmt.Sprintf("protocol/roles.md `## Team flow` must not carry %q - the lead runs to an open PR as LETS_GATES allows (lets-taero)", rolesTeamFlowStaleMandate))
	}
	disp := sectionSpan(roles, "\n## Who dispatches\n")
	if disp == "" {
		return append(p, "protocol/roles.md must carry `## Who dispatches`")
	}
	if !strings.Contains(disp, rolesFastDispatch) {
		p = append(p, fmt.Sprintf("protocol/roles.md `## Who dispatches` lacks %q - the dispatch policy for --fast lives there (lets-huhsd)", rolesFastDispatch))
	}
	return p
}

func TestPlainLead_RolesSection(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(pluginDir(t), "protocol", "roles.md"))
	if err != nil {
		t.Fatal(err)
	}
	roles := string(b)
	for _, problem := range rolesSectionProblems(roles) {
		t.Error(problem)
	}
	type mutant struct{ name, src, want string }
	var mutants []mutant
	sec := sectionSpan(roles, "\n## Team flow\n")
	for _, req := range rolesTeamFlowRequired {
		mutants = append(mutants, mutant{"drop " + req, strings.Replace(roles, sec, strings.ReplaceAll(sec, req, ""), 1), fmt.Sprintf("lacks %q", req)})
	}
	mutants = append(mutants,
		mutant{"better move re-added", strings.Replace(roles, sec, sec+"The lead edits a file itself when that is the better move.\n", 1), "must not carry \"better move\""},
		mutant{"stale mandate re-added", strings.Replace(roles, sec, sec+"The owner approves the plan and the start of code always.\n", 1), fmt.Sprintf("must not carry %q", rolesTeamFlowStaleMandate)},
		mutant{"--fast dispatch literal dropped", strings.Replace(roles, rolesFastDispatch, "`/lets:plan --fast`", 1), fmt.Sprintf("lacks %q", rolesFastDispatch)},
	)
	for _, m := range mutants {
		t.Run(m.name, func(t *testing.T) {
			if m.src == roles {
				t.Fatalf("mutant cannot apply: %s changed nothing", m.name)
			}
			for _, problem := range rolesSectionProblems(m.src) {
				if strings.Contains(problem, m.want) {
					return
				}
			}
			t.Errorf("mutant %q produced no problem containing %q", m.name, m.want)
		})
	}
}

func TestPlainLead_StartReadsTeamFile(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(pluginDir(t), "commands", "start.md"))
	if err != nil {
		t.Fatal(err)
	}
	const lineStart = "**Team worktree** (`lets worktree info --json` reports a `team`): read its `team_lead`"
	line := ""
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, lineStart) {
			line = l
			break
		}
	}
	if line == "" {
		t.Fatalf("commands/start.md: no team-worktree line starting %q", lineStart)
	}
	if !strings.Contains(line, "`match` `lead` -> Read the team file `.lets/teams/<team>.md`") {
		t.Errorf("commands/start.md: the team-worktree line must tell `match` `lead` to Read the team file - its lead paragraph is the session's procedure: %s", line)
	}
}
