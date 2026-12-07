// Package teamfile owns the Go side of the standing-team file
// `.lets/teams/<name>.md`: rendering it from the plugin template
// (plugins/lets/templates/team.md) and finding the team that owns a worktree.
// The file is model-read; Go reads only the frontmatter keys `team`, `worktree`,
// `git_dir` (FindByWorktree, Worktree), `lead_name`, `agent_command` and
// `orca_agent` (LaunchCommands). Go reads the frontmatter, and `Migrate` removes only
// the known stale lines it lists from the body - nothing else below the frontmatter
// is read or written.
//
// `.lets/teams/` is shared by every worktree of the repo, so one broken file must
// not affect another worktree: FindByWorktree skips a malformed file that does not
// claim the caller's worktree and reports it as a warning. A note kept there (a
// frontmatter with neither `team:` nor `worktree:`) is not a team file and is
// skipped silently.
//
// Leaf package: standard library and the fsutil leaf only.
package teamfile

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

var (
	// ErrAmbiguousTeam: two team files claim the same worktree.
	ErrAmbiguousTeam = errors.New("ambiguous team")
	// ErrStaleTeam: the team file's git_dir is not this worktree's git dir - the
	// path was reused by another worktree after the team's own was removed.
	ErrStaleTeam = errors.New("stale team")
	// ErrMalformedTeam: a team file that claims this worktree is malformed (a
	// name that is invalid or differs from the filename, a bad value).
	ErrMalformedTeam = errors.New("malformed team file")
	// ErrPlaceholder: a `{{` is left in the rendered output (an unknown key, or a
	// value that itself carries `{{`).
	ErrPlaceholder = errors.New("unresolved placeholder")
	// ErrControlChar: a value carries a control character.
	ErrControlChar = errors.New("control character in value")
)

// Values maps a template placeholder key to its value.
type Values map[string]string

var (
	placeholderRe = regexp.MustCompile(`\{\{([A-Za-z0-9_]+)\}\}`)
	nameRe        = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)
	keyLineRe     = regexp.MustCompile(`^([A-Za-z0-9_]+):[ \t]*(.*?)[ \t]*$`)
)

// maxFrontmatterLines bounds how far FindByWorktree reads a file looking for the
// closing `---`; the team file's frontmatter is a dozen lines.
const maxFrontmatterLines = 64

// Callsigns are the names a standing team is created under, in the order
// FreeCallsign offers them. Each passes ValidName; TestCallsigns_AllValid pins it.
var Callsigns = []string{
	"snake", "frog", "otter", "falcon", "badger", "heron", "lynx", "marten",
	"raven", "gecko", "bison", "crane", "dingo", "egret", "ferret", "gazelle",
	"hare", "ibis", "jackal", "koala", "lemur", "moose", "newt", "ocelot",
	"panda", "quail", "robin", "salmon", "tapir", "urchin", "viper", "walrus",
	"yak", "zebra", "beaver", "cobra", "dolphin", "eagle", "fox", "gibbon",
}

// FreeCallsign returns the first callsign with no team file in teamsDir and no live
// lead (leadLive reports whether a live session carries that callsign's lead name -
// the caller owns the name rule). ok=false when every callsign is taken.
func FreeCallsign(teamsDir string, leadLive func(callsign string) bool) (string, bool) {
	for _, c := range Callsigns {
		if _, err := os.Lstat(filepath.Join(teamsDir, c+".md")); err == nil || !errors.Is(err, os.ErrNotExist) {
			continue
		}
		if leadLive != nil && leadLive(c) {
			continue
		}
		return c, true
	}
	return "", false
}

// ValidName reports whether s is a usable team name (the callsign): lowercase
// letters, digits and hyphens, 1-40 characters. The `run-` prefix is reserved for
// execute scopes (`run-{RUN}`).
func ValidName(s string) bool {
	return nameRe.MatchString(s) && !strings.HasPrefix(s, "run-")
}

// Render replaces every `{{key}}` in tmpl with the YAML double-quoted value of
// v[key]. A value with a control character is refused; a `{{` left in the output
// (an unknown key, or a value carrying `{{`) fails the render. Nothing partial is
// returned on error.
func Render(tmpl []byte, v Values) ([]byte, error) {
	for k, val := range v {
		if strings.ContainsFunc(val, unicode.IsControl) {
			return nil, fmt.Errorf("%w: %s", ErrControlChar, k)
		}
	}
	out := placeholderRe.ReplaceAllFunc(tmpl, func(m []byte) []byte {
		val, ok := v[string(m[2:len(m)-2])]
		if !ok {
			return m
		}
		return []byte(strconv.Quote(val))
	})
	if i := strings.Index(string(out), "{{"); i >= 0 {
		line := 1 + strings.Count(string(out[:i]), "\n")
		return nil, fmt.Errorf("%w at line %d", ErrPlaceholder, line)
	}
	return out, nil
}

