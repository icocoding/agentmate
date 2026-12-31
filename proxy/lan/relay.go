package lan

import (
	"context"
	"encoding/json"
	"github.com/icocoding/agentmate/proxy/session"
)

// The extension only receives a currently authenticated LAN device and its
// effective project grants. Community servers do not expose this extension.
type RelayBridge func(context.Context, string, string, session.RelayAccess, []byte) session.Result

func isRouteInvoke(data []byte) bool {
	var request struct {
		Method string `json:"method"`
	}
	return json.Unmarshal(data, &request) == nil && request.Method == "route.invoke"
}

func isBridgeRequest(data []byte) bool {
	var request struct {
		Method string `json:"method"`
	}
	return json.Unmarshal(data, &request) == nil && (request.Method == "route.probe" || request.Method == "route.invoke")
}
