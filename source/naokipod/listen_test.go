package main

import (
	"errors"
	"net"
	"testing"
)

func TestControlListenerVsockOnly(t *testing.T) {
	old := listenVsock
	t.Cleanup(func() { listenVsock = old })
	unavailable := errors.New("vsock unavailable")
	calls := 0
	listenVsock = func(port uint32) (net.Listener, error) {
		calls++
		if port != 9090 {
			t.Fatalf("port=%d", port)
		}
		return nil, unavailable
	}
	listener, err := listenControl("")
	if !errors.Is(err, unavailable) || listener != nil || calls != 1 {
		t.Fatalf("default fell back to TCP: %v %v calls=%d", listener, err, calls)
	}
	stub := &struct{ net.Listener }{}
	listenVsock = func(port uint32) (net.Listener, error) { return stub, nil }
	listener, err = listenControl("")
	if err != nil || listener != stub {
		t.Fatal("vsock listener was not selected")
	}
}

func TestControlListenerExplicitTCP(t *testing.T) {
	old := listenVsock
	t.Cleanup(func() { listenVsock = old })
	listenVsock = func(uint32) (net.Listener, error) { t.Fatal("explicit TCP mode selected vsock"); return nil, nil }
	// TCP requires an explicit nonempty development address.
	listener, err := listenControl("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	if listener.Addr().Network() != "tcp" {
		t.Fatal("explicit TCP mode selected vsock")
	}
}
