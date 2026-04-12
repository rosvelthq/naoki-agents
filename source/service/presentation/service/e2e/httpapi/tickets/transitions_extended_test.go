//go:build integration

package tickets

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"naokiagents/service/presentation/service/e2e/internal/httpclient"
	"naokiagents/service/presentation/service/e2e/internal/integration"
)

// Step 31 / route 24: extended legal transition matrix + unknown ticket on POST transition.

func transitionTo(t *testing.T, baseURL, token, orgID, ticketID, status string) ticketSummaryDTO {
	t.Helper()
	body := fmt.Sprintf(`{"status":%q}`, status)
	res := httpclient.JSONRequest(t, http.MethodPost, baseURL+"/v1/tickets/"+ticketID+"/transition", strings.NewReader(body), token, orgID)
	b := httpclient.ReadBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("transition to %s: status = %d, body = %s", status, res.StatusCode, b)
	}
	out := httpclient.DecodeJSON[ticketSummaryDTO](t, b)
	if out.Status != status {
		t.Fatalf("transition response status = %q, want %q", out.Status, status)
	}
	return out
}

func errorJSON(t *testing.T, b []byte) string {
	t.Helper()
	var env struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(b, &env); err != nil {
		t.Fatalf("decode error json: %v", err)
	}
	return env.Error
}

// L1: BACKLOG → TODO → DOING → REVIEWING → DONE (forward path from status.go).

func TestHTTPAPI_Tickets_L1_Transition_ForwardChain(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("trx-fwd-%d", time.Now().UnixNano()))
	_, trackerID := createProjectAndTrackerID(t, srv.URL, sess.AccessToken, orgID)

	name := fmt.Sprintf("ticket-fwd-%d", time.Now().UnixNano())
	ticketID := createTicket(t, srv.URL, sess.AccessToken, orgID, trackerID, name, "d")

	transitionTo(t, srv.URL, sess.AccessToken, orgID, ticketID, "TODO")
	transitionTo(t, srv.URL, sess.AccessToken, orgID, ticketID, "DOING")
	transitionTo(t, srv.URL, sess.AccessToken, orgID, ticketID, "REVIEWING")
	transitionTo(t, srv.URL, sess.AccessToken, orgID, ticketID, "DONE")

	res := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/tickets/"+ticketID, nil, sess.AccessToken, orgID)
	got := httpclient.DecodeJSON[ticketDTO](t, httpclient.ReadBody(t, res))
	if res.StatusCode != http.StatusOK || got.Status != "DONE" {
		t.Fatalf("final GET: status=%d %+v", res.StatusCode, got)
	}
}

// L1: TODO → BLOCKED → TODO (blocked path).

func TestHTTPAPI_Tickets_L1_Transition_BlockedLoop(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("trx-blk-%d", time.Now().UnixNano()))
	_, trackerID := createProjectAndTrackerID(t, srv.URL, sess.AccessToken, orgID)

	name := fmt.Sprintf("ticket-blk-%d", time.Now().UnixNano())
	ticketID := createTicket(t, srv.URL, sess.AccessToken, orgID, trackerID, name, "d")

	transitionTo(t, srv.URL, sess.AccessToken, orgID, ticketID, "TODO")
	transitionTo(t, srv.URL, sess.AccessToken, orgID, ticketID, "BLOCKED")
	transitionTo(t, srv.URL, sess.AccessToken, orgID, ticketID, "TODO")

	res := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/tickets/"+ticketID, nil, sess.AccessToken, orgID)
	got := httpclient.DecodeJSON[ticketDTO](t, httpclient.ReadBody(t, res))
	if res.StatusCode != http.StatusOK || got.Status != "TODO" {
		t.Fatalf("final GET: status=%d %+v", res.StatusCode, got)
	}
}

// L1: transition to the same status as current (noop) — expect 200 and stable summary.

func TestHTTPAPI_Tickets_L1_Transition_NoopSameStatus(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("trx-noop-%d", time.Now().UnixNano()))
	_, trackerID := createProjectAndTrackerID(t, srv.URL, sess.AccessToken, orgID)

	name := fmt.Sprintf("ticket-noop-%d", time.Now().UnixNano())
	ticketID := createTicket(t, srv.URL, sess.AccessToken, orgID, trackerID, name, "d")

	transitionTo(t, srv.URL, sess.AccessToken, orgID, ticketID, "TODO")

	body := `{"status":"TODO"}`
	res := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/tickets/"+ticketID+"/transition", strings.NewReader(body), sess.AccessToken, orgID)
	b := httpclient.ReadBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("noop transition: status = %d, body = %s", res.StatusCode, b)
	}
	out := httpclient.DecodeJSON[ticketSummaryDTO](t, b)
	if out.ID != ticketID || out.Status != "TODO" {
		t.Fatalf("noop response = %+v, want id=%s status=TODO", out, ticketID)
	}
}

// L4: POST transition for a valid UUID that does not exist in the DB.

func TestHTTPAPI_Tickets_L4_TransitionUnknownTicket(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("trx-404-%d", time.Now().UnixNano()))

	unknown := "77777777-7777-4777-8777-777777777777"
	res := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/tickets/"+unknown+"/transition", strings.NewReader(`{"status":"TODO"}`), sess.AccessToken, orgID)
	b := httpclient.ReadBody(t, res)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("unknown ticket transition: status = %d, body = %s", res.StatusCode, b)
	}
	msg := errorJSON(t, b)
	want := fmt.Sprintf("ticket not found: %s", unknown)
	if msg != want {
		t.Fatalf("error = %q, want %q", msg, want)
	}
}
