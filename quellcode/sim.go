package main

import (
	"context"
	"math/rand"
	"net/netip"
	"sync"
	"time"
)

// Sim erfindet ein Heimnetz für --demo und für die Entwicklung.
type Sim struct {
	mu    sync.Mutex
	start time.Time
	devs  []simDev
}

type simDev struct {
	ip, mac string
	ms      float64
	clues   []Clue
	ports   []Port
	finds   []Finding
	from    int // Sekunde, ab der es da ist
	flaky   bool
}

func NewSim() *Sim {
	w := func(p int, title, info string, login bool) Port {
		s, n := "http", "Web page"
		if p == 443 || p == 8443 || p == 5001 || p == 9443 {
			s, n = "https", "Secure web page"
		}
		u := s + "://IP/"
		if p != 80 && p != 443 {
			u = s + "://IP:" + itoa(p) + "/"
		}
		return Port{Port: p, Proto: "tcp", Name: n, Web: u, Title: title, Info: info, Login: login}
	}
	o := func(p int, info string) Port { return Port{Port: p, Proto: "tcp", Name: portName(p), Info: info} }
	c := func(src, name, model string, sv ...string) Clue {
		return Clue{Src: src, Name: name, Model: model, Services: sv}
	}
	login := func(p int) Finding {
		return Finding{ID: "httplogin", Port: p, Sev: 1, Title: "Sign-in without encryption", Text: "The password for this web page travels through your network in readable form.", Advice: "Use the https address if the device offers one, and choose a password that you use nowhere else."}
	}
	s := &Sim{start: time.Now()}
	s.devs = []simDev{
		{ip: "192.168.178.1", mac: "3c:a6:2f:10:20:30", ms: .5, clues: []Clue{c("ssdp", "FRITZ!Box 7590 AX", "FRITZ!Box 7590 AX", "upnp:InternetGatewayDevice")}, ports: []Port{o(53, ""), w(80, "FRITZ!Box", "", true), w(443, "FRITZ!Box", "TLS 1.3", true), o(5060, ""), o(49000, "")}, finds: []Finding{login(80)}},
		{ip: "192.168.178.2", mac: "44:4e:6d:11:22:33", ms: 2.1, clues: []Clue{c("ssdp", "FRITZ!Repeater 3000 AX", "FRITZ!Repeater 3000 AX")}, ports: []Port{w(80, "FRITZ!Repeater", "", true)}, finds: []Finding{login(80)}},
		{ip: "192.168.178.10", mac: "00:11:32:aa:bb:cc", ms: .4, clues: []Clue{c("mdns", "Archive", "DS923+", "_smb", "_http")}, ports: []Port{o(22, "OpenSSH_8.2"), o(445, "SMB 3.0.2"), w(5000, "Archive - Synology DiskStation", "nginx", true), w(5001, "Archive - Synology DiskStation", "TLS 1.3", true)}, finds: []Finding{login(5000)}},
		{ip: "192.168.178.12", mac: "1c:69:7a:01:02:03", ms: .6, clues: []Clue{c("mdns", "Home", "", "_home-assistant")}, ports: []Port{o(22, "OpenSSH_9.9"), o(1883, ""), w(8123, "Home Assistant", "", true)}, finds: []Finding{{ID: "mqtt", Port: 1883, Sev: 2, Title: "Smart home messages without password (MQTT)", Text: "Anyone in your network can read the messages of your smart home and send commands to devices.", Advice: "Set up a user and password on the MQTT server and switch off anonymous access."}, login(8123)}},
		{ip: "192.168.178.21", mac: "b4:2e:99:0a:0b:0c", ms: .3, clues: []Clue{c("netbios", "WORKSHOP-PC", "", "netbios", "wsd:computer")}, ports: []Port{o(135, ""), o(445, "SMB 3.0.2"), o(3389, "")}, finds: []Finding{{ID: "rdp", Port: 3389, Sev: 1, Title: "Remote Desktop is switched on", Text: "It asks for a sign-in before the connection is set up, which is the safe setting.", Advice: "Fine if you use it. Otherwise switch off Remote Desktop in the Windows settings. Never forward it in the router."}}},
		{ip: "192.168.178.24", mac: "a4:83:e7:55:44:33", ms: 4.2, clues: []Clue{c("mdns", "Anna's MacBook Air", "Mac15,12", "_companion-link", "_airplay")}, ports: []Port{o(5000, ""), o(7000, "")}, flaky: true},
		{ip: "192.168.178.31", mac: "9a:12:34:56:78:9a", ms: 38, clues: []Clue{c("dns", "iPhone-Anna", "")}, ports: []Port{o(62078, "")}},
		{ip: "192.168.178.32", mac: "de:ad:be:ef:01:02", ms: 52, clues: []Clue{c("dns", "Pixel-9", "")}},
		{ip: "192.168.178.35", mac: "f2:aa:10:20:30:40", ms: 21, clues: []Clue{c("mdns", "iPad", "iPad14,3", "_companion-link")}, flaky: true},
		{ip: "192.168.178.40", mac: "64:95:6c:77:88:99", ms: 1.8, clues: []Clue{c("mdns", "Living room TV", "OLED55C3", "_airplay", "_googlecast")}, ports: []Port{o(3000, ""), o(3001, ""), o(7000, ""), o(8008, ""), o(8009, "")}},
		{ip: "192.168.178.42", mac: "48:a6:b8:12:13:14", ms: 2.4, clues: []Clue{c("ssdp", "Kitchen - Sonos One", "Sonos One", "_sonos")}, ports: []Port{w(1400, "Sonos", "Linux UPnP/1.0 Sonos/80.1", false)}},
		{ip: "192.168.178.43", mac: "bc:33:29:01:01:01", ms: 1.2, clues: []Clue{c("dns", "PS5-Console", "")}, flaky: true},
		{ip: "192.168.178.50", mac: "ec:b5:fa:21:22:23", ms: .9, clues: []Clue{c("mdns", "Hue Bridge", "Hue Bridge", "_hue", "_hap")}, ports: []Port{w(80, "hue personal wireless lighting", "nginx", false), o(443, "TLS 1.2")}},
		{ip: "192.168.178.51", mac: "80:64:6f:31:32:33", ms: 7.5, clues: []Clue{c("mdns", "shellyplusplugs-kitchen", "PlusPlugS", "_shelly")}, ports: []Port{w(80, "Shelly Plus Plug S", "ShellyHTTP/1.0.0", false)}},
		{ip: "192.168.178.52", mac: "24:0a:c4:41:42:43", ms: 9.8, clues: []Clue{c("mdns", "esp32-radar", "", "_http")}, ports: []Port{w(80, "Radar", "", false)}},
		{ip: "192.168.178.55", mac: "44:19:b6:51:52:53", ms: 3.3, clues: []Clue{c("wsd", "Front door", "DS-2CD2043", "wsd:camera")}, ports: []Port{o(23, "login:"), w(80, "Front door camera", "", true), o(554, "RTSP")}, finds: []Finding{
			{ID: "rtsp", Port: 554, Sev: 3, Title: "Camera picture without password", Text: "The video stream can be opened by anyone in your network without signing in.", Advice: "Set a password in the settings of the camera, also for the RTSP or ONVIF stream."},
			{ID: "telnet", Port: 23, Sev: 3, Title: "Telnet is switched on", Text: "Telnet sends everything unencrypted, including the password. Malware such as Mirai takes over cameras, routers and boxes in exactly this way.", Advice: "Switch off Telnet in the settings of the device. If that is not possible, update the firmware or replace the device."}, login(80)}},
		{ip: "192.168.178.60", mac: "3c:2a:f4:61:62:63", ms: 1.1, clues: []Clue{c("mdns", "Brother HL-L2350DW", "Brother HL-L2350DW series", "_ipp")}, ports: []Port{w(80, "Brother HL-L2350DW series", "debut/1.30", true), o(515, ""), o(631, ""), o(9100, "")}, finds: []Finding{login(80)}},
		{ip: "192.168.178.77", mac: "50:8a:06:71:72:73", ms: 14, ports: []Port{o(6668, "")}, from: 1},
	}
	for i := range s.devs {
		d := &s.devs[i]
		for j := range d.clues {
			d.clues[j].IP = d.ip
		}
		for j := range d.ports {
			if u := d.ports[j].Web; u != "" {
				d.ports[j].Web = replaceIP(u, d.ip)
			}
		}
	}
	return s
}

