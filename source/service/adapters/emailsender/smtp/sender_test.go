package smtp_test

import (
	"context"
	"testing"

	smtpsender "naokiagents/service/adapters/emailsender/smtp"
	"naokiagents/service/core/ports/output"
)

func TestBuildMIMEBody_HTMLOnly(t *testing.T) {
	s := smtpsender.NewSender(smtpsender.Config{
		Host: "localhost",
		Port: 25,
	})

	err := s.Send(context.Background(), output.EmailMessage{
		To:      "user@example.com",
		From:    "naoki@example.com",
		Subject: "Test",
		HTML:    "<h1>Hello</h1>",
	})

	if err == nil {
		t.Fatal("expected connection error, got nil")
	}
}

func TestSend_MissingFields(t *testing.T) {
	s := smtpsender.NewSender(smtpsender.Config{})

	cases := []struct {
		name string
		msg  output.EmailMessage
	}{
		{"empty to", output.EmailMessage{From: "a@b.com", HTML: "<p>x</p>"}},
		{"empty from", output.EmailMessage{To: "a@b.com", HTML: "<p>x</p>"}},
		{"empty body", output.EmailMessage{To: "a@b.com", From: "c@d.com"}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := s.Send(context.Background(), c.msg)
			if err == nil {
				t.Fatal("expected error")
			}
		})
	}
}
