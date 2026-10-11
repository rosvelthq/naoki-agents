package safenet

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestCheckHost_BlocksLoopback(t *testing.T) {
	if err := CheckHost(context.Background(), "127.0.0.1"); !errors.Is(err, ErrBlockedHost) {
		t.Fatalf("err = %v, want ErrBlockedHost", err)
	}
}

func TestCheckRequestURL_BlocksPrivateScheme(t *testing.T) {
	if err := CheckRequestURL(context.Background(), "file:///etc/passwd"); err == nil {
		t.Fatal("expected error")
	}
}

func TestClient_BlocksRedirectToPrivate(t *testing.T) {
	client := Client(5 * time.Second)
	client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host == "example.com" {
			return &http.Response{
				StatusCode: http.StatusFound,
				Header:     http.Header{"Location": []string{"http://127.0.0.1/secret"}},
				Body:       io.NopCloser(strings.NewReader("")),
				Request:    req,
			}, nil
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader("ok")),
			Request:    req,
		}, nil
	})

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://example.com/", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.Do(req)
	if err == nil {
		t.Fatal("expected redirect block error")
	}
	if !errors.Is(err, ErrBlockedHost) && !strings.Contains(err.Error(), "blocked host") {
		t.Fatalf("err = %v", err)
	}
}

type roundTripFunc func(req *http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }
