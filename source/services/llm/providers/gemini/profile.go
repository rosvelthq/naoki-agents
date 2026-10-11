package gemini

import (
	"fmt"
	"strings"
)

// EndpointMode selects Express vs regional Vertex generateContent wiring.
type EndpointMode string

const (
	ModeExpress  EndpointMode = "express"
	ModeRegional EndpointMode = "regional"
)

// EndpointProfile holds URL + path quirks for one Gemini wire family profile.
type EndpointProfile struct {
	Mode     EndpointMode
	BaseURL  string
	Project  string
	Location string
}

// ResolveProfile picks express (API key) or regional (PROJECT+LOCATION).
// Regional wins when both Project and Location are set.
// Location "global" uses https://aiplatform.googleapis.com (not global-aiplatform…).
func ResolveProfile(cfg Config) (EndpointProfile, error) {
	project := strings.TrimSpace(cfg.Project)
	location := strings.TrimSpace(cfg.Location)
	if project != "" && location != "" {
		base := strings.TrimSpace(cfg.BaseURL)
		if base == "" || isExpressHost(base) {
			base = regionalHost(location)
		}
		return EndpointProfile{
			Mode:     ModeRegional,
			BaseURL:  strings.TrimRight(base, "/"),
			Project:  project,
			Location: location,
		}, nil
	}
	if project != "" || location != "" {
		return EndpointProfile{}, fmt.Errorf("gemini: PROJECT and LOCATION are both required for regional mode")
	}
	base := strings.TrimSpace(cfg.BaseURL)
	if base == "" {
		base = DefaultConfig().BaseURL
	}
	return EndpointProfile{
		Mode:    ModeExpress,
		BaseURL: strings.TrimRight(base, "/"),
	}, nil
}

func regionalHost(location string) string {
	if strings.EqualFold(strings.TrimSpace(location), "global") {
		return "https://aiplatform.googleapis.com"
	}
	return fmt.Sprintf("https://%s-aiplatform.googleapis.com", location)
}

func isExpressHost(baseURL string) bool {
	host := strings.ToLower(strings.TrimSpace(baseURL))
	host = strings.TrimPrefix(host, "https://")
	host = strings.TrimPrefix(host, "http://")
	host = strings.Split(host, "/")[0]
	return host == "aiplatform.googleapis.com"
}

// GenerateContentPath embeds the model in the Vertex REST path.
func (p EndpointProfile) GenerateContentPath(model string) string {
	switch p.Mode {
	case ModeRegional:
		return fmt.Sprintf(
			"/v1/projects/%s/locations/%s/publishers/google/models/%s:generateContent",
			p.Project, p.Location, model,
		)
	default:
		return "/v1/publishers/google/models/" + model + ":generateContent"
	}
}
