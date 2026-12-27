package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

func uuid() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	h := hex.EncodeToString(b[:])
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// anyTLS: Geräte im Heimnetz haben selbst ausgestellte Zertifikate und oft alte
// Verschlüsselung. Hier wird nur nachgesehen, nichts Vertrauliches gesendet.
func anyTLS() *tls.Config {
	var all []uint16
	for _, l := range [][]*tls.CipherSuite{tls.CipherSuites(), tls.InsecureCipherSuites()} {
		for _, c := range l {
			all = append(all, c.ID)
		}
	}
	return &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS10, CipherSuites: all}
}

func dial(ctx context.Context, ip netip.Addr, port int, wait time.Duration) (net.Conn, error) {
	d := net.Dialer{Timeout: wait}
	return d.DialContext(ctx, "tcp", net.JoinHostPort(ip.String(), strconv.Itoa(port)))
}

// Scan sucht offene Anschlüsse und prüft sie. Es wird nichts verändert, und es
// werden keine Passwörter ausprobiert.
func (lanCore) Scan(ctx context.Context, ip netip.Addr, mode string, prog func(done, total int)) ScanResult {
	ports := portsFor(mode)
	wait, workers := 900*time.Millisecond, 250
	switch mode {
	case "light":
		workers = 25
	case "full":
		wait, workers = 700*time.Millisecond, 400
	}
	var mu sync.Mutex
	var open []int
	var done atomic.Int64
	ch := make(chan int)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for p := range ch {
				c, err := dial(ctx, ip, p, wait)
				if err == nil {
					_ = c.Close()
					mu.Lock()
					open = append(open, p)
					mu.Unlock()
				}
				if n := done.Add(1); n%64 == 0 {
					prog(int(n), len(ports)+len(ports)/8)
				}
			}
		}()
	}
feed:
	for _, p := range ports {
		select {
		case ch <- p:
		case <-ctx.Done():
			break feed
		}
	}
	close(ch)
	wg.Wait()
	sort.Ints(open)
	if len(open) > 150 { // antwortet auf alles, etwa eine Falle oder eine Firewall
		open = open[:150]
	}
	res := ScanResult{Tried: len(ports), Ports: make([]Port, len(open))}
	sem := make(chan struct{}, 8)
	add := func(f Finding) { mu.Lock(); res.Finds = append(res.Finds, f); mu.Unlock() }
	clue := func(c Clue) {
		c.IP, c.Name, c.Model, c.Maker = ip.String(), tidy(c.Name), tidy(c.Model), tidy(c.Maker)
		mu.Lock()
		res.Clues = append(res.Clues, c)
		mu.Unlock()
	}
	if mode == "light" {
		add = func(Finding) {}
	}
	for i, p := range open {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			pr := &prober{ctx: ctx, ip: ip, deep: mode != "light", add: add, clue: clue}
			x := pr.port(p)
			x.Info, x.Title = tidy(x.Info), tidy(x.Title)
			res.Ports[i] = x
		}()
	}
	wg.Wait()
	if mode != "light" && ctx.Err() == nil {
		if d, name, ok := snmp(ctx, ip); ok {
			res.Ports = append(res.Ports, Port{Port: 161, Proto: "udp", Name: "SNMP", Info: tidy(d)})
			clue(Clue{Src: "snmp", Name: name, Model: d})
			add(Finding{ID: "snmp", Port: 161, Sev: 2, Title: "Device data readable by everyone (SNMP)", Text: "The device answers with the well-known password “public”. Anyone in your network can read its configuration, connected devices and traffic.",
				Advice: "Switch off SNMP in the web interface of the device, or set your own community name.", Proof: d})
		}
	}
	prog(len(ports), len(ports))
	return res
}

type prober struct {
	ctx  context.Context
	ip   netip.Addr
	deep bool
	add  func(Finding)
	clue func(Clue)
}

func (p *prober) talk(port int, send []byte, wait time.Duration) []byte {
	c, err := dial(p.ctx, p.ip, port, 1500*time.Millisecond)
	if err != nil {
		return nil
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(wait))
	if send != nil {
		_, _ = c.Write(send)
	}
	b := make([]byte, 4096)
	n, _ := c.Read(b)
	return b[:n]
}

