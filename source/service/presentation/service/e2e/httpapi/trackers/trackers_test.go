//go:build integration

package trackers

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

// Step 26 / routes 16–18: ticket trackers.

type trackerDTO struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Alias       string `json:"alias"`
	Integration string `json:"integration"`
}

func createProject(t *testing.T, baseURL, token, orgID string) (projectName, projectID string) {
	t.Helper()
	deps := integration.Dependencies(t)
	projectName = fmt.Sprintf("trk-proj-%d", time.Now().UnixNano())
	body := fmt.Sprintf(`{"name":%q,"baseBranch":"main"}`, projectName)
	res := httpclient.JSONRequest(t, http.MethodPost, baseURL+"/v1/projects", strings.NewReader(body), token, orgID)
	b := httpclient.ReadBody(t, res)
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create project: %d %s", res.StatusCode, b)
	}
	projectID = integration.ProjectIDByOrganizationAndName(t, deps.DB, orgID, projectName)
	return projectName, projectID
}

// L1 route 16–17: list trackers (INTERNAL auto-created with project) and get by id.

func TestHTTPAPI_Trackers_L1_ListAndGet(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("tk-%d", time.Now().UnixNano()))
	projectName, projectID := createProject(t, srv.URL, sess.AccessToken, orgID)

	resList := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects/"+projectID+"/ticket-trackers", nil, sess.AccessToken, orgID)
	bodyList := httpclient.ReadBody(t, resList)
	if resList.StatusCode != http.StatusOK {
		t.Fatalf("GET ticket-trackers list status = %d, body = %s", resList.StatusCode, bodyList)
	}
	list := httpclient.DecodeJSON[struct {
		Offset int          `json:"offset"`
		Limit  int          `json:"limit"`
		Total  int          `json:"total"`
		Items  []trackerDTO `json:"items"`
	}](t, bodyList)
	if list.Total < 1 || len(list.Items) < 1 {
		t.Fatalf("expected at least one tracker after project create, got total=%d items=%d", list.Total, len(list.Items))
	}
	first := list.Items[0]
	if first.ID == "" || first.Alias == "" || first.Integration == "" {
		t.Fatalf("tracker item missing fields: %+v", first)
	}
	if first.Integration != "INTERNAL" {
		t.Fatalf("tracker integration = %q, want INTERNAL", first.Integration)
	}
	if first.Alias != projectName {
		t.Fatalf("tracker alias = %q, want project name %q", first.Alias, projectName)
	}

	resGet := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/ticket-trackers/"+first.ID, nil, sess.AccessToken, orgID)
	bodyGet := httpclient.ReadBody(t, resGet)
	if resGet.StatusCode != http.StatusOK {
		t.Fatalf("GET ticket-tracker status = %d, body = %s", resGet.StatusCode, bodyGet)
	}
	got := httpclient.DecodeJSON[trackerDTO](t, bodyGet)
	if got.ID != first.ID || got.Alias != first.Alias || got.Name != first.Name || got.Integration != first.Integration {
		t.Fatalf("get tracker = %+v, list first = %+v", got, first)
	}
}

// L1 route 18: delete runs in an isolated test so removing the org’s tracker does not affect other cases.

func TestHTTPAPI_Trackers_L1_DeleteTracker_Isolated(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("tkdel-%d", time.Now().UnixNano()))
	_, projectID := createProject(t, srv.URL, sess.AccessToken, orgID)

	resList := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects/"+projectID+"/ticket-trackers", nil, sess.AccessToken, orgID)
	bodyList := httpclient.ReadBody(t, resList)
	if resList.StatusCode != http.StatusOK {
		t.Fatalf("list trackers: %d %s", resList.StatusCode, bodyList)
	}
	list := httpclient.DecodeJSON[struct {
		Items []trackerDTO `json:"items"`
	}](t, bodyList)
	if len(list.Items) < 1 {
		t.Fatal("no tracker to delete")
	}
	trackerID := list.Items[0].ID

	resDel := httpclient.JSONRequest(t, http.MethodDelete, srv.URL+"/v1/ticket-trackers/"+trackerID, nil, sess.AccessToken, orgID)
	if resDel.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE ticket-tracker status = %d, body = %s", resDel.StatusCode, string(httpclient.ReadBody(t, resDel)))
	}

	resGone := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/ticket-trackers/"+trackerID, nil, sess.AccessToken, orgID)
	if resGone.StatusCode != http.StatusBadRequest {
		t.Fatalf("GET deleted tracker status = %d, want 400 (handler WriteError), body = %s", resGone.StatusCode, string(httpclient.ReadBody(t, resGone)))
	}

	resList2 := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects/"+projectID+"/ticket-trackers", nil, sess.AccessToken, orgID)
	body2 := httpclient.ReadBody(t, resList2)
	if resList2.StatusCode != http.StatusOK {
		t.Fatalf("list after delete: %d %s", resList2.StatusCode, body2)
	}
	empty := httpclient.DecodeJSON[struct {
		Total int `json:"total"`
	}](t, body2)
	if empty.Total != 0 {
		t.Fatalf("list trackers total after delete = %d, want 0", empty.Total)
	}
}

// L4: unknown tracker id — gettracker handler returns 400 (not 404).

func TestHTTPAPI_Trackers_L4_GetUnknownID(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("tk404-%d", time.Now().UnixNano()))
	unknown := "22222222-2222-4222-8222-222222222222"
	res := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/ticket-trackers/"+unknown, nil, sess.AccessToken, orgID)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("GET unknown tracker status = %d, body = %s", res.StatusCode, string(httpclient.ReadBody(t, res)))
	}
}

func TestHTTPAPI_Trackers_L4_DeleteUnknownID(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("tkd4-%d", time.Now().UnixNano()))
	unknown := "33333333-3333-4333-8333-333333333333"
	res := httpclient.JSONRequest(t, http.MethodDelete, srv.URL+"/v1/ticket-trackers/"+unknown, nil, sess.AccessToken, orgID)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("DELETE unknown tracker status = %d, body = %s", res.StatusCode, string(httpclient.ReadBody(t, res)))
	}
}

// L5: list uses Chunk + PaginationFromRequest (default limit 20, clamp).

func TestHTTPAPI_Trackers_L5_ListPagination(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("tk5-%d", time.Now().UnixNano()))
	_, projectID := createProject(t, srv.URL, sess.AccessToken, orgID)

	resLimit1 := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects/"+projectID+"/ticket-trackers?offset=0&limit=1", nil, sess.AccessToken, orgID)
	body1 := httpclient.ReadBody(t, resLimit1)
	if resLimit1.StatusCode != http.StatusOK {
		t.Fatalf("list limit=1: %d %s", resLimit1.StatusCode, body1)
	}
	chunk1 := httpclient.DecodeJSON[struct {
		Limit int          `json:"limit"`
		Items []trackerDTO `json:"items"`
	}](t, body1)
	if chunk1.Limit != 1 || len(chunk1.Items) > 1 {
		t.Fatalf("limit=1 chunk = limit %d items %d", chunk1.Limit, len(chunk1.Items))
	}

	resDefault := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects/"+projectID+"/ticket-trackers", nil, sess.AccessToken, orgID)
	bodyDef := httpclient.ReadBody(t, resDefault)
	if resDefault.StatusCode != http.StatusOK {
		t.Fatalf("list default: %d %s", resDefault.StatusCode, bodyDef)
	}
	def := httpclient.DecodeJSON[struct {
		Limit int `json:"limit"`
	}](t, bodyDef)
	if def.Limit != 20 {
		t.Fatalf("default list limit = %d, want 20", def.Limit)
	}
}
