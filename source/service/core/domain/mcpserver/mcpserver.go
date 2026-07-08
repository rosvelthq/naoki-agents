// Package mcpserver carries the organization-scoped MCP (Model Context
// Protocol) server records that let ticket agent loops and the assistant
// chat call tools on external MCP servers over streamable HTTP.
//
// Two concerns live here, with pure owners:
//
//   - [MCPServer] is 100% user intent: name, URL, description, enabled
//     flag, and static headers. Header values are always vault refs
//     ("secret://…"); the upsert use case auto-vaults literals so the
//     aggregate never holds cleartext.
//
//   - Status is NOT a field. It is a pure view computed from config plus
//     connection facts ([ComputeStatus]); nothing derived is persisted
//     (benchmark: Cursor/Claude Code/VS Code compute live status and
//     persist only config + tokens).
//
// This package is stdlib-only and does no I/O.
package mcpserver

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// nameRE constrains a server name to a slug usable both as a URL path
// segment and as the identifier the LLM references in mcp_* tool calls.
var nameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// MCPServer is an organization-scoped MCP server configuration — pure
// user intent. Never holds cleartext: Headers values are vault refs.
//
// Scope is not ownership: a server belongs to the org, and its visibility
// is a plain OR over two wildcards plus explicit project links (the link
// table lives behind the repository, not on the aggregate):
//
//   - IsOrgScoped   → usable in the assistant chat (no project needed).
//   - IsAllProjects → usable in every project (wildcard).
type MCPServer struct {
	ID             string
	OrganizationID string
	// Name is the slug ([a-z0-9-]) unique per organization; the LLM uses
	// it to address the server in mcp_list_tools / mcp_call_tool.
	Name string
	// URL is the streamable HTTP endpoint; https:// is required.
	URL string
	// Description is optional free text surfaced to the agent.
	Description string
	// Enabled gates whether the server is exposed to agent loops.
	Enabled bool
	// IsOrgScoped exposes the server to the assistant chat (org-wide, no
	// project context).
	IsOrgScoped bool
	// IsAllProjects exposes the server to every project (wildcard),
	// independent of explicit project links.
	IsAllProjects bool
	// Headers are static request headers. Persisted values are always
	// "secret://…" refs (the upsert use case vaults literals). Header
	// keys are case-insensitive per HTTP; kept verbatim here.
	Headers map[string]string
}

// New validates and normalizes user input into an MCPServer aggregate.
// It performs no I/O. Header values are taken as-is (ref vs literal is
// resolved by the use case, not the domain).
func New(orgID, name, rawURL, description string, enabled, isOrgScoped, isAllProjects bool, headers map[string]string) (MCPServer, error) {
	name = strings.TrimSpace(name)
	if !nameRE.MatchString(name) {
		return MCPServer{}, fmt.Errorf("invalid mcp server name %q: must match %s", name, nameRE.String())
	}
	if err := ValidateURL(rawURL); err != nil {
		return MCPServer{}, err
	}
	if headers == nil {
		headers = map[string]string{}
	}
	return MCPServer{
		OrganizationID: orgID,
		Name:           name,
		URL:            strings.TrimSpace(rawURL),
		Description:    strings.TrimSpace(description),
		Enabled:        enabled,
		IsOrgScoped:    isOrgScoped,
		IsAllProjects:  isAllProjects,
		Headers:        headers,
	}, nil
}

// ValidateURL enforces the transport invariant: a well-formed absolute
// https:// URL. SSRF (private-range denial) is a connect-time concern of
// the client adapter, not a static domain rule.
func ValidateURL(rawURL string) error {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return fmt.Errorf("mcp server url is required")
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("invalid mcp server url: %w", err)
	}
	if u.Scheme != "https" {
		return fmt.Errorf("mcp server url must be https, got %q", u.Scheme)
	}
	if u.Host == "" {
		return fmt.Errorf("mcp server url must include a host")
	}
	return nil
}

// Status is the computed connection state of a server. It is never
// persisted — [ComputeStatus] derives it at read time from config plus
// connection facts.
type Status string

const (
	// StatusStatic: no OAuth discovery recorded (headers-only or nothing).
	StatusStatic Status = "static"
	// StatusConnected: an OAuth connection with a live (or refreshable) token.
	StatusConnected Status = "connected"
	// StatusNeedsAuthorization: discovery present but no live token.
	StatusNeedsAuthorization Status = "needs_authorization"
	// StatusNeedsAttention: discovery present AND a static Authorization
	// header (conflict — OAuth does not auto-enable; the user decides).
	StatusNeedsAttention Status = "needs_attention"
)

// ConnectionFacts is the minimal projection of wsp_mcp_server_connections
// that ComputeStatus needs. It carries only facts (no derived state).
type ConnectionFacts struct {
	// HasDiscovery is true when RFC 9728 / AS metadata has been cached.
	HasDiscovery bool
	// HasLiveToken is true when an access token is present and either
	// unexpired or refreshable.
	HasLiveToken bool
}

// ComputeStatus is the pure status function: config + connection → status.
// conn may be nil (no connection row yet). See the package doc and the
// data-model reference for the truth table. It never dials the server;
// live truth (reachability, tool count) comes only from `inspect`.
func ComputeStatus(s MCPServer, conn *ConnectionFacts) Status {
	if conn == nil || !conn.HasDiscovery {
		return StatusStatic
	}
	if conn.HasLiveToken {
		return StatusConnected
	}
	if hasStaticAuthorization(s.Headers) {
		return StatusNeedsAttention
	}
	return StatusNeedsAuthorization
}

// hasStaticAuthorization reports whether a static "Authorization" header
// is configured (case-insensitive), which conflicts with OAuth ownership
// of that header.
func hasStaticAuthorization(headers map[string]string) bool {
	for k := range headers {
		if strings.EqualFold(k, "Authorization") {
			return true
		}
	}
	return false
}
