package memoryprofile_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"naokiagents/service/adapters/httpapi/platform/handlers/memoryprofile"
	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/core/application/services/memory/memorytest"
	"naokiagents/service/core/application/services/memory/usermemory"
	"naokiagents/service/core/domain/auth"
)

var (
	alice = memorytest.ID(1)
	bob   = memorytest.ID(2)
)

func newMux() *http.ServeMux {
	h := memoryprofile.NewHandler(usermemory.NewService(memorytest.NewUserNotes()))
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/me/memory", h.Get)
	mux.HandleFunc("PUT /v1/me/memory/profile", h.PutProfile)
	mux.HandleFunc("POST /v1/me/memory/notes", h.AddNote)
	mux.HandleFunc("DELETE /v1/me/memory/notes/{noteId}", h.DeleteNote)
	return mux
}

func do(t *testing.T, mux http.Handler, accountID, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if accountID != "" {
		req = req.WithContext(authctx.WithAccount(req.Context(), &auth.Account{ID: accountID}))
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

type memoryJSON struct {
	Profile map[string]*string `json:"profile"`
	Notes   []struct {
		ID        string `json:"id"`
		Body      string `json:"body"`
		Origin    string `json:"origin"`
		CreatedAt string `json:"createdAt"`
	} `json:"notes"`
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) memoryJSON {
	t.Helper()
	var m memoryJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return m
}

func TestGetEmptyMemoryHasTheContractShape(t *testing.T) {
	rec := do(t, newMux(), alice, http.MethodGet, "/v1/me/memory", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d %s", rec.Code, rec.Body)
	}
	want := `{"profile":{"technicalLevel":null,"details":null,"address":null,"language":null,"length":null},"notes":[]}`
	if got := strings.TrimSpace(rec.Body.String()); got != want {
		t.Fatalf("body = %s\nwant   %s", got, want)
	}
}

func TestPutProfileSetsAndClearsFields(t *testing.T) {
	mux := newMux()
	rec := do(t, mux, alice, http.MethodPut, "/v1/me/memory/profile",
		`{"technicalLevel":"NON_TECHNICAL","details":"WITH_DETAILS","address":"FORMAL","language":"es","length":"SHORT"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d %s", rec.Code, rec.Body)
	}
	p := decode(t, rec).Profile
	for field, want := range map[string]string{
		"technicalLevel": "NON_TECHNICAL", "details": "WITH_DETAILS", "address": "FORMAL", "language": "es", "length": "SHORT",
	} {
		if p[field] == nil || *p[field] != want {
			t.Fatalf("%s = %v, want %s", field, p[field], want)
		}
	}

	rec = do(t, mux, alice, http.MethodPut, "/v1/me/memory/profile", `{"address":null}`)
	p = decode(t, rec).Profile
	if rec.Code != http.StatusOK || p["address"] != nil || p["length"] == nil {
		t.Fatalf("status = %d, profile = %v", rec.Code, p)
	}
}

func TestPutProfileValidation(t *testing.T) {
	mux := newMux()
	cases := map[string]int{
		`{"details":"WITH_FILES"}`:                http.StatusUnprocessableEntity,
		`{"language":"a-very-long-language-tag"}`: http.StatusUnprocessableEntity,
		`{"mood":"happy"}`:                        http.StatusBadRequest,
		`{"length":5}`:                            http.StatusBadRequest,
		`not json`:                                http.StatusBadRequest,
	}
	for body, want := range cases {
		if rec := do(t, mux, alice, http.MethodPut, "/v1/me/memory/profile", body); rec.Code != want {
			t.Fatalf("%s: status = %d, want %d (%s)", body, rec.Code, want, rec.Body)
		}
	}
}

func TestNotesCapScrubAndOwnership(t *testing.T) {
	mux := newMux()
	rec := do(t, mux, alice, http.MethodPost, "/v1/me/memory/notes", `{"body":"Call me Sir"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d %s", rec.Code, rec.Body)
	}
	var created struct {
		ID, Body, Origin, CreatedAt string
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.ID == "" || created.Body != "Call me Sir" || created.Origin != "USER" || created.CreatedAt == "" {
		t.Fatalf("created = %+v", created)
	}

	if rec := do(t, mux, alice, http.MethodPost, "/v1/me/memory/notes", `{"body":"password=hunter2hunter2"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("secret: status = %d", rec.Code)
	}
	if rec := do(t, mux, alice, http.MethodPost, "/v1/me/memory/notes", `{"body":"`+strings.Repeat("x", 201)+`"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("201 chars: status = %d", rec.Code)
	}
	for i := 1; i < 10; i++ {
		if rec := do(t, mux, alice, http.MethodPost, "/v1/me/memory/notes", fmt.Sprintf(`{"body":"note %d"}`, i)); rec.Code != http.StatusCreated {
			t.Fatalf("note %d: status = %d", i, rec.Code)
		}
	}
	if rec := do(t, mux, alice, http.MethodPost, "/v1/me/memory/notes", `{"body":"eleventh"}`); rec.Code != http.StatusConflict {
		t.Fatalf("11th: status = %d", rec.Code)
	}

	// Bob cannot delete Alice's note, nor see it.
	if rec := do(t, mux, bob, http.MethodDelete, "/v1/me/memory/notes/"+created.ID, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("bob delete: status = %d", rec.Code)
	}
	if m := decode(t, do(t, mux, bob, http.MethodGet, "/v1/me/memory", "")); len(m.Notes) != 0 {
		t.Fatalf("bob sees %d notes", len(m.Notes))
	}
	if rec := do(t, mux, alice, http.MethodDelete, "/v1/me/memory/notes/"+created.ID, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("alice delete: status = %d", rec.Code)
	}
	if rec := do(t, mux, alice, http.MethodDelete, "/v1/me/memory/notes/garbage", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("malformed id: status = %d", rec.Code)
	}
	if m := decode(t, do(t, mux, alice, http.MethodGet, "/v1/me/memory", "")); len(m.Notes) != 9 {
		t.Fatalf("alice has %d notes, want 9", len(m.Notes))
	}
}

func TestWithoutAccountIsUnauthorized(t *testing.T) {
	if rec := do(t, newMux(), "", http.MethodGet, "/v1/me/memory", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", rec.Code)
	}
}
