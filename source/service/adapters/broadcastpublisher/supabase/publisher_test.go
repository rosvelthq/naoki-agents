package supabase

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"naokiagents/service/core/domain/broadcastenvelope"
)

func TestNew_RequiresSupabaseURL(t *testing.T) {
	_, err := New(Config{SupabaseURL: "", PublishableKey: "anon", SecretKey: "secret"})
	if err == nil {
		t.Fatal("expected error for empty SupabaseURL")
	}
}

func TestNew_RequiresPublishableKey(t *testing.T) {
	_, err := New(Config{SupabaseURL: "http://localhost:54321", PublishableKey: "", SecretKey: "secret"})
	if err == nil {
		t.Fatal("expected error for empty PublishableKey")
	}
}

func TestNew_RequiresSecretKey(t *testing.T) {
	_, err := New(Config{SupabaseURL: "http://localhost:54321", PublishableKey: "anon", SecretKey: ""})
	if err == nil {
		t.Fatal("expected error for empty SecretKey")
	}
}

func TestNew_WhitespaceOnlyValuesRejected(t *testing.T) {
	if _, err := New(Config{SupabaseURL: "   ", PublishableKey: "anon", SecretKey: "secret"}); err == nil {
		t.Fatal("expected error for whitespace-only SupabaseURL")
	}
	if _, err := New(Config{SupabaseURL: "http://x", PublishableKey: "   ", SecretKey: "secret"}); err == nil {
		t.Fatal("expected error for whitespace-only PublishableKey")
	}
	if _, err := New(Config{SupabaseURL: "http://x", PublishableKey: "anon", SecretKey: "   "}); err == nil {
		t.Fatal("expected error for whitespace-only SecretKey")
	}
}

func TestPublish_PostsToBroadcastPath(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	p := mustNew(t, srv.URL)
	_ = p.Publish(context.Background(), "ticket:t-1", anyEnvelope("j-1"))

	if gotPath != broadcastPath {
		t.Errorf("path = %q, want %q", gotPath, broadcastPath)
	}
}

func TestPublish_UsesPostMethod(t *testing.T) {
	var gotMethod string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	p := mustNew(t, srv.URL)
	_ = p.Publish(context.Background(), "ticket:t-1", anyEnvelope("j-1"))

	if gotMethod != http.MethodPost {
		t.Errorf("method = %q, want POST", gotMethod)
	}
}

func TestPublish_SendsAuthorizationHeaderWithSecretKey(t *testing.T) {
	const secret = "test-secret-key"
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	p, _ := New(Config{SupabaseURL: srv.URL, PublishableKey: "anon", SecretKey: secret})
	_ = p.Publish(context.Background(), "ticket:t-1", anyEnvelope("j-1"))

	want := "Bearer " + secret
	if gotAuth != want {
		t.Errorf("Authorization = %q, want %q", gotAuth, want)
	}
}

func TestPublish_SendsAPIKeyHeaderWithSecretKey(t *testing.T) {
	const secret = "test-service-role-key"
	var gotAPIKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAPIKey = r.Header.Get("apikey")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	p, _ := New(Config{SupabaseURL: srv.URL, PublishableKey: "anon-key", SecretKey: secret})
	_ = p.Publish(context.Background(), "ticket:t-1", anyEnvelope("j-1"))

	if gotAPIKey != secret {
		t.Errorf("apikey = %q, want %q (service role)", gotAPIKey, secret)
	}
}

func TestPublish_AuthorizationAndAPIKeyUseServiceRole(t *testing.T) {
	var gotAuth, gotAPIKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotAPIKey = r.Header.Get("apikey")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	p, _ := New(Config{SupabaseURL: srv.URL, PublishableKey: "anon-key", SecretKey: "service-role-key"})
	_ = p.Publish(context.Background(), "ticket:t-1", anyEnvelope("j-1"))

	if gotAuth != "Bearer service-role-key" {
		t.Errorf("Authorization = %q, want Bearer service-role-key", gotAuth)
	}
	if gotAPIKey != "service-role-key" {
		t.Errorf("apikey = %q, want service-role-key", gotAPIKey)
	}
}

func TestPublish_SendsContentTypeJSON(t *testing.T) {
	var gotCT string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCT = r.Header.Get("Content-Type")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	p := mustNew(t, srv.URL)
	_ = p.Publish(context.Background(), "ticket:t-1", anyEnvelope("j-1"))

	if gotCT != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", gotCT)
	}
}

func TestPublish_BodyContainsSupabaseTopicEqualToChannel(t *testing.T) {
	body := captureBody(t, func(p *Publisher) {
		_ = p.Publish(context.Background(), "ticket:abc-123", anyEnvelope("j-1"))
	})

	if body.Entries[0].Channel != "ticket:abc-123" {
		t.Errorf("topic (channel) = %q, want ticket:abc-123", body.Entries[0].Channel)
	}
}

