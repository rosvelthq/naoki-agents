//go:build linux

package main

import (
	"fmt"
	"net"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

type vsockAddr struct{ cid, port uint32 }

func (a vsockAddr) Network() string { return "vsock" }
func (a vsockAddr) String() string  { return fmt.Sprintf("%d:%d", a.cid, a.port) }

// Nonblocking descriptors let os.File use Go's poller for deadlines, concurrent
// IO and Close cancellation. net.FileListener does not support AF_VSOCK.
type vsockListener struct {
	file *os.File
	raw  syscall.RawConn
	addr vsockAddr
}

type vsockConn struct {
	*os.File
	local, remote vsockAddr
}

func (c *vsockConn) LocalAddr() net.Addr  { return c.local }
func (c *vsockConn) RemoteAddr() net.Addr { return c.remote }
func (l *vsockListener) Addr() net.Addr   { return l.addr }
func (l *vsockListener) Close() error     { return l.file.Close() }

func newVsockListener(port uint32) (net.Listener, error) {
	fd, err := unix.Socket(unix.AF_VSOCK, unix.SOCK_STREAM|unix.SOCK_CLOEXEC|unix.SOCK_NONBLOCK, 0)
	if err != nil {
		return nil, fmt.Errorf("vsock socket: %w", err)
	}
	addr := &unix.SockaddrVM{CID: unix.VMADDR_CID_ANY, Port: port}
	if err := unix.Bind(fd, addr); err != nil {
		unix.Close(fd)
		return nil, fmt.Errorf("vsock bind: %w", err)
	}
	if err := unix.Listen(fd, unix.SOMAXCONN); err != nil {
		unix.Close(fd)
		return nil, fmt.Errorf("vsock listen: %w", err)
	}
	file := os.NewFile(uintptr(fd), "vsock-listener")
	raw, err := file.SyscallConn()
	if err != nil {
		file.Close()
		return nil, err
	}
	return &vsockListener{file: file, raw: raw, addr: vsockAddr{addr.CID, port}}, nil
}

func (l *vsockListener) Accept() (net.Conn, error) {
	var fd int
	var peer unix.Sockaddr
	var acceptErr error
	err := l.raw.Read(func(listenerFD uintptr) bool {
		for {
			fd, peer, acceptErr = unix.Accept4(int(listenerFD), unix.SOCK_CLOEXEC|unix.SOCK_NONBLOCK)
			if acceptErr == unix.EINTR {
				continue
			}
			return acceptErr != unix.EAGAIN && acceptErr != unix.EWOULDBLOCK
		}
	})
	if err != nil {
		return nil, err
	}
	if acceptErr != nil {
		return nil, acceptErr
	}
	addr, ok := peer.(*unix.SockaddrVM)
	if !ok {
		unix.Close(fd)
		return nil, fmt.Errorf("unexpected vsock peer %T", peer)
	}
	return &vsockConn{File: os.NewFile(uintptr(fd), "vsock"), local: l.addr, remote: vsockAddr{addr.CID, addr.Port}}, nil
}
