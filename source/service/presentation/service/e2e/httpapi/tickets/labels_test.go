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

// Step 28 / routes 25–27: ticket labels.

func TestHTTPAPI_Labels_L1_AddListDelete(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("lbl-%d", time.Now().UnixNano()))
	_, trackerID := createProjectAndTrackerID(t, srv.URL, sess.AccessToken, orgID)
	ticketID := createTicket(t, srv.URL, sess.AccessToken, orgID, trackerID, fmt.Sprintf("t-%d", time.Now().UnixNano()), "d")

	label := "e2e-label"
	addBody := fmt.Sprintf(`{"label":%q}`, label)
	resAdd := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/tickets/"+ticketID+"/labels", strings.NewReader(addBody), sess.AccessToken, orgID)
	if resAdd.StatusCode != http.StatusNoContent {
		t.Fatalf("POST label status = %d, body = %s", resAdd.StatusCode, string(httpclient.ReadBody(t, resAdd)))
	}

	resList := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/tickets/"+ticketID+"/labels", nil, sess.AccessToken, orgID)
	bodyList := httpclient.ReadBody(t, resList)
	if resList.StatusCode != http.StatusOK {
		t.Fatalf("GET labels status = %d, body = %s", resList.StatusCode, bodyList)
	}
	list := httpclient.DecodeJSON[struct {
		Items []struct {
			Label string `json:"label"`
		} `json:"items"`
	}](t, bodyList)
	found := false
	for _, it := range list.Items {
		if it.Label == label {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("list labels missing %q: %+v", label, list)
	}

	rmBody := fmt.Sprintf(`{"label":%q}`, label)
	resRm := httpclient.JSONRequest(t, http.MethodDelete, srv.URL+"/v1/tickets/"+ticketID+"/labels", strings.NewReader(rmBody), sess.AccessToken, orgID)
	if resRm.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE label status = %d, body = %s", resRm.StatusCode, string(httpclient.ReadBody(t, resRm)))
	}

	resList2 := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/tickets/"+ticketID+"/labels", nil, sess.AccessToken, orgID)
	list2 := httpclient.DecodeJSON[struct {
		Total int `json:"total"`
	}](t, httpclient.ReadBody(t, resList2))
	if resList2.StatusCode != http.StatusOK {
		t.Fatalf("GET labels after delete: %d", resList2.StatusCode)
	}
	if list2.Total != 0 {
		t.Fatalf("labels total after delete = %d, want 0", list2.Total)
	}
}

func TestHTTPAPI_Labels_L4_DuplicateAdd(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("lbdup-%d", time.Now().UnixNano()))
	_, trackerID := createProjectAndTrackerID(t, srv.URL, sess.AccessToken, orgID)
	ticketID := createTicket(t, srv.URL, sess.AccessToken, orgID, trackerID, "t", "d")

	body := `{"label":"dup"}`
	res1 := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/tickets/"+ticketID+"/labels", strings.NewReader(body), sess.AccessToken, orgID)
	if res1.StatusCode != http.StatusNoContent {
		t.Fatalf("first add: %d %s", res1.StatusCode, httpclient.ReadBody(t, res1))
	}
	res2 := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/tickets/"+ticketID+"/labels", strings.NewReader(body), sess.AccessToken, orgID)
	if res2.StatusCode != http.StatusBadRequest {
		t.Fatalf("duplicate add: status = %d, body = %s", res2.StatusCode, string(httpclient.ReadBody(t, res2)))
	}
}

func TestHTTPAPI_Labels_L4_DeleteUnknownLabel(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("lbrm-%d", time.Now().UnixNano()))
	_, trackerID := createProjectAndTrackerID(t, srv.URL, sess.AccessToken, orgID)
	ticketID := createTicket(t, srv.URL, sess.AccessToken, orgID, trackerID, "t", "d")

	body := `{"label":"never-added"}`
	res := httpclient.JSONRequest(t, http.MethodDelete, srv.URL+"/v1/tickets/"+ticketID+"/labels", strings.NewReader(body), sess.AccessToken, orgID)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("DELETE unknown label: status = %d, body = %s", res.StatusCode, string(httpclient.ReadBody(t, res)))
	}
}

func TestHTTPAPI_Labels_L4_EmptyLabelOnAdd(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("lbem-%d", time.Now().UnixNano()))
	_, trackerID := createProjectAndTrackerID(t, srv.URL, sess.AccessToken, orgID)
	ticketID := createTicket(t, srv.URL, sess.AccessToken, orgID, trackerID, "t", "d")

	res := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/tickets/"+ticketID+"/labels", strings.NewReader(`{"label":""}`), sess.AccessToken, orgID)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("empty label add: status = %d, body = %s", res.StatusCode, string(httpclient.ReadBody(t, res)))
	}
}