func (p *prober) port(port int) Port {
	x := Port{Port: port, Proto: "tcp", Name: portName(port)}
	if fragile(port) {
		return x
	}
	switch port {
	case 139, 111, 135, 7680, 5357, 8009, 62078, 6466, 6467, 88, 6668:
		return x
	case 445:
		if p.deep {
			p.smb(&x)
		}
		return x
	case 554, 8554:
		p.rtsp(&x)
		return x
	case 3389:
		if p.deep {
			p.rdp(&x)
		}
		return x
	}
	if !p.deep && !webby(port) && port != 22 && port != 21 && port != 23 {
		return x
	}
	switch port {
	case 1883:
		p.mqtt(&x)
		return x
	case 5555:
		if p.adb(&x) {
			return x
		}
	case 6379:
		if p.redis(&x) {
			return x
		}
	case 11211:
		if b := p.talk(port, []byte("version\r\n"), time.Second); bytes.HasPrefix(b, []byte("VERSION")) {
			x.Info = string(b)
			p.add(Finding{ID: "memcached", Port: port, Sev: 2, Title: "Cache server open to everyone", Text: "Memcached has no password. Anyone in your network can read and change what is stored there.", Advice: "Limit the service to the device itself (listen on 127.0.0.1).", Proof: tidy(string(b))})
			return x
		}
	}
	tlsFirst := port == 443 || port == 8443 || port == 9443 || port == 4443 || port == 5001 || port == 636 || port == 993 || port == 995 || port == 990 || port == 465 || port == 8883 || port == 8006 || port == 10443 || port == 2376 || port == 5986
	if !tlsFirst {
		var b []byte
		if !webby(port) {
			b = p.talk(port, nil, 900*time.Millisecond)
		}
		if len(b) > 0 {
			p.banner(&x, b)
			return x
		}
		if p.http(&x, "http") {
			return x
		}
	}
	if p.deep || tlsFirst {
		if p.tls(&x) {
			if port != 636 && port != 993 && port != 995 && port != 990 && port != 465 && port != 8883 {
				p.http(&x, "https")
			}
			return x
		}
	}
	if tlsFirst {
		p.http(&x, "http")
	}
	return x
}

func webby(p int) bool {
	switch p {
	case 80, 81, 443, 631, 1400, 3000, 5000, 5001, 8000, 8001, 8006, 8008, 8060, 8080, 8081, 8083, 8088, 8089, 8096, 8123, 8200, 8443, 8888, 9000, 9090, 9443, 10000, 32400, 49000, 9200, 2375, 5601, 7080, 8082, 8084, 8085, 8086, 8090, 8180, 8181, 8384, 8880, 9091, 9999:
		return true
	}
	return false
}

var sshVer = regexp.MustCompile(`OpenSSH_(\d+)\.(\d+)`)

