package codex

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestHostAccountKeepsDisplayFields(t *testing.T) {
	call := func(_ context.Context, method string, _, reply any) error {
		if method != "account/read" {
			t.Fatalf("method = %s", method)
		}
		return json.Unmarshal([]byte(`{"account":{"type":"chatgpt","email":"a@example.com","planType":"plus"},
			"workspaceRouting":{"chatgptAccountId":"acct-1"}}`), reply)
	}
	got, err := HostAccount(context.Background(), call)
	if err != nil || got != (Account{ID: "acct-1", Email: "a@example.com", Plan: "plus"}) {
		t.Fatalf("account = %#v, %v", got, err)
	}
}

func TestDesktopLoginReadsSavedClaims(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	claims, _ := json.Marshal(map[string]any{
		"email":                       "b@example.com",
		"https://api.openai.com/auth": map[string]string{"chatgpt_plan_type": "free", "chatgpt_account_id": "acct-2"},
	})
	token := "e30." + base64.RawURLEncoding.EncodeToString(claims) + ".sig"
	saved, _ := json.Marshal(map[string]any{"tokens": map[string]string{"id_token": token, "access_token": "secret"}})
	if err := os.WriteFile(filepath.Join(home, "auth.json"), saved, 0o600); err != nil {
		t.Fatal(err)
	}
	got, ok := DesktopLogin()
	if !ok || got != (Account{ID: "acct-2", Email: "b@example.com", Plan: "free"}) {
		t.Fatalf("login = %#v, %v", got, ok)
	}
	if err := os.Remove(filepath.Join(home, "auth.json")); err != nil {
		t.Fatal(err)
	}
	if _, ok := DesktopLogin(); ok {
		t.Fatal("missing login should not be reported")
	}
}
