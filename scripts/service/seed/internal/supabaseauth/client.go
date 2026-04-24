// Package supabaseauth is a minimal Supabase auth HTTP client with just the
// two methods the seeder needs — Signup and Login. It deliberately does not
// import the service's supabase adapter: the seeder module stays free of
// service-package transitive dependencies (matches scripts/service-start).
package supabaseauth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Config struct {
	BaseURL string
	APIKey  string
}

type Client struct {
	baseURL string
	apiKey  string
	http    *http.Client
}

func New(cfg Config) (*Client, error) {
	if cfg.BaseURL == "" || cfg.APIKey == "" {
		return nil, errors.New("BaseURL and APIKey are required")
	}
	return &Client{
		baseURL: strings.TrimRight(cfg.BaseURL, "/"),
		apiKey:  cfg.APIKey,
		http:    &http.Client{Timeout: 15 * time.Second},
	}, nil
}

// User is the minimal subset of the Supabase user object the seeder reads.
type User struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

// ErrUserAlreadyRegistered is returned by Signup when Supabase reports that
// the email is already on file. Callers typically fall back to Login.
var ErrUserAlreadyRegistered = errors.New("user already registered")

// Signup creates a new user. Returns ErrUserAlreadyRegistered when the email
// exists — callers fall back to Login to retrieve the existing user ID.
func (c *Client) Signup(ctx context.Context, email, password string) (*User, error) {
	body, err := c.post(ctx, "/auth/v1/signup", map[string]string{"email": email, "password": password})
	if err != nil {
		if isAlreadyRegistered(err) {
			return nil, ErrUserAlreadyRegistered
		}
		return nil, err
	}
	return decodeUser(body)
}

// Login authenticates an existing user, returning the user record. Used as
// an idempotency fallback after ErrUserAlreadyRegistered.
func (c *Client) Login(ctx context.Context, email, password string) (*User, error) {
	body, err := c.post(ctx, "/auth/v1/token?grant_type=password", map[string]string{"email": email, "password": password})
	if err != nil {
		return nil, err
	}
	return decodeUser(body)
}

func (c *Client) post(ctx context.Context, path string, payload any) ([]byte, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("apikey", c.apiKey)
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("supabase request %s: %w", path, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("supabase %s: %s: %s", path, resp.Status, strings.TrimSpace(string(body)))
	}
	return body, nil
}

// decodeUser handles both Signup (user object in a "user" field for sessions
// that require confirmation) and Login (session with nested user). Falls back
// to a top-level user object when needed.
func decodeUser(body []byte) (*User, error) {
	var env struct {
		User  *User  `json:"user"`
		ID    string `json:"id"`
		Email string `json:"email"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, fmt.Errorf("decode supabase response: %w", err)
	}
	if env.User != nil && env.User.ID != "" {
		return env.User, nil
	}
	if env.ID != "" {
		return &User{ID: env.ID, Email: env.Email}, nil
	}
	return nil, errors.New("supabase response had no user id")
}

func isAlreadyRegistered(err error) bool {
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "already registered") ||
		strings.Contains(s, "user already") ||
		strings.Contains(s, "email address") && strings.Contains(s, "exists")
}
