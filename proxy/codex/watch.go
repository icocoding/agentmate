package codex

const MaxWatches = 16

type WatchedChat struct {
	ThreadID  string `json:"thread_id"`
	ProjectID string `json:"project_id,omitempty"`
	Title     string `json:"title"`
	Status    string `json:"status"`
	TurnID    string `json:"turn_id,omitempty"`
	Approval  string `json:"approval_key,omitempty"`
	CanSend   bool   `json:"can_send"`
}

func (row *WatchedChat) SetNativeStatus(status ThreadStatus, turn TurnState) {
	row.TurnID = turn.ID
	switch {
	case RunStatus(status) == "approval":
		row.Status, row.Approval = "approval", turn.ID
	case status.Type == "active" || turn.Status == "inProgress":
		row.Status = "running"
	default:
		switch turn.Status {
		case "completed", "interrupted", "failed":
			row.Status = turn.Status
		default:
			row.Status = "idle"
		}
	}
}
