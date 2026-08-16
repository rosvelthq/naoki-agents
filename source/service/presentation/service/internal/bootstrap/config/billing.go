package config

import (
	"fmt"
	"net/url"
	"strings"

	"naokiagents/service/presentation/service/internal/bootstrap/env"
)

// MockStripeSecretKey selects the in-process billing mock adapter instead of Stripe.
const MockStripeSecretKey = "sk_test_naoki_mock"

type BillingConfig struct {
	Enabled             bool
	DefaultPlanCode     string
	StripeSecretKey     string
	StripeWebhookSecret string
	CheckoutSuccessURL  string
	CheckoutCancelURL   string
	PortalReturnURL     string
}

func loadBilling() (BillingConfig, error) {
	code := strings.TrimSpace(env.GetString("INTERNAL:BILLING:DEFAULT_PLAN_CODE").Default("free"))
	if code == "" {
		return BillingConfig{}, fmt.Errorf("INTERNAL__BILLING__DEFAULT_PLAN_CODE is required")
	}
	cfg := BillingConfig{
		Enabled:             env.GetBool("INTERNAL:BILLING:ENABLED").Default(false),
		DefaultPlanCode:     code,
		StripeSecretKey:     strings.TrimSpace(env.GetString("EXTERNALS:STRIPE:SECRET_KEY").Default("")),
		StripeWebhookSecret: strings.TrimSpace(env.GetString("EXTERNALS:STRIPE:WEBHOOK_SECRET").Default("")),
		CheckoutSuccessURL:  strings.TrimSpace(env.GetString("INTERNAL:BILLING:CHECKOUT_SUCCESS_URL").Default("")),
		CheckoutCancelURL:   strings.TrimSpace(env.GetString("INTERNAL:BILLING:CHECKOUT_CANCEL_URL").Default("")),
		PortalReturnURL:     strings.TrimSpace(env.GetString("INTERNAL:BILLING:PORTAL_RETURN_URL").Default("")),
	}
	if !cfg.Enabled {
		return cfg, nil
	}
	required := []struct {
		name, value string
	}{
		{"EXTERNALS__STRIPE__SECRET_KEY", cfg.StripeSecretKey},
		{"EXTERNALS__STRIPE__WEBHOOK_SECRET", cfg.StripeWebhookSecret},
		{"INTERNAL__BILLING__CHECKOUT_SUCCESS_URL", cfg.CheckoutSuccessURL},
		{"INTERNAL__BILLING__CHECKOUT_CANCEL_URL", cfg.CheckoutCancelURL},
		{"INTERNAL__BILLING__PORTAL_RETURN_URL", cfg.PortalReturnURL},
	}
	for _, item := range required {
		if item.value == "" {
			return BillingConfig{}, fmt.Errorf("%s is required when INTERNAL__BILLING__ENABLED=true", item.name)
		}
	}
	for _, item := range []struct{ name, value string }{
		{"INTERNAL__BILLING__CHECKOUT_SUCCESS_URL", cfg.CheckoutSuccessURL},
		{"INTERNAL__BILLING__CHECKOUT_CANCEL_URL", cfg.CheckoutCancelURL},
		{"INTERNAL__BILLING__PORTAL_RETURN_URL", cfg.PortalReturnURL},
	} {
		if err := validateBillingURL(item.name, item.value); err != nil {
			return BillingConfig{}, err
		}
	}
	return cfg, nil
}

func validateBillingURL(name, raw string) error {
	u, err := url.Parse(raw)
	if err != nil || !u.IsAbs() || u.Host == "" {
		return fmt.Errorf("%s must be an absolute URL", name)
	}
	host := strings.ToLower(u.Hostname())
	if u.Scheme == "https" {
		return nil
	}
	if u.Scheme == "http" && (host == "localhost" || host == "127.0.0.1") {
		return nil
	}
	return fmt.Errorf("%s must use https", name)
}
