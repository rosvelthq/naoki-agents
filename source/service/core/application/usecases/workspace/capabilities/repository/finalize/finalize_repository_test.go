package finalize

import "testing"

func TestErrSmokeToolFailureErrorIncludesStep(t *testing.T) {
	err := (&ErrSmokeToolFailure{
		Workflow: "SETUP", ExitCode: 1, FailedStep: 2,
		FailedCommand: "bundle exec rails db:prepare",
	}).Error()
	want := `smoke failed in SETUP: step 2 "bundle exec rails db:prepare" exited 1`
	if err != want {
		t.Fatalf("got %q want %q", err, want)
	}
}

func TestErrSmokeToolFailureErrorUsesRunMessage(t *testing.T) {
	err := (&ErrSmokeToolFailure{
		Workflow: "RUN", Message: "nothing listened on port 3000 after 240s; listening ports: 8080(wildcard)",
	}).Error()
	if want := "smoke failed in RUN: nothing listened on port 3000 after 240s; listening ports: 8080(wildcard)"; err != want {
		t.Fatalf("got %q want %q", err, want)
	}
}
