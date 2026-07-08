// Package streamablehttp is the real [output.MCPProvider], backed by the
// official MCP Go SDK (github.com/modelcontextprotocol/go-sdk) over the
// streamable HTTP transport.
//
// Security (see docs/.../security): a connect-time SSRF guard via
// net.Dialer.Control denies loopback/RFC1918/link-local and requires
// https; header injection happens through a RoundTripper wrapper so the
// resolved cleartext headers are applied per request and never logged;
// errors are sanitized (host only — never headers or the full request)
// because tool errors reach the LLM and the activity feed.
package streamablehttp

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"naokiagents/service/core/ports/output"
)

const (
	clientName    = "naoki"
	clientVersion = "0.1.0"
	// maxTools caps rendered tools to avoid context flooding from a
	// hostile catalog.
	maxTools = 200
	// maxContentBytes caps concatenated tool content (defense in depth on
	// top of the meta-tool's TruncateContent).
	maxContentBytes = 256 * 1024
	dialTimeout     = 10 * time.Second
)

// Provider dials remote MCP servers. allowPrivate is the dev escape hatch
// (EXTERNALS:MCP:ALLOW_PRIVATE) that disables the private-range SSRF denial.
type Provider struct {
	allowPrivate bool
}

var _ output.MCPProvider = (*Provider)(nil)

// New returns a Provider. When allowPrivate is true the SSRF guard permits
// private/loopback targets (local dev only).
func New(allowPrivate bool) *Provider {
	return &Provider{allowPrivate: allowPrivate}
}

func (p *Provider) ListTools(ctx context.Context, ep output.MCPServerEndpoint) ([]output.MCPToolDescriptor, error) {
	session, err := p.connect(ctx, ep)
	if err != nil {
		return nil, err
	}
	defer session.Close()

	res, err := session.ListTools(ctx, nil)
	if err != nil {
		return nil, sanitizeErr(ep, "list tools", err)
	}

	out := make([]output.MCPToolDescriptor, 0, len(res.Tools))
	for _, t := range res.Tools {
		if len(out) >= maxTools {
			break
		}
		schema, _ := json.Marshal(t.InputSchema)
		out = append(out, output.MCPToolDescriptor{
			Name:        t.Name,
			Description: t.Description,
			InputSchema: schema,
		})
	}
	return out, nil
}

func (p *Provider) CallTool(ctx context.Context, ep output.MCPServerEndpoint, tool string, args json.RawMessage) (output.MCPToolResult, error) {
	session, err := p.connect(ctx, ep)
	if err != nil {
		return output.MCPToolResult{}, err
	}
	defer session.Close()

	var arguments any
	if len(args) > 0 {
		arguments = args
	}
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: arguments})
	if err != nil {
		return output.MCPToolResult{}, sanitizeErr(ep, "call tool", err)
	}

	return output.MCPToolResult{
		Content: concatContent(res.Content),
		IsError: res.IsError,
	}, nil
}

// connect builds an SSRF-guarded, header-injecting HTTP client and opens
// a session. The caller must Close the returned session.
func (p *Provider) connect(ctx context.Context, ep output.MCPServerEndpoint) (*mcp.ClientSession, error) {
	if !strings.HasPrefix(strings.ToLower(ep.URL), "https://") {
		return nil, fmt.Errorf("mcp %q: url must be https", ep.Name)
	}

	base := &http.Transport{
		DialContext: (&net.Dialer{
			Timeout: dialTimeout,
			Control: p.ssrfControl,
		}).DialContext,
		ForceAttemptHTTP2:   true,
		TLSHandshakeTimeout: dialTimeout,
	}
	httpClient := &http.Client{
		Transport: &headerRoundTripper{headers: ep.Headers, base: base},
	}

	client := mcp.NewClient(&mcp.Implementation{Name: clientName, Version: clientVersion}, nil)
	transport := &mcp.StreamableClientTransport{
		Endpoint:             ep.URL,
		HTTPClient:           httpClient,
		DisableStandaloneSSE: true,
	}
	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		return nil, sanitizeErr(ep, "connect", err)
	}
	return session, nil
}

// concatContent joins text blocks; non-text blocks become a placeholder.
// Truncation of the full result is done by the meta-tool.
func concatContent(content []mcp.Content) string {
	var b strings.Builder
	for _, c := range content {
		if b.Len() >= maxContentBytes {
			break
		}
		switch v := c.(type) {
		case *mcp.TextContent:
			b.WriteString(v.Text)
		default:
			fmt.Fprintf(&b, "[non-text content: %T]", c)
		}
	}
	s := b.String()
	if len(s) > maxContentBytes {
		s = s[:maxContentBytes]
	}
	return s
}

// sanitizeErr wraps an error with server name + host only — never the
// headers or the full request. The wrapped message reaches the LLM.
func sanitizeErr(ep output.MCPServerEndpoint, op string, err error) error {
	host := ep.URL
	if u := parseHost(ep.URL); u != "" {
		host = u
	}
	return fmt.Errorf("mcp %q %s (%s): %s", ep.Name, op, host, firstLine(err.Error()))
}

func parseHost(rawURL string) string {
	if i := strings.Index(rawURL, "://"); i >= 0 {
		rest := rawURL[i+3:]
		if j := strings.IndexAny(rest, "/?#"); j >= 0 {
			return rest[:j]
		}
		return rest
	}
	return ""
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