func (p *prober) banner(x *Port, b []byte) {
	s := string(b)
	l := tidy(strings.SplitN(s, "\n", 2)[0])
	switch {
	case strings.HasPrefix(s, "SSH-"):
		x.Name, x.Info = "SSH", strings.TrimPrefix(strings.TrimPrefix(l, "SSH-2.0-"), "SSH-1.99-")
		if strings.HasPrefix(s, "SSH-1.") {
			p.add(Finding{ID: "ssh1", Port: x.Port, Sev: 2, Title: "Outdated SSH version", Text: "The device still accepts SSH version 1, whose encryption has been broken for years.", Advice: "Install a firmware update. If there is none, switch off SSH on the device.", Proof: l})
		} else if m := sshVer.FindStringSubmatch(s); m != nil {
			a, _ := strconv.Atoi(m[1])
			c, _ := strconv.Atoi(m[2])
			if a < 7 || a == 7 && c < 4 {
				p.add(Finding{ID: "oldssh", Port: x.Port, Sev: 1, Title: "Very old SSH software", Text: "The version is from 2016 or older. That usually means that the whole device has not been updated for a long time.", Advice: "Look for a firmware or system update.", Proof: l})
			}
		}
	case strings.HasPrefix(s, "220") && (strings.Contains(strings.ToUpper(s), "FTP") || x.Port == 21 || x.Port == 2121):
		x.Name, x.Info = "FTP", strings.TrimLeft(l, "20- ")
		p.ftp(x)
	case strings.HasPrefix(s, "220"):
		x.Name, x.Info = "Mail (SMTP)", strings.TrimLeft(l, "20- ")
	case strings.HasPrefix(s, "RFB "):
		x.Name, x.Info = "Screen sharing (VNC)", l
		p.vnc(x)
	case b[0] == 0xff || x.Port == 23 || x.Port == 2323:
		x.Name = "Telnet"
		x.Info = tidy(strings.Map(func(r rune) rune {
			if r > 126 {
				return -1
			}
			return r
		}, string(bytes.ToValidUTF8(b, nil))))
		p.add(Finding{ID: "telnet", Port: x.Port, Sev: 3, Title: "Telnet is switched on", Text: "Telnet sends everything unencrypted, including the password. Malware such as Mirai takes over cameras, routers and boxes in exactly this way.",
			Advice: "Switch off Telnet in the settings of the device. If that is not possible, update the firmware or replace the device."})
	case len(b) > 5 && b[3] == 0 && b[4] == 10:
		x.Name = "MySQL database"
		if i := bytes.IndexByte(b[5:], 0); i > 0 {
			x.Info = string(b[5 : 5+i])
		}
	default:
		x.Info = l
	}
}

func (p *prober) ftp(x *Port) {
	if !p.deep {
		return
	}
	c, err := dial(p.ctx, p.ip, x.Port, 1500*time.Millisecond)
	if err != nil {
		return
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(6 * time.Second))
	r := bufio.NewReader(io.LimitReader(c, 1<<16))
	reply := func() string {
		for {
			l, err := r.ReadString('\n')
			if err != nil || len(l) > 3 && l[3] == ' ' {
				return l
			}
		}
	}
	reply()
	fmt.Fprint(c, "USER anonymous\r\n")
	a := reply()
	if strings.HasPrefix(a, "331") {
		fmt.Fprint(c, "PASS lanwatch@\r\n")
		a = reply()
	}
	if strings.HasPrefix(a, "230") {
		fmt.Fprint(c, "QUIT\r\n")
		p.add(Finding{ID: "ftpanon", Port: x.Port, Sev: 2, Title: "Files accessible without password (FTP)", Text: "The FTP server lets everyone in your network in as “anonymous”.", Advice: "Switch off FTP or the anonymous access in the settings of the device.", Proof: tidy(a)})
		return
	}
	p.add(Finding{ID: "ftp", Port: x.Port, Sev: 1, Title: "Unencrypted file transfer (FTP)", Text: "FTP sends passwords and files in readable form.", Advice: "Switch off FTP if you do not use it. SFTP or a network share is safer."})
}

func (p *prober) vnc(x *Port) {
	c, err := dial(p.ctx, p.ip, x.Port, 1500*time.Millisecond)
	if err != nil || !p.deep {
		return
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(3 * time.Second))
	var v [12]byte
	if _, err = io.ReadFull(c, v[:]); err != nil {
		return
	}
	_, _ = c.Write(v[:])
	b := make([]byte, 64)
	n, _ := c.Read(b)
	none := false
	if string(v[4:11]) <= "003.006" {
		none = n >= 4 && binary.BigEndian.Uint32(b) == 1
	} else if n > 1 && int(b[0]) < n {
		none = bytes.IndexByte(b[1:1+int(b[0])], 1) >= 0
	}
	if none {
		p.add(Finding{ID: "vncopen", Port: x.Port, Sev: 3, Title: "Screen accessible without password (VNC)", Text: "Anyone in your network can see the screen of this device and control it.", Advice: "Set a password in the VNC settings or switch off screen sharing."})
	} else {
		p.add(Finding{ID: "vnc", Port: x.Port, Sev: 1, Title: "Screen sharing is switched on (VNC)", Text: "It is protected by a password, but most VNC versions transmit the picture unencrypted.", Advice: "Switch it off if you do not use it."})
	}
}

