package supabase_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"naokiagents/service/adapters/authprovider/supabase"
	"naokiagents/service/core/domain/auth"
	"naokiagents/service/core/ports/output"
)

// ---------------------------------------------------------------------------
// Test key & JWT helpers
// ---------------------------------------------------------------------------

var testKey *ecdsa.PrivateKey

func init() {
	var err error
	testKey, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic(err)
	}
}

const testKid = "test-kid-1"

func jwksJSON() []byte {
	x := base64.RawURLEncoding.EncodeToString(testKey.PublicKey.X.Bytes())
	y := base64.RawURLEncoding.EncodeToString(testKey.PublicKey.Y.Bytes())
	resp := map[string]any{
		"keys": []map[string]string{
			{"kty": "EC", "crv": "P-256", "x": x, "y": y, "kid": testKid, "alg": "ES256"},
		},
	}
	b, _ := json.Marshal(resp)
	return b
}

func signJWT(claims map[string]any) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(
		fmt.Sprintf(`{"alg":"ES256","kid":"%s"}`, testKid),
	))
	payloadBytes, _ := json.Marshal(claims)
	payload := base64.RawURLEncoding.EncodeToString(payloadBytes)

	signingInput := header + "." + payload
	hash := sha256.Sum256([]byte(signingInput))
	r, s, _ := ecdsa.Sign(rand.Reader, testKey, hash[:])

	// Pad r and s to 32 bytes each
	rBytes := r.Bytes()
	sBytes := s.Bytes()
	sig := make([]byte, 64)
	copy(sig[32-len(rBytes):32], rBytes)
	copy(sig[64-len(sBytes):], sBytes)

	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func sessionJSON() []byte {
	b, _ := json.Marshal(map[string]any{
		"access_token":  "fake-access",
		"refresh_token": "fake-refresh",
		"expires_in":    3600,
		"user":          map[string]any{"id": "u-1", "email": "test@example.com"},
	})
	return b
}

// ---------------------------------------------------------------------------
// Server factory
// ---------------------------------------------------------------------------

func newTestServer(handler http.HandlerFunc) (*httptest.Server, *supabase.Provider) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth/v1/.well-known/jwks.json" {
			w.Header().Set("Content-Type", "application/json")
			w.Write(jwksJSON())
			return
		}
		handler(w, r)
	}))

	p, err := supabase.New(supabase.Config{BaseURL: srv.URL, APIKey: "test-key"})
	if err != nil {
		srv.Close()
		panic(fmt.Sprintf("failed to create provider: %v", err))
	}
	return srv, p
}

// ---------------------------------------------------------------------------
// Signup
// ---------------------------------------------------------------------------

func TestSignup_Success(t *testing.T) {
	srv, p := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth/v1/signup" || r.Method != http.MethodPost {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusOK)
		w.Write(sessionJSON())
	})
	defer srv.Close()

	session, err := p.Signup(context.Background(), auth.Credentials{
		Email: "test@example.com", Password: "pass",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if session.AccessToken != "fake-access" {
		t.Errorf("AccessToken = %q, want %q", session.AccessToken, "fake-access")
	}
	if session.User.ID != "u-1" {
		t.Errorf("User.ID = %q, want %q", session.User.ID, "u-1")
	}
}

func TestSignup_EmailExists(t *testing.T) {
	srv, p := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(422)
		json.NewEncoder(w).Encode(map[string]string{"msg": "User already registered"})
	})
	defer srv.Close()

	_, err := p.Signup(context.Background(), auth.Credentials{
		Email: "dup@example.com", Password: "pass",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestSignup_MalformedResponse(t *testing.T) {
	srv, p := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("not json"))
	})
	defer srv.Close()

	_, err := p.Signup(context.Background(), auth.Credentials{
		Email: "test@example.com", Password: "pass",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// ---------------------------------------------------------------------------
// Login
// ---------------------------------------------------------------------------

func TestLogin_Success(t *testing.T) {
	srv, p := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth/v1/token" {
			t.Errorf("path = %q, want /auth/v1/token", r.URL.Path)
		}
		if r.URL.Query().Get("grant_type") != "password" {
			t.Errorf("grant_type = %q, want password", r.URL.Query().Get("grant_type"))
		}
		w.WriteHeader(http.StatusOK)
		w.Write(sessionJSON())
	})
	defer srv.Close()

	session, err := p.Login(context.Background(), auth.Credentials{
		Email: "test@example.com", Password: "pass",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if session.AccessToken != "fake-access" {
		t.Errorf("AccessToken = %q", session.AccessToken)
	}
}

func TestLogin_WrongPassword(t *testing.T) {
	srv, p := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		json.NewEncoder(w).Encode(map[string]string{"error_description": "Invalid login credentials"})
	})
	defer srv.Close()

	_, err := p.Login(context.Background(), auth.Credentials{
		Email: "test@example.com", Password: "wrong",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestLogin_RateLimited(t *testing.T) {
	srv, p := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(429)
		json.NewEncoder(w).Encode(map[string]string{"error": "rate limited"})
	})
	defer srv.Close()

	_, err := p.Login(context.Background(), auth.Credentials{
		Email: "test@example.com", Password: "pass",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// ---------------------------------------------------------------------------
// RefreshToken
// ---------------------------------------------------------------------------

func TestRefreshToken_Success(t *testing.T) {
	srv, p := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("grant_type") != "refresh_token" {
			t.Errorf("grant_type = %q, want refresh_token", r.URL.Query().Get("grant_type"))
		}
		w.WriteHeader(http.StatusOK)
		w.Write(sessionJSON())
	})
	defer srv.Close()

	session, err := p.RefreshToken(context.Background(), "refresh-tok")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if session.RefreshToken != "fake-refresh" {
		t.Errorf("RefreshToken = %q", session.RefreshToken)
	}
}

func TestRefreshToken_Expired(t *testing.T) {
	srv, p := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		json.NewEncoder(w).Encode(map[string]string{"error_description": "Token expired"})
	})
	defer srv.Close()

	_, err := p.RefreshToken(context.Background(), "expired")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// ---------------------------------------------------------------------------
