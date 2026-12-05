// Subagenten laufender Sitzungen: die Vertragsform von
// `heddle subagents [ID] --json`.
package tui

// Statuswerte eines Subagenten.
const (
	SubagentStatusRunning = "running"
	SubagentStatusDone    = "done"
	SubagentStatusFailed  = "failed"
	SubagentStatusUnknown = "unknown"
)

// SubagentEntry ist eine laufende Sitzung mit ihren Subagenten.
type SubagentEntry struct {
	Ticket    *string         `json:"ticket"`
	Team      string          `json:"team"`
	Agent     string          `json:"agent"`
	Session   string          `json:"session"`
	Program   string          `json:"program"`
	Subagents []*SubagentNode `json:"subagents"`
}

// SubagentNode ist ein Subagent samt seinen Kindern.
type SubagentNode struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Status    string          `json:"status"`
	StartedAt int64           `json:"started_at"`
	UpdatedAt int64           `json:"updated_at"`
	EndedAt   *int64          `json:"ended_at"`
	Summary   *string         `json:"summary"`
	Children  []*SubagentNode `json:"children"`
}
