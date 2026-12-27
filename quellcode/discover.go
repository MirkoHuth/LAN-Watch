package main

import (
	"context"
	"encoding/binary"
	"encoding/xml"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

// lanCore enthält alle Abfragen, die ohne Windows-Besonderheiten auskommen.
type lanCore struct{}

var mdnsTypes = []string{"_googlecast", "_airplay", "_raop", "_spotify-connect", "_ipp", "_ipps", "_printer", "_pdl-datastream", "_scanner", "_uscan", "_smb", "_afpovertcp", "_ssh", "_sftp-ssh", "_http", "_https", "_workstation", "_device-info", "_companion-link", "_hap", "_hue", "_esphomelib", "_arduino", "_home-assistant", "_sonos", "_amzn-wplay", "_androidtvremote2", "_nvstream", "_rdlink", "_apple-mobdev2", "_mqtt", "_shelly", "_wled", "_axis-video", "_rtsp", "_plexmediasvr", "_octoprint", "_elg", "_homekit", "_sleep-proxy", "_touch-able", "_nas", "_adb", "_viziocast", "_xbmc-jsonrpc-h", "_miio", "_bose", "_soundtouch", "_lifx", "_nanoleafapi", "_tplink", "_ewelink", "_matter", "_matterc", "_mi-connect", "_teamviewer", "_vnc", "_rfb", "_nfs", "_webdav"}

// Clues fragt per Rundruf und einzeln, wer im Netz ist und was er anbietet.
func (lanCore) Clues(ctx context.Context, n Net, ips []netip.Addr) []Clue {
	var mu sync.Mutex
	var out []Clue
	add := func(c Clue) {
		if a, err := netip.ParseAddr(c.IP); err != nil || !n.prefix().Contains(a) {
			return
		}
		c.Name, c.Model, c.Maker = tidy(c.Name), tidy(c.Model), tidy(c.Maker)
		mu.Lock()
		out = append(out, c)
		mu.Unlock()
	}
	var wg sync.WaitGroup
	run := func(f func()) { wg.Add(1); go func() { defer wg.Done(); f() }() }
	run(func() { mdns(ctx, n, add) })
	run(func() { ssdp(ctx, n, add) })
	run(func() { wsd(ctx, n, add) })
	run(func() { netbios(ctx, n, ips, add) })
	run(func() { reverse(ctx, n, ips, add) })
	wg.Wait()
	return out
}

// tidy entfernt Steuerzeichen und kürzt. Alle Texte stammen von fremden Geräten.
func tidy(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 || r == 0xfffd {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 90 {
		s = string(r[:89]) + "…"
	}
	return s
}

// gather schickt Pakete an ein Ziel und reicht alle Antworten weiter.
func gather(ctx context.Context, n Net, dst string, pkts [][]byte, repeat int, wait time.Duration, f func(from netip.Addr, b []byte)) {
	lc := net.ListenConfig{Control: multicastVia(n.IP)}
	pc, err := lc.ListenPacket(ctx, "udp4", net.JoinHostPort(n.IP.String(), "0"))
	if err != nil {
		log.Println("Discovery:", err)
		return
	}
	defer pc.Close()
	to, err := net.ResolveUDPAddr("udp4", dst)
	if err != nil {
		return
	}
	go func() {
		for i := 0; i < repeat; i++ {
			for _, p := range pkts {
				_, _ = pc.WriteTo(p, to)
				time.Sleep(15 * time.Millisecond)
			}
			time.Sleep(700 * time.Millisecond)
		}
	}()
	receive(ctx, pc, wait, f)
}

func receive(ctx context.Context, pc net.PacketConn, wait time.Duration, f func(from netip.Addr, b []byte)) {
	end := time.Now().Add(wait)
	buf := make([]byte, 1<<16)
	for time.Now().Before(end) && ctx.Err() == nil {
		_ = pc.SetReadDeadline(time.Now().Add(250 * time.Millisecond))
		k, from, err := pc.ReadFrom(buf)
		if err != nil {
			// Unter Windows meldet ReadFrom auch „Port nicht erreichbar“ einzelner Ziele
			if ne, ok := err.(net.Error); !ok || !ne.Timeout() {
				time.Sleep(time.Millisecond)
			}
			continue
		}
		if u, ok := from.(*net.UDPAddr); ok {
			a, _ := netip.AddrFromSlice(u.IP)
			f(a.Unmap(), buf[:k])
		}
	}
}

func mdns(ctx context.Context, n Net, add func(Clue)) {
	var pk [][]byte
	names := []string{"_services._dns-sd._udp.local"}
	for _, t := range mdnsTypes {
		if t == "_sleep-proxy" || t == "_nfs" || t == "_webdav" || t == "_matterc" {
			names = append(names, t+"._udp.local")
		}
		names = append(names, t+"._tcp.local")
	}
	for len(names) > 0 {
		k := min(12, len(names))
		pk = append(pk, dnsQuery(0, false, dnsPTR, names[:k]...))
		names = names[k:]
	}
	gather(ctx, n, "224.0.0.251:5353", pk, 2, 4*time.Second, func(from netip.Addr, b []byte) {
		_, rr := dnsParse(b)
		for _, c := range mdnsClues(n, from, rr) {
			add(c)
		}
	})
}

func mdnsClues(n Net, from netip.Addr, rr []dnsRec) []Clue {
	hosts := map[string]netip.Addr{}
	for _, r := range rr {
		if r.Type == dnsA && n.prefix().Contains(r.Addr) {
			hosts[strings.ToLower(r.Name)] = r.Addr
		}
	}
	type inst struct {
		host string
		txt  map[string]string
	}
	m := map[string]*inst{}
	var order []string
	get := func(k string) *inst {
		if m[k] == nil {
			m[k] = &inst{txt: map[string]string{}}
			order = append(order, k)
		}
		return m[k]
	}
	for _, r := range rr {
		if strings.HasSuffix(strings.ToLower(r.Name), "_dns-sd._udp.local") {
			continue
		}
		switch r.Type {
		case dnsPTR:
			if strings.Contains(r.Str, "._") {
				get(r.Str)
			}
		case dnsSRV:
			get(r.Name).host = r.Str
		case dnsTXT:
			get(r.Name).txt = r.TXT
		}
	}
	var out []Clue
	for _, k := range order {
		i := m[k]
		name, rest, ok := strings.Cut(k, "._")
		if !ok {
			continue
		}
		typ, _, _ := strings.Cut("_"+rest, ".")
		c := Clue{IP: from.String(), Src: "mdns", Services: []string{typ}}
		if a, ok := hosts[strings.ToLower(i.host)]; ok {
			c.IP = a.String()
		}
		t := i.txt
		switch typ {
		case "_googlecast":
			c.Name, c.Model = t["fn"], t["md"]
		case "_airplay":
			c.Name, c.Model, c.Maker = name, t["model"], t["manufacturer"]
		case "_raop":
			_, c.Name, _ = strings.Cut(name, "@")
			c.Model = t["am"]
		case "_ipp", "_ipps", "_printer", "_pdl-datastream", "_uscan", "_scanner":
			c.Name, c.Model = name, t["ty"]
		case "_hap":
			c.Name, c.Model = name, t["md"]
			if t["ci"] != "" {
				c.Services = append(c.Services, "hap:"+t["ci"])
			}
		case "_device-info":
			c.Name, c.Model = name, t["model"]
		case "_hue":
			c.Name, c.Model = name, "Hue Bridge"
		case "_shelly":
			c.Name, c.Model = name, t["app"]
		case "_esphomelib":
			c.Name, c.Model = first(t["friendly_name"], name), t["board"]
		case "_sonos":
			c.Name = ""
		case "_spotify-connect", "_companion-link", "_smb", "_workstation", "_androidtvremote2", "_afpovertcp", "_http", "_home-assistant", "_wled", "_nvstream", "_plexmediasvr", "_octoprint", "_axis-video", "_elg":
			c.Name, _, _ = strings.Cut(name, " [")
		}
		if h := strings.TrimSuffix(strings.TrimSuffix(i.host, "."), ".local"); h != "" && !noName(h) {
			out = append(out, Clue{IP: c.IP, Src: "host", Name: h})
		}
		if noName(c.Name) {
			c.Name = ""
		}
		out = append(out, c)
	}
	return out
}

var hexName = regexp.MustCompile(`(?i)^[0-9a-f]{8}-?[0-9a-f]{4}-?[0-9a-f]{4}-?[0-9a-f]{4}-?[0-9a-f]{12}(\b.*)?$|^[0-9a-f:._-]{12,}$|^[0-9.-]+$|^(localhost|unknown|null|none|default|android)$`)

func noName(s string) bool { return s == "" || hexName.MatchString(s) }

func first(l ...string) string {
	for _, s := range l {
		if s != "" {
			return s
		}
	}
	return ""
}

/* ---------- SSDP / UPnP ---------- */

type upnpDesc struct {
	Device struct {
		Type   string `xml:"deviceType"`
		Name   string `xml:"friendlyName"`
		Maker  string `xml:"manufacturer"`
		Model  string `xml:"modelName"`
		Number string `xml:"modelNumber"`
		Pres   string `xml:"presentationURL"`
		upnpNode
	} `xml:"device"`
}
type upnpNode struct {
	Services []struct {
		Type string `xml:"serviceType"`
		Ctrl string `xml:"controlURL"`
	} `xml:"serviceList>service"`
	Devices []upnpNode `xml:"deviceList>device"`
}

func ssdp(ctx context.Context, n Net, add func(Clue)) {
	seen := map[string]bool{}
	var wg sync.WaitGroup
	for from, locs := range ssdpFind(ctx, n, "ssdp:all", "upnp:rootdevice") {
		for _, l := range locs {
			if k := from.String() + l; !seen[k] {
				seen[k] = true
				wg.Add(1)
				go func() {
					defer wg.Done()
					d, err := fetchDesc(ctx, from, l)
					if err != nil {
						return
					}
					c := Clue{IP: from.String(), Src: "ssdp", Name: d.Device.Name, Maker: d.Device.Maker, Model: d.Device.Model}
					if x := d.Device.Number; x != "" && len(x) > 3 && !strings.Contains(c.Model, x) {
						c.Model += " " + x
					}
					if p := strings.Split(d.Device.Type, ":"); len(p) > 3 {
						c.Services = []string{"upnp:" + p[3]}
					}
					if u, err := url.Parse(l); err == nil && d.Device.Pres != "" {
						if r, err := u.Parse(d.Device.Pres); err == nil && (r.Scheme == "http" || r.Scheme == "https") && r.Hostname() == from.String() {
							c.URL = r.String()
						}
					}
					add(c)
				}()
			}
		}
	}
	wg.Wait()
}

func ssdpFind(ctx context.Context, n Net, targets ...string) map[netip.Addr][]string {
	var pk [][]byte
	for _, t := range targets {
		pk = append(pk, []byte("M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\nMAN: \"ssdp:discover\"\r\nMX: 2\r\nST: "+t+"\r\n\r\n"))
	}
	out := map[netip.Addr][]string{}
	have := map[string]bool{}
	gather(ctx, n, "239.255.255.250:1900", pk, 2, 4*time.Second, func(from netip.Addr, b []byte) {
		for _, l := range strings.Split(string(b), "\r\n") {
			if k, v, ok := strings.Cut(l, ":"); ok && strings.EqualFold(k, "location") {
				v = strings.TrimSpace(v)
				if !have[from.String()+v] && len(out[from]) < 12 {
					have[from.String()+v] = true
					out[from] = append(out[from], v)
				}
			}
		}
	})
	return out
}

// lanClient spricht nur mit genau einem Gerät. Weiterleitungen und Adressen,
// die woanders hinzeigen, werden nicht verfolgt.
func lanClient(ip netip.Addr, wait time.Duration) *http.Client {
	d := net.Dialer{Timeout: wait}
	return &http.Client{Timeout: wait * 2, Transport: &http.Transport{DisableKeepAlives: true, TLSClientConfig: anyTLS(), DialContext: func(ctx context.Context, nw, addr string) (net.Conn, error) {
		_, p, _ := net.SplitHostPort(addr)
		return d.DialContext(ctx, "tcp", net.JoinHostPort(ip.String(), p))
	}}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func fetchDesc(ctx context.Context, ip netip.Addr, loc string) (d upnpDesc, err error) {
	u, err := url.Parse(loc)
	if err != nil || u.Scheme != "http" || u.Hostname() != ip.String() {
		return d, io.ErrUnexpectedEOF
	}
	rq, err := http.NewRequestWithContext(ctx, "GET", loc, nil)
	if err != nil {
		return d, err
	}
	r, err := lanClient(ip, 2*time.Second).Do(rq)
	if err != nil {
		return d, err
	}
	defer r.Body.Close()
	err = xml.NewDecoder(io.LimitReader(r.Body, 1<<18)).Decode(&d)
	return d, err
}

/* ---------- WS-Discovery: Windows, Drucker, Kameras ---------- */

var wsdTypes = regexp.MustCompile(`(?s)<[\w.-]*:?Types[^>]*>(.*?)</`)
var wsdScopes = regexp.MustCompile(`(?s)<[\w.-]*:?Scopes[^>]*>(.*?)</`)

func wsd(ctx context.Context, n Net, add func(Clue)) {
	msg := `<?xml version="1.0" encoding="utf-8"?><soap:Envelope xmlns:soap="http://www.w3.org/2003/05/soap-envelope" xmlns:wsa="http://schemas.xmlsoap.org/ws/2004/08/addressing" xmlns:wsd="http://schemas.xmlsoap.org/ws/2005/04/discovery"><soap:Header><wsa:To>urn:schemas-xmlsoap-org:ws:2005:04:discovery</wsa:To><wsa:Action>http://schemas.xmlsoap.org/ws/2005/04/discovery/Probe</wsa:Action><wsa:MessageID>urn:uuid:` + uuid() + `</wsa:MessageID></soap:Header><soap:Body><wsd:Probe/></soap:Body></soap:Envelope>`
	gather(ctx, n, "239.255.255.250:3702", [][]byte{[]byte(msg)}, 2, 4*time.Second, func(from netip.Addr, b []byte) { add(wsdClue(from, string(b))) })
}

func wsdClue(from netip.Addr, s string) Clue {
	c := Clue{IP: from.String(), Src: "wsd"}
	if m := wsdTypes.FindStringSubmatch(s); m != nil {
		for t, k := range map[string]string{"Computer": "wsd:computer", "PrintDeviceType": "wsd:printer", "ScanDeviceType": "wsd:scanner", "NetworkVideoTransmitter": "wsd:camera"} {
			if strings.Contains(m[1], t) {
				c.Services = append(c.Services, k)
			}
		}
	}
	if m := wsdScopes.FindStringSubmatch(s); m != nil {
		for _, x := range strings.Fields(m[1]) {
			x, _ = url.PathUnescape(x)
			if _, v, ok := strings.Cut(x, "onvif.org/name/"); ok {
				c.Name = v
			}
			if _, v, ok := strings.Cut(x, "onvif.org/hardware/"); ok {
				c.Model = v
			}
		}
	}
	return c
}

/* ---------- NetBIOS-Namen ---------- */

func netbios(ctx context.Context, n Net, ips []netip.Addr, add func(Clue)) {
	pc, err := net.ListenPacket("udp4", net.JoinHostPort(n.IP.String(), "0"))
	if err != nil {
		return
	}
	defer pc.Close()
	q := append([]byte{0x4c, 0x57, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0x20}, "CKAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"...)
	q = append(q, 0, 0, 0x21, 0, 1)
	go func() {
		for i := 0; i < 2; i++ {
			for _, ip := range ips {
				_, _ = pc.WriteTo(q, &net.UDPAddr{IP: ip.AsSlice(), Port: 137})
				time.Sleep(4 * time.Millisecond)
			}
			time.Sleep(600 * time.Millisecond)
		}
	}()
	receive(ctx, pc, 2500*time.Millisecond, func(from netip.Addr, b []byte) {
		if name, srv := parseNetbios(b); name != "" {
			c := Clue{IP: from.String(), Src: "netbios", Name: name, Services: []string{"netbios"}}
			if srv {
				c.Services = append(c.Services, "netbios:files")
			}
			add(c)
		}
	})
}

func parseNetbios(b []byte) (name string, files bool) {
	// Kopf 12, Name 34, Typ 2, Klasse 2, TTL 4, Länge 2, Anzahl 1
	if len(b) < 57 || b[2]&0x80 == 0 {
		return "", false
	}
	for i := 0; i < int(b[56]) && 57+(i+1)*18 <= len(b); i++ {
		r := b[57+i*18:]
		group := binary.BigEndian.Uint16(r[16:])&0x8000 != 0
		s := strings.TrimSpace(string(r[:15]))
		if r[15] == 0 && !group && name == "" {
			name = s
		}
		if r[15] == 0x20 && !group {
			files = true
		}
	}
	return
}

/* ---------- Namen, die der Router kennt ---------- */

func reverse(ctx context.Context, n Net, ips []netip.Addr, add func(Clue)) {
	srv := n.GW
	for _, d := range n.DNS {
		if a, err := netip.ParseAddr(d); err == nil && a.Is4() && a.IsPrivate() {
			srv = a
			break
		}
	}
	if !srv.IsValid() {
		return
	}
	pc, err := net.ListenPacket("udp4", net.JoinHostPort(n.IP.String(), "0"))
	if err != nil {
		return
	}
	defer pc.Close()
	to := &net.UDPAddr{IP: srv.AsSlice(), Port: 53}
	go func() {
		for i, ip := range ips {
			a := ip.As4()
			name := netip.AddrFrom4([4]byte{a[3], a[2], a[1], a[0]}).String() + ".in-addr.arpa"
			_, _ = pc.WriteTo(dnsQuery(uint16(i+1), true, dnsPTR, name), to)
			time.Sleep(8 * time.Millisecond)
		}
	}()
	receive(ctx, pc, 2500*time.Millisecond+time.Duration(len(ips))*8*time.Millisecond, func(from netip.Addr, b []byte) {
		id, rr := dnsParse(b)
		if from != srv || id == 0 || int(id) > len(ips) {
			return
		}
		for _, r := range rr {
			if r.Type == dnsPTR && r.Str != "" {
				h, dom, _ := strings.Cut(r.Str, ".")
				_ = dom
				if !noName(h) {
					add(Clue{IP: ips[id-1].String(), Src: "dns", Name: h})
				}
				return
			}
		}
	})
}
