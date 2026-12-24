package dsh

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"

	"github.com/icocoding/agentmate/proxy/localstate"
)

type DesktopPermissionOption struct {
	Value       string `json:"value"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type desktopRPCReply struct {
	Type   string `json:"type"`
	RPCID  string `json:"rpcId"`
	Result struct {
		OK    *bool           `json:"ok"`
		Value json.RawMessage `json:"value"`
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	} `json:"result"`
}

var desktopPermissionPreset = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)

// DesktopPermissionOptions reads the live presets advertised by DSH Desktop.
// ACP does not project these presets as config options, so a paired Desktop
// process is the authoritative source for switching a Desktop-owned session.
func DesktopPermissionOptions(ctx context.Context, statePath string) ([]DesktopPermissionOption, error) {
	var result struct {
		Options []DesktopPermissionOption `json:"options"`
	}
	if err := desktopPermissionCall(ctx, statePath, "permissionPresets/catalog", map[string]any{}, &result); err != nil {
		return nil, err
	}
	options := result.Options[:0]
	for _, option := range result.Options {
		if desktopPermissionPreset.MatchString(option.Value) && option.Name != "" {
			options = append(options, option)
		}
	}
	if len(options) == 0 {
		return nil, errors.New("DSH Desktop reported no permission presets")
	}
	return options, nil
}

// SetDesktopPermission switches one live Desktop session through its native
// permission preset service and returns the confirmed current preset.
func SetDesktopPermission(ctx context.Context, statePath, sessionID, preset string) (string, error) {
	if !IDValid(sessionID) || !desktopPermissionPreset.MatchString(preset) {
		return "", errors.New("invalid DSH Desktop permission request")
	}
	var result struct {
		CurrentValue string `json:"currentValue"`
	}
	err := desktopPermissionCall(ctx, statePath, "permissionPresets/set", map[string]any{
		"request": map[string]string{"sessionId": sessionID, "preset": preset},
	}, &result)
	if err != nil {
		return "", err
	}
	return result.CurrentValue, nil
}

func desktopPermissionCall(ctx context.Context, statePath, method string, args, result any) error {
	grant, origin, err := LoadDesktopRemote(statePath)
	if err != nil {
		return err
	}
	id, err := desktopRemoteUUID()
	if err != nil {
		return err
	}
	wire := map[string]any{
		"type": "client-request", "rpcId": id, "method": method,
		"payload": map[string]any{"args": args},
	}
	response, err := desktopRemotePost(ctx, origin, "/api/"+method, wire, &http.Cookie{Name: RemoteCookieName(grant.Origin), Value: grant.Value})
	if err != nil {
		return errors.New("DSH Desktop permission service is unavailable")
	}
	if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden {
		response.Body.Close()
		if response.StatusCode == http.StatusUnauthorized {
			_ = localstate.SaveFile(desktopRejectedGrantPath(statePath, grant), true)
		}
		return errors.New("DSH Desktop permission service requires a fresh pairing")
	}
	var reply desktopRPCReply
	if desktopRemoteDecode(response, &reply) != nil || response.StatusCode != http.StatusOK ||
		reply.Type != "server-response" || reply.RPCID != id || reply.Result.OK == nil {
		return errors.New("invalid DSH Desktop permission response")
	}
	if !*reply.Result.OK {
		if reply.Result.Error.Message != "" {
			return errors.New(reply.Result.Error.Message)
		}
		return errors.New("DSH Desktop rejected the permission request")
	}
	if err := json.Unmarshal(reply.Result.Value, result); err != nil {
		return errors.New("invalid DSH Desktop permission result")
	}
	return nil
}
