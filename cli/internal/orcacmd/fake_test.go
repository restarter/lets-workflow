//go:build unix

package orcacmd

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

// fakeOrca replaces the binary lookup and the exec seam for one test. handler gets
// the argv and returns stdout, stderr and whether the call fails.
type fakeCall struct{ args []string }

func useFakeOrca(t *testing.T, handler func(args []string) (string, string, bool)) *[]fakeCall {
	t.Helper()
	calls := &[]fakeCall{}
	oldLook, oldRun := lookOrca, runOrca
	lookOrca = func() (string, bool) { return "/fake/orca", true }
	runOrca = func(_ context.Context, _ string, args ...string) ([]byte, []byte, error) {
		*calls = append(*calls, fakeCall{args: args})
		out, errOut, fail := handler(args)
		if fail {
			return []byte(out), []byte(errOut), errors.New("exit status 1")
		}
		return []byte(out), []byte(errOut), nil
	}
	t.Cleanup(func() { lookOrca, runOrca = oldLook, oldRun })
	return calls
}

func joined(args []string) string { return strings.Join(args, " ") }

const statusRunning = `{"ok":true,"result":{"app":{"running":true},"runtime":{"appVersion":"1.4.203"}}}`

// orcaRowJSON is one `worktree ps --json` row; repoID "" omits repoId and
// isMainWorktree (an older Orca).
func orcaRowJSON(repoID, path, branch, name string, isMain bool) string {
	b, _ := json.Marshal(map[string]any{"worktreeId": repoID + "::" + path, "path": path, "branch": "refs/heads/" + branch, "displayName": name})
	if repoID == "" {
		return string(b)
	}
	b, _ = json.Marshal(map[string]any{"worktreeId": repoID + "::" + path, "path": path, "branch": "refs/heads/" + branch, "displayName": name, "repoId": repoID, "isMainWorktree": isMain})
	return string(b)
}

// mainOrcaRow is the ps row of repo's own main checkout under Orca repository id repoID.
func mainOrcaRow(repoID, repo string) string {
	return orcaRowJSON(repoID, repo, "main", filepath.Base(repo), true)
}

// setupsOrca is a fake Orca whose app runs and whose `project setups --json`
// answers stdout / stderr / fail. Any other verb fails.
func setupsOrca(t *testing.T, stdout, stderr string, fail bool) *[]fakeCall {
	t.Helper()
	return useFakeOrca(t, func(args []string) (string, string, bool) {
		switch joined(args) {
		case "status --json":
			return statusRunning, "", false
		case "project setups --json":
			return stdout, stderr, fail
		}
		return "", "unexpected verb", true
	})
}

// setupsJSON is a `project setups --json` envelope holding rows.
func setupsJSON(rows ...ProjectSetup) string {
	b, _ := json.Marshal(map[string]any{"ok": true, "result": map[string]any{"setups": rows}})
	return string(b)
}
