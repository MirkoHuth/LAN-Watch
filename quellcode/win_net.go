//go:build windows

package main

import (
	"encoding/binary"
	"net"
	"net/netip"
	"regexp"
	"slices"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	iphlp        = windows.NewLazySystemDLL("iphlpapi.dll")
	pNetTable2   = iphlp.NewProc("GetIpNetTable2")
	pNetEntry2   = iphlp.NewProc("GetIpNetEntry2")
	pResolve2    = iphlp.NewProc("ResolveIpNetEntry2")
	pFreeMib     = iphlp.NewProc("FreeMibTable")
	pSendARP     = iphlp.NewProc("SendARP")
	pIcmpOpen    = iphlp.NewProc("IcmpCreateFile")
	pIcmpClose   = iphlp.NewProc("IcmpCloseHandle")
	pIcmpEcho    = iphlp.NewProc("IcmpSendEcho")
	kernel32     = windows.NewLazySystemDLL("kernel32.dll")
	pQPC         = kernel32.NewProc("QueryPerformanceCounter")
	pQPF         = kernel32.NewProc("QueryPerformanceFrequency")
	virtualDescr = regexp.MustCompile(`(?i)vmware|virtualbox|\btap\b|tap-|wintun|wireguard|openvpn|tailscale|zerotier|vpn|anyconnect|fortinet|npcap|loopback|bluetooth|docker|hamachi|radmin`)
	hyperV       = regexp.MustCompile(`(?i)hyper-v`)
)

func qpc() (v int64) { pQPC.Call(uintptr(unsafe.Pointer(&v))); return }

var qpf = func() int64 { var v int64; pQPF.Call(uintptr(unsafe.Pointer(&v))); return max(v, 1) }

func sockIP(s windows.SocketAddress) netip.Addr {
	a, _ := netip.AddrFromSlice(s.IP())
	return a.Unmap()
}

// Nets liefert die Netzwerkanschlüsse, der wahrscheinlichste zuerst.
func (w *winPlatform) Nets() []Net {
	size := uint32(1 << 15)
	var buf []byte
	for i := 0; ; i++ {
		buf = make([]byte, size)
		// 0x80 Gateways, 2|4 ohne Anycast und Multicast
		err := windows.GetAdaptersAddresses(windows.AF_INET, 0x80|2|4, 0, (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0])), &size)
		if err == nil {
			break
		}
		if err != windows.ERROR_BUFFER_OVERFLOW || i > 4 {
			return nil
		}
	}
	type entry struct {
		n Net
		m uint32
	}
	var l []entry
	for a := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0])); a != nil; a = a.Next {
		if a.OperStatus != windows.IfOperStatusUp || a.IfType != 6 && a.IfType != 71 || a.PhysicalAddressLength != 6 {
			continue
		}
		n := Net{Adapter: windows.UTF16PtrToString(a.FriendlyName), Desc: windows.UTF16PtrToString(a.Description), Index: a.IfIndex, MAC: net.HardwareAddr(a.PhysicalAddress[:6]).String(), Wifi: a.IfType == 71, Speed: a.ReceiveLinkSpeed, Domain: windows.UTF16PtrToString(a.DnsSuffix), DNS: []string{}}
		if n.Speed == ^uint64(0) {
			n.Speed = 0
		}
		for g := a.FirstGatewayAddress; g != nil; g = g.Next {
			if x := sockIP(g.Address); x.Is4() && !n.GW.IsValid() && !x.IsUnspecified() {
				n.GW = x
			}
		}
		for d := a.FirstDnsServerAddress; d != nil; d = d.Next {
			if x := sockIP(d.Address); x.IsValid() {
				n.DNS = append(n.DNS, x.String())
			}
		}
		for u := a.FirstUnicastAddress; u != nil; u = u.Next {
			x := sockIP(u.Address)
			if !x.Is4() || !x.IsPrivate() || u.OnLinkPrefixLength >= 31 || u.OnLinkPrefixLength < 8 {
				continue
			}
			k := n
			k.IP, k.Bits = x, int(u.OnLinkPrefixLength)
			if k.GW.IsValid() && !k.prefix().Contains(k.GW) {
				k.GW = netip.Addr{}
			}
			k.Virtual = virtualDescr.MatchString(n.Desc) || virtualDescr.MatchString(n.Adapter) || hyperV.MatchString(n.Desc) && !k.GW.IsValid()
			l = append(l, entry{k, a.Ipv4Metric})
			break
		}
	}
	slices.SortStableFunc(l, func(a, b entry) int {
		if x, y := a.n.GW.IsValid(), b.n.GW.IsValid(); x != y {
			if x {
				return -1
			}
			return 1
		}
		return int(a.m) - int(b.m)
	})
	out := make([]Net, len(l))
	for i, x := range l {
		out[i] = x.n
	}
	return out
}

