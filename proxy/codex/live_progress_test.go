package codex

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestLiveProgressScopesAndRetiresPublicEvents(t *testing.T) {
	var live LiveProgress
	send := func(method, body string) {
		live.Observe(method, json.RawMessage(`{"threadId":"A","turnId":"T",`+body+`}`))
	}
	events := func(thread, turn string) []LiveEvent {
		return live.Events(thread, turn, func(t, i string) string { return t + "/" + i })
	}
	send("item/started", `"item":{"id":"r","type":"reasoning","content":["not public"]}`)
	send("item/reasoning/textDelta", `"itemId":"r","delta":"not public"`)
	send("item/reasoning/summaryTextDelta", `"itemId":"r","delta":"进度"`)
	send("item/reasoning/summaryTextDelta", `"itemId":"r","delta":"更新"`)
	send("item/reasoning/summaryTextDelta", `"itemId":"r","summaryIndex":1,"delta":"检查文件"`)
	send("item/started", `"item":{"id":"c","type":"commandExecution","command":"not public"}`)
	if len(events("B", "T"))+len(events("A", "other")) != 0 {
		t.Fatal("cross-scope events")
	}
	rows := events("A", "T")
	if len(rows) != 2 || rows[0].Activity.Preview != "进度更新\n检查文件" || rows[1].Activity.Kind != "command" {
		t.Fatalf("wrong events %+v", rows)
	}
	data, _ := json.Marshal(rows)
	if strings.Contains(string(data), "not public") {
		t.Fatal("raw content leaked")
	}
	send("item/completed", `"item":{"id":"r","type":"reasoning"}`)
	send("item/started", `"item":{"id":"a","type":"agentMessage","phase":"commentary"}`)
	send("item/agentMessage/delta", `"itemId":"a","delta":"working"`)
	send("item/agentMessage/delta", `"itemId":"a","delta":"..."`)
	rows = events("A", "T")
	if len(rows) != 2 || rows[1].Text != "working..." || rows[1].Phase != "commentary" {
		t.Fatal("missing reply")
	}
	send("turn/completed", `"turn":{"id":"T"}`)
	if len(events("A", "T")) != 0 {
		t.Fatal("stale turn")
	}
}
func TestPublicSummaryAndPendingSnapshots(t *testing.T) {
	var item Item
	if err := json.Unmarshal([]byte(`{"type":"reasoning","id":"r","content":["not public"],"summary":["first",{"text":"second"}]}`), &item); err != nil {
		t.Fatal(err)
	}
	if got := item.Timeline(true, nil, nil); got == nil || got.Preview != "first\nsecond" {
		t.Fatal("missing public summary")
	}
	item.Summary = nil
	if item.Timeline(false, nil, nil) != nil {
		t.Fatal("no public summary")
	}
	start, end := int64(500), int64(2040)
	if got := item.Timeline(true, &start, &end); got == nil || got.Preview != "" || got.Duration == nil || *got.Duration != 1540 {
		t.Fatal("missing timing-only reasoning event")
	}
	if item.Timeline(true, &start, nil) != nil || item.PendingEvent("T", "T/r", &start, nil) == nil {
		t.Fatal("unfinished event needs a live marker")
	}
	item.Status = "inProgress"
	step := item.PendingEvent("T", "T/r", nil, nil)
	if step == nil || step.Activity.Preview != "" || step.Activity.Kind != "reasoning" {
		t.Fatal("missing live event")
	}
	if rows := MergeLive([]LiveEvent{*step}, []LiveEvent{*step, {Turn: "B", ID: "b"}}, "T"); len(rows) != 1 {
		t.Fatal("duplicate or unrelated event")
	}
}
