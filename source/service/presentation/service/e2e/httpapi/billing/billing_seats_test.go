//go:build integration

package billing

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"naokiagents/service/presentation/service/e2e/internal/httpclient"
	"naokiagents/service/presentation/service/e2e/internal/integration"
)

func TestHTTPAPI_Billing_AcceptAndRemoveEnqueueSeatSync(t *testing.T) {
	seedMockProPrice(t)
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	owner, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("bill-seats-%d", time.Now().UnixNano()))
	n := time.Now().UnixNano()
	subRID := fmt.Sprintf("sub_seats_%d", n)
	cusRID := fmt.Sprintf("cus_seats_%d", n)
	payload := stripeEventJSON(fmt.Sprintf("evt_seats_%d", n), "customer.subscription.created",
		subscriptionObject(orgID, subRID, cusRID, "active", 1))
	res := postSignedStripe(t, srv.URL, payload)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("webhook: %d %s", res.StatusCode, httpclient.ReadBody(t, res))
	}
	res.Body.Close()

	before := seatSyncJobCount(t, orgID)
	member := inviteAndAccept(t, srv.URL, orgID, owner)
	if seatSyncJobCount(t, orgID) <= before {
		t.Fatal("accept did not enqueue BILLING_SEAT_SYNC")
	}

	del := httpclient.JSONRequest(t, http.MethodDelete, srv.URL+"/v1/organizations/members/"+member.UserID, nil, owner.AccessToken, orgID)
	if del.StatusCode != http.StatusNoContent && del.StatusCode != http.StatusOK {
		t.Fatalf("remove: %d %s", del.StatusCode, httpclient.ReadBody(t, del))
	}
	if seatSyncJobCount(t, orgID) < 1 {
		t.Fatal("expected seat sync job after remove")
	}
}
