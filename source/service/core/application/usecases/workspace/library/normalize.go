package helpers

import (
	"regexp"
	"strings"

	"naokiagents/service/core/domain/naokifile"
)

var tagNamePattern = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)

// NormalizeDraft repairs common LLM mistakes before validation (Docker-style
// TAG/IMAGE.NAME, missing COMPILER, required SETUP script).
func NormalizeDraft(nf naokifile.Naokifile, repoShortName string) naokifile.Naokifile {
	fallback := SanitizeIdent(repoShortName)
	if fallback == "" {
		fallback = "app"
	}

	if strings.TrimSpace(nf.Compiler) == "" {
		nf.Compiler = "1.0"
	}

	nf.Tag = SanitizeIdent(nf.Tag)
	if nf.Tag == "" || !tagNamePattern.MatchString(nf.Tag) {
		nf.Tag = fallback
	}

	nf.Image.Name = SanitizeIdent(nf.Image.Name)
	if nf.Image.Name == "" {
		nf.Image.Name = fallback
	}

	if nf.Workflows.Scripts == nil {
		nf.Workflows.Scripts = map[string]naokifile.Script{}
	}
	setup, ok := nf.Workflows.Scripts[naokifile.SetupScriptName]
	if !ok || len(setup.Steps) == 0 {
		nf.Workflows.Scripts[naokifile.SetupScriptName] = naokifile.Script{
			Steps: []naokifile.Step{{
				Run: "echo 'NAOKIFILE bootstrap placeholder — replace with project install steps'",
			}},
		}
	}

	return nf
}

// SanitizeIdent strips Docker ref noise (owner/repo:tag) down to a bare name.
func SanitizeIdent(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if i := strings.LastIndex(s, "/"); i >= 0 {
		s = s[i+1:]
	}
	if i := strings.Index(s, ":"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}
