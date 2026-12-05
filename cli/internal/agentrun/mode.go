//go:build unix

package agentrun

import "fmt"

// CodexModeArgs renders a LETS launch mode (LETS_LAUNCH_MODE: default | auto |
// all-in) as the Codex flags that start a session in it - the one Codex renderer,
// as worktreecmd.LaunchCommand is for Claude (lets-zqiid). "" is default. Probed on
// codex-cli 0.173: read-only can neither write a temp file nor run a test;
// workspace-write writes inside the checkout and /tmp but cannot commit (.git is
// protected) or write the Go build cache; only the bypass commits. An unknown mode
// is an error, never a guess: all-in is selected only by name.
func CodexModeArgs(mode string) ([]string, error) {
	switch mode {
	case "", "default":
		return []string{"--sandbox", "read-only"}, nil
	case "auto":
		return []string{"--sandbox", "workspace-write"}, nil
	case "all-in":
		return []string{"--dangerously-bypass-approvals-and-sandbox"}, nil
	}
	return nil, fmt.Errorf("launch mode %q is not one of default, auto, all-in", mode)
}