// netRow ist MIB_IPNET_ROW2.
type netRow struct {
	Addr      [28]byte // SOCKADDR_INET
	Index     uint32
	Luid      uint64
	Phys      [32]byte
	PhysLen   uint32
	State     uint32
	Flags     uint32
	Reachable uint32
}

func (r *netRow) ip() netip.Addr {
	switch binary.LittleEndian.Uint16(r.Addr[:]) {
	case windows.AF_INET:
		return netip.AddrFrom4([4]byte(r.Addr[4:8]))
	case windows.AF_INET6:
		return netip.AddrFrom16([16]byte(r.Addr[8:24]))
	}
	return netip.Addr{}
}

func (r *netRow) mac() string {
	if r.PhysLen != 6 || r.Phys[0]&1 != 0 || [6]byte(r.Phys[:6]) == [6]byte{} {
		return ""
	}
	return net.HardwareAddr(r.Phys[:6]).String()
}

func sock4(ip netip.Addr) (b [28]byte) {
	binary.LittleEndian.PutUint16(b[:], windows.AF_INET)
	a := ip.As4()
	copy(b[4:], a[:])
	return
}

// Neigh liest die Nachbartabelle von Windows (IPv4 und IPv6).
func (w *winPlatform) Neigh() []Neigh {
	var t unsafe.Pointer
	if pNetTable2.Find() != nil {
		return nil
	}
	if r, _, _ := pNetTable2.Call(0, uintptr(unsafe.Pointer(&t))); r != 0 || t == nil {
		return nil
	}
	defer pFreeMib.Call(uintptr(t))
	n := *(*uint32)(t)
	var out []Neigh
	for _, r := range unsafe.Slice((*netRow)(unsafe.Add(t, 8)), n) {
		if m := r.mac(); m != "" && r.State >= 3 {
			out = append(out, Neigh{r.ip(), m})
		}
	}
	return out
}

// Resolve fragt per ARP nach der Hardware-Adresse. Nur frische Einträge aus der
// Tabelle gelten, sonst wird wirklich gefragt.
func (w *winPlatform) Resolve(n Net, ip netip.Addr) string {
	if pNetEntry2.Find() != nil || pResolve2.Find() != nil {
		return sendARP(n, ip)
	}
	r := netRow{Addr: sock4(ip), Index: n.Index}
	if e, _, _ := pNetEntry2.Call(uintptr(unsafe.Pointer(&r))); e == 0 && (r.State == 5 || ip == n.GW && r.State >= 3) {
		if m := r.mac(); m != "" {
			return m
		}
	}
	r = netRow{Addr: sock4(ip), Index: n.Index}
	src := sock4(n.IP)
	e, _, _ := pResolve2.Call(uintptr(unsafe.Pointer(&r)), uintptr(unsafe.Pointer(&src)))
	if e == 0 {
		return r.mac()
	}
	if e == uintptr(windows.ERROR_ACCESS_DENIED) || e == uintptr(windows.ERROR_NOT_SUPPORTED) || e == uintptr(windows.ERROR_INVALID_PARAMETER) {
		return sendARP(n, ip)
	}
	return ""
}

func sendARP(n Net, ip netip.Addr) string {
	var b [8]byte
	l := uint32(6)
	d, s := ip.As4(), n.IP.As4()
	if e, _, _ := pSendARP.Call(uintptr(binary.LittleEndian.Uint32(d[:])), uintptr(binary.LittleEndian.Uint32(s[:])), uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&l))); e != 0 || l != 6 || b == [8]byte{} {
		return ""
	}
	return net.HardwareAddr(b[:6]).String()
}

// Ping braucht über diese Schnittstelle keine Administratorrechte.
func (w *winPlatform) Ping(ip netip.Addr, ms int) (int, bool) {
	h, _, _ := pIcmpOpen.Call()
	if h == 0 || h == ^uintptr(0) {
		return 0, false
	}
	defer pIcmpClose.Call(h)
	a := ip.As4()
	dst := binary.LittleEndian.Uint32(a[:])
	data := []byte("LAN Watch")
	var rep [256]byte
	t0 := qpc()
	c, _, _ := pIcmpEcho.Call(h, uintptr(dst), uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), 0, uintptr(unsafe.Pointer(&rep[0])), uintptr(len(rep)), uintptr(ms))
	t1 := qpc()
	if c == 0 || binary.LittleEndian.Uint32(rep[4:]) != 0 || binary.LittleEndian.Uint32(rep[:]) != dst {
		return 0, false
	}
	return max(1, int((t1-t0)*1e6/qpf())), true
}