func TestPublish_BodyUsesSameKindAsEnvelopeAndSupabaseEventField(t *testing.T) {
	body := captureBody(t, func(p *Publisher) {
		env := anyEnvelope("j-1")
		env.Kind = broadcastenvelope.KindTicketJobUpdate
		_ = p.Publish(context.Background(), "ticket:t-1", env)
	})

	if body.Entries[0].Kind != broadcastenvelope.KindTicketJobUpdate {
		t.Errorf("broadcast kind filter = %q, want %q", body.Entries[0].Kind, broadcastenvelope.KindTicketJobUpdate)
	}
}

func TestPublish_NilDataBecomesEmptyObjectInEnvelope(t *testing.T) {
	body := captureBody(t, func(p *Publisher) {
		env := anyEnvelope("j-1")
		env.Data = nil
		_ = p.Publish(context.Background(), "ticket:t-1", env)
	})

	var decoded broadcastenvelope.Envelope
	if err := json.Unmarshal(body.Entries[0].EnvelopeBytes, &decoded); err != nil {
		t.Fatalf("unmarshal envelope: %v", err)
	}
	if string(decoded.Data) != "{}" {
		t.Errorf("envelope.data = %s, want {}", decoded.Data)
	}
}

func TestPublish_ForwardsEnvelopeData(t *testing.T) {
	body := captureBody(t, func(p *Publisher) {
		env := anyEnvelope("j-1")
		env.Data = json.RawMessage(`{"job_id":"j-99"}`)
		_ = p.Publish(context.Background(), "ticket:t-1", env)
	})

	var decoded broadcastenvelope.Envelope
	if err := json.Unmarshal(body.Entries[0].EnvelopeBytes, &decoded); err != nil {
		t.Fatalf("unmarshal envelope: %v", err)
	}
	var pl map[string]string
	if err := json.Unmarshal(decoded.Data, &pl); err != nil {
		t.Fatalf("unmarshal data: %v", err)
	}
	if pl["job_id"] != "j-99" {
		t.Errorf("data.job_id = %q, want j-99", pl["job_id"])
	}
}

func TestPublish_SendsExactlyOneEntry(t *testing.T) {
	body := captureBody(t, func(p *Publisher) {
		_ = p.Publish(context.Background(), "org:o-1", anyEnvelope("j-1"))
	})
	if len(body.Entries) != 1 {
		t.Errorf("entries count = %d, want 1", len(body.Entries))
	}
}

func TestPublish_MarksEntryPrivate(t *testing.T) {
	body := captureBody(t, func(p *Publisher) {
		_ = p.Publish(context.Background(), "tracker:trk-1", anyEnvelope("j-1"))
	})
	if !body.Entries[0].Private {
		t.Error("private = false, want true (workbench subscribes with private: true)")
	}
}

func TestPublish_ReturnsNilOn2xx(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	p := mustNew(t, srv.URL)
	if err := p.Publish(context.Background(), "ticket:t-1", anyEnvelope("j-1")); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestPublish_ReturnsErrorOn4xx(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	p := mustNew(t, srv.URL)
	err := p.Publish(context.Background(), "ticket:t-1", anyEnvelope("j-1"))
	if err == nil {
		t.Fatal("expected error on 4xx")
	}
}

func TestPublish_ReturnsErrorOn5xx(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	p := mustNew(t, srv.URL)
	err := p.Publish(context.Background(), "ticket:t-1", anyEnvelope("j-1"))
	if err == nil {
		t.Fatal("expected error on 5xx")
	}
}

func TestPublish_StripsTrailingSlashFromURL(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	p, _ := New(Config{SupabaseURL: srv.URL + "/", PublishableKey: "anon", SecretKey: "secret"})
	_ = p.Publish(context.Background(), "ticket:t-1", anyEnvelope("j-1"))

	if gotPath != broadcastPath {
		t.Errorf("path = %q, want %q (trailing slash not stripped)", gotPath, broadcastPath)
	}
}

func mustNew(t *testing.T, url string) *Publisher {
	t.Helper()
	p, err := New(Config{SupabaseURL: url, PublishableKey: "test-anon-key", SecretKey: "test-secret-key"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return p
}

func anyEnvelope(jobID string) broadcastenvelope.Envelope {
	return broadcastenvelope.Envelope{
		Channels: []string{"ticket:t-1"},
		ID:       "broadcast-test-envelope-id",
		Kind:     broadcastenvelope.KindTicketJobUpdate,
		Data:     json.RawMessage(`{"job_id":"` + jobID + `"}`),
	}
}

type capturedBody struct {
	Entries []struct {
		Channel       string          `json:"topic"`
		Kind          string          `json:"event"`
		EnvelopeBytes json.RawMessage `json:"payload"`
		Private       bool            `json:"private"`
	} `json:"messages"`
}

func captureBody(t *testing.T, fn func(*Publisher)) capturedBody {
	t.Helper()
	var raw []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	p := mustNew(t, srv.URL)
	fn(p)

	var body capturedBody
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("unmarshal request body: %v\nbody: %s", err, raw)
	}
	return body
}
