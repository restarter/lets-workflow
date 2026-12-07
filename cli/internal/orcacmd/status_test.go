//go:build unix

package orcacmd

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// lets-52jph: every status path reports running=true, or running=false with a
// non-empty reason.
func TestStatus_FalseAlwaysHasReason(t *testing.T) {
	cases := []struct {
		name, stdout, stderr string
		fail                 bool
		want                 string
	}{
		{"running", `{"ok":true,"result":{"app":{"running":true},"runtime":{"appVersion":"1.4.241"}}}`, "", false, ""},
		{"app not running", `{"ok":true,"result":{"app":{"running":false}}}`, "", false, ReasonAppNotRunning},
		{"unrecognized", `{"ok":true,"result":{}}`, "", false, ReasonStatusUnrecognized},
		{"verb failed", "", "boom", true, ReasonError},
		{"ok:false envelope", `{"ok":false,"error":{"code":"x","message":"y"}}`, "", false, ReasonError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			useFakeOrca(t, func([]string) (string, string, bool) { return tc.stdout, tc.stderr, tc.fail })
			res, err := Status(context.Background(), t.TempDir())
			if err != nil || res.Status == nil {
				t.Fatalf("Status: %+v, %v", res, err)
			}
			if res.Status.Running != (tc.want == "") || res.Status.Reason != tc.want {
				t.Errorf("running=%v reason=%q, want reason %q", res.Status.Running, res.Status.Reason, tc.want)
			}
		})
	}
	t.Run("orca absent", func(t *testing.T) {
		old := lookOrca
		lookOrca = func() (string, bool) { return "", false }
		defer func() { lookOrca = old }()
		res, _ := Status(context.Background(), t.TempDir())
		if res.Status == nil || res.Status.Running || res.Status.Reason != ReasonNotFound {
			t.Errorf("absent: %+v", res.Status)
		}
		if w := warns(res); len(w) != 1 || w[0] != "could not check Orca worktreeBasePath for this repo: "+ReasonNotFound {
			t.Errorf("absent warns = %q", w)
		}
	})
}

// repoDir is a directory with a .git dir: gitutil.MainCheckoutOf resolves it.
func repoDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// warns is the messages of res's warn steps.
func warns(res *StatusResult) []string {
	var w []string
	for _, s := range res.Steps {
		if s.Status == StepWarn {
			w = append(w, s.Message)
		}
	}
	return w
}

func setupsCalls(calls *[]fakeCall) int {
	n := 0
	for _, c := range *calls {
		if joined(c.args) == "project setups --json" {
			n++
		}
	}
	return n
}

