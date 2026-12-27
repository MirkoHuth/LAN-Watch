package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

var lo = netip.MustParseAddr("127.0.0.1")

// fake startet einen Dienst mit fester Antwort.
func fake(t *testing.T, f func(c net.Conn)) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() { defer c.Close(); f(c) }()
		}
	}()
	return l.Addr().(*net.TCPAddr).Port
}

func probe() (*prober, *[]Finding, *[]Clue) {
	var fs []Finding
	var cs []Clue
	return &prober{ctx: context.Background(), ip: lo, deep: true, add: func(f Finding) { fs = append(fs, f) }, clue: func(c Clue) { cs = append(cs, c) }}, &fs, &cs
}

func ids(l []Finding) string {
	s := ""
	for _, f := range l {
		s += f.ID + " "
	}
	return strings.TrimSpace(s)
}

func TestProbes(t *testing.T) {
	say := func(s string) func(net.Conn) {
		return func(c net.Conn) { fmt.Fprint(c, s); io.Copy(io.Discard, c) }
	}
	for _, x := range []struct{ name, banner, want, svc string }{
		{"telnet", "\xff\xfd\x18\xff\xfd\x20login: ", "telnet", "Telnet"},
		{"ssh alt", "SSH-2.0-OpenSSH_6.6.1p1 Ubuntu\r\n", "oldssh", "SSH"},
		{"ssh 1", "SSH-1.5-Server\r\n", "ssh1", "SSH"},
		{"ssh neu", "SSH-2.0-OpenSSH_9.9\r\n", "", "SSH"},
		{"smtp", "220 mail ESMTP\r\n", "", "Mail (SMTP)"},
	} {
		p, fs, _ := probe()
		r := p.port(fake(t, say(x.banner)))
		if ids(*fs) != x.want || r.Name != x.svc {
			t.Errorf("%s: %q %q %+v", x.name, ids(*fs), r.Name, r)
		}
	}
	ftp := func(anon bool) func(net.Conn) {
		return func(c net.Conn) {
			fmt.Fprint(c, "220 Box FTP server\r\n")
			r := bufio.NewReader(c)
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if strings.HasPrefix(l, "USER") {
					fmt.Fprint(c, "331 Password\r\n")
				} else if anon {
					fmt.Fprint(c, "230 Welcome\r\n")
				} else {
					fmt.Fprint(c, "530 No\r\n")
				}
			}
		}
	}
	for want, anon := range map[string]bool{"ftpanon": true, "ftp": false} {
		p, fs, _ := probe()
		p.port(fake(t, ftp(anon)))
		if ids(*fs) != want {
			t.Errorf("ftp %v: %q", anon, ids(*fs))
		}
	}
	for want, typ := range map[string]byte{"vncopen": 1, "vnc": 2} {
		p, fs, _ := probe()
		p.port(fake(t, func(c net.Conn) {
			fmt.Fprint(c, "RFB 003.008\n")
			io.ReadFull(c, make([]byte, 12))
			c.Write([]byte{1, typ})
			io.Copy(io.Discard, c)
		}))
		if ids(*fs) != want {
			t.Errorf("vnc %d: %q", typ, ids(*fs))
		}
	}
	reply := func(s string) func(net.Conn) {
		return func(c net.Conn) { c.Read(make([]byte, 4096)); io.WriteString(c, s); time.Sleep(50 * time.Millisecond) }
	}
	rdp := func(typ byte, v uint32) string {
		b := []byte{3, 0, 0, 19, 14, 0xd0, 0, 0, 0, 0, 0, typ, 0, 8, 0, 0, 0, 0, 0}
		binary.LittleEndian.PutUint32(b[15:], v)
		return string(b)
	}
	for _, x := range []struct {
		name, ans, want string
		f               func(*prober, *Port)
	}{
		{"redis offen", "+PONG\r\n", "redis", func(p *prober, x *Port) { p.redis(x) }},
		{"redis zu", "-NOAUTH Authentication required.\r\n", "", func(p *prober, x *Port) { p.redis(x) }},
		{"mqtt offen", "\x20\x02\x00\x00", "mqtt", func(p *prober, x *Port) { p.mqtt(x) }},
		{"mqtt zu", "\x20\x02\x00\x05", "", func(p *prober, x *Port) { p.mqtt(x) }},
		{"adb offen", "CNXN....", "adbopen", func(p *prober, x *Port) { p.adb(x) }},
		{"adb fragt", "AUTH....", "adb", func(p *prober, x *Port) { p.adb(x) }},
		{"rtsp offen", "RTSP/1.0 200 OK\r\nServer: Cam\r\n\r\n", "rtsp", func(p *prober, x *Port) { p.rtsp(x) }},
		{"rtsp zu", "RTSP/1.0 401 Unauthorized\r\n\r\n", "", func(p *prober, x *Port) { p.rtsp(x) }},
		{"rdp nla", rdp(3, 5), "rdp", func(p *prober, x *Port) { p.rdp(x) }},
		{"rdp ohne nla", rdp(2, 0), "rdpnla", func(p *prober, x *Port) { p.rdp(x) }},
	} {
		p, fs, _ := probe()
		x.f(p, &Port{Port: fake(t, reply(x.ans))})
		if ids(*fs) != x.want {
			t.Errorf("%s: %q", x.name, ids(*fs))
		}
	}
}