func (p *prober) redis(x *Port) bool {
	b := p.talk(x.Port, []byte("PING\r\n"), time.Second)
	if bytes.HasPrefix(b, []byte("+PONG")) {
		p.add(Finding{ID: "redis", Port: x.Port, Sev: 3, Title: "Database without password (Redis)", Text: "Anyone in your network can read and change the data. Attackers also use open Redis servers to run programs on the device.", Advice: "Set a password (requirepass) or limit the service to the device itself."})
		return true
	}
	return bytes.HasPrefix(b, []byte("-"))
}

func (p *prober) mqtt(x *Port) {
	b := p.talk(x.Port, append([]byte{0x10, 20, 0, 4, 'M', 'Q', 'T', 'T', 4, 2, 0, 30, 0, 8}, "lanwatch"...), 1500*time.Millisecond)
	if len(b) >= 4 && b[0] == 0x20 && b[3] == 0 {
		p.add(Finding{ID: "mqtt", Port: x.Port, Sev: 2, Title: "Smart home messages without password (MQTT)", Text: "Anyone in your network can read the messages of your smart home and send commands to devices.", Advice: "Set up a user and password on the MQTT server and switch off anonymous access."})
	}
}

func (p *prober) adb(x *Port) bool {
	const cnxn = 0x4e584e43
	d := []byte("host::\x00")
	h := make([]byte, 24)
	sum := uint32(0)
	for _, c := range d {
		sum += uint32(c)
	}
	for i, v := range []uint32{cnxn, 0x01000000, 4096, uint32(len(d)), sum, cnxn ^ 0xffffffff} {
		binary.LittleEndian.PutUint32(h[i*4:], v)
	}
	b := p.talk(x.Port, append(h, d...), 2*time.Second)
	switch {
	case bytes.HasPrefix(b, []byte("CNXN")):
		x.Name = "Android debugging (ADB)"
		p.add(Finding{ID: "adbopen", Port: x.Port, Sev: 3, Title: "Full remote access without password (ADB)", Text: "The debugging interface of Android is open. Anyone in your network can install apps and read data. Malware searches for exactly this.", Advice: "On the device, open the developer options and switch off USB debugging and network debugging."})
	case bytes.HasPrefix(b, []byte("AUTH")):
		x.Name = "Android debugging (ADB)"
		p.add(Finding{ID: "adb", Port: x.Port, Sev: 2, Title: "Android debugging is reachable over the network", Text: "The device asks before it lets someone in. One careless tap on “Allow” is enough for full access.", Advice: "Switch off network debugging in the developer options if you do not need it."})
	default:
		return false
	}
	return true
}

func (p *prober) rtsp(x *Port) {
	u := fmt.Sprintf("rtsp://%s/", net.JoinHostPort(p.ip.String(), strconv.Itoa(x.Port)))
	b := p.talk(x.Port, []byte("DESCRIBE "+u+" RTSP/1.0\r\nCSeq: 1\r\nAccept: application/sdp\r\nUser-Agent: LAN Watch\r\n\r\n"), 2*time.Second)
	s := string(b)
	for _, l := range strings.Split(s, "\r\n") {
		if k, v, ok := strings.Cut(l, ":"); ok && strings.EqualFold(k, "server") {
			x.Info = strings.TrimSpace(v)
		}
	}
	if strings.HasPrefix(s, "RTSP/1.0 200") {
		p.add(Finding{ID: "rtsp", Port: x.Port, Sev: 3, Title: "Camera picture without password", Text: "The video stream can be opened by anyone in your network without signing in.", Advice: "Set a password in the settings of the camera, also for the RTSP or ONVIF stream."})
	}
}

