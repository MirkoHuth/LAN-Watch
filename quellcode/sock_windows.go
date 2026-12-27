//go:build windows

package main

import (
	"net/netip"
	"syscall"
)

// multicastVia legt fest, über welchen Anschluss Rundrufe hinausgehen.
func multicastVia(ip netip.Addr) func(network, address string, c syscall.RawConn) error {
	return func(_, _ string, c syscall.RawConn) error {
		var err error
		_ = c.Control(func(fd uintptr) {
			err = syscall.SetsockoptInet4Addr(syscall.Handle(fd), syscall.IPPROTO_IP, 9 /* IP_MULTICAST_IF */, ip.As4())
		})
		return err
	}
}
