package codex

import (
	"context"
	"errors"
	"time"
)

func MatchesDesktop(thread Thread, path string, since time.Time) bool {
	return thread.CWD == path && thread.CreatedAt >= since.Unix() &&
		thread.Originator == "Codex Desktop" && thread.Parent == "" && thread.AttachedTo == "" && !thread.Ephemeral
}

func DesktopThreads(ctx context.Context, call Call, path string, since time.Time) ([]Thread, error) {
	params := map[string]any{
		"cwd": []string{path}, "limit": 100, "sortKey": "created_at", "sortDirection": "desc",
		"sourceKinds": []string{"vscode"}, "modelProviders": []string{},
		"archived": false, "currentAccountOnly": true, "useStateDbOnly": true,
	}
	var threads []Thread
	seen := map[string]bool{}
	for {
		var page ThreadPage
		if err := call(ctx, "thread/list", params, &page); err != nil {
			return nil, err
		}
		for _, thread := range page.WithReadState() {
			if thread.CreatedAt < since.Unix() {
				return threads, nil
			}
			if thread.ID != "" && !seen[thread.ID] && MatchesDesktop(thread, path, since) {
				threads = append(threads, thread)
				seen[thread.ID] = true
			}
		}
		if page.Next == "" {
			return threads, nil
		}
		if page.Next == params["cursor"] {
			return nil, errors.New("invalid desktop thread cursor")
		}
		params["cursor"] = page.Next
	}
}
