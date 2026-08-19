// Package library holds package-local mechanics for Supabase integration sync.
package library

import "strings"

// ParentConfigSpec is one Management API document copied from parent → branch.
type ParentConfigSpec struct {
	Name   string
	Get    string
	Method string
	Update string
}

// ParentConfigSpecs is the only mirror applied after a ticket branch is healthy:
// Auth OTP / magic-link templates. Other documents (Realtime, Pooler, Postgres,
// PostgREST, Storage) are not copied — OAuth cannot write several of them on
// preview projects, and they are not required for a ticket preview.
var ParentConfigSpecs = []ParentConfigSpec{
	{Name: "auth", Get: "/config/auth", Method: "PATCH", Update: "/config/auth"},
}

// TransformParentConfig prepares a GET payload for PATCH onto the branch.
// Returns nil when there is nothing safe to apply.
func TransformParentConfig(name string, source map[string]any) map[string]any {
	if name != "auth" {
		return nil
	}
	return transformAuthOTP(source)
}

func transformAuthOTP(source map[string]any) map[string]any {
	if len(source) == 0 {
		return nil
	}
	out := make(map[string]any)
	for key, value := range source {
		if value == nil || !isAuthOTPKey(key) {
			continue
		}
		if s, ok := value.(string); ok && strings.TrimSpace(s) == "" {
			continue
		}
		out[key] = value
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func isAuthOTPKey(key string) bool {
	k := strings.ToLower(key)
	switch {
	case strings.HasPrefix(k, "mailer_otp"):
		return true
	case strings.HasPrefix(k, "mailer_templates_"):
		return true
	case k == "external_email_enabled":
		return true
	default:
		return false
	}
}
