//go:build integration

package catalog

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

func TestHTTPAPI_Catalog_SignupProvisionsDefaultCatalog(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()
	deps := integration.Dependencies(t)

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("prov-%d", time.Now().UnixNano()))
	agentID := integration.DefaultOrgAgentID(t, deps.DB, orgID)
	if agentID == "" {
		t.Fatal("expected provisioned agent")
	}

	resAgents := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/agents", nil, sess.AccessToken, orgID)
	if resAgents.StatusCode != http.StatusOK {
		t.Fatalf("list agents: %d", resAgents.StatusCode)
	}
	resDirs := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/directives", nil, sess.AccessToken, orgID)
	if resDirs.StatusCode != http.StatusOK {
		t.Fatalf("list directives: %d", resDirs.StatusCode)
	}
	dirs := httpclient.DecodeJSON[map[string]any](t, httpclient.ReadBody(t, resDirs))
	items, _ := dirs["directives"].([]any)
	if len(items) != 0 {
		t.Fatalf("directives after signup = %d, want 0", len(items))
	}
}

func TestHTTPAPI_Catalog_AgentsSkillsDirectives_HappyAnd4xx(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("catalog-%d", time.Now().UnixNano()))

	// Create skill
	skillBody := `{"name":"e2e-skill","description":"test","content":"do the thing"}`
	resSkill := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/skills", strings.NewReader(skillBody), sess.AccessToken, orgID)
	skillRaw := httpclient.ReadBody(t, resSkill)
	if resSkill.StatusCode != http.StatusCreated {
		t.Fatalf("create skill: %d %s", resSkill.StatusCode, skillRaw)
	}
	skill := httpclient.DecodeJSON[map[string]any](t, skillRaw)
	skillID, _ := skill["id"].(string)
	if skillID == "" {
		t.Fatal("skill id missing")
	}

	// Duplicate skill name → 409
	resDup := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/skills", strings.NewReader(skillBody), sess.AccessToken, orgID)
	if resDup.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate skill: %d %s", resDup.StatusCode, httpclient.ReadBody(t, resDup))
	}

	// Create agent
	agentBody := `{"name":"e2e-agent","description":"bot"}`
	resAgent := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/agents", strings.NewReader(agentBody), sess.AccessToken, orgID)
	agentRaw := httpclient.ReadBody(t, resAgent)
	if resAgent.StatusCode != http.StatusCreated {
		t.Fatalf("create agent: %d %s", resAgent.StatusCode, agentRaw)
	}
	agent := httpclient.DecodeJSON[map[string]any](t, agentRaw)
	agentID, _ := agent["id"].(string)

	// Link skill
	resLink := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/agents/"+agentID+"/skills/"+skillID, nil, sess.AccessToken, orgID)
	if resLink.StatusCode != http.StatusNoContent {
		t.Fatalf("link skill: %d %s", resLink.StatusCode, httpclient.ReadBody(t, resLink))
	}

	// Create directive with rel
	dirBody := `{"kind":"RULE","name":"e2e-rule","content":"always test","rel":{"jobKinds":["TICKETS_EVALUATION"]}}`
	resDir := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/directives", strings.NewReader(dirBody), sess.AccessToken, orgID)
	dirRaw := httpclient.ReadBody(t, resDir)
	if resDir.StatusCode != http.StatusCreated {
		t.Fatalf("create directive: %d %s", resDir.StatusCode, dirRaw)
	}
	dir := httpclient.DecodeJSON[map[string]any](t, dirRaw)
	dirID, _ := dir["id"].(string)

	// Update skill
	resUpd := httpclient.JSONRequest(t, http.MethodPatch, srv.URL+"/v1/skills/"+skillID,
		strings.NewReader(`{"description":"updated"}`), sess.AccessToken, orgID)
	if resUpd.StatusCode != http.StatusOK {
		t.Fatalf("update skill: %d %s", resUpd.StatusCode, httpclient.ReadBody(t, resUpd))
	}

	// Delete directive
	resDel := httpclient.JSONRequest(t, http.MethodDelete, srv.URL+"/v1/directives/"+dirID, nil, sess.AccessToken, orgID)
	if resDel.StatusCode != http.StatusNoContent {
		t.Fatalf("delete directive: %d %s", resDel.StatusCode, httpclient.ReadBody(t, resDel))
	}

	// List endpoints
	for _, path := range []string{"/v1/agents", "/v1/skills", "/v1/directives"} {
		res := httpclient.JSONRequest(t, http.MethodGet, srv.URL+path, nil, sess.AccessToken, orgID)
		if res.StatusCode != http.StatusOK {
			t.Fatalf("list %s: %d %s", path, res.StatusCode, httpclient.ReadBody(t, res))
		}
	}

	// 4xx: missing org header
	resNoOrg := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/agents", nil, sess.AccessToken, "")
	if resNoOrg.StatusCode != http.StatusForbidden && resNoOrg.StatusCode != http.StatusBadRequest {
		t.Fatalf("list agents without org: %d", resNoOrg.StatusCode)
	}

	// 4xx: invalid body
	resBadAgent := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/agents", strings.NewReader(`{"name":""}`), sess.AccessToken, orgID)
	if resBadAgent.StatusCode != http.StatusBadRequest {
		t.Fatalf("create agent empty name: %d", resBadAgent.StatusCode)
	}

	// 4xx: not found
	resMissing := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/agents/00000000-0000-4000-8000-000000009999", nil, sess.AccessToken, orgID)
	if resMissing.StatusCode != http.StatusNotFound {
		t.Fatalf("get missing agent: %d", resMissing.StatusCode)
	}
}

func TestHTTPAPI_Catalog_MemberReadAdminWrite(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()
	deps := integration.Dependencies(t)

	ownerSess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("cat-owner-%d", time.Now().UnixNano()))
	memberSess, _ := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("cat-member-%d", time.Now().UnixNano()))
	integration.AddOrgMemberWithRole(t, deps.DB, orgID, memberSess.UserID, "member")

	resRead := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/agents", nil, memberSess.AccessToken, orgID)
	if resRead.StatusCode != http.StatusOK {
		t.Fatalf("member list agents: %d %s", resRead.StatusCode, httpclient.ReadBody(t, resRead))
	}

	resWrite := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/agents",
		strings.NewReader(`{"name":"member-agent","description":"nope"}`), memberSess.AccessToken, orgID)
	if resWrite.StatusCode != http.StatusForbidden {
		t.Fatalf("member create agent: %d, want 403", resWrite.StatusCode)
	}

	// owner can still create
	resOwner := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/agents",
		strings.NewReader(`{"name":"owner-agent","description":"ok"}`), ownerSess.AccessToken, orgID)
	if resOwner.StatusCode != http.StatusCreated {
		t.Fatalf("owner create agent: %d %s", resOwner.StatusCode, httpclient.ReadBody(t, resOwner))
	}
}