func (p *prober) smb(x *Port) {
	// SMB1-Aushandlung mit nur einem alten Dialekt: Antwortet das Gerät darauf, ist SMB1 aktiv
	body := []byte("\x00\x0c\x00\x02NT LM 0.12\x00")
	m := append([]byte("\xffSMB\x72\x00\x00\x00\x00\x18\x01\x28"), make([]byte, 20)...)
	m = append(m, body...)
	m = append([]byte{0, 0, 0, byte(len(m))}, m...)
	b := p.talk(x.Port, m, 2*time.Second)
	if len(b) == 0 { // manche Geräte brauchen beim ersten Mal zu lange
		b = p.talk(x.Port, m, 3*time.Second)
	}
	if len(b) > 39 && bytes.HasPrefix(b[4:], []byte("\xffSMB\x72")) && binary.LittleEndian.Uint32(b[9:]) == 0 && binary.LittleEndian.Uint16(b[37:]) != 0xffff {
		x.Info = "SMB version 1"
		p.add(Finding{ID: "smb1", Port: x.Port, Sev: 3, Title: "Outdated file sharing (SMB version 1)", Text: "WannaCry and other malware spread through this version. Microsoft has switched it off in Windows since 2017.", Advice: "Set the minimum version for file sharing to SMB 2 or 3 in the settings of the device. On routers and storage devices, a firmware update may be needed."})
		return
	}
	h := make([]byte, 64+36+8)
	copy(h, "\xfeSMB")
	h[4] = 64
	h[14] = 1
	h[64], h[66], h[68] = 36, 4, 1
	copy(h[76:], "LANWatchScanGUID")
	for i, d := range []uint16{0x0202, 0x0210, 0x0300, 0x0302} {
		binary.LittleEndian.PutUint16(h[100+i*2:], d)
	}
	b = p.talk(x.Port, append([]byte{0, 0, 0, byte(len(h))}, h...), 2*time.Second)
	if len(b) > 74 && bytes.HasPrefix(b[4:], []byte("\xfeSMB")) {
		d := binary.LittleEndian.Uint16(b[4+64+4:])
		x.Info = map[uint16]string{0x0202: "SMB 2.0", 0x0210: "SMB 2.1", 0x0300: "SMB 3.0", 0x0302: "SMB 3.0.2"}[d]
	}
}

func (p *prober) rdp(x *Port) {
	b := p.talk(x.Port, []byte{3, 0, 0, 19, 14, 0xe0, 0, 0, 0, 0, 0, 1, 0, 8, 0, 0, 0, 0, 0}, 2*time.Second)
	if len(b) < 11 || b[0] != 3 {
		return
	}
	if len(b) >= 19 && b[11] == 3 && binary.LittleEndian.Uint32(b[15:]) == 5 {
		p.add(Finding{ID: "rdp", Port: x.Port, Sev: 1, Title: "Remote Desktop is switched on", Text: "It asks for a sign-in before the connection is set up, which is the safe setting.", Advice: "Fine if you use it. Otherwise switch off Remote Desktop in the Windows settings. Never forward it in the router."})
		return
	}
	p.add(Finding{ID: "rdpnla", Port: x.Port, Sev: 2, Title: "Remote Desktop without prior sign-in", Text: "The computer shows its sign-in screen to everyone. Known attacks such as BlueKeep need exactly this.", Advice: "In the Windows settings under Remote Desktop, switch on “Require devices to use Network Level Authentication”."})
}

func (p *prober) tls(x *Port) bool {
	c, err := dial(p.ctx, p.ip, x.Port, 1500*time.Millisecond)
	if err != nil {
		return false
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(4 * time.Second))
	t := tls.Client(c, anyTLS())
	if t.HandshakeContext(p.ctx) != nil {
		return false
	}
	s := t.ConnectionState()
	v := tls.VersionName(s.Version)
	x.Info = v
	if x.Name == "Unknown service" {
		x.Name = "Encrypted service"
	}
	if len(s.PeerCertificates) > 0 {
		k := s.PeerCertificates[0]
		if n := k.Subject.CommonName; n != "" {
			x.Info += ", certificate for " + n
		}
		if time.Now().After(k.NotAfter) {
			x.Info += ", expired " + k.NotAfter.Format("2006-01-02")
		}
	}
	if s.Version < tls.VersionTLS12 {
		p.add(Finding{ID: "oldtls", Port: x.Port, Sev: 1, Title: "Outdated encryption (" + v + ")", Text: "The device only offers an encryption version that browsers have rejected since 2020. Its web page may no longer open.", Advice: "Install a firmware update. Only sign in there when you trust everyone in your network."})
	}
	return true
}

