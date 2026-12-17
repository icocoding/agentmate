package dsh

import "encoding/json"

const maxHarnessTokens = 1<<53 - 1

type TokenCounts struct {
	Input      int64 `json:"uncached_input_tokens"`
	Output     int64 `json:"output_tokens"`
	CacheRead  int64 `json:"cache_read_tokens"`
	CacheWrite int64 `json:"cache_write_tokens"`
}

type ContextUsage struct {
	Used int64 `json:"used"`
	Size int64 `json:"size"`
}

type SessionUsage struct {
	Tokens           *TokenCounts  `json:"tokens,omitempty"`
	Context          *ContextUsage `json:"context,omitempty"`
	LastRequestInput *int64        `json:"last_request_input,omitempty"`
	ContextWindow    int64         `json:"context_window,omitempty"`
}

type usageSample struct {
	Input      *int64 `json:"inputTokens"`
	Output     *int64 `json:"outputTokens"`
	CacheRead  int64  `json:"cacheReadTokens"`
	CacheWrite int64  `json:"cacheWriteTokens"`
}

type desktopUsageEvent struct {
	Data struct {
		Turn          int64           `json:"turn"`
		Step          int64           `json:"step"`
		Usage         *usageSample    `json:"usage"`
		Stream        json.RawMessage `json:"stream"`
		ContextWindow int64           `json:"contextWindow"`
	} `json:"data"`
}

func validTokenCount(value int64) bool {
	return value >= 0 && value <= maxHarnessTokens
}

type UsageFold struct {
	usage      SessionUsage
	previous   TokenCounts
	turn, step int64
	matched    bool
	overflow   bool
}

func (fold *UsageFold) Apply(kind string, line []byte) {
	switch kind {
	case "request/context", "llm/retry-started", "assistant/message", "assistant/attempt":
	default:
		return
	}
	var event desktopUsageEvent
	if json.Unmarshal(line, &event) != nil {
		return
	}
	switch kind {
	case "request/context":
		window := event.Data.ContextWindow
		if validTokenCount(window) {
			fold.usage.ContextWindow = window
		}
	case "llm/retry-started":
		if fold.turn == event.Data.Turn && fold.step == event.Data.Step {
			fold.matched = false
		}
	case "assistant/message", "assistant/attempt":
		fold.addSample(event.Data.Turn, event.Data.Step, desktopUsageSample(kind, event))
	}
}

func desktopUsageSample(kind string, event desktopUsageEvent) *usageSample {
	if kind == "assistant/message" && event.Data.Usage != nil {
		return event.Data.Usage
	}
	var stream []struct {
		Type  string `json:"type"`
		Chunk struct {
			Type  string       `json:"type"`
			Usage *usageSample `json:"usage"`
		} `json:"chunk"`
	}
	if len(event.Data.Stream) == 0 || json.Unmarshal(event.Data.Stream, &stream) != nil {
		return nil
	}
	for i := len(stream) - 1; i >= 0; i-- {
		record := stream[i]
		if record.Type == "chunk" && record.Chunk.Type == "usage" {
			return record.Chunk.Usage
		}
	}
	return nil
}

func (fold *UsageFold) addSample(turn, step int64, sample *usageSample) {
	if fold.overflow || sample == nil || sample.Input == nil || sample.Output == nil {
		return
	}
	current := TokenCounts{*sample.Input, *sample.Output, sample.CacheRead, sample.CacheWrite}
	if !validTokenCount(current.Input) || !validTokenCount(current.Output) ||
		!validTokenCount(current.CacheRead) || !validTokenCount(current.CacheWrite) {
		return
	}
	input := current.Input + current.CacheRead + current.CacheWrite
	if validTokenCount(input) {
		fold.usage.LastRequestInput = &input
	}
	if fold.usage.Tokens == nil {
		fold.usage.Tokens = &TokenCounts{}
	}
	previous := TokenCounts{}
	if fold.matched && fold.turn == turn && fold.step == step {
		previous = fold.previous
	}
	// An assistant settlement replaces the sample for the same attempt.
	total := fold.usage.Tokens
	total.Input += current.Input - previous.Input
	total.Output += current.Output - previous.Output
	total.CacheRead += current.CacheRead - previous.CacheRead
	total.CacheWrite += current.CacheWrite - previous.CacheWrite
	if !validTokenCount(total.Input + total.Output + total.CacheRead + total.CacheWrite) {
		fold.overflow = true
		fold.usage.Tokens = nil
	}
	fold.previous, fold.turn, fold.step, fold.matched = current, turn, step, true
}

// Result returns aggregate native usage when the journal contains usage samples.
func (fold *UsageFold) Result() *SessionUsage {
	if fold.usage.Tokens == nil && fold.usage.LastRequestInput == nil {
		return nil
	}
	result := fold.usage
	return &result
}

// LiveContext accepts the context window reported by the running ACP session.
func LiveContext(used, size *int64) *ContextUsage {
	if used == nil || size == nil || *size <= 0 || !validTokenCount(*used) || !validTokenCount(*size) {
		return nil
	}
	return &ContextUsage{Used: *used, Size: *size}
}
