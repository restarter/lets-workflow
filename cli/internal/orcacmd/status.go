//go:build unix

package orcacmd

import (
	"context"
	"strings"
	"time"

	"github.com/restarter/lets-workflow/cli/internal/fsutil"
	"github.com/restarter/lets-workflow/cli/internal/gitutil"
)

// setupsTimeout bounds the one `project setups` read a status makes.
const setupsTimeout = 3 * time.Second

// Status reports whether Orca is usable and, when the app runs and cwd is in a
// git checkout, the Orca project setup of that checkout's main repository
// (its worktreeBasePath). Never hard-fails: a check that cannot complete is one
// warn step.
func Status(ctx context.Context, cwd string) (*StatusResult, error) {
	res := &StatusResult{Envelope: Envelope{SchemaVersion: SchemaVersion, OK: true, Subcommand: "status", Steps: []Step{}}}
	c, f := NewClient()
	if f != nil {
		res.Status = &StatusInfo{Reason: f.Reason}
		setupWarn(res, f.Reason)
		return res, nil
	}
	info, f := c.Status(ctx)
	if f != nil {
		info.Reason = f.Reason
	}
	// lets-52jph: running=false always names its reason - a consumer (/lets:hub)
	// must never see a false negative with nothing to report.
	if !info.Running && info.Reason == "" {
		info.Reason = ReasonError
	}
	res.Status = &info
	if !info.Running {
		setupWarn(res, info.Reason)
		return res, nil
	}
	checkSetup(ctx, c, cwd, res)
	return res, nil
}

// checkSetup reads Orca's project setups and reports the one of cwd's main
// checkout on this host (hostId "local" or empty). Report-only: LETS never
// changes an Orca setting.
func checkSetup(ctx context.Context, c *Client, cwd string, res *StatusResult) {
	main, ok := gitutil.MainCheckoutOf(cwd)
	if !ok {
		setupWarn(res, "no_main_checkout")
		return
	}
	sctx, cancel := context.WithTimeout(ctx, setupsTimeout)
	defer cancel()
	setups, f := c.ProjectSetups(sctx)
	if f != nil {
		res.Status.Setup = &SetupInfo{Reason: f.Reason}
		setupWarn(res, f.Reason)
		return
	}
	var match []ProjectSetup
	for _, s := range setups {
		if (s.HostID == "local" || s.HostID == "") && s.Path != "" && fsutil.SameDir(s.Path, main) {
			match = append(match, s)
		}
	}
	switch len(match) {
	case 0:
		res.Status.Setup = &SetupInfo{Reason: "no_setup_for_repo"}
		setupWarn(res, "no_setup_for_repo")
		return
	case 1:
		res.Status.Setup = &SetupInfo{ID: match[0].ID, WorktreeBasePath: match[0].WorktreeBasePath}
	default:
		res.Status.Setup = &SetupInfo{ID: match[0].ID, WorktreeBasePath: match[0].WorktreeBasePath, Reason: "setup_ambiguous"}
		setupWarn(res, "setup_ambiguous")
		return
	}
	if strings.TrimSpace(match[0].WorktreeBasePath) == "" {
		if strings.TrimSpace(match[0].ID) == "" {
			// no id to name in the setup-update command: the row is unusable
			res.Status.Setup.Reason = ReasonOutputUnrecognized
			setupWarn(res, ReasonOutputUnrecognized)
			return
		}
		res.Steps = append(res.Steps, Step{Status: StepWarn, Message: "Orca worktreeBasePath is empty for this repo - Orca then creates worktrees outside it; to keep them in .worktrees run: orca project setup-update --setup " + match[0].ID + " --worktree-base-path .worktrees"})
	}
}

// setupWarn is the one warn step of a worktreeBasePath check that could not complete.
func setupWarn(res *StatusResult, reason string) {
	res.Steps = append(res.Steps, Step{Status: StepWarn, Message: "could not check Orca worktreeBasePath for this repo: " + reason})
}
