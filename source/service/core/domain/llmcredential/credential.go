package llmcredential

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

type Provider string

const (
	ProviderOpenAI           Provider = "openai"
	ProviderAnthropic        Provider = "anthropic"
	ProviderGemini           Provider = "gemini"
	ProviderDeepSeek         Provider = "deepseek"
	ProviderOpenAICompatible Provider = "openai_compatible"
)

func (p Provider) IsValid() bool {
	switch p {
	case ProviderOpenAI, ProviderAnthropic, ProviderGemini, ProviderDeepSeek, ProviderOpenAICompatible:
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
	Models         []string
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
	Models     []string
	Status     Status
	VerifiedAt *time.Time
	LastError  string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

func (c Credential) View() View {
	return View{ID: c.ID, Provider: c.Provider, Label: c.Label, Last4: c.SecretLast4,
		BaseURL: c.BaseURL, Models: append([]string(nil), c.Models...), Status: c.Status, VerifiedAt: c.VerifiedAt,
		LastError: c.LastError, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt}
}

func New(provider Provider, label string, sealed []byte, last4, baseURL string, models []string, createdBy string) (Credential, error) {
	label = strings.TrimSpace(label)
	if !provider.IsValid() || label == "" || len(sealed) == 0 || last4 == "" {
		return Credential{}, ErrInvalid
	}
	baseURL, models, err := ValidateEndpointConfig(provider, baseURL, models)
	if err != nil {
		return Credential{}, err
	}
	return Credential{
		Provider: provider, Label: label, SealedSecret: append([]byte(nil), sealed...),
		SecretLast4: last4, BaseURL: baseURL, Models: append([]string(nil), models...), Status: StatusUnverified, CreatedBy: strings.TrimSpace(createdBy),
	}, nil
}

// ValidateEndpointConfig checks the endpoint fields for provider: only
// openai_compatible takes them, and then they are required.
func ValidateEndpointConfig(provider Provider, baseURL string, models []string) (string, []string, error) {
	if provider == ProviderOpenAICompatible {
		return ValidateOpenAICompatibleConfig(baseURL, models)
	}
	if strings.TrimSpace(baseURL) != "" || len(models) != 0 {
		return "", nil, fmt.Errorf("%w: base_url and models are only supported by openai_compatible", ErrInvalid)
	}
	return baseURL, models, nil
}

// ValidateOpenAICompatibleConfig validates and normalizes the only
// organization-controlled outbound endpoint. The dial-time guard remains the
// authority for SSRF protection; this keeps malformed endpoint configuration
// out of storage.
func ValidateOpenAICompatibleConfig(baseURL string, models []string) (string, []string, error) {
	parsed, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || parsed.Scheme != "https" || !parsed.IsAbs() || parsed.Host == "" || parsed.Hostname() == "" ||
		parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", nil, fmt.Errorf("%w: base_url must be an absolute https URL without userinfo, query, or fragment", ErrInvalid)
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	if parsed.Path == "/" {
		parsed.Path = ""
	}
	if len(models) == 0 || len(models) > 20 {
		return "", nil, fmt.Errorf("%w: models must contain 1 to 20 entries", ErrInvalid)
	}
	out := make([]string, 0, len(models))
	seen := make(map[string]struct{}, len(models))
	for _, model := range models {
		model = strings.TrimSpace(model)
		if model == "" || len([]rune(model)) > 200 {
			return "", nil, fmt.Errorf("%w: model ids must be non-empty and at most 200 characters", ErrInvalid)
		}
		if _, ok := seen[model]; ok {
			return "", nil, fmt.Errorf("%w: duplicate model %q", ErrInvalid, model)
		}
		seen[model] = struct{}{}
		out = append(out, model)
	}
	return parsed.String(), out, nil
}

func Last4(secret string) string {
	runes := []rune(strings.TrimSpace(secret))
	if len(runes) <= 4 {
		return string(runes)
	}
	return string(runes[len(runes)-4:])
}

// RejectedError is a call the provider refused with the organization's own
// key. There is no fallback to platform keys, so the user has to fix the key.
type RejectedError struct {
	Provider string
	Label    string
	Err      error
}

func (e *RejectedError) Error() string {
	return "organization " + e.Provider + " credential \"" + e.Label + "\" was rejected"
}

func (e *RejectedError) Unwrap() error { return e.Err }
