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
	heredocOpen = regexp.MustCompile(`<<-?([A-Za-z_][A-Za-z0-9_]*)\s*$`) // unquoted delimiter only
	proseHolder = regexp.MustCompile(`(^|[^$])\{[^{}\n$]* [^{}\n]*\}`)   // {a placeholder with a space}, not ${X:-a b}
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
	// the execute.md Step 6 shape must stay legal: ${VAR:-a default} is a shell expansion, not prose
	if p := unquotedProseHeredocs("legal", "cat <<EOF\nFrom: ${TFROM:-execute start}\nEOF\n"); len(p) != 0 {
		t.Errorf("a ${X:-a b} default was flagged as prose: %v", p)
	}
}
