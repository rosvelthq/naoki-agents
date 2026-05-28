package tracing_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/library/tracing"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

type recordLogger struct {
	mods []func(domainlog.Unknown) domainlog.Unknown
}

func (r *recordLogger) With(mod func(domainlog.Unknown) domainlog.Unknown) output.Logger {
	return &recordLogger{
		mods: append(append([]func(domainlog.Unknown) domainlog.Unknown{}, r.mods...), mod),
	}
}

func (r *recordLogger) Log(domainlog.Writable) {}

func TestWithFields_RoundTrip(t *testing.T) {
	ctx := context.Background()
	ctx = tracing.WithFields(ctx, "job_id", "j1", "kind", "EXECUTION")

	ff := tracing.Fields(ctx)
	if len(ff) != 4 {
		t.Fatalf("len(Fields) = %d, want 4", len(ff))
	}
	if ff[0] != "job_id" || ff[1] != "j1" {
		t.Errorf("fields = %v", ff)
	}
}

func TestWithLabels_RoundTrip(t *testing.T) {
	ctx := context.Background()
	ctx = tracing.WithLabels(ctx, "context", "job", "phase", "claim")

	ff := tracing.Fields(ctx)
	if len(ff) != 4 {
		t.Fatalf("len(Fields) = %d, want 4", len(ff))
	}
	if ff[0] != "context" || ff[1] != "job" {
		t.Errorf("fields = %v", ff)
	}
}

func TestLabelsBeforeBody(t *testing.T) {
	ctx := context.Background()
	ctx = tracing.WithFields(ctx, "job_id", "j1")
	ctx = tracing.WithLabels(ctx, "context", "job")

	ff := tracing.Fields(ctx)
	if ff[0] != "context" {
		t.Errorf("labels should come first, got %v", ff)
	}
	if ff[2] != "job_id" {
		t.Errorf("body should follow labels, got %v", ff)
	}
}

func TestWithFields_Accumulates(t *testing.T) {
	ctx := context.Background()
	ctx = tracing.WithFields(ctx, "a", "1")
	ctx = tracing.WithFields(ctx, "b", "2")

	ff := tracing.Fields(ctx)
	if len(ff) != 4 {
		t.Fatalf("len = %d, want 4", len(ff))
	}
}

func TestFields_EmptyContext(t *testing.T) {
	ff := tracing.Fields(context.Background())
	if ff != nil {
		t.Errorf("empty ctx should return nil, got %v", ff)
	}
}

func TestLoggerFromContext_EnrichesLogger(t *testing.T) {
	ctx := context.Background()
	ctx = tracing.WithFields(ctx, "job_id", "j1")
	ctx = tracing.WithLabels(ctx, "phase", "claim")

	base := &recordLogger{}
	lg := tracing.LoggerFromContext(ctx, base)

	cp, ok := lg.(*recordLogger)
	if !ok {
		t.Fatalf("unexpected type %T", lg)
	}
	if len(cp.mods) != 1 {
		t.Errorf("want 1 combined modifier, got %d", len(cp.mods))
	}

	u := cp.mods[0](domainlog.Unknown{})
	if u.Context["labels"]["phase"] != "claim" {
		t.Errorf("labels[phase] = %v, want claim", u.Context["labels"]["phase"])
	}
	if u.Context["fields"]["job_id"] != "j1" {
		t.Errorf("fields[job_id] = %v, want j1", u.Context["fields"]["job_id"])
	}
}

func TestLoggerFromContext_NoOp_WhenEmpty(t *testing.T) {
	base := &recordLogger{}
	lg := tracing.LoggerFromContext(context.Background(), base)
	if lg != base {
		t.Error("empty ctx should return base logger unchanged")
	}
}
