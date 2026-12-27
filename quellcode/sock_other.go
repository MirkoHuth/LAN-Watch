//go:build !windows

package main

import (
	"net/netip"
	"syscall"
)

func multicastVia(ip netip.Addr) func(network, address string, c syscall.RawConn) error {
	return func(_, _ string, c syscall.RawConn) error {
		var err error
		_ = c.Control(func(fd uintptr) { err = syscall.SetsockoptInet4Addr(int(fd), syscall.IPPROTO_IP, 32, ip.As4()) })
		return err
	}
}
