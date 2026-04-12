package httputil_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
)

// ---------------------------------------------------------------------------
// WriteJSON
// ---------------------------------------------------------------------------

func TestWriteJSON_Success(t *testing.T) {
	rec := httptest.NewRecorder()
	data := map[string]string{"key": "value"}

	httputil.WriteJSON(rec, http.StatusOK, data)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want %q", ct, "application/json")
	}

	var got map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if got["key"] != "value" {
		t.Errorf("body key = %q, want %q", got["key"], "value")
	}
}

func TestWriteJSON_CustomStatus(t *testing.T) {
	rec := httptest.NewRecorder()
	httputil.WriteJSON(rec, http.StatusCreated, map[string]string{"id": "1"})

	if rec.Code != http.StatusCreated {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusCreated)
	}
}

func TestWriteJSON_MarshalError(t *testing.T) {
	rec := httptest.NewRecorder()
	// channels cannot be marshalled to JSON
	httputil.WriteJSON(rec, http.StatusOK, make(chan int))

	// Header is already sent, so status is still 200
	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

// ---------------------------------------------------------------------------
// WriteError
// ---------------------------------------------------------------------------

func TestWriteError(t *testing.T) {
	rec := httptest.NewRecorder()
	httputil.WriteError(rec, http.StatusBadRequest, "bad input")

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}

	var got httputil.ErrorResponse
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if got.Error != "bad input" {
		t.Errorf("error = %q, want %q", got.Error, "bad input")
	}
}

func TestWriteError_InternalServerError(t *testing.T) {
	rec := httptest.NewRecorder()
	httputil.WriteError(rec, http.StatusInternalServerError, "something went wrong")

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}

// ---------------------------------------------------------------------------
// DecodeBody
// ---------------------------------------------------------------------------

func TestDecodeBody_Valid(t *testing.T) {
	body := strings.NewReader(`{"name":"alice","age":30}`)
	req := httptest.NewRequest(http.MethodPost, "/", body)

	var dst struct {
		Name string `json:"name"`
		Age  int    `json:"age"`
	}
	if err := httputil.DecodeBody(req, &dst); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dst.Name != "alice" {
		t.Errorf("Name = %q, want %q", dst.Name, "alice")
	}
	if dst.Age != 30 {
		t.Errorf("Age = %d, want %d", dst.Age, 30)
	}
}

func TestDecodeBody_EmptyBody(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(""))

	var dst map[string]any
	if err := httputil.DecodeBody(req, &dst); err == nil {
		t.Fatal("expected error for empty body, got nil")
	}
}

func TestDecodeBody_OversizedBody(t *testing.T) {
	// 2 MiB exceeds the 1 MiB limit
	big := strings.NewReader(strings.Repeat("x", 2*1024*1024))
	req := httptest.NewRequest(http.MethodPost, "/", big)

	var dst map[string]any
	if err := httputil.DecodeBody(req, &dst); err == nil {
		t.Fatal("expected error for oversized body, got nil")
	}
}

func TestDecodeBody_MalformedJSON(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{invalid"))

	var dst map[string]any
	if err := httputil.DecodeBody(req, &dst); err == nil {
		t.Fatal("expected error for malformed JSON, got nil")
	}
}

func TestDecodeBody_UnknownFields(t *testing.T) {
	body := strings.NewReader(`{"name":"alice","extra":"field"}`)
	req := httptest.NewRequest(http.MethodPost, "/", body)

	var dst struct {
		Name string `json:"name"`
	}
	if err := httputil.DecodeBody(req, &dst); err == nil {
		t.Fatal("expected error for unknown fields, got nil")
	}
}

// ---------------------------------------------------------------------------
// PaginationFromRequest
// ---------------------------------------------------------------------------

func TestPaginationFromRequest_Defaults(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	offset, limit := httputil.PaginationFromRequest(req)
	if offset != 0 || limit != 20 {
		t.Errorf("offset=%d limit=%d, want offset=0 limit=20", offset, limit)
	}
}

func TestPaginationFromRequest_Custom(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/?offset=10&limit=5", nil)
	offset, limit := httputil.PaginationFromRequest(req)
	if offset != 10 || limit != 5 {
		t.Errorf("offset=%d limit=%d, want offset=10 limit=5", offset, limit)
	}
}

func TestPaginationFromRequest_LimitZeroUsesDefault(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/?limit=0", nil)
	_, limit := httputil.PaginationFromRequest(req)
	if limit != 20 {
		t.Errorf("limit = %d, want 20 (default)", limit)
	}
}

func TestPaginationFromRequest_LimitCappedAtMax(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/?limit=5000", nil)
	_, limit := httputil.PaginationFromRequest(req)
	if limit != 1000 {
		t.Errorf("limit = %d, want 1000", limit)
	}
}

func TestPaginationFromRequest_NegativeOffsetClamped(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/?offset=-5", nil)
	offset, _ := httputil.PaginationFromRequest(req)
	if offset != 0 {
		t.Errorf("offset = %d, want 0", offset)
	}
}
