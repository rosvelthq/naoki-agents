package llmcredential

import (
	"errors"
	"strings"
	"time"
)

type Provider string

const (
	ProviderOpenAI    Provider = "openai"
	ProviderAnthropic Provider = "anthropic"
	ProviderGemini    Provider = "gemini"
)

func (p Provider) IsValid() bool {
	switch p {
	case ProviderOpenAI, ProviderAnthropic, ProviderGemini:
		return true
	default:
		return false
	}
}

type Status string

const (
	StatusUnverified Status = "unverified"
	StatusActive     Status = "active"
	StatusFailing    Status = "failing"
)

var (
	ErrInvalid                 = errors.New("invalid LLM credential")
	ErrNotFound                = errors.New("LLM credential not found")
	ErrEncryptionNotConfigured = errors.New("encryption not configured")
	ErrVerificationUnavailable = errors.New("LLM credential verification unavailable")
)

type Credential struct {
	ID             string
	OrganizationID string
	Provider       Provider
	Label          string
	SealedSecret   []byte
	SecretLast4    string
	BaseURL        string
	Status         Status
	VerifiedAt     *time.Time
	LastError      string
	CreatedBy      string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type View struct {
	ID         string
	Provider   Provider
	Label      string
	Last4      string
	BaseURL    string
	Status     Status
	VerifiedAt *time.Time
	LastError  string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

func (c Credential) View() View {
	return View{ID: c.ID, Provider: c.Provider, Label: c.Label, Last4: c.SecretLast4,
		BaseURL: c.BaseURL, Status: c.Status, VerifiedAt: c.VerifiedAt,
		LastError: c.LastError, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt}
}

func New(provider Provider, label string, sealed []byte, last4, baseURL, createdBy string) (Credential, error) {
	label = strings.TrimSpace(label)
	baseURL = strings.TrimSpace(baseURL)
	if !provider.IsValid() || label == "" || len(sealed) == 0 || last4 == "" {
		return Credential{}, ErrInvalid
	}
	return Credential{
		Provider: provider, Label: label, SealedSecret: append([]byte(nil), sealed...),
		SecretLast4: last4, BaseURL: baseURL, Status: StatusUnverified, CreatedBy: strings.TrimSpace(createdBy),
	}, nil
}

func Last4(secret string) string {
	runes := []rune(strings.TrimSpace(secret))
	if len(runes) <= 4 {
		return string(runes)
	}
	return string(runes[len(runes)-4:])
}
