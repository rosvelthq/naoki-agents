package mcpserver

import "testing"

func TestNewValidatesNameAndURL(t *testing.T) {
	cases := []struct {
		name    string
		slug    string
		url     string
		wantErr bool
	}{
		{"ok", "my-api", "https://mcp.example.com/", false},
		{"upper name", "MyApi", "https://mcp.example.com/", true},
		{"leading dash", "-api", "https://mcp.example.com/", true},
		{"http not https", "api", "http://mcp.example.com/", true},
		{"empty url", "api", "", true},
		{"no host", "api", "https:///path", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := New("org", c.slug, c.url, "", true, false, false, nil)
			if (err != nil) != c.wantErr {
				t.Fatalf("New(%q,%q) err=%v wantErr=%v", c.slug, c.url, err, c.wantErr)
			}
		})
	}
}

func TestComputeStatus(t *testing.T) {
	static := MCPServer{Headers: map[string]string{"X-Api-Key": "secret://mcp/api/X-Api-Key"}}
	withAuth := MCPServer{Headers: map[string]string{"Authorization": "secret://mcp/api/Authorization"}}

	cases := []struct {
		name string
		s    MCPServer
		conn *ConnectionFacts
		want Status
	}{
		{"no connection", static, nil, StatusStatic},
		{"discovery no token", static, &ConnectionFacts{HasDiscovery: true}, StatusNeedsAuthorization},
		{"discovery live token", static, &ConnectionFacts{HasDiscovery: true, HasLiveToken: true}, StatusConnected},
		{"discovery + static auth conflict", withAuth, &ConnectionFacts{HasDiscovery: true}, StatusNeedsAttention},
		{"no discovery", static, &ConnectionFacts{}, StatusStatic},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ComputeStatus(c.s, c.conn); got != c.want {
				t.Fatalf("ComputeStatus = %q, want %q", got, c.want)
			}
		})
	}
}
