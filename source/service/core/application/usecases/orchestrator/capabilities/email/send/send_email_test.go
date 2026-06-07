package send_test

import (
	"context"
	"errors"
	"testing"

	sendemail "naokiagents/service/core/application/usecases/orchestrator/capabilities/email/send"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
)

type fakeMailer struct {
	msg output.EmailMessage
	err error
}

func (f *fakeMailer) Send(_ context.Context, msg output.EmailMessage) error {
	f.msg = msg
	return f.err
}

func TestExecute_Success(t *testing.T) {
	m := &fakeMailer{}
	uc := sendemail.NewUseCase(m)

	resp, err := uc.Execute(context.Background(), sendemail.Command{
		To: "a@example.com", From: "from@example.com",
		Subject: "invite", HTML: "<p>hi</p>", Text: "hi",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.LogStatus != job.LogStatusSucceeded {
		t.Fatalf("LogStatus = %q, want %q", resp.LogStatus, job.LogStatusSucceeded)
	}
	if resp.Note != "sent to a@example.com" {
		t.Errorf("Note = %q", resp.Note)
	}
	if m.msg.To != "a@example.com" || m.msg.Subject != "invite" {
		t.Errorf("mailer msg = %+v", m.msg)
	}
}

func TestExecute_MissingRecipient(t *testing.T) {
	uc := sendemail.NewUseCase(&fakeMailer{})

	resp, err := uc.Execute(context.Background(), sendemail.Command{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.LogStatus != job.LogStatusUnworkable {
		t.Fatalf("LogStatus = %q, want %q", resp.LogStatus, job.LogStatusUnworkable)
	}
}

func TestExecute_SMTPSendFailed(t *testing.T) {
	m := &fakeMailer{err: errors.New("connection refused")}
	uc := sendemail.NewUseCase(m)

	resp, err := uc.Execute(context.Background(), sendemail.Command{
		To: "a@example.com", From: "from@example.com", Subject: "invite",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.LogStatus != job.LogStatusFailed {
		t.Fatalf("LogStatus = %q, want %q", resp.LogStatus, job.LogStatusFailed)
	}
	if resp.Note == "" {
		t.Fatal("expected failure note")
	}
}
