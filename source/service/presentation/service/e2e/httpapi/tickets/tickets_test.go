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

// Step 27 / routes 19–24: tickets CRUD, list, transition.

type ticketSummaryDTO struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Status      string  `json:"status"`
	Priority    int     `json:"priority"`
	Confidence  *int    `json:"confidence,omitempty"`
	Effort     *string `json:"effort,omitempty"`
}

type ticketDTO struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Status      string  `json:"status"`
	Priority    int     `json:"priority"`
	Confidence  *int    `json:"confidence,omitempty"`
	Effort     *string `json:"effort,omitempty"`
}

func createProjectAndTrackerID(t *testing.T, baseURL, token, orgID string) (projectID, trackerID string) {
	t.Helper()
	deps := integration.Dependencies(t)
	projectName := fmt.Sprintf("tkt-proj-%d", time.Now().UnixNano())
	body := fmt.Sprintf(`{"name":%q}`, projectName)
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
		t.Fatal("expected INTERNAL tracker after project create")
	}
	return projectID, list.Items[0].ID
}

func createTicket(t *testing.T, baseURL, token, orgID, trackerID, name, desc string) string {
	t.Helper()
	body := fmt.Sprintf(`{"name":%q,"description":%q}`, name, desc)
	res := httpclient.JSONRequest(t, http.MethodPost, baseURL+"/v1/ticket-trackers/"+trackerID+"/tickets", strings.NewReader(body), token, orgID)
	b := httpclient.ReadBody(t, res)
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create ticket: %d %s", res.StatusCode, b)
	}
	return httpclient.DecodeJSON[ticketSummaryDTO](t, b).ID
}

// L1 routes 19–24: create, list, get, patch, transition, delete, gone.

func TestHTTPAPI_Tickets_L1_CRUDListTransitionDelete(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("tkt-%d", time.Now().UnixNano()))
	_, trackerID := createProjectAndTrackerID(t, srv.URL, sess.AccessToken, orgID)

	ticketName := fmt.Sprintf("ticket-%d", time.Now().UnixNano())
	desc := "original description"
	createBody := fmt.Sprintf(`{"name":%q,"description":%q}`, ticketName, desc)
	resCreate := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/ticket-trackers/"+trackerID+"/tickets", strings.NewReader(createBody), sess.AccessToken, orgID)
	bodyCreate := httpclient.ReadBody(t, resCreate)
	if resCreate.StatusCode != http.StatusCreated {
		t.Fatalf("POST tickets status = %d, body = %s", resCreate.StatusCode, bodyCreate)
	}
	created := httpclient.DecodeJSON[ticketSummaryDTO](t, bodyCreate)
	if created.ID == "" || created.Name != ticketName || created.Status != "BACKLOG" {
		t.Fatalf("create response = %+v, want id, name, status BACKLOG", created)
	}
	ticketID := created.ID

	resList := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/ticket-trackers/"+trackerID+"/tickets?offset=0&limit=50", nil, sess.AccessToken, orgID)
	bodyList := httpclient.ReadBody(t, resList)
	if resList.StatusCode != http.StatusOK {
		t.Fatalf("GET tickets list status = %d, body = %s", resList.StatusCode, bodyList)
	}
	list := httpclient.DecodeJSON[struct {
		Offset int                `json:"offset"`
		Limit  int                `json:"limit"`
		Total  int                `json:"total"`
		Items  []ticketSummaryDTO `json:"items"`
	}](t, bodyList)
	found := false
	for _, it := range list.Items {
		if it.ID == ticketID && it.Name == ticketName {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("list tickets missing created id: %+v", list)
	}

	resGet := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/tickets/"+ticketID, nil, sess.AccessToken, orgID)
	bodyGet := httpclient.ReadBody(t, resGet)
	if resGet.StatusCode != http.StatusOK {
		t.Fatalf("GET ticket status = %d, body = %s", resGet.StatusCode, bodyGet)
	}
	got := httpclient.DecodeJSON[ticketDTO](t, bodyGet)
	if got.ID != ticketID || got.Description != desc || got.Status != "BACKLOG" {
		t.Fatalf("get ticket = %+v", got)
	}

	newName := ticketName + "-updated"
	patchBody := fmt.Sprintf(`{"name":%q}`, newName)
	resPatch := httpclient.JSONRequest(t, http.MethodPatch, srv.URL+"/v1/tickets/"+ticketID, strings.NewReader(patchBody), sess.AccessToken, orgID)
	bodyPatch := httpclient.ReadBody(t, resPatch)
	if resPatch.StatusCode != http.StatusOK {
		t.Fatalf("PATCH ticket status = %d, body = %s", resPatch.StatusCode, bodyPatch)
	}
	patched := httpclient.DecodeJSON[ticketSummaryDTO](t, bodyPatch)
	if patched.Name != newName {
		t.Fatalf("patch response name = %q", patched.Name)
	}

	resGet2 := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/tickets/"+ticketID, nil, sess.AccessToken, orgID)
	got2 := httpclient.DecodeJSON[ticketDTO](t, httpclient.ReadBody(t, resGet2))
	if resGet2.StatusCode != http.StatusOK || got2.Name != newName {
		t.Fatalf("GET after patch: status=%d %+v", resGet2.StatusCode, got2)
	}

	transBody := `{"status":"TO_DO"}`
	resTrans := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/tickets/"+ticketID+"/transition", strings.NewReader(transBody), sess.AccessToken, orgID)
	bodyTrans := httpclient.ReadBody(t, resTrans)
	if resTrans.StatusCode != http.StatusOK {
		t.Fatalf("POST transition status = %d, body = %s", resTrans.StatusCode, bodyTrans)
	}
	trans := httpclient.DecodeJSON[ticketSummaryDTO](t, bodyTrans)
	if trans.Status != "TO_DO" {
		t.Fatalf("transition response status = %q, want TODO", trans.Status)
	}

	resDel := httpclient.JSONRequest(t, http.MethodDelete, srv.URL+"/v1/tickets/"+ticketID, nil, sess.AccessToken, orgID)
	if resDel.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE ticket status = %d, body = %s", resDel.StatusCode, string(httpclient.ReadBody(t, resDel)))
	}

	resGone := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/tickets/"+ticketID, nil, sess.AccessToken, orgID)
	if resGone.StatusCode != http.StatusNotFound {
		t.Fatalf("GET deleted ticket status = %d, want 404, body = %s", resGone.StatusCode, string(httpclient.ReadBody(t, resGone)))
	}
}

