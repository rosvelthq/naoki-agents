package auth_test

import (
	"testing"

	"naokiagents/service/core/domain/auth"
)

func TestAccount_Struct(t *testing.T) {
	a := auth.Account{
		ID:    "a-1",
		Name:  "Alice",
		Email: "alice@example.com",
	}
	if a.ID != "a-1" {
		t.Errorf("ID = %q, want %q", a.ID, "a-1")
	}
	if a.Name != "Alice" {
		t.Errorf("Name = %q, want %q", a.Name, "Alice")
	}
	if a.Email != "alice@example.com" {
		t.Errorf("Email = %q, want %q", a.Email, "alice@example.com")
	}
}

func TestCredentials_Struct(t *testing.T) {
	c := auth.Credentials{
		Email:    "alice@example.com",
		Password: "s3cret",
	}
	if c.Email != "alice@example.com" {
		t.Errorf("Email = %q, want %q", c.Email, "alice@example.com")
	}
	if c.Password != "s3cret" {
		t.Errorf("Password = %q, want %q", c.Password, "s3cret")
	}
}

func TestSession_Struct(t *testing.T) {
	s := auth.Session{
		AccessToken:  "access-token",
		RefreshToken: "refresh-token",
		ExpiresIn:    3600,
		User: auth.Account{
			ID:    "a-1",
			Name:  "Alice",
			Email: "alice@example.com",
		},
	}
	if s.AccessToken != "access-token" {
		t.Errorf("AccessToken = %q, want %q", s.AccessToken, "access-token")
	}
	if s.RefreshToken != "refresh-token" {
		t.Errorf("RefreshToken = %q, want %q", s.RefreshToken, "refresh-token")
	}
	if s.ExpiresIn != 3600 {
		t.Errorf("ExpiresIn = %d, want %d", s.ExpiresIn, 3600)
	}
	if s.User.ID != "a-1" {
		t.Errorf("User.ID = %q, want %q", s.User.ID, "a-1")
	}
}

func TestSession_ZeroValue(t *testing.T) {
	var s auth.Session
	if s.AccessToken != "" {
		t.Errorf("zero-value AccessToken = %q, want empty", s.AccessToken)
	}
	if s.ExpiresIn != 0 {
		t.Errorf("zero-value ExpiresIn = %d, want 0", s.ExpiresIn)
	}
	if s.User.ID != "" {
		t.Errorf("zero-value User.ID = %q, want empty", s.User.ID)
	}
}
