package cli_test

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// lets-me9qt: the division of labour lives in ONE file, protocol/roles.md. The
// core carries a one-line pointer; /lets:start loads the file on both entry
// paths; member-run hands every member of every caller a copy at spawn,
// because none of those agents runs /lets:start. A /lets:handoff brief does not
// carry it: the external agent cannot use the routes (lets-xmhby).
// rolesProblems reads only its arguments, so the test feeds it mutants.

const rolesFile = "protocol/roles.md"

var (
	routeNames = []string{"CLAIM", "PLAN-CHANGE", "FACT", "CHECK", "ACCEPT", "INDEPENDENT", "OWNER", "CROSS-TASK"}
	routeRow   = regexp.MustCompile(`(?m)^\|\s*(CLAIM|PLAN-CHANGE|FACT|CHECK|ACCEPT|INDEPENDENT|OWNER|CROSS-TASK)\s*\|`)
	rolesLoad  = "${CLAUDE_PLUGIN_ROOT}/" + rolesFile
	// each place that must load or deliver the routes: file, the heading its region starts at,
	// and the prefix of the next heading that ends it
	rolesLoaders = []struct{ file, from, to string }{
		{"commands/start.md", "\n## Step 8: Task Size Assessment", "\n## "},
		{"commands/start.md", "\n### Step M2: Set the stance", "\n### "},
		{"skills/member-run/SKILL.md", "\n## Step 2: Spawn", "\n## "},
	}
	// memberRoutes is the copy member-run makes at spawn; its Step 2 names it twice:
	// the copy and the Agent prompt.
	memberRoutes = ".lets/cache/routes-{scope}.md"
	claimMode    = regexp.MustCompile(`(?s)\n## Modes\n.*\n### CLAIM \(.*\n## Report\n`)
	bashFence    = regexp.MustCompile("(?s)```bash\n(.*?)\n[ \t]*```[ \t]*(?:\n|$)")
)

// region returns the text from the first `from` to the next `to` after it ("" when absent).
func region(body, from, to string) string {
	i := strings.Index(body, from)
	if i < 0 {
		return ""
	}
	rest := body[i+len(from):]
	if j := strings.Index(rest, to); j >= 0 {
		return rest[:j]
	}
	return rest
}

