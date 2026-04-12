package auth

import (
	loginaccount "naokiagents/service/core/application/usecases/accounts/login"
	registeraccount "naokiagents/service/core/application/usecases/accounts/register"
	domainauth "naokiagents/service/core/domain/auth"
)

// --- Request DTOs ---

type SignupRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refreshToken"`
}

// --- Response DTOs ---

type SessionResponse struct {
	AccessToken  string  `json:"accessToken"`
	RefreshToken string  `json:"refreshToken"`
	ExpiresIn    int     `json:"expiresIn"`
	User         UserDTO `json:"user"`
}

type UserDTO struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

func toSessionResponse(s *domainauth.Session) SessionResponse {
	return SessionResponse{
		AccessToken:  s.AccessToken,
		RefreshToken: s.RefreshToken,
		ExpiresIn:    s.ExpiresIn,
		User: UserDTO{
			ID:    s.User.ID,
			Email: s.User.Email,
		},
	}
}

func toRegisterResponse(r *registeraccount.Response) SessionResponse {
	return SessionResponse{
		AccessToken:  r.AccessToken,
		RefreshToken: r.RefreshToken,
		ExpiresIn:    r.ExpiresIn,
		User: UserDTO{
			ID: r.AccountID,
		},
	}
}

func toLoginResponse(r *loginaccount.Response) SessionResponse {
	return SessionResponse{
		AccessToken:  r.AccessToken,
		RefreshToken: r.RefreshToken,
		ExpiresIn:    r.ExpiresIn,
		User: UserDTO{
			ID: r.AccountID,
		},
	}
}
