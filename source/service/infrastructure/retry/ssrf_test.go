package retry

import (
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
)

func TestSSRFDialControl_DeniesNonPublicRanges(t *testing.T) {
	for _, address := range []string{
		"127.0.0.1", "10.0.0.1", "172.16.0.1", "192.168.0.1", "169.254.169.254",
		"100.64.0.1", "0.0.0.0", "224.0.0.1", "::1", "fc00::1", "fe80::1", "::ffff:127.0.0.1",
	} {
		t.Run(address, func(t *testing.T) {
			if err := ssrfDialControl("tcp", net.JoinHostPort(address, "443"), nil); err == nil {
				t.Fatal("expected denied address")
			}
		})
	}
	if err := ssrfDialControl("tcp", "8.8.8.8:443", nil); err != nil {
		t.Fatalf("public address rejected: %v", err)
	}
}

func TestNewSSRFGuardedHTTPClient_RefusesRedirects(t *testing.T) {
	client := NewSSRFGuardedHTTPClient()
	client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusFound,
			Header:     http.Header{"Location": []string{"https://example.com/next"}},
			Body:       io.NopCloser(strings.NewReader("")),
			Request:    req,
		}, nil
	})
	resp, err := client.Get("https://example.com/start")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("status = %d, expected un-followed redirect", resp.StatusCode)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }
