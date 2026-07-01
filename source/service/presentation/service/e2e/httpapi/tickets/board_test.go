//go:build integration

package tickets

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"naokiagents/service/presentation/service/e2e/internal/httpclient"
	"naokiagents/service/presentation/service/e2e/internal/integration"
)

// Route: GET /v1/board — cross-project aggregate board.

type boardTicketDTO struct {
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	Status            string   `json:"status"`
	ProjectID         string   `json:"projectId"`
	ProjectName       string   `json:"projectName"`
	TrackerID         string   `json:"trackerId"`
	AssignedMemberIDs []string `json:"assignedMemberIds"`
	Labels            []string `json:"labels"`
}

type boardDTO struct {
	Tickets  []boardTicketDTO `json:"tickets"`
	Projects []struct {
		ID string `json:"id"`
	} `json:"projects"`
	MembersByProject map[string][]string `json:"membersByProject"`
}

func TestHTTPAPI_Board_L1_AggregatesTicketsAndMembers(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("board-%d", time.Now().UnixNano()))
	projectID, trackerID := createProjectAndTrackerID(t, srv.URL, sess.AccessToken, orgID)
	ticketID := createTicket(t, srv.URL, sess.AccessToken, orgID, trackerID, "Board card", "d")

	res := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/board", nil, sess.AccessToken, orgID)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("board: %d %s", res.StatusCode, string(httpclient.ReadBody(t, res)))
	}
	board := httpclient.DecodeJSON[boardDTO](t, httpclient.ReadBody(t, res))

	var found *boardTicketDTO
	for i := range board.Tickets {
		if board.Tickets[i].ID == ticketID {
			found = &board.Tickets[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("board tickets missing created ticket %s: %+v", ticketID, board.Tickets)
	}
	if found.ProjectID != projectID {
		t.Errorf("ticket ProjectID = %q, want %q", found.ProjectID, projectID)
	}
	if found.TrackerID != trackerID {
		t.Errorf("ticket TrackerID = %q, want %q", found.TrackerID, trackerID)
	}
	if _, ok := board.MembersByProject[projectID]; !ok {
		t.Errorf("membersByProject missing project %s: %+v", projectID, board.MembersByProject)
	}
}

func TestHTTPAPI_Board_L5_ProjectFilter(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("board-f-%d", time.Now().UnixNano()))
	projectID, trackerID := createProjectAndTrackerID(t, srv.URL, sess.AccessToken, orgID)
	createTicket(t, srv.URL, sess.AccessToken, orgID, trackerID, "Only card", "d")

	res := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/board?projectId="+projectID, nil, sess.AccessToken, orgID)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("board filtered: %d %s", res.StatusCode, string(httpclient.ReadBody(t, res)))
	}
	board := httpclient.DecodeJSON[boardDTO](t, httpclient.ReadBody(t, res))

	if len(board.Projects) != 1 || board.Projects[0].ID != projectID {
		t.Fatalf("filtered board projects = %+v, want only %s", board.Projects, projectID)
	}
	for _, tk := range board.Tickets {
		if tk.ProjectID != projectID {
			t.Errorf("filtered board leaked ticket from project %s", tk.ProjectID)
		}
	}
}
