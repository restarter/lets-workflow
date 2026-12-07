package teamfile_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/restarter/lets-workflow/cli/internal/teamfile"
)

// realDir is a t.TempDir with symlinks resolved (macOS /var -> /private/var), so a
// test that wants a symlink makes one on purpose.
func realDir(t *testing.T) string {
	t.Helper()
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// teamBody is a hand-made team file: plain values, as an owner might write one.
func teamBody(team, worktree, gitDir string) string {
	s := "---\nteam: " + team + "\nworktree: " + worktree + "\n"
	if gitDir != "" {
		s += "git_dir: " + gitDir + "\n"
	}
	return s + "---\n\n# Team file\n"
}

func allValues(worktree, gitDir string) teamfile.Values {
	return teamfile.Values{
		"team": "snake", "area": "backend-api", "repo": "lets-workflow", "worktree": worktree,
		"git_dir": gitDir, "base": "origin/main", "created": "2026-09-26T10:00:00Z",
		"lead_name": "snake-lead", "agent_command": "claude", "orca_agent": "claude-agent-teams",
	}
}

func TestRender_QuotesValues(t *testing.T) {
	tmpl := []byte("---\nteam: {{team}}\narea: {{area}}\n---\nbody\n")
	out, err := teamfile.Render(tmpl, teamfile.Values{"team": "snake", "area": `a: "b" # c \ d`})
	if err != nil {
		t.Fatal(err)
	}
	want := "---\nteam: \"snake\"\narea: \"a: \\\"b\\\" # c \\\\ d\"\n---\nbody\n"
	if string(out) != want {
		t.Errorf("got\n%s\nwant\n%s", out, want)
	}

	// Round trip: a worktree path with YAML-special characters comes back intact.
	root := realDir(t)
	wt := filepath.Join(root, `wt "x": #y 'z'`)
	if err := os.MkdirAll(wt, 0o755); err != nil {
		t.Fatal(err)
	}
	out, err = teamfile.Render([]byte("---\nteam: {{team}}\nworktree: {{worktree}}\n---\n"), teamfile.Values{"team": "snake", "worktree": wt})
	if err != nil {
		t.Fatal(err)
	}
	teams := filepath.Join(root, "teams")
	writeFile(t, filepath.Join(teams, "snake.md"), string(out))
	name, ok, warns, err := teamfile.FindByWorktree(teams, wt, "")
	if err != nil || !ok || name != "snake" || len(warns) != 0 {
		t.Errorf("round trip: name=%q ok=%v warns=%v err=%v", name, ok, warns, err)
	}
}

func TestRender_RefusesLeftoverPlaceholder(t *testing.T) {
	for label, tc := range map[string]struct {
		tmpl string
		v    teamfile.Values
	}{
		"unknown key":      {"team: {{team}}\narea: {{area}}\n", teamfile.Values{"team": "snake"}},
		"value carries {{": {"team: {{team}}\n", teamfile.Values{"team": "{{area}}"}},
		"malformed":        {"team: {{ team }}\n", teamfile.Values{"team": "snake"}},
	} {
		out, err := teamfile.Render([]byte(tc.tmpl), tc.v)
		if !errors.Is(err, teamfile.ErrPlaceholder) || out != nil {
			t.Errorf("%s: out=%q err=%v, want ErrPlaceholder and no output", label, out, err)
		}
	}
}

func TestRender_RefusesControlChars(t *testing.T) {
	for _, v := range []string{"a\nb", "a\rb", "a\x1bb", "a\x00b", "a\x7fb", "a\u0085b", "a\tb"} {
		out, err := teamfile.Render([]byte("team: {{team}}\n"), teamfile.Values{"team": v})
		if !errors.Is(err, teamfile.ErrControlChar) || out != nil {
			t.Errorf("%q: out=%q err=%v, want ErrControlChar", v, out, err)
		}
	}
}

// templateFlowRequired are the lets-huhsd pointers the rendered team file must carry.
var templateFlowRequired = []string{
	"**The lead** follows `protocol/roles.md` `## Team flow`",
	"Roster: lead only",
	"`protocol/roles.md` `## Team flow`",
}

// templateFlowForbidden is a second role inventory the template must not carry - the
// role list is protocol/roles.md `## Team flow`'s.
var templateFlowForbidden = []string{
	"Available roles",
	"`architect`, `explorer`, `skeptic`, `implementer`",
	"`architect` (`lets:architect`), `skeptic` (`lets:skeptic`), `explorer` (`lets:explorer`), `implementer` (`lets:implementer`)",
}

// templateFlowProblems validates the rendered team file's lets-huhsd text; it reads
// only its argument, so TestRender_Template feeds it in-memory mutants.
func templateFlowProblems(out string) []string {
	var p []string
	for _, s := range templateFlowRequired {
		if !strings.Contains(out, s) {
			p = append(p, "rendered template lacks "+s)
		}
	}
	for _, s := range templateFlowForbidden {
		if strings.Contains(out, s) {
			p = append(p, "the template carries a second role inventory ("+s+") - the role list is protocol/roles.md `## Team flow`'s (lets-huhsd)")
		}
	}
	if strings.Contains(out, templateMandate) {
		p = append(p, "the template carries the owner mandate ("+templateMandate+") - the rule is protocol/roles.md `## Team flow`'s (lets-taero K13)")
	}
	return p
}

// templateMandate is the section-1 approval line the template no longer writes: a
// team file holds data and pointers, roles.md the rule (lets-taero K13).
const templateMandate = "**Owner approves**"

type templateMutant struct{ name, src, want string }

// templateFlowMutants removes each required literal and introduces each forbidden form.
func templateFlowMutants(out string) []templateMutant {
	var ms []templateMutant
	for _, s := range templateFlowRequired {
		ms = append(ms, templateMutant{"drop " + s, strings.ReplaceAll(out, s, ""), "lacks " + s})
	}
	for _, s := range templateFlowForbidden {
		ms = append(ms, templateMutant{"add " + s, out + "\n" + s + "\n", "second role inventory (" + s + ")"})
	}
	ms = append(ms, templateMutant{"re-add the owner mandate", strings.Replace(out, "## 2. Workspace", "- **Owner approves** in the lead's pane: the plan.\n\n## 2. Workspace", 1), "owner mandate"})
	return ms
}

// The shipped template renders with exactly the documented keys, keeps its
// Workspace section, and the result is found by FindByWorktree.
func TestRender_Template(t *testing.T) {
	tmpl, err := os.ReadFile(filepath.Join("..", "..", "..", "plugins", "lets", "templates", "team.md"))
	if err != nil {
		t.Fatal(err)
	}
	root := realDir(t)
	wt := filepath.Join(root, "team_snake")
	gitDir := filepath.Join(root, "repo", ".git", "worktrees", "team_snake")
	for _, d := range []string{wt, gitDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	v := allValues(wt, gitDir)
	out, err := teamfile.Render(tmpl, v)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{
		"team: \"snake\"\n", "lead_name: \"snake-lead\"\n", "orca_agent: \"claude-agent-teams\"\n",
		"## 2. Workspace", "`DOCKER_PREFIX`", "`COMPOSE_PROJECT_NAME`", "<first>-<last>", "`.lets/hooks/team-setup`",
		"Resume artefacts:", "Continuity = files only",
		"launched as a plain session",
		"| lead | team lead | (the lead session) | (inherited) | |", "The roster starts with the lead alone",
	} {
		if !strings.Contains(string(out), s) {
			t.Errorf("rendered template lacks %q", s)
		}
	}
	// lets-huhsd: the team flow pointers and no second role inventory.
	for _, problem := range templateFlowProblems(string(out)) {
		t.Error(problem)
	}
	for _, m := range templateFlowMutants(string(out)) {
		t.Run(m.name, func(t *testing.T) {
			if m.src == string(out) {
				t.Fatalf("mutant cannot apply: %s changed nothing", m.name)
			}
			for _, problem := range templateFlowProblems(m.src) {
				if strings.Contains(problem, m.want) {
					return
				}
			}
			t.Errorf("mutant %q produced no problem containing %q", m.name, m.want)
		})
	}
	if strings.Contains(string(out), "--agent lets:lead") {
		t.Error("the lead launches as a plain session - the template still names --agent lets:lead (lets-eolec)")
	}
	for _, row := range []string{"| architect | architect | lets:architect |", "| skeptic | skeptic | lets:skeptic |", "| explorer | explorer | lets:explorer |"} {
		if strings.Contains(string(out), row) {
			t.Errorf("a new team file starts with the lead alone - the template still writes %q (lets-7k6ae)", row)
		}
	}
	// Every key is required: dropping any one leaves a placeholder.
	for k := range v {
		less := teamfile.Values{}
		for k2, v2 := range v {
			if k2 != k {
				less[k2] = v2
			}
		}
		if _, err := teamfile.Render(tmpl, less); !errors.Is(err, teamfile.ErrPlaceholder) {
			t.Errorf("template without %q: err=%v, want ErrPlaceholder", k, err)
		}
	}
	teams := filepath.Join(root, "teams")
	writeFile(t, filepath.Join(teams, "snake.md"), string(out))
	name, ok, warns, err := teamfile.FindByWorktree(teams, wt, gitDir)
	if err != nil || !ok || name != "snake" || len(warns) != 0 {
		t.Errorf("rendered template: name=%q ok=%v warns=%v err=%v", name, ok, warns, err)
	}
}

func TestValidName(t *testing.T) {
	for _, s := range []string{"snake", "frog-2", "a", "0", strings.Repeat("a", 40), "backend-api", "runner", "run"} {
		if !teamfile.ValidName(s) {
			t.Errorf("%q must be valid", s)
		}
	}
	for _, s := range []string{"", "Snake", "team_snake", "a b", "a/b", "../x", "a.b", strings.Repeat("a", 41), "run-73671c", "run-", "x\n"} {
		if teamfile.ValidName(s) {
			t.Errorf("%q must be invalid", s)
		}
	}
}

func TestFindByWorktree_Symlink(t *testing.T) {
	root := realDir(t)
	wt := filepath.Join(root, "team_snake")
	link := filepath.Join(root, "link")
	gitDir := filepath.Join(root, "gitdir")
	gitLink := filepath.Join(root, "gitlink")
	for _, d := range []string{wt, gitDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(wt, link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(gitDir, gitLink); err != nil {
		t.Fatal(err)
	}
	teams := filepath.Join(root, "teams")

	// The file records the symlink; the caller asks with the real path.
	writeFile(t, filepath.Join(teams, "snake.md"), teamBody("snake", link, gitLink))
	if name, ok, _, err := teamfile.FindByWorktree(teams, wt, gitDir); err != nil || !ok || name != "snake" {
		t.Errorf("file=link, query=real: name=%q ok=%v err=%v", name, ok, err)
	}
	// The file records the real path; the caller asks through the symlink.
	writeFile(t, filepath.Join(teams, "snake.md"), teamBody("snake", wt, gitDir))
	if name, ok, _, err := teamfile.FindByWorktree(teams, link, gitLink); err != nil || !ok || name != "snake" {
		t.Errorf("file=real, query=link: name=%q ok=%v err=%v", name, ok, err)
	}
	// A relative caller git dir (`.git` in a main checkout) is taken from toplevel.
	if err := os.MkdirAll(filepath.Join(wt, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(teams, "snake.md"), teamBody("snake", wt, filepath.Join(wt, ".git")))
	if name, ok, _, err := teamfile.FindByWorktree(teams, link, ".git"); err != nil || !ok || name != "snake" {
		t.Errorf("relative git dir: name=%q ok=%v err=%v", name, ok, err)
	}
}

func TestFindByWorktree_Ambiguous(t *testing.T) {
	root := realDir(t)
	wt := filepath.Join(root, "wt")
	if err := os.MkdirAll(wt, 0o755); err != nil {
		t.Fatal(err)
	}
	teams := filepath.Join(root, "teams")
	writeFile(t, filepath.Join(teams, "snake.md"), teamBody("snake", wt, ""))
	writeFile(t, filepath.Join(teams, "frog.md"), teamBody("frog", wt, ""))
	name, ok, _, err := teamfile.FindByWorktree(teams, wt, "")
	if !errors.Is(err, teamfile.ErrAmbiguousTeam) || ok || name != "" {
		t.Fatalf("name=%q ok=%v err=%v, want ErrAmbiguousTeam", name, ok, err)
	}
	for _, f := range []string{"snake.md", "frog.md"} {
		if !strings.Contains(err.Error(), f) {
			t.Errorf("error %q does not name %s", err, f)
		}
	}
	// A malformed second claimer is still a second claimer.
	writeFile(t, filepath.Join(teams, "frog.md"), teamBody("toad", wt, ""))
	if _, _, _, err := teamfile.FindByWorktree(teams, wt, ""); !errors.Is(err, teamfile.ErrAmbiguousTeam) {
		t.Errorf("malformed second claimer: err=%v, want ErrAmbiguousTeam", err)
	}
}

func TestFindByWorktree_StaleGitDir(t *testing.T) {
	root := realDir(t)
	wt := filepath.Join(root, "wt")
	oldGit := filepath.Join(root, "git-old")
	newGit := filepath.Join(root, "git-new")
	for _, d := range []string{wt, oldGit, newGit} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	teams := filepath.Join(root, "teams")
	writeFile(t, filepath.Join(teams, "snake.md"), teamBody("snake", wt, oldGit))
	name, ok, _, err := teamfile.FindByWorktree(teams, wt, newGit)
	if !errors.Is(err, teamfile.ErrStaleTeam) || ok || name != "" {
		t.Fatalf("name=%q ok=%v err=%v, want ErrStaleTeam", name, ok, err)
	}
	if !strings.Contains(err.Error(), "snake.md") {
		t.Errorf("error %q does not name the file", err)
	}
	// An unknown caller git dir cannot prove the path was not reused.
	if _, _, _, err := teamfile.FindByWorktree(teams, wt, ""); !errors.Is(err, teamfile.ErrStaleTeam) {
		t.Errorf("empty caller git dir: err=%v, want ErrStaleTeam", err)
	}
	// A hand-made file without git_dir skips the check.
	writeFile(t, filepath.Join(teams, "snake.md"), teamBody("snake", wt, ""))
	if name, ok, _, err := teamfile.FindByWorktree(teams, wt, newGit); err != nil || !ok || name != "snake" {
		t.Errorf("no git_dir: name=%q ok=%v err=%v", name, ok, err)
	}
}

func TestFindByWorktree_NameMismatch(t *testing.T) {
	root := realDir(t)
	wt := filepath.Join(root, "wt")
	other := filepath.Join(root, "other")
	for _, d := range []string{wt, other} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	teams := filepath.Join(root, "teams")

	// Claims this worktree: fail-safe error naming the file, no team.
	writeFile(t, filepath.Join(teams, "snake.md"), teamBody("frog", wt, ""))
	name, ok, _, err := teamfile.FindByWorktree(teams, wt, "")
	if !errors.Is(err, teamfile.ErrMalformedTeam) || ok || name != "" || !strings.Contains(err.Error(), "snake.md") {
		t.Errorf("claiming mismatch: name=%q ok=%v err=%v, want ErrMalformedTeam naming snake.md", name, ok, err)
	}
	// An invalid filename that claims this worktree is malformed too.
	if err := os.Remove(filepath.Join(teams, "snake.md")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(teams, "run-1.md"), teamBody("run-1", wt, ""))
	if _, _, _, err := teamfile.FindByWorktree(teams, wt, ""); !errors.Is(err, teamfile.ErrMalformedTeam) {
		t.Errorf("reserved name claiming: err=%v, want ErrMalformedTeam", err)
	}
	if err := os.Remove(filepath.Join(teams, "run-1.md")); err != nil {
		t.Fatal(err)
	}

	// Names another worktree: skipped with a warning; this worktree's team is found.
	writeFile(t, filepath.Join(teams, "snake.md"), teamBody("frog", other, ""))
	writeFile(t, filepath.Join(teams, "lion.md"), teamBody("lion", wt, ""))
	name, ok, warns, err := teamfile.FindByWorktree(teams, wt, "")
	if err != nil || !ok || name != "lion" {
		t.Errorf("other worktree mismatch: name=%q ok=%v err=%v, want lion", name, ok, err)
	}
	if len(warns) != 1 || !strings.Contains(warns[0], "snake.md") {
		t.Errorf("warnings=%v, want one naming snake.md", warns)
	}
}

// One broken file in the shared .lets/teams cannot affect another worktree; a
// markdown file without frontmatter (notes, briefs) is not a team file at all.
func TestFindByWorktree_UnrelatedMalformedSkipped(t *testing.T) {
	root := realDir(t)
	wt := filepath.Join(root, "wt")
	if err := os.MkdirAll(wt, 0o755); err != nil {
		t.Fatal(err)
	}
	teams := filepath.Join(root, "teams")
	writeFile(t, filepath.Join(teams, "notes.md"), "# notes\n\nteam: snake\nworktree: "+wt+"\n")
	writeFile(t, filepath.Join(teams, "open.md"), "---\nteam: open\nworktree: /elsewhere\n")
	writeFile(t, filepath.Join(teams, "quote.md"), "---\nteam: \"quote\nworktree: /elsewhere\n---\n")
	writeFile(t, filepath.Join(teams, "dup.md"), "---\nteam: dup\nworktree: /a\nworktree: /b\n---\n")
	writeFile(t, filepath.Join(teams, "snake.md.tmp-abc"), teamBody("snake", wt, ""))
	writeFile(t, filepath.Join(teams, ".hidden.md"), teamBody("hidden", wt, ""))
	writeFile(t, filepath.Join(teams, "note-fm.md"), "---\ntitle: x\n---\nbody\n") // a note with frontmatter
	writeFile(t, filepath.Join(teams, "half.md"), "---\nteam: \"half\"\n---\n")    // team: without worktree:
	writeFile(t, filepath.Join(teams, "empty.md"), "---\nteam: \"\"\n---\n")       // an empty team: still claims to be one

	name, ok, warns, err := teamfile.FindByWorktree(teams, wt, "")
	if err != nil || ok || name != "" {
		t.Errorf("name=%q ok=%v err=%v, want no team and no error", name, ok, err)
	}
	joined := strings.Join(warns, "\n")
	for _, f := range []string{"open.md", "quote.md", "dup.md", "half.md", "empty.md"} {
		if !strings.Contains(joined, f) {
			t.Errorf("warnings %v do not name %s", warns, f)
		}
	}
	if len(warns) != 5 || strings.Contains(joined, "note-fm.md") {
		t.Errorf("warnings=%v, want exactly 5 (notes - with or without frontmatter -, temp and dot files are not team files)", warns)
	}

	// The good file still wins next to them.
	writeFile(t, filepath.Join(teams, "snake.md"), teamBody("snake", wt, ""))
	if name, ok, _, err := teamfile.FindByWorktree(teams, wt, ""); err != nil || !ok || name != "snake" {
		t.Errorf("with a good file: name=%q ok=%v err=%v", name, ok, err)
	}
}

func TestFindByWorktree_MissingDir(t *testing.T) {
	root := realDir(t)
	name, ok, warns, err := teamfile.FindByWorktree(filepath.Join(root, "nope"), root, "")
	if err != nil || ok || name != "" || warns != nil {
		t.Errorf("name=%q ok=%v warns=%v err=%v, want nothing", name, ok, warns, err)
	}
}

func TestCallsigns_AllValid(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range teamfile.Callsigns {
		if !teamfile.ValidName(c) {
			t.Errorf("callsign %q fails ValidName", c)
		}
		if seen[c] {
			t.Errorf("callsign %q listed twice", c)
		}
		seen[c] = true
	}
	if len(teamfile.Callsigns) < 30 {
		t.Errorf("only %d callsigns", len(teamfile.Callsigns))
	}
}

func TestFreeCallsign_SkipsFileAndLiveLead(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, teamfile.Callsigns[0]+".md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	live := func(c string) bool { return c == teamfile.Callsigns[1] }
	if c, ok := teamfile.FreeCallsign(dir, live); !ok || c != teamfile.Callsigns[2] {
		t.Errorf("FreeCallsign = %q, %v; want %q (file and live lead skipped)", c, ok, teamfile.Callsigns[2])
	}
	if c, ok := teamfile.FreeCallsign(filepath.Join(dir, "missing"), nil); !ok || c != teamfile.Callsigns[0] {
		t.Errorf("a missing teams dir: %q, %v", c, ok)
	}
	if _, ok := teamfile.FreeCallsign(dir, func(string) bool { return true }); ok {
		t.Error("every lead live must leave no callsign")
	}
}

// FreeCallsign asks the caller per callsign - the lead-name rule is the caller's: a
// callsign whose lead runs is skipped, whatever name that lead carries.
func TestFreeCallsign_PerCallsign(t *testing.T) {
	dir := t.TempDir()
	var asked []string
	leadLive := func(c string) bool {
		asked = append(asked, c)
		return c == "snake" || c == "frog"
	}
	if c, ok := teamfile.FreeCallsign(dir, leadLive); !ok || c != "otter" {
		t.Errorf("FreeCallsign = %q, %v; want otter", c, ok)
	}
	if strings.Join(asked, ",") != "snake,frog,otter" {
		t.Errorf("asked %v, want the callsigns in order", asked)
	}
}

func TestLeadName(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name+".md"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("snake", "---\nteam: \"snake\"\nlead_name: \"lets-workflow-snake-lead\"\n---\nbody lead_name: ignored\n")
	write("frog", "---\nteam: \"frog\"\n---\n")
	write("otter", "---\nteam: \"otter\"\nlead_name: \"a\"\nlead_name: \"b\"\n---\n")
	if got, err := teamfile.LeadName(dir, "snake"); err != nil || got != "lets-workflow-snake-lead" {
		t.Errorf("present: %q, %v", got, err)
	}
	if got, err := teamfile.LeadName(dir, "frog"); err != nil || got != "" {
		t.Errorf("absent: %q, %v", got, err)
	}
	if _, err := teamfile.LeadName(dir, "otter"); err == nil || !strings.Contains(err.Error(), "duplicate key lead_name") {
		t.Errorf("duplicate key: err=%v", err)
	}
	if _, err := teamfile.LeadName(dir, "missing"); err == nil {
		t.Error("a missing team file must be an error")
	}
}

// LaunchCommands reads agent_command / orca_agent under lead_name's rules (one
// line each, a parsing scalar); a bad launch key never makes the rest unreadable.
func TestLaunchCommands(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name+".md"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("snake", "---\nteam: \"snake\"\nagent_command: \"claude --permission-mode auto\"\norca_agent: 'claude --settings ''{}'''\n---\nbody agent_command: ignored\n")
	write("frog", "---\nteam: \"frog\"\n---\n")
	write("otter", "---\nteam: \"otter\"\nagent_command: \"claude\"\nagent_command: \"claude --dangerously-skip-permissions\"\n---\n")
	write("heron", "---\nteam: \"heron\"\norca_agent: \"unterminated\n---\n")
	write("lynx", "---\nteam: \"lynx\"\nlead_name: \"lynx-lead\"\n")
	if agent, orca, err := teamfile.LaunchCommands(dir, "snake"); err != nil || agent != "claude --permission-mode auto" || orca != "claude --settings '{}'" {
		t.Errorf("present: %q, %q, %v", agent, orca, err)
	}
	if agent, orca, err := teamfile.LaunchCommands(dir, "frog"); err != nil || agent != "" || orca != "" {
		t.Errorf("absent: %q, %q, %v", agent, orca, err)
	}
	if _, _, err := teamfile.LaunchCommands(dir, "otter"); err == nil || !strings.Contains(err.Error(), "duplicate key agent_command") {
		t.Errorf("duplicate key: err=%v", err)
	}
	if _, _, err := teamfile.LaunchCommands(dir, "heron"); err == nil || !strings.Contains(err.Error(), "key orca_agent") {
		t.Errorf("bad scalar: err=%v", err)
	}
	if _, _, err := teamfile.LaunchCommands(dir, "lynx"); err == nil {
		t.Error("an unclosed frontmatter must be an error")
	}
	if _, _, err := teamfile.LaunchCommands(dir, "missing"); err == nil {
		t.Error("a missing team file must be an error")
	}
	// lead_name beside a repeated agent_command still reads.
	write("otter", "---\nteam: \"otter\"\nlead_name: \"otter-lead\"\nagent_command: \"a\"\nagent_command: \"b\"\n---\n")
	if got, err := teamfile.LeadName(dir, "otter"); err != nil || got != "otter-lead" {
		t.Errorf("lead_name beside a repeated agent_command: %q, %v", got, err)
	}
}

// fakeWorktree is a directory whose .git file points at gitdir (as git writes it for
// a linked worktree); the gitdir directory exists.
func fakeWorktree(t *testing.T, gitdirLine string) string {
	t.Helper()
	wt := realDir(t)
	writeFile(t, filepath.Join(wt, ".git"), "gitdir: "+gitdirLine+"\n")
	return wt
}

func TestWorktree(t *testing.T) {
	teams := realDir(t)
	gd := filepath.Join(realDir(t), "worktrees", "team_snake")
	if err := os.MkdirAll(gd, 0o755); err != nil {
		t.Fatal(err)
	}
	wt := fakeWorktree(t, gd)

	writeFile(t, filepath.Join(teams, "snake.md"), teamBody("snake", wt, gd))
	if got, err := teamfile.Worktree(teams, "snake"); err != nil || got != wt {
		t.Errorf("matching git_dir: %q, %v; want %q", got, err, wt)
	}

	// A path through a symlink resolves to the worktree.
	link := filepath.Join(realDir(t), "wt-link")
	if err := os.Symlink(wt, link); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(teams, "snake.md"), teamBody("snake", link, gd))
	if got, err := teamfile.Worktree(teams, "snake"); err != nil || got != wt {
		t.Errorf("symlinked path: %q, %v; want %q", got, err, wt)
	}

	// No git_dir recorded: the path, once a .git is there.
	writeFile(t, filepath.Join(teams, "snake.md"), teamBody("snake", wt, ""))
	if got, err := teamfile.Worktree(teams, "snake"); err != nil || got != wt {
		t.Errorf("no git_dir: %q, %v", got, err)
	}

	// A relative gitdir: line is taken from the worktree.
	rel := realDir(t)
	if err := os.MkdirAll(filepath.Join(rel, "gd"), 0o755); err != nil {
		t.Fatal(err)
	}
	relWt := filepath.Join(rel, "wt")
	writeFile(t, filepath.Join(relWt, ".git"), "gitdir: ../gd\n")
	writeFile(t, filepath.Join(teams, "rel.md"), teamBody("rel", relWt, filepath.Join(rel, "gd")))
	if got, err := teamfile.Worktree(teams, "rel"); err != nil || got != relWt {
		t.Errorf("relative gitdir: %q, %v", got, err)
	}

	// A main checkout's .git directory is its git dir.
	main := realDir(t)
	if err := os.MkdirAll(filepath.Join(main, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(teams, "main.md"), teamBody("main", main, filepath.Join(main, ".git")))
	if got, err := teamfile.Worktree(teams, "main"); err != nil || got != main {
		t.Errorf(".git directory: %q, %v", got, err)
	}

	// No worktree key: "" and no error.
	writeFile(t, filepath.Join(teams, "empty.md"), "---\nteam: empty\n---\n")
	if got, err := teamfile.Worktree(teams, "empty"); err != nil || got != "" {
		t.Errorf("no worktree key: %q, %v", got, err)
	}

	// A missing file, a missing .git and a malformed frontmatter are errors.
	if _, err := teamfile.Worktree(teams, "nope"); err == nil {
		t.Error("a missing file must be an error")
	}
	writeFile(t, filepath.Join(teams, "gone.md"), teamBody("gone", realDir(t), gd))
	if got, err := teamfile.Worktree(teams, "gone"); err == nil || got != "" || errors.Is(err, teamfile.ErrStaleTeam) {
		t.Errorf("a missing .git: %q, %v", got, err)
	}
	writeFile(t, filepath.Join(teams, "dup.md"), "---\nteam: dup\nworktree: "+wt+"\nworktree: "+wt+"\n---\n")
	if _, err := teamfile.Worktree(teams, "dup"); err == nil {
		t.Error("a duplicate key must be an error")
	}
}

// The path was reused: the worktree now there has another git dir.
func TestWorktree_StaleGitDir(t *testing.T) {
	teams := realDir(t)
	now := filepath.Join(realDir(t), "worktrees", "team_snake1")
	if err := os.MkdirAll(now, 0o755); err != nil {
		t.Fatal(err)
	}
	wt := fakeWorktree(t, now)
	writeFile(t, filepath.Join(teams, "snake.md"), teamBody("snake", wt, filepath.Join(filepath.Dir(now), "team_snake")))
	got, err := teamfile.Worktree(teams, "snake")
	if !errors.Is(err, teamfile.ErrStaleTeam) || got != "" {
		t.Errorf("reused path: %q, %v; want ErrStaleTeam and no path", got, err)
	}
	if err != nil && !strings.Contains(err.Error(), wt) {
		t.Errorf("the error must name the path: %v", err)
	}
}
