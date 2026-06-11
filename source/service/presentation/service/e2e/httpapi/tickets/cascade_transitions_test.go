//go:build integration

package tickets

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"naokiagents/service/presentation/service/e2e/internal/httpclient"
	"naokiagents/service/presentation/service/e2e/internal/integration"
)

// Integration: cascade outcomes from a single transition (unblock, parent completion, downstream block).

func addRelation(t *testing.T, baseURL, token, orgID, fromTicketID, toTicketID, relType string) {
	t.Helper()
	body := fmt.Sprintf(`{"toTicketId":%q,"type":%q}`, toTicketID, relType)
	res := httpclient.JSONRequest(t, http.MethodPost, baseURL+"/v1/tickets/"+fromTicketID+"/relations", strings.NewReader(body), token, orgID)
	b := httpclient.ReadBody(t, res)
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("POST relation %s %s→%s: status = %d, body = %s", relType, fromTicketID, toTicketID, res.StatusCode, b)
	}
}

func getTicketStatus(t *testing.T, baseURL, token, orgID, ticketID string) string {
	t.Helper()
	res := httpclient.JSONRequest(t, http.MethodGet, baseURL+"/v1/tickets/"+ticketID, nil, token, orgID)
	b := httpclient.ReadBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET ticket %s: status = %d, body = %s", ticketID, res.StatusCode, b)
	}
	return httpclient.DecodeJSON[ticketDTO](t, b).Status
}

// Human BLOCKED (no agentic tag) does not auto-unblock when blockers reach DONE (IP-191 cascade guard).
func TestHTTPAPI_Tickets_CascadeUnblock_HumanBlockedStaysBlocked(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("casc-ub-%d", time.Now().UnixNano()))
	_, trackerID := createProjectAndTrackerID(t, srv.URL, sess.AccessToken, orgID)

	idB := createTicket(t, srv.URL, sess.AccessToken, orgID, trackerID, fmt.Sprintf("blocker-%d", time.Now().UnixNano()), "blocker")
	idA := createTicket(t, srv.URL, sess.AccessToken, orgID, trackerID, fmt.Sprintf("blocked-%d", time.Now().UnixNano()), "blocked")

	transitionTo(t, srv.URL, sess.AccessToken, orgID, idB, "TO_DO")
	transitionTo(t, srv.URL, sess.AccessToken, orgID, idA, "TO_DO")

	addRelation(t, srv.URL, sess.AccessToken, orgID, idA, idB, "BLOCKED_BY")

	transitionTo(t, srv.URL, sess.AccessToken, orgID, idA, "BLOCKED")

	transitionTo(t, srv.URL, sess.AccessToken, orgID, idB, "IN_PROGRESS")
	transitionTo(t, srv.URL, sess.AccessToken, orgID, idB, "IN_REVIEW")
	transitionTo(t, srv.URL, sess.AccessToken, orgID, idB, "DONE")

	if got := getTicketStatus(t, srv.URL, sess.AccessToken, orgID, idA); got != "BLOCKED" {
		t.Fatalf("dependent A after blocker DONE: status = %q, want BLOCKED (human block, no cascade unblock)", got)
	}
	if got := getTicketStatus(t, srv.URL, sess.AccessToken, orgID, idB); got != "DONE" {
		t.Fatalf("blocker B: status = %q, want DONE", got)
	}
}

// Y is BLOCKED_BY X only; transitioning X to BLOCKED moves Y to BLOCKED.
func TestHTTPAPI_Tickets_CascadeDownstreamBlock_DependentFollows(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("casc-dw-%d", time.Now().UnixNano()))
	_, trackerID := createProjectAndTrackerID(t, srv.URL, sess.AccessToken, orgID)

	idX := createTicket(t, srv.URL, sess.AccessToken, orgID, trackerID, fmt.Sprintf("blocker-x-%d", time.Now().UnixNano()), "x")
	idY := createTicket(t, srv.URL, sess.AccessToken, orgID, trackerID, fmt.Sprintf("dep-y-%d", time.Now().UnixNano()), "y")

	transitionTo(t, srv.URL, sess.AccessToken, orgID, idX, "TO_DO")
	transitionTo(t, srv.URL, sess.AccessToken, orgID, idY, "TO_DO")

	addRelation(t, srv.URL, sess.AccessToken, orgID, idY, idX, "BLOCKED_BY")

	transitionTo(t, srv.URL, sess.AccessToken, orgID, idX, "BLOCKED")

	if got := getTicketStatus(t, srv.URL, sess.AccessToken, orgID, idY); got != "BLOCKED" {
		t.Fatalf("dependent Y after X blocked: status = %q, want BLOCKED", got)
	}
	if got := getTicketStatus(t, srv.URL, sess.AccessToken, orgID, idX); got != "BLOCKED" {
		t.Fatalf("blocker X: status = %q, want BLOCKED", got)
	}
}

// Parent P in REVIEWING; children C1 and C2 are CHILD_OF P. Last child → DONE completes P when allowed.
func TestHTTPAPI_Tickets_CascadeParentDone_LastChildCompletesParent(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("casc-pd-%d", time.Now().UnixNano()))
	_, trackerID := createProjectAndTrackerID(t, srv.URL, sess.AccessToken, orgID)

	idP := createTicket(t, srv.URL, sess.AccessToken, orgID, trackerID, fmt.Sprintf("parent-%d", time.Now().UnixNano()), "parent")
	idC1 := createTicket(t, srv.URL, sess.AccessToken, orgID, trackerID, fmt.Sprintf("child1-%d", time.Now().UnixNano()), "c1")
	idC2 := createTicket(t, srv.URL, sess.AccessToken, orgID, trackerID, fmt.Sprintf("child2-%d", time.Now().UnixNano()), "c2")

	addRelation(t, srv.URL, sess.AccessToken, orgID, idC1, idP, "CHILD_OF")
	addRelation(t, srv.URL, sess.AccessToken, orgID, idC2, idP, "CHILD_OF")

	transitionTo(t, srv.URL, sess.AccessToken, orgID, idP, "TO_DO")
	transitionTo(t, srv.URL, sess.AccessToken, orgID, idP, "IN_PROGRESS")
	transitionTo(t, srv.URL, sess.AccessToken, orgID, idP, "IN_REVIEW")

	transitionTo(t, srv.URL, sess.AccessToken, orgID, idC1, "TO_DO")
	transitionTo(t, srv.URL, sess.AccessToken, orgID, idC1, "IN_PROGRESS")
	transitionTo(t, srv.URL, sess.AccessToken, orgID, idC1, "IN_REVIEW")
	transitionTo(t, srv.URL, sess.AccessToken, orgID, idC1, "DONE")

	transitionTo(t, srv.URL, sess.AccessToken, orgID, idC2, "TO_DO")
	transitionTo(t, srv.URL, sess.AccessToken, orgID, idC2, "IN_PROGRESS")
	transitionTo(t, srv.URL, sess.AccessToken, orgID, idC2, "IN_REVIEW")

	transitionTo(t, srv.URL, sess.AccessToken, orgID, idC2, "DONE")

	if got := getTicketStatus(t, srv.URL, sess.AccessToken, orgID, idP); got != "DONE" {
		t.Fatalf("parent P after last child DONE: status = %q, want DONE", got)
	}
	if got := getTicketStatus(t, srv.URL, sess.AccessToken, orgID, idC1); got != "DONE" {
		t.Fatalf("child C1: status = %q, want DONE", got)
	}
	if got := getTicketStatus(t, srv.URL, sess.AccessToken, orgID, idC2); got != "DONE" {
		t.Fatalf("child C2: status = %q, want DONE", got)
	}
}
