package main

import (
	"encoding/binary"
	"net/netip"
	"strings"
)

// Kleiner DNS-Leser für mDNS und Rückwärtssuche.

const (
	dnsA    = 1
	dnsPTR  = 12
	dnsTXT  = 16
	dnsAAAA = 28
	dnsSRV  = 33
)

type dnsRec struct {
	Name string
	Type uint16
	Str  string // PTR-Ziel oder SRV-Ziel
	Port int
	TXT  map[string]string
	Addr netip.Addr
}

func dnsName(b []byte, s string) []byte {
	for _, l := range strings.Split(strings.TrimSuffix(s, "."), ".") {
		if len(l) == 0 || len(l) > 63 {
			continue
		}
		b = append(append(b, byte(len(l))), l...)
	}
	return append(b, 0)
}

func dnsQuery(id uint16, rd bool, typ uint16, names ...string) []byte {
	b := make([]byte, 12, 512)
	binary.BigEndian.PutUint16(b, id)
	if rd {
		b[2] = 1
	}
	binary.BigEndian.PutUint16(b[4:], uint16(len(names)))
	for _, n := range names {
		b = dnsName(b, n)
		b = binary.BigEndian.AppendUint16(b, typ)
		b = binary.BigEndian.AppendUint16(b, 1)
	}
	return b
}

func readName(m []byte, o int) (string, int) {
	var parts []string
	end, hops, size := -1, 0, 0
	for {
		if o >= len(m) {
			return "", -1
		}
		n := int(m[o])
		switch {
		case n == 0:
			if end < 0 {
				end = o + 1
			}
			return strings.Join(parts, "."), end
		case n&0xc0 == 0xc0:
			if o+1 >= len(m) || hops > 20 {
				return "", -1
			}
			if end < 0 {
				end = o + 2
			}
			o = (n&0x3f)<<8 | int(m[o+1])
			hops++
		case n&0xc0 != 0 || o+1+n > len(m) || size > 255:
			return "", -1
		default:
			parts = append(parts, string(m[o+1:o+1+n]))
			size += n + 1
			o += 1 + n
		}
	}
}

func dnsParse(m []byte) (id uint16, out []dnsRec) {
	if len(m) < 12 || m[2]&0x80 == 0 {
		return 0, nil
	}
	be := binary.BigEndian
	id = be.Uint16(m)
	o := 12
	for i := 0; i < int(be.Uint16(m[4:])); i++ {
		if _, o = readName(m, o); o < 0 {
			return
		}
		o += 4
	}
	for i := 0; i < int(be.Uint16(m[6:]))+int(be.Uint16(m[8:]))+int(be.Uint16(m[10:])); i++ {
		var r dnsRec
		if r.Name, o = readName(m, o); o < 0 || o+10 > len(m) {
			return
		}
		r.Type = be.Uint16(m[o:])
		n := int(be.Uint16(m[o+8:]))
		o += 10
		if o+n > len(m) {
			return
		}
		d := m[o : o+n]
		switch {
		case r.Type == dnsPTR:
			r.Str, _ = readName(m, o)
		case r.Type == dnsSRV && n > 6:
			r.Port = int(be.Uint16(d[4:]))
			r.Str, _ = readName(m, o+6)
		case r.Type == dnsTXT:
			r.TXT = map[string]string{}
			for len(d) > 0 && int(d[0]) < len(d) {
				k, v, _ := strings.Cut(string(d[1:1+int(d[0])]), "=")
				if k != "" {
					r.TXT[strings.ToLower(k)] = v
				}
				d = d[1+int(d[0]):]
			}
		case r.Type == dnsA && n == 4, r.Type == dnsAAAA && n == 16:
			r.Addr, _ = netip.AddrFromSlice(d)
		}
		out = append(out, r)
		o += n
	}
	return
}
