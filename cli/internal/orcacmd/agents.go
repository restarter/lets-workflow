//go:build unix

package orcacmd

import (
	"context"
	"encoding/json"
	"regexp"
)

// AgentRow is one row of `orca agent list --json` (observed on 1.4.282; the CLI
// documents no schema, so every field is optional).
type AgentRow struct {
	OrcaSessionID string `json:"orcaSessionId"` // Orca's own id - NOT the Claude session id
	Kind          string `json:"kind"`          // chat | terminal
	Agent         string `json:"agent"`         // claude | codex | ...
	State         string `json:"state"`         // working | blocked | waiting | done
	Title         string `json:"title"`         // a Claude agent's session name
	HostID        string `json:"hostId"`
}

// AgentsInfo is this host's agent list and what it left out: OmittedHostIDs are the
// paired environments it did not list (hostScope.omittedHostIds).
type AgentsInfo struct {
	Agents         []AgentRow
	OmittedHostIDs []string
	Truncated      bool
}

// unknownCommandRe recognizes an Orca that has no `agent list` verb.
var unknownCommandRe = regexp.MustCompile(`(?i)unknown command`)

// ListAgents runs `orca agent list --json` on this host within ctx. An Orca without
// the verb is ReasonVerbMissing (Verb "agent list"), never an error to stop on.
func ListAgents(ctx context.Context) (*AgentsInfo, *Failure) {
	const verb = "agent list"
	c, f := NewClient()
	if f != nil {
		return nil, f
	}
	out, f := c.Run(ctx, verb, "agent", "list", "--json")
	if f != nil {
		// the message may be on stderr (in f.Detail) or on stdout, whatever the exit code
		if unknownCommandRe.MatchString(f.Detail) || unknownCommandRe.Match(out) {
			return nil, &Failure{Reason: ReasonVerbMissing, Verb: verb, Detail: detail(f.Detail + " " + string(out))}
		}
		return nil, f
	}
	var env struct {
		Result *struct {
			Agents    []AgentRow `json:"agents"`
			Truncated bool       `json:"truncated"`
			HostScope *struct {
				OmittedHostIDs []string `json:"omittedHostIds"`
			} `json:"hostScope"`
		} `json:"result"`
	}
	if json.Unmarshal(out, &env) != nil || env.Result == nil {
		// an older Orca may print its usage text with exit 0
		if unknownCommandRe.Match(out) {
			return nil, &Failure{Reason: ReasonVerbMissing, Verb: verb, Detail: detail(string(out))}
		}
		return nil, &Failure{Reason: ReasonOutputUnrecognized, Verb: verb, Detail: detail(string(out))}
	}
	info := &AgentsInfo{Agents: env.Result.Agents, Truncated: env.Result.Truncated}
	if info.Agents == nil {
		info.Agents = []AgentRow{}
	}
	if hs := env.Result.HostScope; hs != nil {
		for _, id := range hs.OmittedHostIDs {
			info.OmittedHostIDs = append(info.OmittedHostIDs, Truncate(detail(id), 80))
		}
	}
	return info, nil
}
