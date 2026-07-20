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

// Step 28 / routes 31–34: threads and messages.

type threadDTO struct {
	ID   string `json:"id"`
	Type string `json:"type"`
}

type messageDTO struct {
	ID              string  `json:"id"`
	Message         string  `json:"message"`
	ParentMessageID *string `json:"parentMessageId"`
	AgentID         *string `json:"agentId"`
}

func TestHTTPAPI_ThreadsMessages_L1_CreateThreadListPostMessageList(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("th-%d", time.Now().UnixNano()))
	_, trackerID := createProjectAndTrackerID(t, srv.URL, sess.AccessToken, orgID)
	ticketID := createTicket(t, srv.URL, sess.AccessToken, orgID, trackerID, fmt.Sprintf("tm-%d", time.Now().UnixNano()), "d")

	resTh := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/tickets/"+ticketID+"/threads", strings.NewReader(`{"type":"DISCUSSION"}`), sess.AccessToken, orgID)
	bodyTh := httpclient.ReadBody(t, resTh)
	if resTh.StatusCode != http.StatusCreated {
		t.Fatalf("POST thread status = %d, body = %s", resTh.StatusCode, bodyTh)
	}
	threadID := httpclient.DecodeJSON[struct {
		ID string `json:"id"`
	}](t, bodyTh).ID
	if threadID == "" {
		t.Fatalf("thread id missing")
	}

	resListTh := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/tickets/"+ticketID+"/threads", nil, sess.AccessToken, orgID)
	bodyListTh := httpclient.ReadBody(t, resListTh)
	if resListTh.StatusCode != http.StatusOK {
		t.Fatalf("GET threads status = %d, body = %s", resListTh.StatusCode, bodyListTh)
	}
	thChunk := httpclient.DecodeJSON[struct {
		Offset int         `json:"offset"`
		Limit  int         `json:"limit"`
		Total  int         `json:"total"`
		Items  []threadDTO `json:"items"`
	}](t, bodyListTh)
	found := false
	for _, it := range thChunk.Items {
		if it.ID == threadID && it.Type == "DISCUSSION" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("list threads missing created thread: %+v", thChunk)
	}

	msgText := "hello from e2e"
	resMsg := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/threads/"+threadID+"/messages", strings.NewReader(fmt.Sprintf(`{"message":%q}`, msgText)), sess.AccessToken, orgID)
	bodyMsg := httpclient.ReadBody(t, resMsg)
	if resMsg.StatusCode != http.StatusCreated {
		t.Fatalf("POST message status = %d, body = %s", resMsg.StatusCode, bodyMsg)
	}
	parentID := httpclient.DecodeJSON[struct {
		ID string `json:"id"`
	}](t, bodyMsg).ID
	if parentID == "" {
		t.Fatal("parent message id missing")
	}

	replyText := "reply from e2e"
	resReply := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/threads/"+threadID+"/messages", strings.NewReader(fmt.Sprintf(`{"message":%q,"parentMessageId":%q}`, replyText, parentID)), sess.AccessToken, orgID)
	bodyReply := httpclient.ReadBody(t, resReply)
	if resReply.StatusCode != http.StatusCreated {
		t.Fatalf("POST reply status = %d, body = %s", resReply.StatusCode, bodyReply)
	}

	resNested := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/threads/"+threadID+"/messages", strings.NewReader(fmt.Sprintf(
		`{"message":"nested","parentMessageId":%q}`,
		httpclient.DecodeJSON[struct {
			ID string `json:"id"`
		}](t, bodyReply).ID,
	)), sess.AccessToken, orgID)
	if resNested.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("nested reply status = %d, want 422, body = %s", resNested.StatusCode, httpclient.ReadBody(t, resNested))
	}

	resListMsg := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/threads/"+threadID+"/messages", nil, sess.AccessToken, orgID)
	bodyListMsg := httpclient.ReadBody(t, resListMsg)
	if resListMsg.StatusCode != http.StatusOK {
		t.Fatalf("GET messages status = %d, body = %s", resListMsg.StatusCode, bodyListMsg)
	}
	msgChunk := httpclient.DecodeJSON[struct {
		Offset int          `json:"offset"`
		Limit  int          `json:"limit"`
		Total  int          `json:"total"`
		Items  []messageDTO `json:"items"`
	}](t, bodyListMsg)
	if msgChunk.Total < 2 {
		t.Fatalf("messages total = %d, want >= 2", msgChunk.Total)
	}
	msgFound := false
	replyFound := false
	for _, it := range msgChunk.Items {
		if it.Message == msgText {
			msgFound = true
			if it.ParentMessageID != nil {
				t.Fatalf("top-level message has parentMessageId: %+v", it)
			}
		}
		if it.Message == replyText {
			replyFound = true
			if it.ParentMessageID == nil || *it.ParentMessageID != parentID {
				t.Fatalf("reply parentMessageId = %v, want %q", it.ParentMessageID, parentID)
			}
		}
	}
	if !msgFound {
		t.Fatalf("list messages missing text: %+v", msgChunk)
	}
	if !replyFound {
		t.Fatalf("list messages missing reply: %+v", msgChunk)
	}
}

func TestHTTPAPI_Threads_L4_EmptyType(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("th4e-%d", time.Now().UnixNano()))
	_, trackerID := createProjectAndTrackerID(t, srv.URL, sess.AccessToken, orgID)
	ticketID := createTicket(t, srv.URL, sess.AccessToken, orgID, trackerID, "t", "d")

	res := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/tickets/"+ticketID+"/threads", strings.NewReader(`{"type":""}`), sess.AccessToken, orgID)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("empty thread type: status = %d, body = %s", res.StatusCode, string(httpclient.ReadBody(t, res)))
	}
}

func TestHTTPAPI_Threads_L4_InvalidThreadType(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("th4i-%d", time.Now().UnixNano()))
	_, trackerID := createProjectAndTrackerID(t, srv.URL, sess.AccessToken, orgID)
	ticketID := createTicket(t, srv.URL, sess.AccessToken, orgID, trackerID, "t", "d")

	res := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/tickets/"+ticketID+"/threads", strings.NewReader(`{"type":"NOT_A_THREAD"}`), sess.AccessToken, orgID)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid thread type: status = %d, body = %s", res.StatusCode, string(httpclient.ReadBody(t, res)))
	}
}

func TestHTTPAPI_Messages_L4_EmptyMessage(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("msg4-%d", time.Now().UnixNano()))
	_, trackerID := createProjectAndTrackerID(t, srv.URL, sess.AccessToken, orgID)
	ticketID := createTicket(t, srv.URL, sess.AccessToken, orgID, trackerID, "t", "d")

	resTh := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/tickets/"+ticketID+"/threads", strings.NewReader(`{"type":"DISCUSSION"}`), sess.AccessToken, orgID)
	if resTh.StatusCode != http.StatusCreated {
		t.Fatalf("create thread: %d %s", resTh.StatusCode, httpclient.ReadBody(t, resTh))
	}
	threadID := httpclient.DecodeJSON[struct {
		ID string `json:"id"`
	}](t, httpclient.ReadBody(t, resTh)).ID

	res := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/threads/"+threadID+"/messages", strings.NewReader(`{"message":""}`), sess.AccessToken, orgID)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("empty message: status = %d, body = %s", res.StatusCode, string(httpclient.ReadBody(t, res)))
	}
}
