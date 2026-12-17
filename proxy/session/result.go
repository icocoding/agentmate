package session

import (
	"crypto/sha256"
	"encoding/hex"
)

type Failure struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type Result struct {
	OK    bool     `json:"ok"`
	Value any      `json:"result,omitempty"`
	Error *Failure `json:"error,omitempty"`
}

func Reject(code, message string) Result {
	return Result{Error: &Failure{Code: code, Message: message}}
}
func success(value any) Result { return Result{OK: true, Value: value} }
func Fingerprint(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

type Receipt struct {
	RequestID string   `json:"request_id"`
	State     string   `json:"state"`
	ThreadID  string   `json:"thread_id,omitempty"`
	Error     *Failure `json:"error,omitempty"`
}