func srvPort(s *httptest.Server) int {
	u, _ := url.Parse(s.URL)
	n, _ := strconv.Atoi(u.Port())
	return n
}

func TestWeb(t *testing.T) {
	m := http.NewServeMux()
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			w.Header().Set("Location", "http://fritz.box:"+strings.Split(r.Host, ":")[1]+"/login")
			w.WriteHeader(302)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, `<html><title>My &amp; Box<script></title><input type="password">`)
	})
	h := httptest.NewServer(m)
	defer h.Close()
	p, fs, cs := probe()
	x := p.port(srvPort(h))
	if x.Title != "My & Box<script>" || x.Web == "" || !x.Login || ids(*fs) != "httplogin" || len(*cs) != 1 {
		t.Errorf("http: %+v %q %v", x, ids(*fs), *cs)
	}
	s := httptest.NewTLSServer(m)
	defer s.Close()
	p, fs, _ = probe()
	if x = p.port(srvPort(s)); !strings.HasPrefix(x.Web, "https://") || !strings.HasPrefix(x.Info, "TLS 1.3") {
		t.Errorf("https: %+v %q", x, ids(*fs))
	}
	if strings.Contains(ids(*fs), "oldtls") {
		t.Error("TLS 1.3 als veraltet gemeldet")
	}
}

func TestScanRange(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("dauert unter Windows zwei Minuten")
	}
	a := fake(t, func(c net.Conn) { fmt.Fprint(c, "SSH-2.0-dropbear_2024\r\n"); io.Copy(io.Discard, c) })
	var last atomic.Int64
	r := lanCore{}.Scan(context.Background(), lo, "full", func(d, n int) { last.Store(int64(d * 100 / n)) })
	ok := false
	for _, p := range r.Ports {
		ok = ok || p.Port == a && p.Name == "SSH"
	}
	if !ok || last.Load() != 100 || r.Tried != 65535 {
		t.Errorf("Anschluss %d nicht gefunden, %d %%", a, last.Load())
	}
}

func TestParsers(t *testing.T) {
	n := Net{IP: netip.MustParseAddr("192.168.1.10"), Bits: 24}
	// mDNS-Antwort mit Namenskürzung
	b := make([]byte, 12)
	b[2] = 0x84
	be := binary.BigEndian
	be.PutUint16(b[6:], 4)
	rr := func(name []byte, typ uint16, data []byte) {
		b = append(b, name...)
		b = be.AppendUint16(b, typ)
		b = append(b, 0, 1, 0, 0, 0, 10)
		b = be.AppendUint16(b, uint16(len(data)))
		b = append(b, data...)
	}
	inst := dnsName(nil, "abc123._googlecast._tcp.local")
	rr(dnsName(nil, "_googlecast._tcp.local"), dnsPTR, append([]byte("\x06abc123"), 0xc0, 12))
	rr(inst, dnsTXT, []byte("\x0afn=Wohnen!\x0dmd=Chromecast"))
	rr(inst, dnsSRV, append([]byte{0, 0, 0, 0, 0x1f, 0x49}, dnsName(nil, "tv-box.local")...))
	rr(dnsName(nil, "tv-box.local"), dnsA, []byte{192, 168, 1, 77})
	_, recs := dnsParse(b)
	cl := mdnsClues(n, netip.MustParseAddr("192.168.1.5"), recs)
	if len(cl) != 2 || cl[1].Name != "Wohnen!" || cl[1].IP != "192.168.1.77" || cl[0].Name != "tv-box" {
		t.Errorf("mdns: %+v", cl)
	}
	for i := range b { // beschädigte Pakete dürfen nicht abstürzen
		dnsParse(b[:i])
		c := append([]byte{}, b...)
		c[i] ^= 0xff
		dnsParse(c)
	}
	nb := make([]byte, 57)
	nb[2], nb[56] = 0x84, 2
	nb = append(nb, append([]byte(fmt.Sprintf("%-15s\x00", "WORKGROUP")), 0x84, 0)...)
	nb = append(nb, append([]byte(fmt.Sprintf("%-15s\x00", "KELLER-PC")), 0x04, 0)...)
	if s, _ := parseNetbios(nb); s != "KELLER-PC" {
		t.Errorf("netbios: %q", s)
	}
	if c := wsdClue(lo, `<d:Types>dn:NetworkVideoTransmitter</d:Types><d:Scopes>onvif://www.onvif.org/name/Garden%20Cam</d:Scopes>`); c.Name != "Garden Cam" || c.Services[0] != "wsd:camera" {
		t.Errorf("wsd: %+v", c)
	}
	if m := maker("b8:27:eb:11:22:33"); !strings.HasPrefix(m, "Raspberry") {
		t.Errorf("Hersteller: %q", m)
	}
	if maker("9a:12:34:56:78:9a") != "" || !private("9a:12:34:56:78:9a") {
		t.Error("private Adresse nicht erkannt")
	}
}

