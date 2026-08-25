package awslambda

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"unicode"
)

// AWS Cloud Map RegisterInstance IDs allow up to 64 characters: lowercase
// letters, digits, and hyphens. naoki-platform registers instances as
// {projectID}__{environmentName}.
const (
	cloudMapInstanceIDMaxLen = 64
	provisionerNameSeparator = "__"
)

func sanitizeEnvironmentName(projectID, name string) string {
	name = normalizeProvisionerName(name)
	if name == "" {
		name = "env"
	}
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return truncateWithHash(name, cloudMapInstanceIDMaxLen)
	}
	maxNameLen := cloudMapInstanceIDMaxLen - len(projectID) - len(provisionerNameSeparator)
	if maxNameLen < 1 {
		maxNameLen = 1
	}
	if len(name) <= maxNameLen {
		return name
	}
	return truncateWithHash(name, maxNameLen)
}

func normalizeProvisionerName(raw string) string {
	raw = strings.ToLower(strings.TrimSpace(raw))
	var b strings.Builder
	prevDash := false
	for _, r := range raw {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			prevDash = false
		case r == '-' || r == '_':
			if b.Len() > 0 && !prevDash {
				b.WriteByte('-')
				prevDash = true
			}
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if b.Len() > 0 && !prevDash {
				b.WriteByte('-')
				prevDash = true
			}
		default:
			if b.Len() > 0 && !prevDash {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

func truncateWithHash(name string, maxLen int) string {
	if maxLen <= 0 {
		return "env"
	}
	if len(name) <= maxLen {
		return name
	}
	sum := sha256.Sum256([]byte(name))
	suffix := fmt.Sprintf("-%x", sum[:4])
	if len(suffix) > maxLen {
		return suffix[len(suffix)-maxLen:]
	}
	keep := maxLen - len(suffix)
	if keep < 1 {
		return suffix
	}
	return name[:keep] + suffix
}
