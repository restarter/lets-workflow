//go:build unix

package peerscmd

import (
	"github.com/restarter/lets-workflow/cli/internal/orcacmd"
	"github.com/restarter/lets-workflow/cli/internal/peertail"
)

// ErrorInfo is the typed error of a failed envelope.
type ErrorInfo struct {
	Kind        string `json:"kind"`
	Message     string `json:"message"`
	Remediation string `json:"remediation,omitempty"`
}

// deprecatedText is the one line every v0.10.0 compatibility envelope carries.
const deprecatedText = "removed next release - peer messages go through SendMessage (/lets:orc); run /lets:update to load the matching plugin"

// Envelope is the core of every `lets peers` result. A degraded source keeps ok=true
// and names itself in degraded[]. Deprecated is set on a verb (or flag) that still
// works for this release only.
type Envelope struct {
	SchemaVersion int        `json:"schema_version"`
	OK            bool       `json:"ok"`
	Subcommand    string     `json:"subcommand"`
	Deprecated    string     `json:"deprecated,omitempty"`
	Error         *ErrorInfo `json:"error,omitempty"`
	Degraded      []Degraded `json:"degraded"`
}

func newEnvelope(sub string) Envelope {
	return Envelope{SchemaVersion: SchemaVersion, Subcommand: sub, Degraded: []Degraded{}}
}

// WhoResult lists the repo's peers.
type WhoResult struct {
	Envelope
	Peers             []Peer             `json:"peers"`
	Self              *Peer              `json:"self,omitempty"`
	LastOrchestrators []LastOrchestrator `json:"last_orchestrators,omitempty"`
	// NotRunning: this repo's recorded orchestrators with no live process - never a row.
	NotRunning []NotRunning `json:"not_running,omitempty"`
	// Orca: what Orca's agent list added (LETS_LAUNCHER=orca only) - never degraded[].
	Orca  *OrcaView          `json:"orca,omitempty"`
	Repos []orcacmd.RepoInfo `json:"repos,omitempty"`
	// RepoSlug is <repo> of every role name (peername.RepoSlug of the main checkout).
	RepoSlug string `json:"repo_slug"`
	Standing
}

// Standing is the process-bound standing answer for one inbound message, present
// only when --from-name / --from-addr were passed: StandingOK is then always in the
// envelope (false included), StandingReason names why it is false.
type Standing struct {
	StandingOK     *bool  `json:"standing_ok,omitempty"`
	StandingReason string `json:"standing_reason,omitempty"`
}

func standingOf(ok bool, reason string) Standing {
	return Standing{StandingOK: &ok, StandingReason: reason}
}

// TailResult is a session's recent output.
type TailResult struct {
	Envelope
	Session string          `json:"session,omitempty"`
	Turns   []peertail.Turn `json:"turns"`
	Omitted int             `json:"omitted,omitempty"` // earlier turns the limit left out
	Note    string          `json:"note,omitempty"`
	// TruncatedBytes counts SOURCE bytes lost to either cut: bytes removed inside a
	// turn that was kept, plus the full SOURCE size of a turn the call ceiling
	// dropped. So a whole-turn drop moves both Omitted and this counter - omitted: 0
	// does not imply a complete answer on its own.
	TruncatedBytes int `json:"truncated_bytes,omitempty"`
}

// FrameResult is a framed, addressed message slot (deprecated: v0.10.0 skills).
type FrameResult struct {
	Envelope
	Header      string `json:"header"`
	MsgID       string `json:"msgid"`
	SentAt      string `json:"sent_at"`
	HandoffPath string `json:"handoff_path"`
}

// TellResult is the deprecated `tell`: it never types anything - it hands the framed
// text back (route claude, reason claude_transport_model_send) for the v0.10.0
// skill's SendMessage.
type TellResult struct {
	Envelope
	Delivered bool   `json:"delivered"`
	Route     string `json:"route"` // claude | none
	Reason    string `json:"reason,omitempty"`
	Text      string `json:"text,omitempty"` // the framed text, header line included
}

// WaitResult is the deprecated `wait`: completion is never verified any more.
type WaitResult struct {
	Envelope
	Satisfied bool   `json:"satisfied"`
	Reason    string `json:"reason,omitempty"`
}

// RoleInfo is a `role set` answer: nothing is recorded (v0.10.0 compatibility).
type RoleInfo struct {
	Granted     bool   `json:"granted"`
	Role        string `json:"role,omitempty"` // the word the caller passed; it means nothing any more
	Reason      string `json:"reason,omitempty"`
	Remediation string `json:"remediation,omitempty"`
	Registered  bool   `json:"registered"`
}

// RoleResult is a `role set` / `role clear` (deprecated: records nothing).
type RoleResult struct {
	Envelope
	Role *RoleInfo `json:"role,omitempty"`
}

// SenderResult answers who sent an inbound message, by provenance only: the ONE
// live registry entry named from-name whose pid is the envelope socket's. No
// scope - the caller (the orc skill, by LETS_GATES) decides what the sender may
// do. sender_ok is false with a sender_reason in every other case, fail closed.
type SenderResult struct {
	Envelope
	SenderOK     bool   `json:"sender_ok"`
	SenderReason string `json:"sender_reason,omitempty"`
	Name         string `json:"name,omitempty"`
	Session6     string `json:"session6,omitempty"`
	Cwd          string `json:"cwd,omitempty"`
	InRepo       bool   `json:"in_repo"`
	Relation     string `json:"relation,omitempty"` // the sender's repo to this one (same | shared_lets | parent | nested | none), or unknown when the caller could not place itself (degraded[] names the repo reason); in_repo stays same / shared_lets
}

// OrchestratorResult is the resolver's answer. SelfRecord ("is this session an
// orchestrator") is always present - null when the caller has no record; Source /
// Target answer "whom do my messages go to".
type OrchestratorResult struct {
	Envelope
	SelfRecord  *SelfRecord  `json:"self_record"`
	Source      string       `json:"source"`
	Scope       string       `json:"scope"`
	Target      *Peer        `json:"target,omitempty"`
	Candidates  []Candidate  `json:"candidates"`
	Elsewhere   []Candidate  `json:"elsewhere"`   // live orchestrators outside the deciding tier, unrelated ones included - informational, never picked
	NotRunning  []NotRunning `json:"not_running"` // recorded here, no live process - never a candidate, never addressable
	Reason      string       `json:"reason,omitempty"`
	Remediation string       `json:"remediation,omitempty"` // the exact line to show the user; set with every Reason
	Refused     []Refused    `json:"refused,omitempty"`
	Orca        *OrcaView    `json:"orca,omitempty"` // read only for none / target_not_alive with LETS_LAUNCHER=orca - never degraded[]
	Standing
}