// lets-ao61v: status reports the Orca project setup of this repo and warns when
// its worktreeBasePath is empty. Report-only: no setup-update is ever called.
func TestStatus_SetupWorktreeBase(t *testing.T) {
	t.Run("empty base path - warn with the exact command", func(t *testing.T) {
		repo := repoDir(t)
		calls := setupsOrca(t, setupsJSON(
			ProjectSetup{ID: "other", HostID: "local", Path: "/elsewhere", WorktreeBasePath: ".worktrees"},
			ProjectSetup{ID: "s-1", RepoID: "r", HostID: "local", Path: repo, WorktreeBasePath: "  "},
		), "", false)
		sub := filepath.Join(repo, "sub")
		if err := os.Mkdir(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		res, err := Status(context.Background(), sub)
		if err != nil {
			t.Fatal(err)
		}
		if res.Status.Setup == nil || res.Status.Setup.ID != "s-1" || res.Status.Setup.Reason != "" {
			t.Errorf("setup = %+v", res.Status.Setup)
		}
		want := "Orca worktreeBasePath is empty for this repo - Orca then creates worktrees outside it; to keep them in .worktrees run: orca project setup-update --setup s-1 --worktree-base-path .worktrees"
		if w := warns(res); len(w) != 1 || w[0] != want {
			t.Errorf("warns = %q, want [%q]", w, want)
		}
		for _, c := range *calls {
			if strings.Contains(joined(c.args), "setup-update") {
				t.Errorf("status changed an Orca setting: %v", c.args)
			}
		}
		var buf bytes.Buffer
		RenderStatus(&buf, res)
		if !strings.Contains(buf.String(), "[warn] "+want) {
			t.Errorf("render:\n%s", buf.String())
		}
	})

	t.Run("empty base path and no setup id - incomplete check, no command", func(t *testing.T) {
		repo := repoDir(t)
		setupsOrca(t, setupsJSON(ProjectSetup{ID: " ", HostID: "local", Path: repo}), "", false)
		res, _ := Status(context.Background(), repo)
		if res.Status.Setup == nil || res.Status.Setup.Reason != ReasonOutputUnrecognized {
			t.Errorf("setup = %+v", res.Status.Setup)
		}
		if w := warns(res); len(w) != 1 || w[0] != "could not check Orca worktreeBasePath for this repo: "+ReasonOutputUnrecognized {
			t.Errorf("warns = %q", w)
		}
	})

	t.Run("base path set - no warn", func(t *testing.T) {
		repo := repoDir(t)
		setupsOrca(t, setupsJSON(ProjectSetup{ID: "s-1", Path: repo, WorktreeBasePath: ".worktrees"}), "", false)
		res, _ := Status(context.Background(), repo)
		if res.Status.Setup == nil || res.Status.Setup.WorktreeBasePath != ".worktrees" {
			t.Errorf("setup = %+v", res.Status.Setup)
		}
		if w := warns(res); len(w) != 0 {
			t.Errorf("warns = %q, want none", w)
		}
	})

	t.Run("another host's setup does not match", func(t *testing.T) {
		repo := repoDir(t)
		setupsOrca(t, setupsJSON(ProjectSetup{ID: "s-r", HostID: "remote-1", Path: repo}), "", false)
		res, _ := Status(context.Background(), repo)
		if res.Status.Setup == nil || res.Status.Setup.Reason != "no_setup_for_repo" {
			t.Errorf("setup = %+v", res.Status.Setup)
		}
	})

	t.Run("no matching setup - one warn", func(t *testing.T) {
		repo := repoDir(t)
		setupsOrca(t, setupsJSON(ProjectSetup{ID: "s-1", Path: "/elsewhere"}), "", false)
		res, _ := Status(context.Background(), repo)
		if res.Status.Setup == nil || res.Status.Setup.Reason != "no_setup_for_repo" {
			t.Errorf("setup = %+v", res.Status.Setup)
		}
		if w := warns(res); len(w) != 1 || w[0] != "could not check Orca worktreeBasePath for this repo: no_setup_for_repo" {
			t.Errorf("warns = %q", w)
		}
	})

	t.Run("two matching setups - the first, ambiguous", func(t *testing.T) {
		repo := repoDir(t)
		setupsOrca(t, setupsJSON(ProjectSetup{ID: "s-1", Path: repo}, ProjectSetup{ID: "s-2", Path: repo, HostID: "local"}), "", false)
		res, _ := Status(context.Background(), repo)
		if res.Status.Setup == nil || res.Status.Setup.ID != "s-1" || res.Status.Setup.Reason != "setup_ambiguous" {
			t.Errorf("setup = %+v", res.Status.Setup)
		}
		if w := warns(res); len(w) != 1 || w[0] != "could not check Orca worktreeBasePath for this repo: setup_ambiguous" {
			t.Errorf("warns = %q", w)
		}
	})

	for _, tc := range []struct {
		name, stdout, stderr string
		fail                 bool
		want                 string
	}{
		{"verb missing on a failed exit", "", "Error: Unknown command: project setups", true, ReasonVerbMissing},
		{"verb missing on stdout of an exit-0 run", "Unknown command \"project\"\nUsage: orca ...", "", false, ReasonVerbMissing},
		{"empty object", `{}`, "", false, ReasonOutputUnrecognized},
		{"result without setups", `{"result":{}}`, "", false, ReasonOutputUnrecognized},
		{"garbage", "not json at all", "", false, ReasonOutputUnrecognized},
		{"other failure", "", "boom", true, ReasonError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := repoDir(t)
			setupsOrca(t, tc.stdout, tc.stderr, tc.fail)
			res, err := Status(context.Background(), repo)
			if err != nil || !res.OK || !res.Status.Running {
				t.Fatalf("status failed: %+v %v", res.Status, err)
			}
			if res.Status.Setup == nil || res.Status.Setup.Reason != tc.want {
				t.Errorf("setup = %+v, want reason %q", res.Status.Setup, tc.want)
			}
			if w := warns(res); len(w) != 1 || w[0] != "could not check Orca worktreeBasePath for this repo: "+tc.want {
				t.Errorf("warns = %q", w)
			}
		})
	}

	t.Run("app not running - no setups call", func(t *testing.T) {
		repo := repoDir(t)
		calls := useFakeOrca(t, func([]string) (string, string, bool) {
			return `{"ok":true,"result":{"app":{"running":false}}}`, "", false
		})
		res, _ := Status(context.Background(), repo)
		if n := setupsCalls(calls); n != 0 {
			t.Errorf("setups calls = %d, want 0", n)
		}
		if res.Status.Setup != nil {
			t.Errorf("setup = %+v, want nil", res.Status.Setup)
		}
		if w := warns(res); len(w) != 1 || w[0] != "could not check Orca worktreeBasePath for this repo: "+ReasonAppNotRunning {
			t.Errorf("warns = %q", w)
		}
	})

	t.Run("not a repository - no setups call", func(t *testing.T) {
		calls := setupsOrca(t, setupsJSON(), "", false)
		res, _ := Status(context.Background(), t.TempDir())
		if n := setupsCalls(calls); n != 0 {
			t.Errorf("setups calls = %d, want 0", n)
		}
		if w := warns(res); len(w) != 1 || w[0] != "could not check Orca worktreeBasePath for this repo: no_main_checkout" {
			t.Errorf("warns = %q", w)
		}
	})
}