// Logout
// ---------------------------------------------------------------------------

func TestLogout_Success(t *testing.T) {
	srv, p := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth/v1/logout" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer access-tok" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	err := p.Logout(context.Background(), "access-tok")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestLogout_InvalidToken(t *testing.T) {
	srv, p := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		json.NewEncoder(w).Encode(map[string]string{"msg": "Invalid token"})
	})
	defer srv.Close()

	err := p.Logout(context.Background(), "bad-tok")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// ---------------------------------------------------------------------------
// ValidateToken
// ---------------------------------------------------------------------------

func TestValidateToken_Valid(t *testing.T) {
	srv, p := newTestServer(func(w http.ResponseWriter, r *http.Request) {})
	defer srv.Close()

	token := signJWT(map[string]any{
		"sub":   "u-1",
		"email": "test@example.com",
		"exp":   time.Now().Add(time.Hour).Unix(),
	})

	acct, err := p.ValidateToken(context.Background(), token)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if acct.ID != "u-1" {
		t.Errorf("ID = %q, want %q", acct.ID, "u-1")
	}
	if acct.Email != "test@example.com" {
		t.Errorf("Email = %q, want %q", acct.Email, "test@example.com")
	}
}

func TestValidateToken_Expired(t *testing.T) {
	srv, p := newTestServer(func(w http.ResponseWriter, r *http.Request) {})
	defer srv.Close()

	token := signJWT(map[string]any{
		"sub": "u-1",
		"exp": time.Now().Add(-time.Hour).Unix(),
	})

	_, err := p.ValidateToken(context.Background(), token)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestValidateToken_MissingSub(t *testing.T) {
	srv, p := newTestServer(func(w http.ResponseWriter, r *http.Request) {})
	defer srv.Close()

	token := signJWT(map[string]any{
		"email": "test@example.com",
		"exp":   time.Now().Add(time.Hour).Unix(),
	})

	_, err := p.ValidateToken(context.Background(), token)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestValidateToken_Malformed(t *testing.T) {
	srv, p := newTestServer(func(w http.ResponseWriter, r *http.Request) {})
	defer srv.Close()

	_, err := p.ValidateToken(context.Background(), "not.a.valid.jwt")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestValidateToken_InvalidSignature(t *testing.T) {
	srv, p := newTestServer(func(w http.ResponseWriter, r *http.Request) {})
	defer srv.Close()

	// Sign with a different key
	otherKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	header := base64.RawURLEncoding.EncodeToString([]byte(
		fmt.Sprintf(`{"alg":"ES256","kid":"%s"}`, testKid),
	))
	payloadBytes, _ := json.Marshal(map[string]any{"sub": "u-1", "exp": time.Now().Add(time.Hour).Unix()})
	payload := base64.RawURLEncoding.EncodeToString(payloadBytes)
	signingInput := header + "." + payload
	hash := sha256.Sum256([]byte(signingInput))
	r, s, _ := ecdsa.Sign(rand.Reader, otherKey, hash[:])
	sig := make([]byte, 64)
	rBytes := r.Bytes()
	sBytes := s.Bytes()
	copy(sig[32-len(rBytes):32], rBytes)
	copy(sig[64-len(sBytes):], sBytes)
	token := signingInput + "." + base64.RawURLEncoding.EncodeToString(sig)

	_, err := p.ValidateToken(context.Background(), token)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestValidateToken_UnknownKid(t *testing.T) {
	srv, p := newTestServer(func(w http.ResponseWriter, r *http.Request) {})
	defer srv.Close()

	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"ES256","kid":"unknown"}`))
	payloadBytes, _ := json.Marshal(map[string]any{"sub": "u-1"})
	payload := base64.RawURLEncoding.EncodeToString(payloadBytes)
	sig := base64.RawURLEncoding.EncodeToString(make([]byte, 64))
	token := header + "." + payload + "." + sig

	_, err := p.ValidateToken(context.Background(), token)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// ---------------------------------------------------------------------------
// readError (tested indirectly through auth methods)
// ---------------------------------------------------------------------------

func TestReadError_ErrorDescription(t *testing.T) {
	srv, p := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		json.NewEncoder(w).Encode(map[string]string{
			"error_description": "description text",
			"msg":               "msg text",
			"error":             "error text",
		})
	})
	defer srv.Close()

	_, err := p.Login(context.Background(), auth.Credentials{Email: "a", Password: "b"})
	if err == nil || !strings.Contains(err.Error(), "description text") {
		t.Errorf("err = %v, want to contain 'description text'", err)
	}
}

func TestReadError_MsgField(t *testing.T) {
	srv, p := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		json.NewEncoder(w).Encode(map[string]string{"msg": "msg text"})
	})
	defer srv.Close()

	_, err := p.Login(context.Background(), auth.Credentials{Email: "a", Password: "b"})
	if err == nil || !strings.Contains(err.Error(), "msg text") {
		t.Errorf("err = %v, want to contain 'msg text'", err)
	}
}

func TestReadError_ErrorField(t *testing.T) {
	srv, p := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		json.NewEncoder(w).Encode(map[string]string{"error": "error text"})
	})
	defer srv.Close()

	_, err := p.Login(context.Background(), auth.Credentials{Email: "a", Password: "b"})
	if err == nil || !strings.Contains(err.Error(), "error text") {
		t.Errorf("err = %v, want to contain 'error text'", err)
	}
}

func TestReadError_EmptyBody(t *testing.T) {
	srv, p := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
	})
	defer srv.Close()

	_, err := p.Login(context.Background(), auth.Credentials{Email: "a", Password: "b"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestLogin_WrongPassword_MapsSentinel(t *testing.T) {
	srv, p := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		json.NewEncoder(w).Encode(map[string]string{"error_description": "Invalid login credentials"})
	})
	defer srv.Close()

	_, err := p.Login(context.Background(), auth.Credentials{Email: "a", Password: "b"})
	if !errors.Is(err, output.ErrInvalidCredentials) {
		t.Errorf("err = %v, want errors.Is(ErrInvalidCredentials)", err)
	}
}

func TestLogin_RateLimited_MapsSentinel(t *testing.T) {
	srv, p := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(429)
		json.NewEncoder(w).Encode(map[string]string{"error": "rate limited"})
	})
	defer srv.Close()

	_, err := p.Login(context.Background(), auth.Credentials{Email: "a", Password: "b"})
	if !errors.Is(err, output.ErrOTPRateLimited) {
		t.Errorf("err = %v, want errors.Is(ErrOTPRateLimited)", err)
	}
}

// ---------------------------------------------------------------------------
// SendEmailOTP / VerifyEmailOTP
// ---------------------------------------------------------------------------

func TestSendEmailOTP_Success(t *testing.T) {
	srv, p := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth/v1/otp" || r.Method != http.MethodPost {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		if body["create_user"] != true {
			t.Errorf("create_user = %v, want true", body["create_user"])
		}
		w.WriteHeader(http.StatusOK)
	})
	defer srv.Close()

	if err := p.SendEmailOTP(context.Background(), "a@example.com"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestSendEmailOTP_RateLimited(t *testing.T) {
	srv, p := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(429)
		json.NewEncoder(w).Encode(map[string]string{"error": "rate limited"})
	})
	defer srv.Close()

	err := p.SendEmailOTP(context.Background(), "a@example.com")
	if !errors.Is(err, output.ErrOTPRateLimited) {
		t.Errorf("err = %v, want errors.Is(ErrOTPRateLimited)", err)
	}
}

func TestVerifyEmailOTP_Success(t *testing.T) {
	srv, p := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth/v1/verify" || r.Method != http.MethodPost {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		if body["type"] != "email" {
			t.Errorf("type = %q, want email", body["type"])
		}
		w.WriteHeader(http.StatusOK)
		w.Write(sessionJSON())
	})
	defer srv.Close()

	session, err := p.VerifyEmailOTP(context.Background(), "a@example.com", "123456")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if session.AccessToken != "fake-access" {
		t.Errorf("AccessToken = %q", session.AccessToken)
	}
}

func TestVerifyEmailOTP_InvalidCode(t *testing.T) {
	srv, p := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error_description": "Token has expired or is invalid"})
	})
	defer srv.Close()

	_, err := p.VerifyEmailOTP(context.Background(), "a@example.com", "wrong")
	if !errors.Is(err, output.ErrOTPInvalid) {
		t.Errorf("err = %v, want errors.Is(ErrOTPInvalid)", err)
	}
}

func TestVerifyEmailOTP_RateLimited(t *testing.T) {
	srv, p := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(429)
		json.NewEncoder(w).Encode(map[string]string{"error": "rate limited"})
	})
	defer srv.Close()

	_, err := p.VerifyEmailOTP(context.Background(), "a@example.com", "123456")
	if !errors.Is(err, output.ErrOTPRateLimited) {
		t.Errorf("err = %v, want errors.Is(ErrOTPRateLimited)", err)
	}
}

func TestReadError_MalformedJSON(t *testing.T) {
	srv, p := newTestServer(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		w.Write([]byte("not json"))
	})
	defer srv.Close()

	_, err := p.Login(context.Background(), auth.Credentials{Email: "a", Password: "b"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
