package codex

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
)

type Content struct {
	Type string `json:"type"`
	Text string `json:"text"`
	Path string `json:"path"`
	URL  string `json:"url"`
}

// Newer App Servers serialize reasoning content as a list of plain strings.
// Message content still uses the structured object form.
func (c *Content) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 0 && trimmed[0] == '"' {
		var text string
		if err := json.Unmarshal(trimmed, &text); err != nil {
			return err
		}
		*c = Content{Type: "text", Text: text}
		return nil
	}
	type content Content
	return json.Unmarshal(trimmed, (*content)(c))
}

type Item struct {
	ImagePath      string    `json:"path,omitempty"`
	ID             string    `json:"id"`
	Type           string    `json:"type"`
	Text           string    `json:"text"`
	Phase          string    `json:"phase"`
	ClientID       string    `json:"clientId"`
	LegacyClientID string    `json:"clientUserMessageId"`
	Summary        []Content `json:"summary,omitempty"`
	Content        []Content `json:"content"`
	Status         string    `json:"status"`
	Duration       *int64    `json:"durationMs"`
	Command        string    `json:"command"`
	Output         string    `json:"aggregatedOutput"`
	ExitCode       *int      `json:"exitCode"`
	Actions        []struct {
		Type string `json:"type"`
	} `json:"commandActions"`
	Changes []FileChange `json:"changes"`
}

func (i Item) UserRequestID() string {
	if i.ClientID != "" {
		return i.ClientID
	}
	return i.LegacyClientID
}

type Turn struct {
	ID       string `json:"id"`
	Status   string `json:"status"`
	Items    []Item `json:"items"`
	Duration *int64 `json:"durationMs"`
}

type Entry struct {
	TurnID                               string
	Item                                 Item
	StartedAt, CompletedAt, TurnDuration *int64
}

type ItemPage struct {
	Data []Entry
	Next string
}

var ErrItemsNotFound = errors.New("Codex history items were not found in the requested turn")

func ReadItems(ctx context.Context, call Call, thread, turn string, ids []string) (map[string]Entry, error) {
	found := make(map[string]Entry, len(ids))
	add := func(entry Entry) {
		if entry.TurnID == turn && slices.Contains(ids, entry.Item.ID) {
			found[entry.Item.ID] = entry
		}
	}
	var reply struct {
		Data []struct {
			Turn string `json:"turnId"`
			Item Item   `json:"item"`
		}
	}
	err := call(ctx, "thread/items/read", map[string]any{"threadId": thread, "turnId": turn, "itemIds": ids}, &reply)
	if err == nil {
		for _, row := range reply.Data {
			add(Entry{TurnID: row.Turn, Item: row.Item})
		}
		if len(found) == len(ids) {
			return found, nil
		}
		return nil, ErrItemsNotFound
	}
	if !Unsupported(err) {
		return nil, err
	}
	cursor := ""
	for range 30 {
		page, err := History(ctx, call, thread, cursor, 50)
		if err != nil {
			return nil, err
		}
		for _, row := range page.Data {
			add(row)
		}
		if len(found) == len(ids) {
			return found, nil
		}
		if page.Next == "" {
			break
		}
		cursor = page.Next
	}
	return nil, ErrItemsNotFound
}

func History(ctx context.Context, call Call, thread, cursor string, limit int) (ItemPage, error) {
	var items struct {
		Data []struct {
			Turn        string `json:"turnId"`
			Item        Item   `json:"item"`
			StartedAt   *int64 `json:"startedAtMs"`
			CompletedAt *int64 `json:"completedAtMs"`
		} `json:"data"`
		Next string `json:"nextCursor"`
	}
	params := map[string]any{"threadId": thread, "limit": limit, "sortDirection": "desc"}
	if cursor != "" {
		params["cursor"] = cursor
	}
	err := call(ctx, "thread/items/list", params, &items)
	if err == nil {
		if len(items.Data) > limit || (items.Next != "" && items.Next == cursor) {
			return ItemPage{}, errors.New("invalid native history page")
		}
		p := ItemPage{Next: items.Next}
		for _, row := range items.Data {
			p.Data = append(p.Data, Entry{TurnID: row.Turn, Item: row.Item, StartedAt: row.StartedAt, CompletedAt: row.CompletedAt})
		}
		return p, nil
	}
	if !Unsupported(err) {
		return ItemPage{}, err
	}
	var snapshot struct {
		Thread struct {
			ID    string `json:"id"`
			Turns []Turn `json:"turns"`
		} `json:"thread"`
	}
	if err := call(ctx, "thread/read", map[string]any{"threadId": thread, "includeTurns": true}, &snapshot); err != nil {
		return ItemPage{}, err
	}
	if snapshot.Thread.ID != thread {
		return ItemPage{}, errors.New("Codex returned a mismatched thread")
	}
	found := cursor == ""
	p := ItemPage{}
	for t := len(snapshot.Thread.Turns) - 1; t >= 0; t-- {
		turn := snapshot.Thread.Turns[t]
		for i := len(turn.Items) - 1; i >= 0; i-- {
			item := turn.Items[i]
			id := turn.ID + "/" + item.ID
			if !found {
				found = id == cursor
				continue
			}
			if len(p.Data) == limit {
				p.Next = p.Data[limit-1].TurnID + "/" + p.Data[limit-1].Item.ID
				return p, nil
			}
			p.Data = append(p.Data, Entry{TurnID: turn.ID, Item: item, TurnDuration: turn.Duration})
		}
	}
	if !found {
		return ItemPage{}, errors.New("history cursor is no longer available")
	}
	return p, nil
}