var (
	reTitle  = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	rePass   = regexp.MustCompile(`(?i)<input[^>]+type\s*=\s*["']?password`)
	reMeta   = regexp.MustCompile(`(?i)<meta[^>]+http-equiv\s*=\s*["']?refresh["']?[^>]+url\s*=\s*['"]?([^"'>\s]+)`)
	reScript = regexp.MustCompile(`(?i)(?:window|document|self|top)?\.?location(?:\.href)?\s*=\s*["']([^"']{1,200})["']`)
)

// http ruft die Startseite ab und folgt Weiterleitungen nur innerhalb des Geräts.
func (p *prober) http(x *Port, scheme string) bool {
	host := net.JoinHostPort(p.ip.String(), strconv.Itoa(x.Port))
	if scheme == "http" && x.Port == 80 || scheme == "https" && x.Port == 443 {
		host = p.ip.String()
	}
	start := scheme + "://" + host + "/"
	u, _ := url.Parse(start)
	cl := lanClient(p.ip, 2*time.Second)
	var body []byte
	var r *http.Response
	for hop := 0; hop < 4; hop++ {
		rq, err := http.NewRequestWithContext(p.ctx, "GET", u.String(), nil)
		if err != nil {
			break
		}
		rq.Header.Set("User-Agent", "Mozilla/5.0 (LAN Watch)")
		rq.Header.Set("Accept", "text/html,*/*")
		q, err := cl.Do(rq)
		if err != nil {
			break
		}
		body, _ = io.ReadAll(io.LimitReader(q.Body, 1<<18))
		q.Body.Close()
		if hop == 0 && q.StatusCode == 400 && scheme == "http" && bytes.Contains(bytes.ToLower(body), []byte("https")) {
			return false // spricht nur verschlüsselt
		}
		r = q
		to := q.Header.Get("Location")
		if q.StatusCode < 300 || q.StatusCode > 399 {
			to = ""
			if !reTitle.Match(body) || len(body) < 1500 {
				if m := reMeta.FindSubmatch(body); m != nil {
					to = html.UnescapeString(string(m[1]))
				} else if m := reScript.FindSubmatch(body); m != nil && len(body) < 1500 {
					to = string(m[1])
				}
			}
		}
		if to == "" {
			break
		}
		n, err := u.Parse(to)
		if err != nil || n.Scheme != "http" && n.Scheme != "https" || n.String() == u.String() {
			break
		}
		if n.Hostname() != p.ip.String() { // Name statt Adresse, etwa fritz.box: beim Gerät bleiben
			pt := n.Port()
			n.Host = p.ip.String()
			if pt != "" {
				n.Host = net.JoinHostPort(p.ip.String(), pt)
			}
		}
		if n.Port() != "" && n.Port() == u.Port() {
			n.Scheme = u.Scheme // derselbe Anschluss spricht nicht plötzlich ein anderes Protokoll
		}
		u = n
	}
	if r == nil {
		return false
	}
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	isHTML := strings.Contains(ct, "html") || bytes.Contains(bytes.ToLower(body[:min(len(body), 600)]), []byte("<html"))
	if m := reTitle.FindSubmatch(body); m != nil {
		x.Title = html.UnescapeString(string(m[1]))
	}
	auth := r.Header.Get("Www-Authenticate")
	if x.Title == "" || r.StatusCode == 401 {
		if m := regexp.MustCompile(`(?i)realm="?([^",]+)`).FindStringSubmatch(auth); m != nil && !noName(m[1]) {
			x.Title = m[1]
		}
	}
	if s := r.Header.Get("Server"); s != "" {
		x.Info = strings.TrimPrefix(x.Info+", "+s, ", ")
	}
	if x.Name == "Unknown service" || x.Name == "Encrypted service" || x.Port == 5000 || x.Port == 5001 && isHTML {
		x.Name = map[string]string{"http": "Web page", "https": "Secure web page"}[scheme]
	}
	ok := r.StatusCode < 400 && isHTML || r.StatusCode == 401 || r.StatusCode == 403 && isHTML && x.Title != ""
	if ok && x.Port != 49000 && x.Port != 8008 && x.Port != 5357 {
		x.Web = start
	}
	x.Login = r.StatusCode == 401 || rePass.Match(body)
	if x.Login && x.Web != "" && u.Scheme == "http" {
		p.add(Finding{ID: "httplogin", Port: x.Port, Sev: 1, Title: "Sign-in without encryption", Text: "The password for this web page travels through your network in readable form.", Advice: "Use the https address if the device offers one, and choose a password that you use nowhere else.", Proof: start})
	}
	if x.Title != "" {
		p.clue(Clue{Src: "http", Name: x.Title})
	}
	if s := string(body); strings.Contains(s, "ApiVersion") && strings.Contains(s, "docker") || x.Port == 2375 {
		if b, _ := p.get(start + "version"); bytes.Contains(b, []byte(`"ApiVersion"`)) {
			p.add(Finding{ID: "docker", Port: x.Port, Sev: 3, Title: "Docker control without password", Text: "Anyone in your network can take over this computer completely.", Advice: "Switch off the network access of Docker (option -H tcp://) or protect it with certificates."})
		}
	}
	if bytes.Contains(body, []byte(`"cluster_name"`)) && r.StatusCode == 200 {
		p.add(Finding{ID: "elastic", Port: x.Port, Sev: 2, Title: "Database without password (Elasticsearch)", Text: "Anyone in your network can read, change and delete the data.", Advice: "Switch on the security features or limit the service to the device itself."})
	}
	return true
}

