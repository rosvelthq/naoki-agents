//go:build integration

package security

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

// Multiorg: same project name allowed per organization; tickets are invisible across org scope.

func TestHTTPAPI_Multiorg_SameProjectNamePerOrganization(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	const sharedName = "shared-project-name"
	sessA, orgA := integration.SignupNewUser(t, srv.URL, "multiorg-a")
	sessB, orgB := integration.SignupNewUser(t, srv.URL, "multiorg-b")

	body := fmt.Sprintf(`{"name":%q}`, sharedName)
	resA := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/projects", strings.NewReader(body), sessA.AccessToken, orgA)
	if resA.StatusCode != http.StatusCreated {
		t.Fatalf("org A create project: %d %s", resA.StatusCode, httpclient.ReadBody(t, resA))
	}
	resB := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/projects", strings.NewReader(body), sessB.AccessToken, orgB)
	if resB.StatusCode != http.StatusCreated {
		t.Fatalf("org B create project: %d %s", resB.StatusCode, httpclient.ReadBody(t, resB))
	}

	listA := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects", nil, sessA.AccessToken, orgA)
	rawA := httpclient.ReadBody(t, listA)
	if listA.StatusCode != http.StatusOK {
		t.Fatalf("org A list: %d %s", listA.StatusCode, rawA)
	}
	listB := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects", nil, sessB.AccessToken, orgB)
	rawB := httpclient.ReadBody(t, listB)
	if listB.StatusCode != http.StatusOK {
		t.Fatalf("org B list: %d %s", listB.StatusCode, rawB)
	}

	type item struct {
		Name string `json:"name"`
	}
	decodedA := httpclient.DecodeJSON[struct {
		Items []item `json:"items"`
	}](t, rawA)
	decodedB := httpclient.DecodeJSON[struct {
		Items []item `json:"items"`
	}](t, rawB)
	if len(decodedA.Items) != 1 || decodedA.Items[0].Name != sharedName {
		t.Fatalf("org A projects = %+v", decodedA.Items)
	}
	if len(decodedB.Items) != 1 || decodedB.Items[0].Name != sharedName {
		t.Fatalf("org B projects = %+v", decodedB.Items)
	}
}

func TestHTTPAPI_Multiorg_TicketInvisibleAcrossOrganizations(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sessA, orgA := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("tkt-xorg-a-%d", time.Now().UnixNano()))
	sessB, orgB := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("tkt-xorg-b-%d", time.Now().UnixNano()))

	projectName := fmt.Sprintf("xorg-proj-%d", time.Now().UnixNano())
	createProj := fmt.Sprintf(`{"name":%q}`, projectName)
	resProj := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/projects", strings.NewReader(createProj), sessA.AccessToken, orgA)
	if resProj.StatusCode != http.StatusCreated {
		t.Fatalf("create project: %d %s", resProj.StatusCode, httpclient.ReadBody(t, resProj))
	}
	deps := integration.Dependencies(t)
	projectID := integration.ProjectIDByOrganizationAndName(t, deps.DB, orgA, projectName)

	resTrackers := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects/"+projectID+"/ticket-trackers", nil, sessA.AccessToken, orgA)
	rawTrackers := httpclient.ReadBody(t, resTrackers)
	if resTrackers.StatusCode != http.StatusOK {
		t.Fatalf("list trackers: %d %s", resTrackers.StatusCode, rawTrackers)
	}
	trackers := httpclient.DecodeJSON[struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}](t, rawTrackers)
	if len(trackers.Items) < 1 {
		t.Fatal("expected tracker")
	}
	trackerID := trackers.Items[0].ID

	ticketName := fmt.Sprintf("secret-%d", time.Now().UnixNano())
	createTicket := fmt.Sprintf(`{"name":%q,"description":"org A only"}`, ticketName)
	resTicket := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/ticket-trackers/"+trackerID+"/tickets", strings.NewReader(createTicket), sessA.AccessToken, orgA)
	rawTicket := httpclient.ReadBody(t, resTicket)
	if resTicket.StatusCode != http.StatusCreated {
		t.Fatalf("create ticket: %d %s", resTicket.StatusCode, rawTicket)
	}
	ticketID := httpclient.DecodeJSON[struct {
		ID string `json:"id"`
	}](t, rawTicket).ID

	// User B in org B cannot read org A ticket even with the UUID.
	resGet := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/tickets/"+ticketID, nil, sessB.AccessToken, orgB)
	rawGet := httpclient.ReadBody(t, resGet)
	if resGet.StatusCode != http.StatusNotFound {
		t.Fatalf("cross-org GET status = %d, want 404, body = %s", resGet.StatusCode, rawGet)
	}
}
