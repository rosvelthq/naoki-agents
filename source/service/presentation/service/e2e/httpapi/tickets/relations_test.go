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

// Step 28 / routes 28–30: ticket relations.

type relationDTO struct {
	ID           string `json:"id"`
	FromTicketID string `json:"fromTicketId"`
	ToTicketID   string `json:"toTicketId"`
	Type         string `json:"type"`
}

func TestHTTPAPI_Relations_L1_ChildOfAddListDelete(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("rel-%d", time.Now().UnixNano()))
	_, trackerID := createProjectAndTrackerID(t, srv.URL, sess.AccessToken, orgID)
	idA := createTicket(t, srv.URL, sess.AccessToken, orgID, trackerID, fmt.Sprintf("a-%d", time.Now().UnixNano()), "da")
	idB := createTicket(t, srv.URL, sess.AccessToken, orgID, trackerID, fmt.Sprintf("b-%d", time.Now().UnixNano()), "db")

	addBody := fmt.Sprintf(`{"toTicketId":%q,"type":"CHILD_OF"}`, idB)
	resAdd := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/tickets/"+idA+"/relations", strings.NewReader(addBody), sess.AccessToken, orgID)
	bodyAdd := httpclient.ReadBody(t, resAdd)
	if resAdd.StatusCode != http.StatusCreated {
		t.Fatalf("POST relation status = %d, body = %s", resAdd.StatusCode, bodyAdd)
	}
	relID := httpclient.DecodeJSON[struct {
		ID string `json:"id"`
	}](t, bodyAdd).ID
	if relID == "" {
		t.Fatalf("relation id missing: %s", bodyAdd)
	}

	resList := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/tickets/"+idA+"/relations", nil, sess.AccessToken, orgID)
	bodyList := httpclient.ReadBody(t, resList)
	if resList.StatusCode != http.StatusOK {
		t.Fatalf("GET relations status = %d, body = %s", resList.StatusCode, bodyList)
	}
	list := httpclient.DecodeJSON[struct {
		Items []relationDTO `json:"items"`
	}](t, bodyList)
	found := false
	for _, it := range list.Items {
		if it.ID == relID && it.Type == "CHILD_OF" && it.FromTicketID == idA && it.ToTicketID == idB {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("list relations missing created row: %+v", list)
	}

	resDel := httpclient.JSONRequest(t, http.MethodDelete, srv.URL+"/v1/tickets/"+idA+"/relations/"+relID, nil, sess.AccessToken, orgID)
	if resDel.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE relation status = %d, body = %s", resDel.StatusCode, string(httpclient.ReadBody(t, resDel)))
	}

	resList2 := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/tickets/"+idA+"/relations", nil, sess.AccessToken, orgID)
	list2 := httpclient.DecodeJSON[struct {
		Total int           `json:"total"`
		Items []relationDTO `json:"items"`
	}](t, httpclient.ReadBody(t, resList2))
	if resList2.StatusCode != http.StatusOK {
		t.Fatalf("GET relations after delete: %d", resList2.StatusCode)
	}
	for _, it := range list2.Items {
		if it.ID == relID {
			t.Fatalf("relation still listed after delete: %+v", list2)
		}
	}
}

func TestHTTPAPI_Relations_L4_MissingFields(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("r4m-%d", time.Now().UnixNano()))
	_, trackerID := createProjectAndTrackerID(t, srv.URL, sess.AccessToken, orgID)
	idA := createTicket(t, srv.URL, sess.AccessToken, orgID, trackerID, "a", "d")

	res := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/tickets/"+idA+"/relations", strings.NewReader(`{"type":"CHILD_OF"}`), sess.AccessToken, orgID)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("missing toTicketId: status = %d, body = %s", res.StatusCode, string(httpclient.ReadBody(t, res)))
	}
}

func TestHTTPAPI_Relations_L4_InvalidRelationType(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("r4t-%d", time.Now().UnixNano()))
	_, trackerID := createProjectAndTrackerID(t, srv.URL, sess.AccessToken, orgID)
	idA := createTicket(t, srv.URL, sess.AccessToken, orgID, trackerID, "a", "d")
	idB := createTicket(t, srv.URL, sess.AccessToken, orgID, trackerID, "b", "d")

	body := fmt.Sprintf(`{"toTicketId":%q,"type":"NOT_A_REAL_TYPE"}`, idB)
	res := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/tickets/"+idA+"/relations", strings.NewReader(body), sess.AccessToken, orgID)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid relation type: status = %d, body = %s", res.StatusCode, string(httpclient.ReadBody(t, res)))
	}
}