func (s *Sim) find(ip netip.Addr) *simDev {
	t := int(time.Since(s.start).Seconds())
	for i := range s.devs {
		if d := &s.devs[i]; d.ip == ip.String() && t >= d.from {
			return d
		}
	}
	return nil
}

func (s *Sim) Info() map[string]any {
	return map[string]any{"demo": true, "host": "DESK"}
}
func (s *Sim) Start() []string { return nil }
func (s *Sim) Stop()           {}
func (s *Sim) Nets() []Net {
	return []Net{{Adapter: "Ethernet", Desc: "Intel Ethernet Controller I225-V", IP: netip.MustParseAddr("192.168.178.20"), Bits: 24, MAC: "04:42:1a:0a:0b:0c", GW: netip.MustParseAddr("192.168.178.1"), DNS: []string{"192.168.178.1"}, Speed: 1e9, Domain: "fritz.box"}}
}
func (s *Sim) Neigh() []Neigh {
	return []Neigh{{netip.MustParseAddr("fe80::211:32ff:feaa:bbcc"), "00:11:32:aa:bb:cc"}, {netip.MustParseAddr("fe80::3ea6:2fff:fe10:2030"), "3c:a6:2f:10:20:30"}}
}
func (s *Sim) Resolve(n Net, ip netip.Addr) string {
	time.Sleep(time.Duration(200+rand.Intn(900)) * time.Millisecond)
	if d := s.find(ip); d != nil {
		return d.mac
	}
	return ""
}
func (s *Sim) Ping(ip netip.Addr, ms int) (int, bool) {
	j := .8 + rand.Float64()*.5
	if ip.String() == "1.1.1.1" {
		return int(11500 * j), true
	}
	if d := s.find(ip); d != nil {
		return int(d.ms * 1000 * j), true
	}
	return 0, false
}
func (s *Sim) Clues(ctx context.Context, n Net, ips []netip.Addr) []Clue {
	time.Sleep(1500 * time.Millisecond)
	var l []Clue
	for _, ip := range ips {
		if d := s.find(ip); d != nil {
			l = append(l, d.clues...)
		}
	}
	return l
}
func (s *Sim) Scan(ctx context.Context, ip netip.Addr, mode string, prog func(done, total int)) ScanResult {
	n := map[string]int{"light": 2, "standard": 30, "full": 120}[mode]
	for i := 0; i < n && ctx.Err() == nil; i++ {
		time.Sleep(100 * time.Millisecond)
		prog(i, n)
	}
	d := s.find(ip)
	if d == nil {
		return ScanResult{}
	}
	return ScanResult{Ports: append([]Port{}, d.ports...), Finds: append([]Finding{}, d.finds...)}
}
func (s *Sim) Router(ctx context.Context, n Net) RouterInfo {
	return RouterInfo{OK: true, Ext: "203.0.113.42", At: time.Now().Unix(), Since: time.Now().Unix() - 400000, Maps: []Forward{{Proto: "TCP", Ext: 32400, Int: 32400, Client: "192.168.178.10", Desc: "Plex Media Server", On: true}, {Proto: "UDP", Ext: 9308, Int: 9308, Client: "192.168.178.43", Desc: "192.168.178.43:9308 to 9308 (UDP)", On: true}, {Proto: "TCP", Ext: 8055, Int: 80, Client: "192.168.178.55", Desc: "IPCAM", On: true}}}
}
func (s *Sim) Wake(n Net, mac string) error   { return nil }
func (s *Sim) Open(what, target string) error { return nil }
func (s *Sim) OpenPath(p string) error        { return nil }
func (s *Sim) Autostart() bool                { return false }
func (s *Sim) SetAutostart(on bool) error     { return nil }

