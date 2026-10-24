package main

import (
	"context"
	"net"
	"testing"
)

func TestControlSessionsDrainLateDial(t *testing.T) {
	var sessions controlSessions
	entered, cancelled, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	a, b := net.Pipe()
	defer b.Close()
	dialDone := make(chan error, 1)
	go func() {
		_, err := sessions.dial(context.Background(), "tcp", "guest", func(ctx context.Context, _, _ string) (net.Conn, error) {
			close(entered)
			<-ctx.Done()
			close(cancelled)
			<-release
			// A dial can succeed concurrently with cancellation. Its connection
			// still belongs to the old VM and must never escape to a caller.
			return a, nil
		})
		dialDone <- err
	}()
	<-entered
	drained := make(chan error, 1)
	go func() { sessions.closeAndWait(); drained <- nil }()
	<-cancelled
	select {
	case <-drained:
		t.Fatal("teardown released the address with a dial still in flight")
	default:
	}
	close(release)
	if err := ownersResult(t, dialDone); err == nil {
		t.Fatal("late connection escaped teardown")
	}
	_ = ownersResult(t, drained)
	if _, err := b.Write([]byte("closed")); err == nil {
		t.Fatal("late connection remained open after teardown")
	}
}

func TestControlSessionsCloseConnectionsAndAdmission(t *testing.T) {
	var sessions controlSessions
	a, b := net.Pipe()
	defer b.Close()
	conn, err := sessions.dial(context.Background(), "tcp", "guest", func(context.Context, string, string) (net.Conn, error) {
		return a, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sessions.closeAndWait()
	defer conn.Close()
	if _, err := b.Write([]byte("closed")); err == nil {
		t.Fatal("control connection remained open after teardown")
	}
	_, err = sessions.dial(context.Background(), "tcp", "replacement", func(context.Context, string, string) (net.Conn, error) {
		t.Fatal("closed VM admitted a dial to its replacement")
		return nil, nil
	})
	if err == nil {
		t.Fatal("closed VM accepted a control session")
	}
}
