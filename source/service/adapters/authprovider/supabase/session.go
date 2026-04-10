package supabase

import (
	"encoding/json"
	"fmt"
	"io"

	"naokiagents/service/core/domain/auth"
)

type supabaseSessionResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	User         struct {
		ID    string `json:"id"`
		Email string `json:"email"`
	} `json:"user"`
}

func (p *Provider) decodeSession(r io.Reader) (*auth.Session, error) {
	var raw supabaseSessionResponse
	if err := json.NewDecoder(r).Decode(&raw); err != nil {
		return nil, fmt.Errorf("decode session: %w", err)
	}

	return &auth.Session{
		AccessToken:  raw.AccessToken,
		RefreshToken: raw.RefreshToken,
		ExpiresIn:    raw.ExpiresIn,
		User: auth.Account{
			ID:    raw.User.ID,
			Email: raw.User.Email,
		},
	}, nil
}
