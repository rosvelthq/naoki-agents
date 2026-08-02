package environmentteardown

import (
	"encoding/json"
	"testing"

	"naokiagents/service/core/application/library/jobenqueue"
	"naokiagents/service/core/domain/job"
)

// The queue collapses an enqueue onto any QUEUED or RUNNING row with the same idempotency
// key and keeps the *original* payload. Destroy and hard reboot are the same job kind on
// the same environment, so on a shared key the second request runs the first one's intent:
// destroy-then-reboot leaves the preview dead, reboot-then-destroy leaves it alive.
func TestIdempotencyKeySeparatesRebootFromTeardown(t *testing.T) {
	teardown := JobRequest{EnvironmentID: "env-1"}
	reboot := JobRequest{EnvironmentID: "env-1", Reboot: true}

	if teardown.IdempotencyKey() == reboot.IdempotencyKey() {
		t.Fatalf("destroy and reboot share idempotency key %q", teardown.IdempotencyKey())
	}
	if got, want := teardown.IdempotencyKey(), "environment-teardown:env-1:teardown"; got != want {
		t.Fatalf("teardown key = %q, want %q", got, want)
	}
	if got, want := reboot.IdempotencyKey(), "environment-teardown:env-1:reboot"; got != want {
		t.Fatalf("reboot key = %q, want %q", got, want)
	}
}

// Distinct idempotency keys let both jobs exist at once, which is only safe because the
// lock keeps them from running at once: a reboot's provision must not race a destroy's
// teardown on the same environment.
func TestLockKeySerialisesRebootAndTeardown(t *testing.T) {
	teardown := JobRequest{EnvironmentID: "env-1"}
	reboot := JobRequest{EnvironmentID: "env-1", Reboot: true}

	if teardown.LockKey() != reboot.LockKey() {
		t.Fatalf("lock keys diverge: %q vs %q", teardown.LockKey(), reboot.LockKey())
	}
	if got, want := teardown.LockKey(), "environment-teardown:env-1"; got != want {
		t.Fatalf("lock key = %q, want %q", got, want)
	}
	if (JobRequest{EnvironmentID: "env-2"}).LockKey() == teardown.LockKey() {
		t.Fatal("lock key must not serialise unrelated environments")
	}
}

// Ticket-scoped teardowns (the ticket-move sweep) have no environment ID.
func TestKeysFallBackToTicket(t *testing.T) {
	r := JobRequest{TicketID: "tkt-1"}
	if got, want := r.IdempotencyKey(), "environment-teardown:tkt-1:teardown"; got != want {
		t.Fatalf("idempotency key = %q, want %q", got, want)
	}
	if got, want := r.LockKey(), "environment-teardown:tkt-1"; got != want {
		t.Fatalf("lock key = %q, want %q", got, want)
	}
}

func TestCustomIdempotencyKeyWins(t *testing.T) {
	r := JobRequest{
		JobConfiguration: jobenqueue.JobConfiguration{CustomIdempotencyKey: "custom"},
		EnvironmentID:    "env-1",
	}
	if got := r.IdempotencyKey(); got != "custom" {
		t.Fatalf("idempotency key = %q", got)
	}
}

// A reboot provisions, and a retry after a successful provision collides with the
// one-active-environment-per-ticket rule.
func TestMaxAttempts(t *testing.T) {
	if got := (JobRequest{EnvironmentID: "env-1", Reboot: true}).MaxAttempts(); got != 1 {
		t.Fatalf("reboot attempts = %d, want 1", got)
	}
	if got := (JobRequest{EnvironmentID: "env-1"}).MaxAttempts(); got != job.DefaultMaxAttempts {
		t.Fatalf("teardown attempts = %d, want %d", got, job.DefaultMaxAttempts)
	}
}

func TestPayloadCarriesIntent(t *testing.T) {
	raw, err := JobRequest{EnvironmentID: "env-1", TicketID: "tkt-1", Reboot: true, CreatedBy: "acct-1"}.PayloadBytes()
	if err != nil {
		t.Fatal(err)
	}
	var got JobPayload
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !got.Reboot || got.EnvironmentID != "env-1" || got.TicketID != "tkt-1" || got.CreatedBy != "acct-1" {
		t.Fatalf("payload = %+v", got)
	}
}
