package main

import "net"

const controlVsockPort = 9090

var listenVsock = newVsockListener

func listenControl(tcpAddress string) (net.Listener, error) {
	if tcpAddress != "" {
		return net.Listen("tcp", tcpAddress)
	}
	// A missing vsock device is fatal; never expose control on the network.
	return listenVsock(controlVsockPort)
}
