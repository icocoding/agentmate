package connection

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

const HarnessPath = "/agma/dsh/v1"
const LocalHarnessID = "local-harness"

var ErrHarnessReply = errors.New("invalid DSH CLI reply")

type HarnessClient struct {
	endpoint string
	token    string
}

type HarnessResponse struct {
	OK     bool           `json:"ok"`
	Result map[string]any `json:"result"`
	Error  *struct {
		Code string `json:"code"`
	} `json:"error"`
}

func NewHarnessClient(profile Profile) (*HarnessClient, error) {
	if profile.Kind != Harness || !profile.ValidEndpoint() || ValidateToken(profile.Token, Harness, false, false) != nil {
		return nil, errors.New("invalid DSH CLI connection")
	}
	endpoint := strings.TrimSuffix(profile.Endpoint, "/")
	if !strings.HasSuffix(endpoint, HarnessPath) {
		endpoint += HarnessPath
	}
	return &HarnessClient{endpoint: endpoint, token: profile.Token}, nil
}

var harnessHTTP = &http.Client{
	Timeout:       12 * time.Second,
	Transport:     &http.Transport{DisableKeepAlives: true},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (h *HarnessClient) Call(ctx context.Context, id, method string, params any) (HarnessResponse, error) {
	var reply HarnessResponse
	data, err := json.Marshal(struct {
		ID     string `json:"id"`
		Method string `json:"method"`
		Params any    `json:"params"`
	}{id, method, params})
	if err != nil {
		return reply, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.endpoint, bytes.NewReader(data))
	if err != nil {
		return reply, err
	}
	req.Header.Set("Authorization", "Bearer "+h.token)
	req.Header.Set("Content-Type", "application/json")
	response, err := harnessHTTP.Do(req)
	if err != nil {
		return reply, err
	}
	defer response.Body.Close()
	const maxReply = 2 << 20
	b, err := io.ReadAll(io.LimitReader(response.Body, maxReply+1))
	if response.StatusCode != 200 || err != nil || len(b) > maxReply || json.Unmarshal(b, &reply) != nil || reply.OK == (reply.Error != nil) || (reply.OK && reply.Result == nil) {
		return HarnessResponse{}, ErrHarnessReply
	}
	return reply, nil
}
