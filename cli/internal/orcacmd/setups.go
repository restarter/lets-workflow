//go:build unix

package orcacmd

import (
	"context"
	"encoding/json"
)

// ProjectSetup is one row of `orca project setups --json` (observed with Orca
// 1.4.282 on 2026-12-07; every field optional).
type ProjectSetup struct {
	ID               string `json:"id"`
	RepoID           string `json:"repoId"`
	HostID           string `json:"hostId"`
	Path             string `json:"path"`
	WorktreeBasePath string `json:"worktreeBasePath"`
}

// ProjectSetups runs `orca project setups --json`. An Orca without the verb is
// ReasonVerbMissing (Verb "project setups"); unparseable output - `{}` and a
// result without setups included - is ReasonOutputUnrecognized: never a panic,
// never a guess. Boundary handling mirrors ListAgents.
func (c *Client) ProjectSetups(ctx context.Context) ([]ProjectSetup, *Failure) {
	const verb = "project setups"
	out, f := c.Run(ctx, verb, "project", "setups", "--json")
	if f != nil {
		// the message may be on stderr (in f.Detail) or on stdout, whatever the exit code
		if unknownCommandRe.MatchString(f.Detail) || unknownCommandRe.Match(out) {
			return nil, &Failure{Reason: ReasonVerbMissing, Verb: verb, Detail: detail(f.Detail + " " + string(out))}
		}
		return nil, f
	}
	var env struct {
		Result *struct {
			Setups *[]ProjectSetup `json:"setups"`
		} `json:"result"`
	}
	if json.Unmarshal(out, &env) != nil || env.Result == nil || env.Result.Setups == nil {
		// an older Orca may print its usage text with exit 0
		if unknownCommandRe.Match(out) {
			return nil, &Failure{Reason: ReasonVerbMissing, Verb: verb, Detail: detail(string(out))}
		}
		return nil, &Failure{Reason: ReasonOutputUnrecognized, Verb: verb, Detail: detail(string(out))}
	}
	return *env.Result.Setups, nil
}
