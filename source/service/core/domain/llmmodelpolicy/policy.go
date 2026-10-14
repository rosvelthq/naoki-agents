// Package llmmodelpolicy is an organization's copy of the platform model
// catalog: which models its turns may run on and the default per purpose.
package llmmodelpolicy

import (
	"errors"
	"fmt"
	"strings"
)

type Purpose string

const (
	PurposeChat    Purpose = "chat"
	PurposeSession Purpose = "session"
	PurposeAgentic Purpose = "agentic"
)

var Purposes = []Purpose{PurposeChat, PurposeSession, PurposeAgentic}

func (p Purpose) IsValid() bool {
	switch p {
	case PurposeChat, PurposeSession, PurposeAgentic:
		return true
	default:
		return false
	}
}

const MaxDisplayName = 80

var (
	ErrInvalid                 = errors.New("invalid model policy")
	ErrModelNotEnabled         = errors.New("model not enabled for this organization")
	ErrDefaultModelUnavailable = errors.New("default model has no key on this workspace")
)

// DefaultModelUnavailableError reports a default that cannot route on this
// workspace because its provider has no usable key.
type DefaultModelUnavailableError struct {
	Model string
}

func (e *DefaultModelUnavailableError) Error() string {
	return fmt.Sprintf("%s has no key on this workspace. Add one in Settings → LLM keys or pick another default.", e.Model)
}

func (e *DefaultModelUnavailableError) Is(target error) bool {
	return target == ErrDefaultModelUnavailable
}

// Model is one entry of the organization's catalog copy. ID is the platform
// catalog id, provider/model (gemini/gemini-3.6-flash).
type Model struct {
	ID          string
	DisplayName string
	Enabled     bool
}

type Policy struct {
	Models   []Model
	Defaults map[Purpose]string
	// Declared lists the model ids the organization's OpenAI-compatible key
	// declares. It is not stored with the policy; the caller fills it.
	Declared []string
}

// Configured reports whether the organization customized its catalog. An
// unconfigured policy allows every model, which is the behavior before L5.
func (p Policy) Configured() bool { return len(p.Models) > 0 }

// Find matches a requested model in any routing form (gemini-3.6-flash,
// gemini/gemini-3.6-flash, GEMINI:gemini-3.6-flash/3.6) to its entry. Policy
// is about the model, not the platform connection that serves it, so the
// model part decides; an exact provider match wins when two providers share a
// model name.
func (p Policy) Find(requested string) (Model, bool) {
	if isCustomID(requested) {
		for i := range p.Models {
			if NormalizeID(p.Models[i].ID) == NormalizeID(requested) {
				return p.Models[i], true
			}
		}
		return Model{}, false
	}
	provider, model := splitModel(requested)
	if model == "" {
		return Model{}, false
	}
	var fallback *Model
	for i := range p.Models {
		entryProvider, entryModel := splitModel(p.Models[i].ID)
		if entryModel != model {
			continue
		}
		if provider == "" || entryProvider == provider {
			return p.Models[i], true
		}
		if fallback == nil {
			fallback = &p.Models[i]
		}
	}
	if fallback != nil {
		return *fallback, true
	}
	return Model{}, false
}

func (p Policy) Allows(requested string) bool {
	if isCustomID(requested) {
		// A custom model exists only while the organization's key declares
		// it; declared, it is allowed until an admin switches it off.
		if !p.declares(requested) {
			return false
		}
		m, ok := p.Find(requested)
		return !ok || m.Enabled
	}
	if !p.Configured() {
		return true
	}
	m, ok := p.Find(requested)
	return ok && m.Enabled
}

func (p Policy) declares(id string) bool {
	model := strings.TrimSpace(NormalizeID(id)[len("custom/"):])
	for _, declared := range p.Declared {
		if strings.TrimSpace(declared) == model {
			return true
		}
	}
	return false
}

// Resolve picks the model a turn runs on: the requested one if enabled, else
// the organization default for purpose, else the process default if enabled,
// else the first enabled model. An empty result means "no model", which the
// caller reports as it always has.
func (p Policy) Resolve(requested string, purpose Purpose, processDefault string) (string, error) {
	requested = strings.TrimSpace(requested)
	processDefault = strings.TrimSpace(processDefault)
	if requested != "" {
		if !p.Allows(requested) {
			return "", ErrModelNotEnabled
		}
		return requested, nil
	}
	if !p.Configured() {
		return processDefault, nil
	}
	if d := strings.TrimSpace(p.Defaults[purpose]); d != "" && p.Allows(d) {
		return d, nil
	}
	if processDefault != "" && p.Allows(processDefault) {
		return processDefault, nil
	}
	for _, m := range p.Models {
		if m.Enabled {
			return m.ID, nil
		}
	}
	return "", ErrModelNotEnabled
}

// Validate checks a policy an admin is saving against the platform catalog ids.
func (p Policy) Validate(catalog map[string]bool) error {
	seen := map[string]bool{}
	enabled := map[string]bool{}
	for _, m := range p.Models {
		id := NormalizeID(m.ID)
		if !catalog[id] {
			return errors.Join(ErrInvalid, errors.New("unknown model "+m.ID))
		}
		if seen[id] {
			return errors.Join(ErrInvalid, errors.New("duplicate model "+m.ID))
		}
		if len([]rune(m.DisplayName)) > MaxDisplayName {
			return errors.Join(ErrInvalid, errors.New("display name too long for "+m.ID))
		}
		seen[id] = true
		enabled[id] = m.Enabled
	}
	for purpose, model := range p.Defaults {
		if !purpose.IsValid() {
			return errors.Join(ErrInvalid, errors.New("unknown purpose "+string(purpose)))
		}
		if model == "" {
			continue
		}
		if !enabled[NormalizeID(model)] {
			return errors.Join(ErrInvalid, errors.New("default "+string(purpose)+" must be an enabled model"))
		}
	}
	return nil
}

// ValidateDefaultAvailability ensures saved defaults can route on this
// workspace. Purpose order is stable so a request with several bad defaults
// always reports the same first model.
func (p Policy) ValidateDefaultAvailability(catalog Catalog) error {
	available := make(map[string]bool, len(catalog.Models))
	for _, model := range catalog.Models {
		available[NormalizeID(model.ID)] = model.Available
	}
	for _, purpose := range Purposes {
		model := p.Defaults[purpose]
		if model != "" && !available[NormalizeID(model)] {
			return &DefaultModelUnavailableError{Model: model}
		}
	}
	return nil
}

func isCustomID(id string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(id)), "custom/")
}

// splitModel returns the lowercased provider (may be empty) and model parts,
// dropping a trailing catalog release (…/0813).
func splitModel(s string) (provider, model string) {
	parts := strings.FieldsFunc(strings.ToLower(strings.TrimSpace(s)), func(r rune) bool { return r == '/' || r == ':' })
	switch len(parts) {
	case 0:
		return "", ""
	case 1:
		return "", parts[0]
	default:
		return parts[0], parts[1]
	}
}