func (p *prober) get(u string) ([]byte, int) {
	rq, err := http.NewRequestWithContext(p.ctx, "GET", u, nil)
	if err != nil {
		return nil, 0
	}
	r, err := lanClient(p.ip, 2*time.Second).Do(rq)
	if err != nil {
		return nil, 0
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<16))
	return b, r.StatusCode
}

/* ---------- SNMP ---------- */

var oidDescr = []byte{0x2b, 6, 1, 2, 1, 1, 1, 0}
var oidName = []byte{0x2b, 6, 1, 2, 1, 1, 5, 0}

func ber(t byte, parts ...[]byte) []byte {
	b := bytes.Join(parts, nil)
	return append([]byte{t, byte(len(b))}, b...) // nur für kurze Inhalte
}

func snmp(ctx context.Context, ip netip.Addr) (descr, name string, ok bool) {
	vb := func(o []byte) []byte { return ber(0x30, ber(6, o), []byte{5, 0}) }
	for _, v := range []byte{1, 0} {
		q := ber(0x30, []byte{2, 1, v}, ber(4, []byte("public")), ber(0xa0, []byte{2, 1, 7, 2, 1, 0, 2, 1, 0}, ber(0x30, vb(oidDescr), vb(oidName))))
		c, err := net.DialTimeout("udp", net.JoinHostPort(ip.String(), "161"), time.Second)
		if err != nil {
			return
		}
		_ = c.SetDeadline(time.Now().Add(900 * time.Millisecond))
		_, _ = c.Write(q)
		b := make([]byte, 2048)
		n, _ := c.Read(b)
		c.Close()
		if d, o1 := snmpStr(b[:n], oidDescr); o1 {
			s, _ := snmpStr(b[:n], oidName)
			return d, s, true
		}
	}
	return
}

func snmpStr(b, oid []byte) (string, bool) {
	i := bytes.Index(b, append([]byte{6, byte(len(oid))}, oid...))
	if i < 0 {
		return "", false
	}
	b = b[i+2+len(oid):]
	if len(b) < 2 || b[0] != 4 {
		return "", false
	}
	n, o := int(b[1]), 2
	if b[1]&0x80 != 0 {
		k := int(b[1] & 0x7f)
		if k > 2 || len(b) < 2+k {
			return "", false
		}
		n = 0
		for _, x := range b[2 : 2+k] {
			n = n<<8 | int(x)
		}
		o += k
	}
	if o+n > len(b) {
		return "", false
	}
	return string(b[o : o+n]), true
}