// AI metadata is read-only in JSON: not accepted on create/update, but returned when present in DB.

func TestHTTPAPI_Tickets_CreateRejectsInternalMetadataFields(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("tmeta-%d", time.Now().UnixNano()))
	_, trackerID := createProjectAndTrackerID(t, srv.URL, sess.AccessToken, orgID)

	res := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/ticket-trackers/"+trackerID+"/tickets",
		strings.NewReader(`{"name":"t","description":"d","confidence":42}`), sess.AccessToken, orgID)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("create with confidence: want 400 (unknown field), got %d %s", res.StatusCode, httpclient.ReadBody(t, res))
	}
}

func TestHTTPAPI_Tickets_ReadOnlyMetadataReturned(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	deps := integration.Dependencies(t)
	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("tread-%d", time.Now().UnixNano()))
	_, trackerID := createProjectAndTrackerID(t, srv.URL, sess.AccessToken, orgID)

	body := `{"name":"ro-ticket","description":"d"}`
	resC := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/ticket-trackers/"+trackerID+"/tickets", strings.NewReader(body), sess.AccessToken, orgID)
	if resC.StatusCode != http.StatusCreated {
		t.Fatalf("create: %d %s", resC.StatusCode, httpclient.ReadBody(t, resC))
	}
	ticketID := httpclient.DecodeJSON[ticketSummaryDTO](t, httpclient.ReadBody(t, resC)).ID
	if ticketID == "" {
		t.Fatal("empty ticket id")
	}

	integration.SetTicketAIMetadata(t, deps.DB, ticketID, 88, "HEAVY")

	resGet := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/tickets/"+ticketID, nil, sess.AccessToken, orgID)
	if resGet.StatusCode != http.StatusOK {
		t.Fatalf("GET: %d %s", resGet.StatusCode, httpclient.ReadBody(t, resGet))
	}
	got := httpclient.DecodeJSON[ticketDTO](t, httpclient.ReadBody(t, resGet))
	if got.Confidence == nil || *got.Confidence != 88 || got.Effort == nil || *got.Effort != "HEAVY" {
		t.Fatalf("GET ticket metadata = conf=%v effort=%v", got.Confidence, got.Effort)
	}

	resList := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/ticket-trackers/"+trackerID+"/tickets?offset=0&limit=50", nil, sess.AccessToken, orgID)
	list := httpclient.DecodeJSON[struct {
		Items []ticketSummaryDTO `json:"items"`
	}](t, httpclient.ReadBody(t, resList))
	if resList.StatusCode != http.StatusOK {
		t.Fatalf("list: %d", resList.StatusCode)
	}
	var found *ticketSummaryDTO
	for i := range list.Items {
		if list.Items[i].ID == ticketID {
			found = &list.Items[i]
			break
		}
	}
	if found == nil || found.Confidence == nil || *found.Confidence != 88 || found.Effort == nil || *found.Effort != "HEAVY" {
		t.Fatalf("list item metadata = %+v", found)
	}

	patchBody := `{"name":"ro-ticket-renamed"}`
	resPatch := httpclient.JSONRequest(t, http.MethodPatch, srv.URL+"/v1/tickets/"+ticketID, strings.NewReader(patchBody), sess.AccessToken, orgID)
	if resPatch.StatusCode != http.StatusOK {
		t.Fatalf("PATCH: %d %s", resPatch.StatusCode, httpclient.ReadBody(t, resPatch))
	}
	patched := httpclient.DecodeJSON[ticketSummaryDTO](t, httpclient.ReadBody(t, resPatch))
	if patched.Name != "ro-ticket-renamed" || patched.Confidence == nil || *patched.Confidence != 88 {
		t.Fatalf("patch should return name + preserved metadata: %+v", patched)
	}

	resBad := httpclient.JSONRequest(t, http.MethodPatch, srv.URL+"/v1/tickets/"+ticketID,
		strings.NewReader(`{"confidence":1}`), sess.AccessToken, orgID)
	if resBad.StatusCode != http.StatusBadRequest {
		t.Fatalf("PATCH with confidence: want 400, got %d", resBad.StatusCode)
	}
}

