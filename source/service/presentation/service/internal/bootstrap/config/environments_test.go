package config

import (
	"testing"
	"time"
)

func TestLoadEnvironments_AWSLambda(t *testing.T) {
	t.Setenv("INTERNAL__ENVIRONMENT__PROVIDER", "aws-lambda")
	t.Setenv(
		"INTERNAL__ENVIRONMENT__AWS_LAMBDA__ENDPOINT",
		"http://127.0.0.1:8088",
	)
	t.Setenv("INTERNAL__ENVIRONMENT__AWS_LAMBDA__POLL_INTERVAL", "250ms")
	t.Setenv("INTERNAL__ENVIRONMENT__AWS_LAMBDA__TTL_MINUTES", "30")

	cfg, err := loadEnvironments()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ProviderMode != "aws-lambda" {
		t.Fatalf("provider mode = %q", cfg.ProviderMode)
	}
	if cfg.AWSLambda.Endpoint != "http://127.0.0.1:8088" {
		t.Fatalf("endpoint = %q", cfg.AWSLambda.Endpoint)
	}
	if cfg.AWSLambda.PollInterval != 250*time.Millisecond {
		t.Fatalf("poll interval = %s", cfg.AWSLambda.PollInterval)
	}
	if cfg.AWSLambda.TTLMinutes != 30 {
		t.Fatalf("TTL minutes = %d", cfg.AWSLambda.TTLMinutes)
	}
}

func TestLoadEnvironments_RejectsInvalidDuration(t *testing.T) {
	t.Setenv("INTERNAL__ENVIRONMENT__AWS_LAMBDA__DELETE_TIMEOUT", "eventually")

	if _, err := loadEnvironments(); err == nil {
		t.Fatal("expected invalid duration error")
	}
}
