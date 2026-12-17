package lan

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"github.com/icocoding/agentmate/proxy/session"
	"io"
)

const maxPayload = 256 << 10

var wireEncoding = base64.RawURLEncoding

func decodeJSON(data []byte, dst any) bool {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	return decoder.Decode(dst) == nil && decoder.Decode(new(any)) == io.EOF
}

func randomBytes(size int) ([]byte, error) {
	b := make([]byte, size)
	_, err := rand.Read(b)
	return b, err
}

var reject = session.Reject
