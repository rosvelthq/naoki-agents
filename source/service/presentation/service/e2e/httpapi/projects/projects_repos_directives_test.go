//go:build integration

package projects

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

// L1 routes 6–15: projects CRUD, repositories, directives.

func TestHTTPAPI_Projects_L1_CreateListGetDelete(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()
	deps := integration.Dependencies(t)

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("pr-%d", time.Now().UnixNano()))
	suffix := time.Now().UnixNano()
	projectName := fmt.Sprintf("proj-%d", suffix)

	createBody := fmt.Sprintf(`{"name":%q}`, projectName)
	resCreate := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/projects", strings.NewReader(createBody), sess.AccessToken, orgID)
	bodyCreate := httpclient.ReadBody(t, resCreate)
	if resCreate.StatusCode != http.StatusCreated {
		t.Fatalf("POST /v1/projects status = %d, body = %s", resCreate.StatusCode, bodyCreate)
	}
	created := httpclient.DecodeJSON[struct {
		ID           string `json:"id"`
		Name         string `json:"name"`
		TrackerAlias string `json:"trackerAlias"`
	}](t, bodyCreate)
	if created.Name != projectName || created.TrackerAlias != projectName {
		t.Fatalf("create response = %+v, want name and trackerAlias %q", created, projectName)
	}

	projectID := integration.ProjectIDByOrganizationAndName(t, deps.DB, orgID, projectName)
	if created.ID != projectID {
		t.Fatalf("create response id = %q, want %q (from DB)", created.ID, projectID)
	}

	resList := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects?offset=0&limit=50", nil, sess.AccessToken, orgID)
	bodyList := httpclient.ReadBody(t, resList)
	if resList.StatusCode != http.StatusOK {
		t.Fatalf("GET /v1/projects status = %d, body = %s", resList.StatusCode, bodyList)
	}
	list := httpclient.DecodeJSON[struct {
		Offset int `json:"offset"`
		Limit  int `json:"limit"`
		Total  int `json:"total"`
		Items  []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"items"`
	}](t, bodyList)
	found := false
	for _, it := range list.Items {
		if it.Name == projectName {
			if it.ID != projectID {
				t.Fatalf("list item id = %q, want %q", it.ID, projectID)
			}
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("list projects missing %q: %+v", projectName, list)
	}

	resGet := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects/"+projectID, nil, sess.AccessToken, orgID)
	bodyGet := httpclient.ReadBody(t, resGet)
	if resGet.StatusCode != http.StatusOK {
		t.Fatalf("GET /v1/projects/{id} status = %d, body = %s", resGet.StatusCode, bodyGet)
	}
	got := httpclient.DecodeJSON[struct {
		ID           string `json:"id"`
		Name         string `json:"name"`
		Repositories []any  `json:"repositories"`
		Directives   []any  `json:"directives"`
	}](t, bodyGet)
	if got.ID != projectID {
		t.Fatalf("get project id = %q, want %q", got.ID, projectID)
	}
	if got.Name != projectName {
		t.Fatalf("get project = %+v", got)
	}

	resDel := httpclient.JSONRequest(t, http.MethodDelete, srv.URL+"/v1/projects/"+projectID, nil, sess.AccessToken, orgID)
	if resDel.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /v1/projects/{id} status = %d, body = %s", resDel.StatusCode, string(httpclient.ReadBody(t, resDel)))
	}

	resGone := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects/"+projectID, nil, sess.AccessToken, orgID)
	if resGone.StatusCode != http.StatusNotFound {
		t.Fatalf("GET deleted project status = %d, want 404, body = %s", resGone.StatusCode, string(httpclient.ReadBody(t, resGone)))
	}
}

func TestHTTPAPI_Projects_L1_Repositories(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()
	deps := integration.Dependencies(t)

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("repo-%d", time.Now().UnixNano()))
	projectName := fmt.Sprintf("proj-repo-%d", time.Now().UnixNano())
	createBody := fmt.Sprintf(`{"name":%q}`, projectName)
	resCreate := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/projects", strings.NewReader(createBody), sess.AccessToken, orgID)
	if resCreate.StatusCode != http.StatusCreated {
		t.Fatalf("create project: %d %s", resCreate.StatusCode, httpclient.ReadBody(t, resCreate))
	}
	projectID := integration.ProjectIDByOrganizationAndName(t, deps.DB, orgID, projectName)

	addBody := `{"repositories":[{"ref":"git@github.com:org/e2e-repo.git","baseBranch":"develop"},{"ref":"/tmp/e2e-local-repo"}]}`
	resAdd := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/projects/"+projectID+"/repositories", strings.NewReader(addBody), sess.AccessToken, orgID)
	bodyAdd := httpclient.ReadBody(t, resAdd)
	if resAdd.StatusCode != http.StatusOK {
		t.Fatalf("POST repositories status = %d, body = %s", resAdd.StatusCode, bodyAdd)
	}
	added := httpclient.DecodeJSON[struct {
		Repositories []struct {
			LocalPath  string `json:"localPath"`
			Remote     string `json:"remote"`
			BaseBranch string `json:"baseBranch"`
		} `json:"repositories"`
	}](t, bodyAdd)
	if len(added.Repositories) != 2 {
		t.Fatalf("repositories len = %d, want 2: %+v", len(added.Repositories), added)
	}
	if added.Repositories[0].BaseBranch != "develop" || added.Repositories[1].BaseBranch != "main" {
		t.Fatalf("add repos baseBranch = %+v, want develop + main", added.Repositories)
	}

	resList := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects/"+projectID+"/repositories", nil, sess.AccessToken, orgID)
	bodyList := httpclient.ReadBody(t, resList)
	if resList.StatusCode != http.StatusOK {
		t.Fatalf("GET repositories status = %d, body = %s", resList.StatusCode, bodyList)
	}
	list := httpclient.DecodeJSON[struct {
		Offset int `json:"offset"`
		Limit  int `json:"limit"`
		Total  int `json:"total"`
		Items  []struct {
			LocalPath  string `json:"localPath"`
			Remote     string `json:"remote"`
			BaseBranch string `json:"baseBranch"`
		} `json:"items"`
	}](t, bodyList)
	if list.Total < 2 || len(list.Items) < 2 {
		t.Fatalf("list repositories: total=%d items=%d", list.Total, len(list.Items))
	}
	branches := map[string]string{}
	for _, it := range list.Items {
		key := it.Remote
		if key == "" {
			key = it.LocalPath
		}
		branches[key] = it.BaseBranch
	}
	if branches["git@github.com:org/e2e-repo.git"] != "develop" || branches["/tmp/e2e-local-repo"] != "main" {
		t.Fatalf("list repos baseBranch map = %v", branches)
	}

	rmBody := `{"repositories":[{"ref":"git@github.com:org/e2e-repo.git"}]}`
	resRm := httpclient.JSONRequest(t, http.MethodDelete, srv.URL+"/v1/projects/"+projectID+"/repositories", strings.NewReader(rmBody), sess.AccessToken, orgID)
	if resRm.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE repositories status = %d, body = %s", resRm.StatusCode, string(httpclient.ReadBody(t, resRm)))
	}

	resList2 := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects/"+projectID+"/repositories", nil, sess.AccessToken, orgID)
	bodyList2 := httpclient.ReadBody(t, resList2)
	if resList2.StatusCode != http.StatusOK {
		t.Fatalf("GET repositories after delete: %d, body = %s", resList2.StatusCode, bodyList2)
	}
	list2 := httpclient.DecodeJSON[struct {
		Total int `json:"total"`
		Items []struct {
			Remote string `json:"remote"`
		} `json:"items"`
	}](t, bodyList2)
	for _, it := range list2.Items {
		if it.Remote == "git@github.com:org/e2e-repo.git" {
			t.Fatalf("removed repo still listed: %+v", list2)
		}
	}
}

func TestHTTPAPI_Projects_L1_Directives(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()
	deps := integration.Dependencies(t)

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("dir-%d", time.Now().UnixNano()))
	projectName := fmt.Sprintf("proj-dir-%d", time.Now().UnixNano())
	createBody := fmt.Sprintf(`{"name":%q}`, projectName)
	resCreate := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/projects", strings.NewReader(createBody), sess.AccessToken, orgID)
	if resCreate.StatusCode != http.StatusCreated {
		t.Fatalf("create project: %d %s", resCreate.StatusCode, httpclient.ReadBody(t, resCreate))
	}
	projectID := integration.ProjectIDByOrganizationAndName(t, deps.DB, orgID, projectName)

	addBody := `{"directives":[{"ref":"COMMAND:build","content":"make test"}]}`
	resAdd := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/projects/"+projectID+"/directives", strings.NewReader(addBody), sess.AccessToken, orgID)
	bodyAdd := httpclient.ReadBody(t, resAdd)
	if resAdd.StatusCode != http.StatusOK {
		t.Fatalf("POST directives status = %d, body = %s", resAdd.StatusCode, bodyAdd)
	}
	added := httpclient.DecodeJSON[struct {
		Directives []struct {
			Kind    string `json:"kind"`
			Name    string `json:"name"`
			Content string `json:"content"`
		} `json:"directives"`
	}](t, bodyAdd)
	if len(added.Directives) != 1 || added.Directives[0].Kind != "COMMAND" || added.Directives[0].Name != "build" {
		t.Fatalf("add directives response = %+v", added)
	}

	resList := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects/"+projectID+"/directives", nil, sess.AccessToken, orgID)
	bodyList := httpclient.ReadBody(t, resList)
	if resList.StatusCode != http.StatusOK {
		t.Fatalf("GET directives status = %d, body = %s", resList.StatusCode, bodyList)
	}
	list := httpclient.DecodeJSON[struct {
		Offset int `json:"offset"`
		Limit  int `json:"limit"`
		Total  int `json:"total"`
		Items  []struct {
			Kind    string `json:"kind"`
			Name    string `json:"name"`
			Content string `json:"content"`
		} `json:"items"`
	}](t, bodyList)
	if list.Total < 1 || len(list.Items) < 1 {
		t.Fatalf("list directives: total=%d items=%d", list.Total, len(list.Items))
	}

	directiveID := integration.DirectiveIDByProjectKindName(t, deps.DB, projectID, "COMMAND", "build")
	resDel := httpclient.JSONRequest(t, http.MethodDelete, srv.URL+"/v1/projects/"+projectID+"/directives/"+directiveID, nil, sess.AccessToken, orgID)
	if resDel.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE directive status = %d, body = %s", resDel.StatusCode, string(httpclient.ReadBody(t, resDel)))
	}

	resList2 := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects/"+projectID+"/directives", nil, sess.AccessToken, orgID)
	bodyList2 := httpclient.ReadBody(t, resList2)
	if resList2.StatusCode != http.StatusOK {
		t.Fatalf("GET directives after delete: %d, body = %s", resList2.StatusCode, bodyList2)
	}
	list2 := httpclient.DecodeJSON[struct {
		Total int `json:"total"`
	}](t, bodyList2)
	if list2.Total != 0 {
		t.Fatalf("directives total after delete = %d, want 0", list2.Total)
	}
}

// L4: validation and not-found.

func TestHTTPAPI_Projects_L4_CreateMissingName(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("l4-%d", time.Now().UnixNano()))
	body := `{}`
	res := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/projects", strings.NewReader(body), sess.AccessToken, orgID)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("create without name: status = %d, body = %s", res.StatusCode, string(httpclient.ReadBody(t, res)))
	}
}

func TestHTTPAPI_Projects_L4_GetUnknownProjectID(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("l4g-%d", time.Now().UnixNano()))
	unknownID := "11111111-1111-4111-8111-111111111111"
	res := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects/"+unknownID, nil, sess.AccessToken, orgID)
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("GET unknown project: status = %d, body = %s", res.StatusCode, string(httpclient.ReadBody(t, res)))
	}
}

// L5: pagination (projects list + one Chunk list for repositories).

func TestHTTPAPI_Projects_L5_ListPagination(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("l5-%d", time.Now().UnixNano()))

	resDefault := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects", nil, sess.AccessToken, orgID)
	bodyDefault := httpclient.ReadBody(t, resDefault)
	if resDefault.StatusCode != http.StatusOK {
		t.Fatalf("GET /v1/projects: %d, body = %s", resDefault.StatusCode, bodyDefault)
	}
	chunkDefault := httpclient.DecodeJSON[struct {
		Limit int `json:"limit"`
	}](t, bodyDefault)
	if chunkDefault.Limit != 20 {
		t.Fatalf("default limit = %d, want 20", chunkDefault.Limit)
	}

	resClamp := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects?limit=9999", nil, sess.AccessToken, orgID)
	bodyClamp := httpclient.ReadBody(t, resClamp)
	if resClamp.StatusCode != http.StatusOK {
		t.Fatalf("GET clamp: %d, body = %s", resClamp.StatusCode, bodyClamp)
	}
	chunkClamp := httpclient.DecodeJSON[struct {
		Limit int `json:"limit"`
	}](t, bodyClamp)
	if chunkClamp.Limit != 1000 {
		t.Fatalf("clamped limit = %d, want 1000", chunkClamp.Limit)
	}

	suffix := time.Now().UnixNano()
	name := fmt.Sprintf("pag-%d", suffix)
	httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/projects", strings.NewReader(fmt.Sprintf(`{"name":%q}`, name)), sess.AccessToken, orgID)

	resWin := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects?offset=0&limit=1", nil, sess.AccessToken, orgID)
	bodyWin := httpclient.ReadBody(t, resWin)
	if resWin.StatusCode != http.StatusOK {
		t.Fatalf("GET window: %d, body = %s", resWin.StatusCode, bodyWin)
	}
	chunkWin := httpclient.DecodeJSON[struct {
		Limit int   `json:"limit"`
		Total int   `json:"total"`
		Items []any `json:"items"`
	}](t, bodyWin)
	if chunkWin.Limit != 1 || len(chunkWin.Items) > 1 || chunkWin.Total < 1 {
		t.Fatalf("window chunk = %+v", chunkWin)
	}
}

func TestHTTPAPI_Projects_L5_RepositoriesListPagination(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()
	deps := integration.Dependencies(t)

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("l5r-%d", time.Now().UnixNano()))
	projectName := fmt.Sprintf("proj-l5r-%d", time.Now().UnixNano())
	httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/projects", strings.NewReader(fmt.Sprintf(`{"name":%q}`, projectName)), sess.AccessToken, orgID)
	projectID := integration.ProjectIDByOrganizationAndName(t, deps.DB, orgID, projectName)

	addBody := `{"repositories":[{"ref":"git@github.com:org/r1.git"},{"ref":"git@github.com:org/r2.git"}]}`
	resAdd := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/projects/"+projectID+"/repositories", strings.NewReader(addBody), sess.AccessToken, orgID)
	if resAdd.StatusCode != http.StatusOK {
		t.Fatalf("add repos: %d %s", resAdd.StatusCode, httpclient.ReadBody(t, resAdd))
	}

	res := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects/"+projectID+"/repositories?offset=0&limit=1", nil, sess.AccessToken, orgID)
	chunk := httpclient.DecodeJSON[struct {
		Limit int   `json:"limit"`
		Total int   `json:"total"`
		Items []any `json:"items"`
	}](t, httpclient.ReadBody(t, res))
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET repos: %d", res.StatusCode)
	}
	if chunk.Limit != 1 || len(chunk.Items) > 1 || chunk.Total < 2 {
		t.Fatalf("repos chunk = %+v", chunk)
	}
}