// header is the part of a team file's frontmatter Go reads. agentCommand and
// orcaAgent (the lead's launch commands, read by LaunchCommands) keep their own
// error, launchErr: a bad launch key makes the launch commands unreadable without
// making the file malformed for FindByWorktree or LeadName.
type header struct {
	hasTeam, hasWorktree             bool // the key appears at all (an empty value included)
	team, worktree, gitDir, leadName string
	agentCommand, orcaAgent          string
	launchErr                        error
}

// LeadName is the lead_name the team file <teamsDir>/<team>.md records ("" when the
// key is absent). A file that cannot be read, or whose frontmatter is malformed (a
// duplicate key, a bad value, no closing ---), is an error.
func LeadName(teamsDir, team string) (string, error) {
	h, found, err := readHeader(filepath.Join(teamsDir, team+".md"))
	if err != nil {
		return "", err
	}
	if !found {
		return "", nil
	}
	return h.leadName, nil
}

// Worktree is the worktree path the team file <teamsDir>/<team>.md records, resolved
// ("" when the key is absent). It is returned only after the stale-identity check
// FindByWorktree makes: the worktree now at that path must have a git dir (its `.git`
// file's gitdir:, or a `.git` directory), and a recorded git_dir must equal it -
// otherwise the path belongs to a replacement worktree and the error is ErrStaleTeam
// (lets-t5nom). A file that cannot be read, a malformed frontmatter, or a missing
// `.git` is an error.
func Worktree(teamsDir, team string) (string, error) {
	path := filepath.Join(teamsDir, team+".md")
	h, found, err := readHeader(path)
	if err != nil {
		return "", err
	}
	if !found || h.worktree == "" {
		return "", nil
	}
	wt := resolve(h.worktree, "")
	gd, err := worktreeGitDir(wt)
	if err != nil {
		return "", fmt.Errorf("%q records worktree %q: %w", path, h.worktree, err)
	}
	if h.gitDir != "" && resolve(h.gitDir, h.worktree) != gd {
		return "", fmt.Errorf("%w: %q records git_dir %q, the worktree at %q has %q", ErrStaleTeam, path, h.gitDir, wt, gd)
	}
	return wt, nil
}

// worktreeGitDir is the resolved git dir of the worktree at wt: the gitdir: of its
// `.git` file (relative to wt), or the `.git` directory itself.
func worktreeGitDir(wt string) (string, error) {
	dotgit := filepath.Join(wt, ".git")
	fi, err := os.Stat(dotgit)
	if err != nil {
		return "", err
	}
	if fi.IsDir() {
		return resolve(dotgit, ""), nil
	}
	b, err := os.ReadFile(dotgit)
	if err != nil {
		return "", err
	}
	line, _, _ := strings.Cut(string(b), "\n")
	gd, ok := strings.CutPrefix(strings.TrimSpace(line), "gitdir:")
	if !ok || strings.TrimSpace(gd) == "" {
		return "", fmt.Errorf("%s has no gitdir: line", dotgit)
	}
	return resolve(strings.TrimSpace(gd), wt), nil
}

// LaunchCommands are the agent_command and orca_agent the team file
// <teamsDir>/<team>.md records ("" for an absent key) - how its lead is launched.
// A file that cannot be read, a malformed frontmatter, or a launch key that is
// repeated or does not parse (the same rules as lead_name) is an error: the launch
// command would be ambiguous.
func LaunchCommands(teamsDir, team string) (agent, orca string, err error) {
	h, found, err := readHeader(filepath.Join(teamsDir, team+".md"))
	if err == nil {
		err = h.launchErr
	}
	if err != nil {
		return "", "", err
	}
	if !found {
		return "", "", nil
	}
	return h.agentCommand, h.orcaAgent, nil
}

