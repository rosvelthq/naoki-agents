package supabase

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestEnsureBucketTreatsSupabaseLocalBadRequestNotFoundAsMissing(t *testing.T) {
	var sawCreate bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/storage/v1/bucket/org_1":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"statusCode":"404","error":"Bucket not found","message":"Bucket not found"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/storage/v1/bucket":
			sawCreate = true
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	store, err := New(Config{SupabaseURL: server.URL, SecretKey: "secret"})
	if err != nil {
		t.Fatal(err)
	}

	if err := store.EnsureBucket(context.Background(), "org_1"); err != nil {
		t.Fatalf("EnsureBucket: %v", err)
	}
	if !sawCreate {
		t.Fatal("expected missing bucket response to trigger create")
	}
}
