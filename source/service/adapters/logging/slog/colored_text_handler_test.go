package slogadapter

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestColoredTextHandler_NoColorShape(t *testing.T) {
	var buf bytes.Buffer
	h := NewColoredTextHandler(&buf, &ColoredTextHandlerOptions{NoColor: true, Level: slog.LevelDebug})
	log := slog.New(h)
	log.Info(`{"level":"info","message":"hi"}`)

	out := buf.String()
	if !strings.Contains(out, "[INF]") {
		t.Fatalf("header: %q", out)
	}
	if !strings.Contains(out, "TGS: []") || !strings.Contains(out, "MSG: hi") || !strings.Contains(out, "CTX: {}") {
		t.Fatalf("body: %q", out)
	}
}

func TestColoredTextHandler_EnabledLevel(t *testing.T) {
	var buf bytes.Buffer
	h := NewColoredTextHandler(&buf, &ColoredTextHandlerOptions{NoColor: true, Level: slog.LevelWarn})
	log := slog.New(h)
	log.Info("skip")
	log.Warn("ok")
	out := buf.String()
	if !strings.Contains(out, "WRN") || !strings.HasSuffix(strings.TrimSpace(out), "ok") {
		t.Fatalf("got %q", out)
	}
}

func TestColoredTextHandler_WithAttrs(t *testing.T) {
	var buf bytes.Buffer
	h := NewColoredTextHandler(&buf, &ColoredTextHandlerOptions{NoColor: true, Level: slog.LevelInfo})
	log := slog.New(h).With("k", "v")
	log.Info("m")
	out := buf.String()
	if !strings.Contains(out, `k="v"`) || !strings.HasSuffix(strings.TrimSpace(out), "m") {
		t.Fatalf("out: %q", out)
	}
}

func TestColoredTextHandler_Time(t *testing.T) {
	var buf bytes.Buffer
	h := NewColoredTextHandler(&buf, &ColoredTextHandlerOptions{NoColor: true, Level: slog.LevelInfo})
	ctx := context.Background()
	r := slog.NewRecord(time.Date(2024, 1, 2, 15, 4, 5, 0, time.UTC), slog.LevelInfo, "x", 0)
	_ = h.Handle(ctx, r)
	out := buf.String()
	if !strings.Contains(out, "[INF]") || !strings.HasSuffix(strings.TrimSpace(out), "x") {
		t.Fatalf("out: %q", out)
	}
}

func TestColoredTextHandler_EmptyJSONObjectFallback(t *testing.T) {
	var buf bytes.Buffer
	h := NewColoredTextHandler(&buf, &ColoredTextHandlerOptions{NoColor: true, Level: slog.LevelInfo})
	log := slog.New(h)
	log.Info("{}")
	out := buf.String()
	if !strings.Contains(out, "{}") {
		t.Fatalf("out: %q", out)
	}
	if strings.Contains(out, "TGS:") {
		t.Fatalf("expected fallback, got %q", out)
	}
}
