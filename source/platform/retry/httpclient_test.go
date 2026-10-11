package retry

import (
	"net/http"
	"testing"
	"time"
)

func TestNewHTTPClient_OmitsClientTimeout(t *testing.T) {
	c := NewHTTPClient(0)
	if c.Timeout != 0 {
		t.Fatalf("Client.Timeout = %s, want 0 (stream body must not be wall-clock capped)", c.Timeout)
	}
	tr, ok := c.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("Transport type = %T, want *http.Transport", c.Transport)
	}
	if tr.ResponseHeaderTimeout != defaultResponseHeaderTimeout {
		t.Fatalf("ResponseHeaderTimeout = %s, want %s", tr.ResponseHeaderTimeout, defaultResponseHeaderTimeout)
	}
}

func TestNewHTTPClient_CustomHeaderTimeout(t *testing.T) {
	c := NewHTTPClient(45 * time.Second)
	tr := c.Transport.(*http.Transport)
	if tr.ResponseHeaderTimeout != 45*time.Second {
		t.Fatalf("ResponseHeaderTimeout = %s, want 45s", tr.ResponseHeaderTimeout)
	}
}
