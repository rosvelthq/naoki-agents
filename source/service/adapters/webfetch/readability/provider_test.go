package readability

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"naokiagents/service/core/ports/output"
)

func TestFetch_BlocksRedirectToPrivate(t *testing.T) {
	p := New()
	p.httpClient.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host == "example.com" {
			return &http.Response{
				StatusCode: http.StatusFound,
				Header:     http.Header{"Location": []string{"http://127.0.0.1/secret"}},
				Body:       io.NopCloser(strings.NewReader("")),
				Request:    req,
			}, nil
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("ok")), Request: req}, nil
	})
	_, err := p.Fetch(context.Background(), output.WebFetchInput{URL: "https://example.com/start"})
	if err == nil {
		t.Fatal("expected redirect block error")
	}
	if !strings.Contains(err.Error(), "blocked") {
		t.Fatalf("err = %v", err)
	}
}

func TestFetch_HTMLExtraction(t *testing.T) {
	p := New()
	p.httpClient = &http.Client{
		Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: 200,
				Header:     http.Header{"Content-Type": []string{"text/html; charset=utf-8"}},
				Body:       io.NopCloser(strings.NewReader(`<html><head><title>Hi</title><style>.x{}</style></head><body><script>1</script>Hello <b>world</b></body></html>`)),
				Request:    &http.Request{URL: mustURL("https://example.com/final")},
			}, nil
		}),
	}
	got, err := p.Fetch(context.Background(), output.WebFetchInput{
		URL:      "https://example.com/start",
		MaxChars: 1000,
	})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if got.Title != "Hi" {
		t.Fatalf("title = %q, want Hi", got.Title)
	}
	if got.Source != "html_strip" {
		t.Fatalf("source = %q, want html_strip", got.Source)
	}
	if got.Content == "" {
		t.Fatal("content should not be empty")
	}
	if got.FinalURL != "https://example.com/final" {
		t.Fatalf("final url = %q", got.FinalURL)
	}
}

type roundTripFunc func(req *http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func mustURL(raw string) *url.URL {
	u, err := url.Parse(raw)
	if err != nil {
		panic(err)
	}
	return u
}