// L4: create validation, transition validation, unknown id.

func TestHTTPAPI_Tickets_L4_CreateMissingName(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("t4n-%d", time.Now().UnixNano()))
	_, trackerID := createProjectAndTrackerID(t, srv.URL, sess.AccessToken, orgID)

	body := `{"description":"only desc"}`
	res := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/ticket-trackers/"+trackerID+"/tickets", strings.NewReader(body), sess.AccessToken, orgID)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("create without name: status = %d, body = %s", res.StatusCode, string(httpclient.ReadBody(t, res)))
	}
}

func TestHTTPAPI_Tickets_L4_CreateMissingDescription(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("t4d-%d", time.Now().UnixNano()))
	_, trackerID := createProjectAndTrackerID(t, srv.URL, sess.AccessToken, orgID)

	body := `{"name":"x"}`
	res := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/ticket-trackers/"+trackerID+"/tickets", strings.NewReader(body), sess.AccessToken, orgID)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("create without description: status = %d, body = %s", res.StatusCode, string(httpclient.ReadBody(t, res)))
	}
}

func TestHTTPAPI_Tickets_L4_TransitionEmptyStatus(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("t4s-%d", time.Now().UnixNano()))
	_, trackerID := createProjectAndTrackerID(t, srv.URL, sess.AccessToken, orgID)

	createBody := `{"name":"t","description":"d"}`
	resC := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/ticket-trackers/"+trackerID+"/tickets", strings.NewReader(createBody), sess.AccessToken, orgID)
	if resC.StatusCode != http.StatusCreated {
		t.Fatalf("create: %d %s", resC.StatusCode, httpclient.ReadBody(t, resC))
	}
	ticketID := httpclient.DecodeJSON[ticketSummaryDTO](t, httpclient.ReadBody(t, resC)).ID

	res := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/tickets/"+ticketID+"/transition", strings.NewReader(`{"status":""}`), sess.AccessToken, orgID)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("transition empty status: %d %s", res.StatusCode, string(httpclient.ReadBody(t, res)))
	}
}

