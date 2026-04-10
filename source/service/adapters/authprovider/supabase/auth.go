package supabase

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"naokiagents/service/core/domain/auth"
)

func (p *Provider) Signup(ctx context.Context, creds auth.Credentials) (*auth.Session, error) {
	body, _ := json.Marshal(map[string]string{
		"email":    creds.Email,
		"password": creds.Password,
	})

	req, err := p.authRequest(ctx, http.MethodPost, "/auth/v1/signup", body)
	if err != nil {
		return nil, err
	}

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("signup request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, p.readError(resp)
	}

	return p.decodeSession(resp.Body)
}

func (p *Provider) Login(ctx context.Context, creds auth.Credentials) (*auth.Session, error) {
	body, _ := json.Marshal(map[string]string{
		"email":    creds.Email,
		"password": creds.Password,
	})

	req, err := p.authRequest(ctx, http.MethodPost, "/auth/v1/token?grant_type=password", body)
	if err != nil {
		return nil, err
	}

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("login request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, p.readError(resp)
	}

	return p.decodeSession(resp.Body)
}

func (p *Provider) RefreshToken(ctx context.Context, refreshToken string) (*auth.Session, error) {
	body, _ := json.Marshal(map[string]string{
		"refresh_token": refreshToken,
	})

	req, err := p.authRequest(ctx, http.MethodPost, "/auth/v1/token?grant_type=refresh_token", body)
	if err != nil {
		return nil, err
	}

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("refresh request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, p.readError(resp)
	}

	return p.decodeSession(resp.Body)
}

func (p *Provider) Logout(ctx context.Context, accessToken string) error {
	req, err := p.authRequest(ctx, http.MethodPost, "/auth/v1/logout", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)

	resp, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("logout request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		return p.readError(resp)
	}
	return nil
}
