// Package helpers holds package-local mechanics for Supabase integration sync.
package helpers

import (
	"regexp"
	"strings"
)

// ParentConfigSpec is one Management API document to mirror from parent → branch.
// Matches Supabase's official project config sync script (Auth, Realtime, Pooler,
// Postgres, PostgREST, Storage).
type ParentConfigSpec struct {
	Name   string
	Get    string
	Method string
	Update string
}

// ParentConfigSpecs is the mirror set applied after a ticket branch is healthy.
var ParentConfigSpecs = []ParentConfigSpec{
	{Name: "auth", Get: "/config/auth", Method: "PATCH", Update: "/config/auth"},
	{Name: "realtime", Get: "/config/realtime", Method: "PATCH", Update: "/config/realtime"},
	{Name: "database_pooler", Get: "/config/database/pooler", Method: "PATCH", Update: "/config/database/pooler"},
	{Name: "database_postgres", Get: "/config/database/postgres", Method: "PUT", Update: "/config/database/postgres"},
	{Name: "postgrest", Get: "/postgrest", Method: "PATCH", Update: "/postgrest"},
	{Name: "storage", Get: "/config/storage", Method: "PATCH", Update: "/config/storage"},
}

var (
	authSecretKeyRE = regexp.MustCompile(`(?i)(_secrets?$|^smtp_|^sms_messagebird_|^sms_textlocal_|^sms_twilio_|^sms_vonage_|^sms_test_otp|hook_mfa_verification_attempt_|hook_password_verification_attempt_|passkey|web_?authn)`)
)

var authDropExact = map[string]struct{}{
	"rate_limit_email_sent":      {},
	"rate_limit_sms_sent":        {},
	"security_captcha_secret":    {},
	"nimbus_oauth_client_secret": {},
	"db_max_pool_size":           {},
	"db_max_pool_size_unit":      {},
	"api_max_request_duration":   {},
	"sessions_single_per_user":   {},
	"sessions_tags":              {},
}

// TransformParentConfig prepares a GET payload for PATCH/PUT onto the branch.
// Returns nil when there is nothing safe to apply.
func TransformParentConfig(name string, source map[string]any) map[string]any {
	switch name {
	case "auth":
		return transformAuth(source)
	case "database_pooler":
		return transformDatabasePooler(source)
	case "postgrest":
		return dropNulls(source)
	case "storage":
		return transformStorage(source)
	default:
		return dropNulls(source)
	}
}

func transformAuth(source map[string]any) map[string]any {
	if len(source) == 0 {
		return nil
	}
	out := make(map[string]any, len(source))
	for key, value := range source {
		if value == nil {
			continue
		}
		if _, drop := authDropExact[key]; drop {
			continue
		}
		if authSecretKeyRE.MatchString(key) {
			continue
		}
		if s, ok := value.(string); ok && strings.TrimSpace(s) == "" {
			continue
		}
		out[key] = value
	}
	return out
}

func transformDatabasePooler(source map[string]any) map[string]any {
	out := map[string]any{}
	if v, ok := source["default_pool_size"]; ok && v != nil {
		out["default_pool_size"] = v
	}
	if v, ok := source["pool_mode"]; ok && v != nil {
		out["pool_mode"] = v
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func transformStorage(source map[string]any) map[string]any {
	out := dropNulls(source)
	delete(out, "capabilities")
	delete(out, "migrationVersion")
	delete(out, "databasePoolMode")
	delete(out, "features")
	if len(out) == 0 {
		return nil
	}
	return out
}

func dropNulls(source map[string]any) map[string]any {
	if len(source) == 0 {
		return nil
	}
	out := make(map[string]any, len(source))
	for key, value := range source {
		if value == nil {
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