func TestHTTPAPI_Tickets_L1_HumanTransitionBypassesStateMachine(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("t4i-%d", time.Now().UnixNano()))
	_, trackerID := createProjectAndTrackerID(t, srv.URL, sess.AccessToken, orgID)

	createBody := `{"name":"t","description":"d"}`
	resC := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/ticket-trackers/"+trackerID+"/tickets", strings.NewReader(createBody), sess.AccessToken, orgID)
	if resC.StatusCode != http.StatusCreated {
		t.Fatalf("create: %d %s", resC.StatusCode, httpclient.ReadBody(t, resC))
	}
	ticketID := httpclient.DecodeJSON[ticketSummaryDTO](t, httpclient.ReadBody(t, resC)).ID

	// Human-driven transitions skip the state-machine invariants, so a ticket
	// can move anywhere (e.g. BACKLOG straight to IN_PROGRESS).
	res := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/tickets/"+ticketID+"/transition", strings.NewReader(`{"status":"IN_PROGRESS"}`), sess.AccessToken, orgID)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("human transition: status = %d, body = %s", res.StatusCode, string(httpclient.ReadBody(t, res)))
	}
	got := httpclient.DecodeJSON[ticketSummaryDTO](t, httpclient.ReadBody(t, res))
	if got.Status != "IN_PROGRESS" {
		t.Fatalf("status after transition = %q, want IN_PROGRESS", got.Status)
	}
}

func TestHTTPAPI_Tickets_L4_GetUnknownID(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("t404-%d", time.Now().UnixNano()))
	unknown := "44444444-4444-4444-8444-444444444444"
	res := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/tickets/"+unknown, nil, sess.AccessToken, orgID)
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("GET unknown ticket status = %d, body = %s", res.StatusCode, string(httpclient.ReadBody(t, res)))
	}
}

// L5: list tickets pagination (Chunk + PaginationFromRequest).

func TestHTTPAPI_Tickets_L5_ListPagination(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("t5-%d", time.Now().UnixNano()))
	_, trackerID := createProjectAndTrackerID(t, srv.URL, sess.AccessToken, orgID)

	for i := range 2 {
		body := fmt.Sprintf(`{"name":"pag-%d-%d","description":"d"}`, time.Now().UnixNano(), i)
		res := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/ticket-trackers/"+trackerID+"/tickets", strings.NewReader(body), sess.AccessToken, orgID)
		if res.StatusCode != http.StatusCreated {
			t.Fatalf("create ticket %d: %d %s", i, res.StatusCode, httpclient.ReadBody(t, res))
		}
	}

	resLimit1 := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/ticket-trackers/"+trackerID+"/tickets?offset=0&limit=1", nil, sess.AccessToken, orgID)
	body1 := httpclient.ReadBody(t, resLimit1)
	if resLimit1.StatusCode != http.StatusOK {
		t.Fatalf("list limit=1: %d %s", resLimit1.StatusCode, body1)
	}
	chunk1 := httpclient.DecodeJSON[struct {
		Offset int                `json:"offset"`
		Limit  int                `json:"limit"`
		Total  int                `json:"total"`
		Items  []ticketSummaryDTO `json:"items"`
	}](t, body1)
	if chunk1.Limit != 1 || len(chunk1.Items) > 1 || chunk1.Total < 2 {
		t.Fatalf("limit=1 chunk = %+v", chunk1)
	}

	resDefault := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/ticket-trackers/"+trackerID+"/tickets", nil, sess.AccessToken, orgID)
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

	resHuge := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/ticket-trackers/"+trackerID+"/tickets?limit=5000", nil, sess.AccessToken, orgID)
	huge := httpclient.DecodeJSON[struct {
		Limit int `json:"limit"`
	}](t, httpclient.ReadBody(t, resHuge))
	if resHuge.StatusCode != http.StatusOK {
		t.Fatalf("list huge limit: %d", resHuge.StatusCode)
	}
	if huge.Limit != 1000 {
		t.Fatalf("clamped limit = %d, want 1000", huge.Limit)
	}
}
