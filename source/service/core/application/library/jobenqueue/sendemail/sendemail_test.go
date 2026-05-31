package sendemail_test

import (
	"testing"

	"naokiagents/service/core/application/library/jobenqueue"
	sendemailenqueue "naokiagents/service/core/application/library/jobenqueue/sendemail"
	"naokiagents/service/core/domain/job"
)

func TestJobRequest_RequiresCustomIdempotencyKey(t *testing.T) {
	_, err := sendemailenqueue.JobRequest{
		To:      "to@example.com",
		From:    "from@example.com",
		Subject: "Hello",
	}.PayloadBytes()
	if err == nil {
		t.Fatal("expected error without CustomIdempotencyKey")
	}
}

func TestJobRequest_DecodeContract(t *testing.T) {
	raw, err := sendemailenqueue.JobRequest{
		To:      "to@example.com",
		From:    "from@example.com",
		Subject: "Hello",
		HTML:    "<p>hi</p>",
		Text:    "hi",
		JobConfiguration: jobenqueue.JobConfiguration{
			CustomIdempotencyKey: "idem",
		},
	}.PayloadBytes()
	if err != nil {
		t.Fatal(err)
	}
	p, err := job.UnmarshalEmailPayload(raw)
	if err != nil {
		t.Fatal(err)
	}
	if p.To != "to@example.com" || p.From != "from@example.com" || p.Subject != "Hello" {
		t.Fatalf("payload = %+v", p)
	}
	if p.HTML != "<p>hi</p>" || p.Text != "hi" {
		t.Fatalf("body = %+v", p)
	}
}
