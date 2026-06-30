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

// ticketStateDTO includes subStatus/agentic fields added for the ticketmove refactor.
type ticketStateDTO struct {
	ID              string  `json:"id"`
	Name            string  `json:"name"`
	Status          string  `json:"status"`
	Substatus       string  `json:"subStatus"`
	Agentic         *string `json:"agentic,omitempty"`
	AssignedAgentID *string `json:"assignedAgentId,omitempty"`
}

// TestHTTPAPI_Tickets_AssignNaokiOnTodoSetsAgenticQueued exercises UpdateTicket →
// TicketMoveService.Move (not a fake): assigning the provisioned org agent on a
// TO_DO ticket must persist agentic=QUEUED.
func TestHTTPAPI_Tickets_AssignNaokiOnTodoSetsAgenticQueued(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()
	deps := integration.Dependencies(t)

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("naoki-%d", time.Now().UnixNano()))
	agentID := integration.DefaultOrgAgentID(t, deps.DB, orgID)

	_, trackerID := createProjectAndTrackerID(t, srv.URL, sess.AccessToken, orgID)
	ticketID := createTicket(t, srv.URL, sess.AccessToken, orgID, trackerID, "naoki-queue", "e2e")

	transitionTo(t, srv.URL, sess.AccessToken, orgID, ticketID, "TO_DO")

	patchBody := fmt.Sprintf(`{"assignedAgentId":%q}`, agentID)
	resPatch := httpclient.JSONRequest(t, http.MethodPatch, srv.URL+"/v1/tickets/"+ticketID, strings.NewReader(patchBody), sess.AccessToken, orgID)
	bodyPatch := httpclient.ReadBody(t, resPatch)
	if resPatch.StatusCode != http.StatusOK {
		t.Fatalf("PATCH assign agent: %d %s", resPatch.StatusCode, bodyPatch)
	}
	patched := httpclient.DecodeJSON[ticketStateDTO](t, bodyPatch)
	if patched.AssignedAgentID == nil || *patched.AssignedAgentID != agentID {
		t.Fatalf("patch assignedAgentId = %v, want %q", patched.AssignedAgentID, agentID)
	}
	if patched.Agentic == nil || *patched.Agentic != "QUEUED" {
		t.Fatalf("patch agentic = %v, want QUEUED", patched.Agentic)
	}
	if patched.Substatus != "TO_DO" {
		t.Fatalf("patch subStatus = %q, want TO_DO", patched.Substatus)
	}

	resGet := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/tickets/"+ticketID, nil, sess.AccessToken, orgID)
	if resGet.StatusCode != http.StatusOK {
		t.Fatalf("GET ticket: %d %s", resGet.StatusCode, httpclient.ReadBody(t, resGet))
	}
	got := httpclient.DecodeJSON[ticketStateDTO](t, httpclient.ReadBody(t, resGet))
	if got.Agentic == nil || *got.Agentic != "QUEUED" {
		t.Fatalf("get agentic = %v, want QUEUED", got.Agentic)
	}
}

// TestHTTPAPI_Tickets_MultiTransitionOutboundIdempotent asserts several HTTP
// transitions that each call TicketMoveService only produce one non-terminal
// OUTBOUND_CHECK row per ticket (idempotency key org:<org_id>:outbound:TICKET:<id>).
func TestHTTPAPI_Tickets_MultiTransitionOutboundIdempotent(t *testing.T) {
	// Outbound enqueue uses the Postgres job queue; it does not require worker pools
	// (NAOKI_JOBS_ENABLED). Bootstrap always passes a non-nil JobQueue to TicketMove.
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()
	deps := integration.Dependencies(t)

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("outbound-%d", time.Now().UnixNano()))
	_, trackerID := createProjectAndTrackerID(t, srv.URL, sess.AccessToken, orgID)
	ticketID := createTicket(t, srv.URL, sess.AccessToken, orgID, trackerID, "outbound-idem", "e2e")

	transitionTo(t, srv.URL, sess.AccessToken, orgID, ticketID, "TO_DO")
	transitionTo(t, srv.URL, sess.AccessToken, orgID, ticketID, "IN_PROGRESS")
	transitionTo(t, srv.URL, sess.AccessToken, orgID, ticketID, "IN_REVIEW")

	n := integration.OutboundJobCountForTicket(t, deps.DB, orgID, ticketID)
	if n != 1 {
		t.Fatalf("outbound job rows for ticket = %d, want 1 (idempotent enqueue)", n)
	}
}