// pluginFiles returns every .md and .js file under the plugin, keyed by the
// path relative to the plugin root.
func pluginFiles(t *testing.T, pluginDir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(pluginDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if ext := filepath.Ext(p); ext != ".md" && ext != ".js" {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(pluginDir, p)
		files[filepath.ToSlash(rel)] = string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func rolesProblems(files map[string]string) []string {
	var bad []string
	law, ok := files[rolesFile]
	if !ok {
		return []string{rolesFile + " is missing"}
	}
	seen := map[string]int{}
	for _, m := range routeRow.FindAllStringSubmatch(law, -1) {
		seen[m[1]]++
	}
	for _, r := range routeNames {
		if seen[r] != 1 {
			bad = append(bad, rolesFile+": route "+r+" must appear in exactly one table row")
		}
	}
	for rel, body := range files {
		if rel != rolesFile && routeRow.MatchString(body) {
			bad = append(bad, rel+" restates a route row - point at "+rolesFile+" instead")
		}
	}
	if !strings.Contains(files["rules/lets-rules.md"], rolesFile) {
		bad = append(bad, "rules/lets-rules.md must name "+rolesFile+" in its who-does-what line")
	}
	for _, l := range rolesLoaders {
		if !strings.Contains(region(files[l.file], l.from, l.to), rolesLoad) {
			bad = append(bad, l.file+" "+strings.TrimSpace(l.from)+" must load or deliver "+rolesLoad)
		}
	}
	if n := strings.Count(region(files["skills/member-run/SKILL.md"], "\n## Step 2: Spawn", "\n## "), memberRoutes); n != 2 {
		bad = append(bad, "skills/member-run/SKILL.md Step 2 must name "+memberRoutes+" twice (the copy and the Agent prompt)")
	}
	if !claimMode.MatchString(files["agents/skeptic.md"]) {
		bad = append(bad, "agents/skeptic.md needs a ### CLAIM mode inside ## Modes, before ## Report")
	}
	return bad
}

func TestRolesLint(t *testing.T) {
	pluginDir := filepath.Join("..", "..", "..", "plugins", "lets")
	files := pluginFiles(t, pluginDir)
	for _, p := range rolesProblems(files) {
		t.Error(p)
	}

	// mutate replaces `old` inside the region of `from` (the whole file when from is "").
	mutate := func(rel, from, old, new string) map[string]string {
		m := make(map[string]string, len(files))
		for k, v := range files {
			m[k] = v
		}
		body := m[rel]
		start := 0
		if from != "" {
			if start = strings.Index(body, from); start < 0 {
				t.Fatalf("mutant region %q not in %s", from, rel)
			}
		}
		i := strings.Index(body[start:], old)
		if i < 0 {
			t.Fatalf("mutant anchor %q not in %s after %q", old, rel, from)
		}
		m[rel] = body[:start+i] + new + body[start+i+len(old):]
		return m
	}
	x := "${CLAUDE_PLUGIN_ROOT}/protocol/x.md"
	for name, m := range map[string]map[string]string{
		"a route row restated in the team template": mutate("templates/team.md", "", "## 5. Message format", "| CLAIM | x | y | z |\n\n## 5. Message format"),
		"a route row dropped from the law":          mutate(rolesFile, "", "| INDEPENDENT |", "| SOMETHING |"),
		"core pointer gone":                         mutate("rules/lets-rules.md", "", rolesFile, "protocol/x.md"),
		"start Step 8 no longer loads the routes":   mutate("commands/start.md", "\n## Step 8: Task Size Assessment", rolesLoad, x),
		"start Step M2 no longer loads the routes":  mutate("commands/start.md", "\n### Step M2: Set the stance", rolesLoad, x),
		"member-run no longer delivers the routes":  mutate("skills/member-run/SKILL.md", "\n## Step 2: Spawn", rolesLoad, x),
		"skeptic CLAIM mode gone":                   mutate("agents/skeptic.md", "", "### CLAIM (", "### CLAIMS-GONE ("),
		"member prompt no longer names the routes":  mutate("skills/member-run/SKILL.md", "\n## Step 2: Spawn", "then read "+memberRoutes+" - ", ""),
	} {
		if len(rolesProblems(m)) == 0 {
			t.Errorf("mutant %q was not caught", name)
		}
	}
}

// TestRolesDelivery runs the two delivery snippets exactly as the plugin carries them.
func TestRolesDelivery(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not on PATH")
	}
	pluginDir, _ := filepath.Abs(filepath.Join("..", "..", "..", "plugins", "lets"))
	lawBytes, err := os.ReadFile(filepath.Join(pluginDir, rolesFile))
	if err != nil {
		t.Fatal(err)
	}
	law := string(lawBytes)
	snippet := func(rel string) string {
		b, err := os.ReadFile(filepath.Join(pluginDir, rel))
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range bashFence.FindAllStringSubmatch(string(b), -1) {
			if strings.Contains(m[1], "ROLES_FAILED") {
				return m[1]
			}
		}
		t.Fatalf("%s: no bash block containing ROLES_FAILED", rel)
		return ""
	}
	// run returns the status token (stdout) apart from any diagnostics (stderr).
	run := func(script, root string) (string, string) {
		var out, errb bytes.Buffer
		c := exec.Command(bash, "-c", script)
		c.Env = append(os.Environ(), "CLAUDE_PLUGIN_ROOT="+root)
		c.Stdout, c.Stderr = &out, &errb
		_ = c.Run()
		return strings.TrimSpace(out.String()), errb.String()
	}
	missing := t.TempDir() // a plugin root without protocol/roles.md
	emptyLaw := t.TempDir()
	if err := os.MkdirAll(filepath.Join(emptyLaw, "protocol"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(emptyLaw, rolesFile), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	failRoots := map[string]string{"missing law": missing, "empty law": emptyLaw}

	// /lets:handoff no longer delivers the routes: no ROLES_FAILED snippet, and the file names
	// protocol/roles.md only through the two section pointers (Items handed over, Team flow).
	handoffNoRoles := func(body string) bool {
		pointers := strings.NewReplacer("`protocol/roles.md` `## Items handed over`", "", "`protocol/roles.md` `## Team flow`", "")
		return !strings.Contains(body, "ROLES_FAILED") && !strings.Contains(pointers.Replace(body), rolesFile)
	}
	hb, err := os.ReadFile(filepath.Join(pluginDir, "commands", "handoff.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !handoffNoRoles(string(hb)) {
		t.Error("commands/handoff.md delivers protocol/roles.md again - an external agent cannot use it")
	}
	for name, mut := range map[string]string{
		"a ROLES_FAILED snippet returns": string(hb) + "\necho ROLES_FAILED\n",
		"a paste in other words returns": string(hb) + "\nAppend the text of protocol/roles.md to the brief.\n",
	} {
		if handoffNoRoles(mut) {
			t.Errorf("mutant %q was not caught", name)
		}
	}

	// member-run: the routes are copied to a file of their own; the brief is never touched.
	const memberRel = "skills/member-run/SKILL.md"
	member := strings.ReplaceAll(snippet(memberRel), "{scope}", "frog")
	inDir := func(dir string) string { return "cd '" + dir + "' && " + member }
	newRepo := func() string {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, ".lets", "cache"), 0o700); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	dir := newRepo()
	if tok, diag := run(inDir(dir), pluginDir); tok != "ROLES_OK" {
		t.Fatalf("%s: %q (stderr %q)", memberRel, tok, diag)
	}
	if b, err := os.ReadFile(filepath.Join(dir, ".lets", "cache", "routes-frog.md")); err != nil || string(b) != law {
		t.Errorf("%s: routes-frog.md = %q (err %v), want the law", memberRel, b, err)
	}
	for name, root := range failRoots {
		if tok, diag := run(inDir(newRepo()), root); tok != "ROLES_FAILED" {
			t.Errorf("%s %s: %q (stderr %q), want ROLES_FAILED", memberRel, name, tok, diag)
		}
	}
}
