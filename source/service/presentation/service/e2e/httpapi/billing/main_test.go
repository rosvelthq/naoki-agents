//go:build integration

package billing

import (
	"os"
	"testing"

	"naokiagents/service/presentation/service/e2e/internal/integration"
	"naokiagents/service/presentation/service/internal/bootstrap/config"
)

func TestMain(m *testing.M) {
	_ = os.Setenv("INTERNAL__BILLING__ENABLED", "true")
	_ = os.Setenv("INTERNAL__BILLING__DEFAULT_PLAN_CODE", "free")
	_ = os.Setenv("EXTERNALS__STRIPE__SECRET_KEY", config.MockStripeSecretKey)
	_ = os.Setenv("EXTERNALS__STRIPE__WEBHOOK_SECRET", stripeWebhookSecret)
	_ = os.Setenv("INTERNAL__BILLING__CHECKOUT_SUCCESS_URL", "http://localhost:5173/billing/success")
	_ = os.Setenv("INTERNAL__BILLING__CHECKOUT_CANCEL_URL", "http://localhost:5173/billing/cancel")
	_ = os.Setenv("INTERNAL__BILLING__PORTAL_RETURN_URL", "http://localhost:5173/billing")
	os.Exit(integration.Run(m))
}
