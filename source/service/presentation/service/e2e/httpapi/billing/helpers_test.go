//go:build integration

package billing

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stripe/stripe-go/v82"
	"github.com/stripe/stripe-go/v82/webhook"

	"naokiagents/service/presentation/service/e2e/internal/httpclient"
	"naokiagents/service/presentation/service/e2e/internal/integration"
)

const (
	stripeWebhookSecret = "whsec_test_naoki"
	mockProPriceRID     = "price_mock_pro"
)

func seedMockProPrice(t *testing.T) {
	t.Helper()
	db := integration.Dependencies(t).DB
	ctx := context.Background()
	_, err := db.ExecContext(ctx, `
		INSERT INTO bil_plans (
			code, interval, billing_mode, name, description,
			unit_amount_cents, currency, limits, is_public, active, sort, price_rid
		)
		SELECT
			'pro', 'month', 'per_seat', 'Pro', 'e2e paid package',
			9900, 'usd',
			'{"seats":10,"projects":20,"repositories":20,"tickets":2000,"threads_per_ticket":25,"mcp_servers":20}'::jsonb,
			true, true, 20, $1
		WHERE NOT EXISTS (
			SELECT 1 FROM bil_plans WHERE code = 'pro' AND interval = 'month' AND active
		)`,
		mockProPriceRID,
	)
	if err != nil {
		t.Fatalf("insert e2e pro plan: %v", err)
	}
	_, err = db.ExecContext(ctx,
		`UPDATE bil_plans SET price_rid = $1 WHERE code = 'pro' AND interval = 'month'`,
		mockProPriceRID,
	)
	if err != nil {
		t.Fatalf("seed pro price_rid: %v", err)
	}
}

func postSignedStripe(t *testing.T, baseURL string, payload []byte) *http.Response {
	t.Helper()
	signed := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{
		Payload: payload,
		Secret:  stripeWebhookSecret,
	})
	req, err := http.NewRequest(http.MethodPost, baseURL+"/v1/webhooks/stripe", bytes.NewReader(signed.Payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Stripe-Signature", signed.Header)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func stripeEventJSON(id, eventType string, object map[string]any) []byte {
	return stripeEventJSONAt(id, eventType, time.Now(), object)
}

func stripeEventJSONAt(id, eventType string, created time.Time, object map[string]any) []byte {
	raw, err := json.Marshal(map[string]any{
		"id":          id,
		"object":      "event",
		"type":        eventType,
		"api_version": stripe.APIVersion,
		"created":     created.Unix(),
		"data":        map[string]any{"object": object},
	})
	if err != nil {
		panic(err)
	}
	return raw
}

func subscriptionObject(orgID, subRID, customerRID, status string, quantity int64) map[string]any {
	now := time.Now().Unix()
	return map[string]any{
		"id":                   subRID,
		"status":               status,
		"customer":             customerRID,
		"cancel_at_period_end": false,
		"metadata":             map[string]string{"organization_id": orgID},
		"items": map[string]any{
			"object": "list",
			"data": []map[string]any{{
				"id":                   "si_1",
				"quantity":             quantity,
				"current_period_start": now,
				"current_period_end":   now + 86400,
				"price":                map[string]any{"id": mockProPriceRID},
			}},
		},
	}
}

func subscriptionRID(t *testing.T, orgID string) string {
	t.Helper()
	var rid *string
	err := integration.Dependencies(t).DB.QueryRowContext(context.Background(),
		`SELECT subscription_rid FROM bil_subscriptions WHERE organization_id = $1`, orgID,
	).Scan(&rid)
	if err != nil {
		t.Fatalf("load subscription_rid: %v", err)
	}
	if rid == nil {
		return ""
	}
	return *rid
}

func seatSyncJobCount(t *testing.T, orgID string) int {
	t.Helper()
	var n int
	err := integration.Dependencies(t).DB.QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM orc_jobs
		 WHERE kind = 'BILLING_SEAT_SYNC'
		   AND idempotency = $1`,
		fmt.Sprintf("org:%s:billing:seatsync", orgID),
	).Scan(&n)
	if err != nil {
		t.Fatalf("count seat sync jobs: %v", err)
	}
	return n
}

func inviteAndAccept(t *testing.T, baseURL, orgID string, owner httpclient.Session) httpclient.Session {
	t.Helper()
	email := fmt.Sprintf("bill-member-%d@example.com", time.Now().UnixNano())
	member := httpclient.SignupUser(t, baseURL, email, httpclient.IntegrationTestPassword)
	body := fmt.Sprintf(`{"email":%q,"roleName":"member"}`, email)
	res := httpclient.JSONRequest(t, http.MethodPost, baseURL+"/v1/organizations/members/invite", stringsReader(body), owner.AccessToken, orgID)
	raw := httpclient.ReadBody(t, res)
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("invite: %d %s", res.StatusCode, raw)
	}
	token := httpclient.DecodeJSON[map[string]any](t, raw)["inviteToken"].(string)
	acc := httpclient.JSONRequest(t, http.MethodPost, baseURL+"/v1/invites/"+token+"/accept", nil, member.AccessToken, "")
	if acc.StatusCode != http.StatusOK {
		t.Fatalf("accept: %d %s", acc.StatusCode, httpclient.ReadBody(t, acc))
	}
	return member
}

func stringsReader(s string) *bytes.Reader {
	return bytes.NewReader([]byte(s))
}