func TestRouter(t *testing.T) {
	m := http.NewServeMux()
	m.HandleFunc("/d.xml", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<root xmlns="urn:schemas-upnp-org:device-1-0"><device><friendlyName>Box</friendlyName><deviceList><device><deviceList><device><serviceList><service><serviceType>urn:schemas-upnp-org:service:WANIPConnection:1</serviceType><controlURL>/ctl</controlURL></service></serviceList></device></deviceList></device></deviceList></device></root>`)
	})
	m.HandleFunc("/ctl", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		switch s := string(b); {
		case strings.Contains(s, "GetExternalIP"):
			io.WriteString(w, `<Envelope><Body><x><NewExternalIPAddress>203.0.113.7</NewExternalIPAddress></x></Body></Envelope>`)
		case strings.Contains(s, "<NewPortMappingIndex>0<"):
			io.WriteString(w, `<a><NewExternalPort>3389</NewExternalPort><NewProtocol>TCP</NewProtocol><NewInternalPort>3389</NewInternalPort><NewInternalClient>192.168.178.21</NewInternalClient><NewEnabled>1</NewEnabled></a>`)
		default:
			w.WriteHeader(500)
		}
	})
	s := httptest.NewServer(m)
	defer s.Close()
	d, err := fetchDesc(context.Background(), lo, s.URL+"/d.xml")
	var r RouterInfo
	u, _ := url.Parse(s.URL + "/d.xml")
	readIGD(context.Background(), lo, u, d.Device.upnpNode, &r)
	if err != nil || !r.OK || r.Ext != "203.0.113.7" || len(r.Maps) != 1 || r.Maps[0].Int != 3389 {
		t.Errorf("%v %+v", err, r)
	}
	if _, err := fetchDesc(context.Background(), netip.MustParseAddr("127.0.0.2"), s.URL+"/d.xml"); err == nil {
		t.Error("fremde Adresse wurde abgerufen")
	}
}

func testEngine(t *testing.T) (*Engine, Net) {
	s := NewSim()
	s.start = time.Now().Add(-time.Hour)
	e := NewEngine(s, t.TempDir())
	n := s.Nets()[0]
	e.net, e.netOK = n, true
	e.openNet(n, "3c:a6:2f:10:20:30")
	return e, n
}

func TestEngine(t *testing.T) {
	e, n := testEngine(t)
	at := func(ip, mac string) { e.apply(e.ns, n, []hit{{netip.MustParseAddr(ip), mac}}, nil) }
	call := func(m string, p any) (any, error) { b, _ := json.Marshal(p); return e.Call(m, b) }
	// Neues Gerät nach der Lernzeit
	at("192.168.178.77", "50:8a:06:71:72:73")
	d := e.ns.Devices["50:8a:06:71:72:73"]
	if d.Known {
		t.Fatal("neues Gerät gilt als bekannt")
	}
	d.LightAt = 1
	e.reportNew(time.Now().Unix())
	e.reportNew(time.Now().Unix())
	if len(e.st.Alerts) != 1 || e.st.Alerts[0].Kind != "new" || e.st.Alerts[0].Count != 1 {
		t.Fatalf("Meldung: %+v", e.st.Alerts)
	}
	if _, err := call("device.known", map[string]any{"mac": d.MAC, "on": true}); err != nil || !d.Known || !e.st.Alerts[0].Read {
		t.Error("Bestätigen", err)
	}
	// Adresse wechselt zu anderem Gerät, dreimal hin und her ist ein Konflikt
	for i := 0; i < 2; i++ {
		at("192.168.178.77", "00:11:32:aa:bb:cc")
		at("192.168.178.77", "50:8a:06:71:72:73")
	}
	if e.st.Alerts[0].Kind != "conflict" {
		t.Errorf("Konflikt nicht gemeldet: %+v", e.st.Alerts[0])
	}
	if len(d.IPs) != 1 || d.IPs[0] != "192.168.178.77" {
		t.Errorf("Adressen: %v", d.IPs)
	}
	e.gatewayChanged("50:8a:06:71:72:73")
	if a := e.st.Alerts[0]; a.Kind != "gw" || a.Sev != 3 {
		t.Errorf("Router: %+v", a)
	}
	// Prüfung, neue Anschlüsse, Risiko hinnehmen
	at("192.168.178.55", "44:19:b6:51:52:53")
	cam := e.ns.Devices["44:19:b6:51:52:53"]
	e.scanOne(e.ns, cam.MAC, "standard", func(int, int) {})
	if _, sev := cam.open(); sev != 3 || e.kind(cam) != "camera" || len(cam.webs()) != 1 {
		t.Errorf("Kamera: %+v", cam)
	}
	before := len(e.st.Alerts)
	e.portsChanged(cam, ScanResult{Ports: append([]Port{{Port: 22, Proto: "tcp", Name: "SSH"}}, cam.Ports...)}, "standard")
	if len(e.st.Alerts) != before+1 || e.st.Alerts[0].Kind != "port" {
		t.Error("neuer Anschluss nicht gemeldet")
	}
	for _, k := range []string{"rtsp:554", "telnet:23"} {
		call("device.accept", map[string]any{"mac": cam.MAC, "key": k, "on": true})
	}
	if _, sev := cam.open(); sev != 1 {
		t.Error("hingenommene Befunde zählen noch")
	}
	// Nur Adressen gefundener Geräte öffnen
	for u, ok := range map[string]bool{"http://192.168.178.55/": true, "https://192.168.178.55:8443/x": true, "http://example.com/": false, "file:///c:/x": false, "http://a@192.168.178.55/": false, "javascript:1": false} {
		if err := e.openWeb(u); (err == nil) != ok {
			t.Errorf("%s: %v", u, err)
		}
	}
	for _, m := range []string{"init", "alerts", "security", "history", "adapters", "about"} {
		if _, err := call(m, map[string]any{}); err != nil {
			t.Error(m, err)
		}
	}
	for _, k := range []string{"devices", "events", "report"} {
		if _, err := call("export", map[string]any{"kind": k}); err != nil {
			t.Error(k, err)
		}
	}
	e.Save()
	if s := (&Store{dir: e.store.dir}).Load(); len(s.Nets) != 1 || len(s.Nets[e.ns.ID].Devices) != len(e.ns.Devices) {
		t.Error("Speichern")
	}
}

func TestOffline(t *testing.T) {
	e, _ := testEngine(t)
	s := e.plat.(*Sim)
	e.checkPresence()
	d := e.ns.Devices["48:a6:b8:12:13:14"]
	if !d.online || d.rtt == 0 {
		t.Fatal("nicht erkannt")
	}
	d.Watch = true
	for i := range s.devs {
		if s.devs[i].mac == d.MAC {
			s.devs[i].from = 1 << 30
		}
	}
	for i := 0; i < maxMiss; i++ {
		if !d.online {
			t.Fatal("zu früh abgemeldet")
		}
		e.checkPresence()
	}
	if d.online || e.st.Alerts[0].Kind != "gone" {
		t.Error("Abwesenheit nicht erkannt")
	}
}

func TestOutage(t *testing.T) {
	e, _ := testEngine(t)
	e.series = [][2]int{{500, 9000}}
	for i := 1; i <= 6; i++ {
		e.inFail = i
		e.inetState(1000 + int64(i))
	}
	e.inFail = 0
	e.inetState(1100)
	if n := len(e.ns.Outages); e.ns.Outages[n-1] != [2]int64{995, 1100} || e.st.Alerts[0].Kind != "inet" {
		t.Errorf("%v %+v", e.ns.Outages, e.st.Alerts)
	}
}

func TestHosts(t *testing.T) {
	n := Net{IP: netip.MustParseAddr("192.168.1.10"), Bits: 24}
	if l := hostsOf(n); len(l) != 253 {
		t.Error(len(l))
	}
	n = Net{IP: netip.MustParseAddr("10.1.2.3"), Bits: 8}
	if l := hostsOf(n); len(l) < 1000 || len(l) > 1024 {
		t.Error(len(l))
	}
	if broadcast(Net{IP: netip.MustParseAddr("10.0.5.9"), Bits: 22}).String() != "10.0.7.255" {
		t.Error("broadcast")
	}
}
