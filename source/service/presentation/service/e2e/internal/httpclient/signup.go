//go:build integration

package httpclient

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

// IntegrationTestPassword is the shared password for integration signups.
const IntegrationTestPassword = "test-password-integration-123!"

// Session holds access and refresh tokens plus user id from signup/login responses.
type Session struct {
	AccessToken  string
	RefreshToken string
	UserID       string
}

// SignupUser registers via POST /v1/auth/signup with retries for transient upstream errors.
func SignupUser(t *testing.T, baseURL, email, password string) Session {
	t.Helper()
	if os.Getenv("INTERNAL__AUTH__SIGNUP_ENABLED") != "true" {
		t.Skip("signup route disabled; set INTERNAL__AUTH__SIGNUP_ENABLED=true")
	}
	signupBody := fmt.Sprintf(`{"email":%q,"password":%q}`, email, password)
	var body []byte
	var statusCode int
	for attempt := 0; attempt < 30; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Second)
		}
		req, err := http.NewRequest(http.MethodPost, baseURL+"/v1/auth/signup", strings.NewReader(signupBody))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")

		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ = io.ReadAll(res.Body)
		res.Body.Close()
		statusCode = res.StatusCode
		if statusCode == http.StatusCreated || (statusCode >= 400 && statusCode < 500 && statusCode != 400) {
			break
		}
		if statusCode == 400 && !strings.Contains(string(body), "502") {
			break
		}
		t.Logf("signup attempt %d: status %d, retrying…", attempt+1, statusCode)
	}
	if statusCode != http.StatusCreated {
		t.Fatalf("signup status = %d, body = %s", statusCode, body)
	}

	var raw struct {
		AccessToken  string `json:"accessToken"`
		RefreshToken string `json:"refreshToken"`
		User         struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		t.Fatalf("decode signup: %v", err)
	}
	if raw.AccessToken == "" || raw.User.ID == "" {
		t.Fatalf("missing token or user id")
	}
	return Session{
		AccessToken:  raw.AccessToken,
		RefreshToken: raw.RefreshToken,
		UserID:       raw.User.ID,
	}
}
