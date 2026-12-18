package codex

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Account identifies the ChatGPT login a Codex process uses. Only display
// fields are kept; tokens never leave this package.
type Account struct {
	ID    string
	Email string
	Plan  string
}

// HostAccount asks the App Server which login it loaded. The server reads
// the login once at startup, so it can lag behind the desktop.
func HostAccount(ctx context.Context, call Call) (Account, error) {
	var reply struct {
		Account *struct {
			Email    string `json:"email"`
			PlanType string `json:"planType"`
		} `json:"account"`
		WorkspaceRouting *struct {
			ChatGPTAccountID string `json:"chatgptAccountId"`
		} `json:"workspaceRouting"`
	}
	if err := call(ctx, "account/read", map[string]any{}, &reply); err != nil {
		return Account{}, err
	}
	var account Account
	if reply.Account != nil {
		account.Email, account.Plan = clipField(reply.Account.Email), clipField(reply.Account.PlanType)
	}
	if reply.WorkspaceRouting != nil {
		account.ID = clipField(reply.WorkspaceRouting.ChatGPTAccountID)
	}
	return account, nil
}

// DesktopLogin reports the login currently saved by Codex on this computer.
func DesktopLogin() (Account, bool) {
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		user, err := os.UserHomeDir()
		if err != nil {
			return Account{}, false
		}
		home = filepath.Join(user, ".codex")
	}
	file, err := os.Open(filepath.Join(home, "auth.json"))
	if err != nil {
		return Account{}, false
	}
	defer file.Close()
	var saved struct {
		Tokens struct {
			IDToken   string `json:"id_token"`
			AccountID string `json:"account_id"`
		} `json:"tokens"`
	}
	if json.NewDecoder(file).Decode(&saved) != nil {
		return Account{}, false
	}
	return loginClaims(saved.Tokens.IDToken, saved.Tokens.AccountID)
}

func loginClaims(idToken, accountID string) (Account, bool) {
	account := Account{ID: clipField(accountID)}
	parts := strings.Split(idToken, ".")
	if len(parts) == 3 {
		payload, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
		var claims struct {
			Email string `json:"email"`
			Auth  struct {
				Plan      string `json:"chatgpt_plan_type"`
				AccountID string `json:"chatgpt_account_id"`
			} `json:"https://api.openai.com/auth"`
		}
		if err == nil && json.Unmarshal(payload, &claims) == nil {
			account.Email, account.Plan = clipField(claims.Email), clipField(claims.Auth.Plan)
			if account.ID == "" {
				account.ID = clipField(claims.Auth.AccountID)
			}
		}
	}
	return account, account.ID != ""
}

func clipField(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 256 || strings.ContainsAny(value, "\r\n") {
		return ""
	}
	return value
}
