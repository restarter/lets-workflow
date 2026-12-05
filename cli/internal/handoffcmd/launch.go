//go:build unix

package handoffcmd

import (
	"errors"
	"os"
	"strconv"
	"strings"

	"github.com/restarter/lets-workflow/cli/internal/agentrun"
	"github.com/restarter/lets-workflow/cli/internal/gitutil"
	"github.com/restarter/lets-workflow/cli/internal/letsconfig"
)

// launchHome is the home directory the user-level LETS_LAUNCH_MODE is read from (a seam).
var launchHome = func() string { h, _ := os.UserHomeDir(); return h }

// LaunchInfo is the mode a Codex session LETS starts runs in: the mode, where it
// came from (flag | project | user | unset - letsconfig.LaunchModeSetting) and
// the command it renders to.
type LaunchInfo struct {
	Mode    string `json:"mode"`
	Source  string `json:"source"`
	Command string `json:"command"`
}

// resolveLaunch picks the launch mode: a --launch-mode flag beats LETS_LAUNCH_MODE
// (project .lets/.env, then ~/.lets/.env); neither -> default. An invalid flag is a
// usage error; an invalid key value is default plus a warning, never a guess - all-in
// only by name. base is the Codex command the flags follow ("codex" or "codex exec").
func resolveLaunch(root, flag, base string) (*LaunchInfo, string, error) {
	mode, source, warn := flag, "flag", ""
	if flag == "" {
		// The main checkout's .lets/.env, as lets worktree info reads it - a worktree
		// without the .lets symlink must not resolve differently from /lets:handoff.
		_, main := gitutil.DetectInsideWorktreeAt(root)
		if main == "" {
			main = root
		}
		v, src := letsconfig.LaunchModeSetting(main, launchHome())
		mode, source = v, src
		if v != "" && !letsconfig.ValidLaunchMode(v) {
			warn = "LETS_LAUNCH_MODE " + strconv.Quote(v) + " (" + src + ") is not one of default | auto | all-in; launching in default"
			mode = ""
		}
	} else if !letsconfig.ValidLaunchMode(flag) {
		return nil, "", &Error{Code: ExitUsage, Kind: "usage", Message: "--launch-mode " + strconv.Quote(flag) + " is not one of default | auto | all-in"}
	}
	if mode == "" {
		mode = "default"
	}
	args, err := agentrun.CodexModeArgs(mode)
	if err != nil {
		return nil, "", &Error{Code: ExitUsage, Kind: "usage", Message: err.Error()}
	}
	return &LaunchInfo{Mode: mode, Source: source, Command: base + " " + strings.Join(args, " ")}, warn, nil
}

// launchFailed puts resolveLaunch's error on the envelope, as usage() does.
func launchFailed(env *Envelope, err error) error {
	var e *Error
	if errors.As(err, &e) {
		env.Error = &ErrorInfo{Kind: e.Kind, Message: e.Message}
		return e
	}
	return usage(env, err.Error())
}
