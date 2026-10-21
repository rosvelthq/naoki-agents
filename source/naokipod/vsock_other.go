//go:build !linux

package main

import (
	"errors"
	"net"
)

func newVsockListener(uint32) (net.Listener, error) {
	return nil, errors.New("AF_VSOCK requires Linux; use -tcp-listen explicitly for local development")
}
