package retry

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"
)

func TestStreamIdleTimeoutUnblocksRead(t *testing.T) {
	r, w := io.Pipe()
	defer w.Close()
	body := WithStreamIdleTimeout(r, 20*time.Millisecond)
	defer body.Close()
	done := make(chan error, 1)
	go func() {
		_, err := io.ReadAll(body)
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("idle stream read did not unblock")
	}
}

func TestStreamIdleTimeoutResetsOnBytes(t *testing.T) {
	r, w := io.Pipe()
	defer w.Close()
	body := WithStreamIdleTimeout(r, 100*time.Millisecond)
	defer body.Close()
	done := make(chan error, 1)
	go func() {
		_, err := io.Copy(io.Discard, body)
		done <- err
	}()
	// Total stream duration exceeds the idle budget, with regular bytes.
	for range 5 {
		if _, err := w.Write([]byte("data")); err != nil {
			t.Fatal(err)
		}
		time.Sleep(30 * time.Millisecond)
	}
	w.Close()
	if err := <-done; err != nil {
		t.Fatalf("active stream timed out: %v", err)
	}
}
