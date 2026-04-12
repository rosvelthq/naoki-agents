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

// Step 29: L5 pagination edge cases on two list endpoints (projects + ticket list).

func createProjectAndTrackerID(t *testing.T, baseURL, token, orgID string) (projectID, trackerID string) {
	t.Helper()
	deps := integration.Dependencies(t)
	projectName := fmt.Sprintf("pg-proj-%d", time.Now().UnixNano())
	body := fmt.Sprintf(`{"name":%q,"baseBranch":"main"}`, projectName)
	res := httpclient.JSONRequest(t, http.MethodPost, baseURL+"/v1/projects", strings.NewReader(body), token, orgID)
	b := httpclient.ReadBody(t, res)
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create project: %d %s", res.StatusCode, b)
	}
	projectID = integration.ProjectIDByOrganizationAndName(t, deps.DB, orgID, projectName)

	resList := httpclient.JSONRequest(t, http.MethodGet, baseURL+"/v1/projects/"+projectID+"/ticket-trackers", nil, token, orgID)
	bodyList := httpclient.ReadBody(t, resList)
	if resList.StatusCode != http.StatusOK {
		t.Fatalf("list trackers: %d %s", resList.StatusCode, bodyList)
	}
	list := httpclient.DecodeJSON[struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}](t, bodyList)
	if len(list.Items) < 1 {
		t.Fatal("expected tracker")
	}
	return projectID, list.Items[0].ID
}

func TestHTTPAPI_Pagination_L5_ProjectsList(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("pgp-%d", time.Now().UnixNano()))

	neg := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects?offset=-1&limit=10", nil, sess.AccessToken, orgID)
	chunkNeg := httpclient.DecodeJSON[struct {
		Offset int `json:"offset"`
		Limit  int `json:"limit"`
	}](t, httpclient.ReadBody(t, neg))
	if neg.StatusCode != http.StatusOK {
		t.Fatalf("negative offset: %d", neg.StatusCode)
	}
	if chunkNeg.Offset != 0 {
		t.Fatalf("offset = %d, want 0 (clamped)", chunkNeg.Offset)
	}
	if chunkNeg.Limit != 10 {
		t.Fatalf("limit = %d, want 10", chunkNeg.Limit)
	}

	zeroLim := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects?offset=0&limit=0", nil, sess.AccessToken, orgID)
	z := httpclient.DecodeJSON[struct {
		Limit int `json:"limit"`
	}](t, httpclient.ReadBody(t, zeroLim))
	if zeroLim.StatusCode != http.StatusOK {
		t.Fatalf("limit=0: %d", zeroLim.StatusCode)
	}
	if z.Limit != 20 {
		t.Fatalf("limit = %d, want default 20", z.Limit)
	}

	huge := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects?limit=10000", nil, sess.AccessToken, orgID)
	hu := httpclient.DecodeJSON[struct {
		Limit int `json:"limit"`
	}](t, httpclient.ReadBody(t, huge))
	if huge.StatusCode != http.StatusOK {
		t.Fatalf("huge limit: %d", huge.StatusCode)
	}
	if hu.Limit != 1000 {
		t.Fatalf("limit = %d, want 1000 (max)", hu.Limit)
	}
}

func TestHTTPAPI_Pagination_L5_TicketList(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("pgt-%d", time.Now().UnixNano()))
	_, trackerID := createProjectAndTrackerID(t, srv.URL, sess.AccessToken, orgID)

	base := srv.URL + "/v1/ticket-trackers/" + trackerID + "/tickets"

	neg := httpclient.JSONRequest(t, http.MethodGet, base+"?offset=-1&limit=5", nil, sess.AccessToken, orgID)
	chunkNeg := httpclient.DecodeJSON[struct {
		Offset int `json:"offset"`
		Limit  int `json:"limit"`
	}](t, httpclient.ReadBody(t, neg))
	if neg.StatusCode != http.StatusOK {
		t.Fatalf("negative offset: %d", neg.StatusCode)
	}
	if chunkNeg.Offset != 0 {
		t.Fatalf("offset = %d, want 0", chunkNeg.Offset)
	}

	zeroLim := httpclient.JSONRequest(t, http.MethodGet, base+"?limit=0", nil, sess.AccessToken, orgID)
	z := httpclient.DecodeJSON[struct {
		Limit int `json:"limit"`
	}](t, httpclient.ReadBody(t, zeroLim))
	if zeroLim.StatusCode != http.StatusOK {
		t.Fatalf("limit=0: %d", zeroLim.StatusCode)
	}
	if z.Limit != 20 {
		t.Fatalf("limit = %d, want default 20", z.Limit)
	}

	huge := httpclient.JSONRequest(t, http.MethodGet, base+"?limit=99999", nil, sess.AccessToken, orgID)
	hu := httpclient.DecodeJSON[struct {
		Limit int `json:"limit"`
	}](t, httpclient.ReadBody(t, huge))
	if huge.StatusCode != http.StatusOK {
		t.Fatalf("huge limit: %d", huge.StatusCode)
	}
	if hu.Limit != 1000 {
		t.Fatalf("limit = %d, want 1000", hu.Limit)
	}
}