// FindByWorktree returns the team whose file in teamsDir claims the worktree at
// toplevel. gitDir is that worktree's git dir (`git rev-parse --absolute-git-dir`;
// a relative one is taken from toplevel). Both paths are compared after symlink
// resolution. Only the frontmatter is read.
//
//   - A file with no frontmatter, or a well-formed frontmatter with neither `team:`
//     nor `worktree:` (a note), is not a team file and is skipped silently.
//   - A malformed file that does not claim toplevel is skipped and named in
//     warnings - it cannot affect this worktree.
//   - Two files claiming toplevel -> ErrAmbiguousTeam; the claiming file is
//     malformed or its name differs from the filename -> ErrMalformedTeam; its
//     git_dir is set and differs from gitDir -> ErrStaleTeam. Every error names
//     the file(s).
//
// A missing teamsDir is no team (ok=false, nil error).
func FindByWorktree(teamsDir, toplevel, gitDir string) (name string, ok bool, warnings []string, err error) {
	entries, err := os.ReadDir(teamsDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", false, nil, nil
		}
		return "", false, nil, err
	}
	top := resolve(toplevel, "")
	type claim struct {
		path, stem string
		h          header
		bad        error
	}
	var claims []claim
	for _, e := range entries {
		fname := e.Name()
		stem, isMD := strings.CutSuffix(fname, ".md")
		if !isMD || strings.HasPrefix(fname, ".") || !e.Type().IsRegular() {
			continue
		}
		path := filepath.Join(teamsDir, fname)
		h, found, perr := readHeader(path)
		if !found && perr == nil {
			continue
		}
		if perr == nil && !h.hasTeam && !h.hasWorktree {
			continue // a note kept in .lets/teams/, not a team file
		}
		if h.worktree == "" || resolve(h.worktree, "") != top {
			if perr != nil || !ValidName(stem) || h.team != stem || h.worktree == "" {
				warnings = append(warnings, fmt.Sprintf("skipped malformed team file %q", path))
			}
			continue
		}
		c := claim{path: path, stem: stem, h: h, bad: perr}
		if c.bad == nil && (!ValidName(stem) || h.team != stem) {
			c.bad = fmt.Errorf("team %q does not match the filename", h.team)
		}
		claims = append(claims, c)
	}
	switch len(claims) {
	case 0:
		return "", false, warnings, nil
	case 1:
	default:
		paths := make([]string, len(claims))
		for i, c := range claims {
			paths[i] = strconv.Quote(c.path)
		}
		return "", false, warnings, fmt.Errorf("%w: %s all claim %q", ErrAmbiguousTeam, strings.Join(paths, ", "), toplevel)
	}
	c := claims[0]
	if c.bad != nil {
		return "", false, warnings, fmt.Errorf("%w: %q: %v", ErrMalformedTeam, c.path, c.bad)
	}
	if c.h.gitDir != "" && resolve(c.h.gitDir, c.h.worktree) != resolve(gitDir, toplevel) {
		return "", false, warnings, fmt.Errorf("%w: %q records git_dir %q, the worktree's is %q", ErrStaleTeam, c.path, c.h.gitDir, gitDir)
	}
	return c.h.team, true, warnings, nil
}

// readHeader reads the frontmatter keys Go uses. found=false with a nil error
// means the file has no frontmatter (not a team file). A frontmatter that does not
// close, repeats a key Go reads, or carries a value that does not parse is an
// error; the keys read so far are still returned so the caller can tell whether
// the file claims its worktree.
func readHeader(path string) (h header, found bool, err error) {
	f, err := os.Open(path)
	if err != nil {
		return h, true, err
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	if !sc.Scan() || strings.TrimSpace(sc.Text()) != "---" {
		return h, false, sc.Err()
	}
	seen := map[string]bool{}
	for n := 0; n < maxFrontmatterLines && sc.Scan(); n++ {
		line := sc.Text()
		if strings.TrimSpace(line) == "---" {
			return h, true, err
		}
		m := keyLineRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		var dst *string
		errp := &err
		switch m[1] {
		case "team":
			dst, h.hasTeam = &h.team, true
		case "worktree":
			dst, h.hasWorktree = &h.worktree, true
		case "git_dir":
			dst = &h.gitDir
		case "lead_name":
			dst = &h.leadName
		case "agent_command":
			dst, errp = &h.agentCommand, &h.launchErr
		case "orca_agent":
			dst, errp = &h.orcaAgent, &h.launchErr
		default:
			continue
		}
		if seen[m[1]] {
			*errp = errors.Join(*errp, fmt.Errorf("duplicate key %s", m[1]))
			continue
		}
		seen[m[1]] = true
		val, verr := scalar(m[2])
		if verr != nil {
			*errp = errors.Join(*errp, fmt.Errorf("key %s: %w", m[1], verr))
			continue
		}
		*dst = val
	}
	if serr := sc.Err(); serr != nil {
		return h, true, serr
	}
	return h, true, errors.Join(err, errors.New("frontmatter does not close"))
}

// scalar parses a one-line YAML scalar: double-quoted (as Render writes it),
// single-quoted, or plain (a hand-made file).
func scalar(raw string) (string, error) {
	var val string
	switch {
	case strings.HasPrefix(raw, `"`):
		v, err := strconv.Unquote(raw)
		if err != nil {
			return "", errors.New("bad double-quoted value")
		}
		val = v
	case strings.HasPrefix(raw, `'`):
		if len(raw) < 2 || !strings.HasSuffix(raw, `'`) {
			return "", errors.New("bad single-quoted value")
		}
		val = strings.ReplaceAll(raw[1:len(raw)-1], `''`, `'`)
	default:
		if i := strings.Index(raw, " #"); i >= 0 {
			raw = strings.TrimSpace(raw[:i])
		}
		val = raw
	}
	if strings.ContainsFunc(val, unicode.IsControl) {
		return "", ErrControlChar
	}
	return val, nil
}

// resolve makes p absolute (a relative p is taken from base, else from the
// process cwd), then resolves symlinks. A path that does not exist stays cleaned.
func resolve(p, base string) string {
	if p == "" {
		return ""
	}
	if !filepath.IsAbs(p) && base != "" {
		p = filepath.Join(base, p)
	}
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	if real, err := filepath.EvalSymlinks(p); err == nil {
		return real
	}
	return filepath.Clean(p)
}
