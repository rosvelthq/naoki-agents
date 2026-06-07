package auth

import (
	signin "naokiagents/service/core/application/usecases/identity/capabilities/authentication/signin"
	signup "naokiagents/service/core/application/usecases/identity/capabilities/authentication/signup"
	verifyotp "naokiagents/service/core/application/usecases/identity/capabilities/otp/verify"
	domainauth "naokiagents/service/core/domain/auth"
)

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

type SendOTPRequest struct {
	Email string `json:"email"`
}

type VerifyOTPRequest struct {
	Email string `json:"email"`
	Code  string `json:"code"`
}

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

// OrganizationMembershipDTO is one organization the authenticated account belongs to.
type OrganizationMembershipDTO struct {
	ID                  string `json:"id"`
	Name                string `json:"name"`
	IsAdministrator     bool   `json:"isAdministrator"`
	IsOrganizationOwner bool   `json:"isOrganizationOwner"`
	Role                string `json:"role,omitempty"`
}

// ListMyOrganizationsResponse is returned by GET /v1/me/organizations.
type ListMyOrganizationsResponse struct {
	Organizations []OrganizationMembershipDTO `json:"organizations"`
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

func toSignupResponse(r *signup.Response) SessionResponse {
	return SessionResponse{
		AccessToken:  r.AccessToken,
		RefreshToken: r.RefreshToken,
		ExpiresIn:    r.ExpiresIn,
		User: UserDTO{
			ID: r.AccountID,
		},
	}
}

func toVerifyOTPResponse(r *verifyotp.Response) SessionResponse {
	return SessionResponse{
		AccessToken:  r.AccessToken,
		RefreshToken: r.RefreshToken,
		ExpiresIn:    r.ExpiresIn,
		User: UserDTO{
			ID: r.AccountID,
		},
	}
}

func toSigninResponse(r *signin.Response) SessionResponse {
	return SessionResponse{
		AccessToken:  r.AccessToken,
		RefreshToken: r.RefreshToken,
		ExpiresIn:    r.ExpiresIn,
		User: UserDTO{
			ID: r.AccountID,
		},
	}
}
