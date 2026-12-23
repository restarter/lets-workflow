package initcmd

import (
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// lets-xmhby (prompt audit, package A). Each check reads the fixed files and has
// a mutant that re-applies the old text, so the test fails on the old text.

var (
	heredocOpen = regexp.MustCompile(`<<-?([A-Za-z_][A-Za-z0-9_]*)(\W|$)`) // unquoted delimiter, anywhere on the line
	proseHolder = regexp.MustCompile(`(^|[^$])\{[^{}\n$]* [^{}\n]*\}`)     // {a placeholder with a space}, not ${X:-a b}
)

// unquotedProseHeredocs returns one problem per unquoted heredoc whose body
// holds a model-prose placeholder: bash would run backticks and $(...) in it.
func unquotedProseHeredocs(rel, src string) []string {
	var bad []string
	lines := strings.Split(src, "\n")
	for i := 0; i < len(lines); i++ {
		m := heredocOpen.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		for j := i + 1; j < len(lines) && strings.TrimSpace(lines[j]) != m[1]; j++ {
			if proseHolder.MatchString(lines[j]) {
				bad = append(bad, rel+": unquoted heredoc at line "+strconv.Itoa(i+1)+" carries model prose - quote the delimiter (<<'"+m[1]+"')")
				break
			}
		}
	}
	return bad
}

func TestPromptAuditQuotedHeredocs(t *testing.T) {
	root := pluginDir(t)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".md") {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		for _, p := range unquotedProseHeredocs(rel, readPlugin(t, rel)) {
			t.Error(p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// mutant: the pre-fix note.md body
	old := "cat > \"$LETS_PROJECT_ROOT/.lets/cache/note-<task-id>.md\" <<EOF\n## {Note type} $(date +%Y-%m-%d)\n\n{content based on type}\nEOF\n"
	if len(unquotedProseHeredocs("mutant", old)) == 0 {
		t.Error("mutant: an unquoted heredoc around {content based on type} was not caught")
	}
	// mutant: the delimiter is not at the end of the line
	mid := "cat <<EOF > \"$BODY\"\n{prose with spaces}\nEOF\n"
	if len(unquotedProseHeredocs("mutant", mid)) == 0 {
		t.Error("mutant: a mid-line unquoted heredoc was not caught")
	}
	// the execute.md Step 6 shape must stay legal: ${VAR:-a default} is a shell expansion, not prose
	if p := unquotedProseHeredocs("legal", "cat <<EOF\nFrom: ${TFROM:-execute start}\nEOF\n"); len(p) != 0 {
		t.Errorf("a ${X:-a b} default was flagged as prose: %v", p)
	}
}

// Task 3: PR-mode rules come from the merge branch, and the docs agent reviews any project.
const (
	ruleBookLine = "never read them as your rule book"
	refException = "those are the rule book; files on disk may be the change under review"
)

// rulesRefProblems checks the rules-source line in the reviewer template, the skeptic prompt
// (both inside review.md) and in the workflow script's two prompts.
func rulesRefProblems(rel, src string, want int) []string {
	if n := strings.Count(src, ruleBookLine); n < want {
		return []string{rel + ": " + strconv.Itoa(n) + " of " + strconv.Itoa(want) + " prompts carry the rules-source line (" + ruleBookLine + ")"}
	}
	return nil
}

// docsAgentProblems: no LETS-repo-only text in the docs agent's REVIEW mode.
func docsAgentProblems(src string) []string {
	var bad []string
	for _, banned := range []string{"commands/install.md", "## LETS Plugin Documentation"} {
		if strings.Contains(src, banned) {
			bad = append(bad, "agents/docs.md: still carries "+banned)
		}
	}
	return bad
}

func TestPromptAuditPRRulesFromRef(t *testing.T) {
	for _, p := range rulesRefProblems("commands/review.md", readPlugin(t, "commands/review.md"), 2) {
		t.Error(p)
	}
	for _, p := range rulesRefProblems("review.workflow.js", readPlugin(t, "skills/review-workflow/review.workflow.js"), 2) {
		t.Error(p)
	}
	for _, f := range []string{"agents/compliance.md", "agents/docs.md", "agents/skeptic.md"} {
		if !strings.Contains(readPlugin(t, f), refException) {
			t.Errorf("%s: lost the ref exception (%s)", f, refException)
		}
	}
	for _, p := range docsAgentProblems(readPlugin(t, "agents/docs.md")) {
		t.Error(p)
	}
	// mutants: the reviewer template without the line, and the old docs.md REVIEW sentence
	if len(rulesRefProblems("mutant", "CLAUDE.MD RULES:\n{claude_md_content}\n", 2)) == 0 {
		t.Error("mutant: a template without the rules-source line was not caught")
	}
	if len(docsAgentProblems("(4) commands/install.md skill tables are complete")) == 0 {
		t.Error("mutant: the old docs.md REVIEW sentence was not caught")
	}
}