// seed erfindet eine Vorgeschichte, damit die Demo einen Verlauf zeigt.
func (s *Sim) seed(ns *NetState, now int64) {
	day := int64(86400)
	ns.Born, ns.Swept = now-9*day, now-300
	ns.Watched = [][2]int64{{now - 9*day, now - 5*day}, {now - 5*day + 30000, now - 60}}
	ns.Outages = [][2]int64{{now - 3*day, now - 3*day + 1500}, {now - 20000, now - 19400}}
	mid := time.Now()
	midnight := time.Date(mid.Year(), mid.Month(), mid.Day(), 0, 0, 0, 0, mid.Location()).Unix()
	for i := range s.devs {
		x := &s.devs[i]
		if x.from > 0 {
			continue
		}
		d := &Device{MAC: x.mac, IPs: []string{x.ip}, Names: map[string]string{}, Maker: maker(x.mac), Known: true, First: now - 9*day, Last: now - 60}
		for _, c := range x.clues {
			d.learn(c)
		}
		phone := private(x.mac) || x.flaky
		for k := int64(8); k >= 0; k-- {
			t := midnight - k*day
			for _, w := range ns.Watched {
				a, b := max(t, w[0]), min(t+day, w[1])
				if phone { // tagsüber unterwegs
					if e := min(b, t+int64(7+i%3)*3600); e > a {
						d.Spans = append(d.Spans, [2]int64{a, e})
					}
					a = max(a, t+int64(15+i%4)*3600+int64(rand.Intn(2400)))
				}
				if b > a {
					d.Spans = append(d.Spans, [2]int64{a, b})
				}
			}
		}
		if n := len(d.Spans); n > 0 {
			d.Last = d.Spans[n-1][1]
		}
		ns.Devices[x.mac] = d
	}
	own := &Device{MAC: "04:42:1a:0a:0b:0c", IPs: []string{"192.168.178.20"}, Names: map[string]string{"mdns": "DESK"}, Maker: maker("04:42:1a:0a:0b:0c"), Known: true, First: now - 9*day, Last: now - 60, Spans: append([][2]int64{}, ns.Watched...)}
	ns.Devices[own.MAC] = own
	ns.Devices["7c:2f:80:01:02:03"] = &Device{MAC: "7c:2f:80:01:02:03", IPs: []string{"192.168.178.65"}, Names: map[string]string{"dns": "Gigaset-S850A"}, Maker: maker("7c:2f:80:01:02:03"), Known: true, First: now - 9*day, Last: now - 2*day, Spans: [][2]int64{{now - 9*day, now - 5*day}, {now - 5*day + 30000, now - 2*day}}}
}
