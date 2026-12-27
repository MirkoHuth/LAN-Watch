package main

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

func (e *Engine) alert(a Alert) {
	now := time.Now().Unix()
	for _, o := range e.st.Alerts {
		if o.Dedup == a.Dedup && now-o.Time < 24*3600 {
			o.Count++
			o.Last = now
			e.alertRev++
			return
		}
	}
	e.st.NextID++
	a.ID, a.Count, a.Time, a.Last = e.st.NextID, 1, now, now
	n := a
	e.st.Alerts = append([]*Alert{&n}, e.st.Alerts...)
	if len(e.st.Alerts) > 500 {
		e.st.Alerts = e.st.Alerts[:500]
	}
	e.alertRev++
	mode := e.st.Settings.Notify
	if e.OnAlert != nil && (mode == "alles" || mode == "wichtig" && a.Sev >= 2) {
		c := n
		go e.OnAlert(&c)
	}
}

// reportNew meldet neue Geräte, sobald Namen und Webseiten gesammelt sind,
// spätestens nach 45 Sekunden.
func (e *Engine) reportNew(now int64) {
	for _, d := range e.ns.Devices {
		if d.Known || now-d.First > 3600 || d.joined == 0 || now-d.First < 45 && d.LightAt == 0 {
			continue
		}
		key := "new|" + e.ns.ID + d.MAC
		if !e.st.Settings.NewWarn || slices.ContainsFunc(e.st.Alerts, func(a *Alert) bool { return a.Dedup == key }) {
			continue
		}
		k := e.kind(d)
		name := "Unknown device"
		for _, x := range kinds {
			if x.Key == k {
				name = x.Name
			}
		}
		text := name
		if d.Maker != "" {
			text += " by " + d.Maker
		}
		if len(d.IPs) > 0 {
			text += ", address " + d.IPs[0]
		}
		text += "."
		adv := "If you recognize it, choose “I know this device”. If not, change your Wi-Fi password, or block the device in the router."
		if private(d.MAC) {
			adv = "It uses a random hardware address, as phones and tablets do. A phone that you already know can therefore appear as new. " + adv
		}
		e.alert(Alert{Sev: 2, Kind: "new", MAC: d.MAC, Title: "New device: " + d.name(), Text: text, Advice: adv, Dedup: key})
	}
}

// gatewayChanged: Unter der Adresse des Routers meldet sich andere Hardware.
func (e *Engine) gatewayChanged(mac string) {
	who := "an unknown device"
	if d := e.ns.Devices[mac]; d != nil {
		who = d.name()
	} else if m := maker(mac); m != "" {
		who = "a device by " + m
	}
	e.alert(Alert{Sev: 3, Kind: "gw", MAC: mac, Title: "Someone else answers as your router", Text: fmt.Sprintf("The address %s now belongs to %s (%s). Before, it was %s. An attacker can redirect all your traffic this way.", e.ns.GW, who, mac, strings.Join(e.ns.GwMACs, ", ")),
		Advice: "Harmless if you have just replaced the router or if it has a backup device. Otherwise disconnect the named device from the network, and do not sign in anywhere until then.", Dedup: "gw|" + mac})
}

func (e *Engine) newRouter(mac string) {
	e.alert(Alert{Sev: 2, Kind: "gw", MAC: mac, Title: "The router has changed", Text: "Your known devices are there, but the router has a different hardware address (" + mac + ") than last time.",
		Advice: "Expected after replacing the router. If nobody did that, check which device has the address " + e.ns.GW + ".", Dedup: "gw|" + mac})
}

// conflict: Zwei Geräte beanspruchen abwechselnd dieselbe Adresse.
func (e *Engine) conflict(ns *NetState, ip, a, b string, now int64) {
	l := slices.DeleteFunc(e.flips[ip], func(t int64) bool { return now-t > 900 })
	l = append(l, now)
	e.flips[ip] = l
	if len(l) < 3 {
		return
	}
	nm := func(m string) string {
		if d := ns.Devices[m]; d != nil {
			return d.name() + " (" + m + ")"
		}
		return m
	}
	e.alert(Alert{Sev: 2, Kind: "conflict", MAC: b, Title: "Two devices use the address " + ip, Text: nm(a) + " and " + nm(b) + " take turns answering. Both will have connection problems.",
		Advice: "One of them probably has a fixed address. Switch it to automatic (DHCP), or give it an address outside the range of the router.", Dedup: "conflict|" + ip})
}

/* ---------- Internet ---------- */

func (e *Engine) inetState(now int64) {
	switch {
	case e.outSince == 0 && e.inFail == 5:
		// Ging es überhaupt schon einmal? Manche Netze sperren Ping ganz
		if !slices.ContainsFunc(e.series, func(s [2]int) bool { return s[1] >= 0 }) {
			return
		}
		e.outSince = now - 10
		if e.gwFail > 0 {
			e.event("inet", "", "Router and Internet do not answer")
		} else {
			e.event("inet", "", "Internet does not answer")
		}
	case e.outSince > 0 && e.inFail == 0:
		from := e.outSince
		e.closeOutage(now)
		e.event("inet", "", "Internet is back after "+span(now-from))
		if now-from >= 20 {
			e.alert(Alert{Sev: 1, Kind: "inet", Title: "The Internet was not reachable", Text: "The interruption lasted " + span(now-from) + ", starting at " + time.Unix(from, 0).Format("15:04") + ".",
				Advice: "If this happens often, History shows when. This helps when talking to your provider.", Dedup: "inet|" + time.Unix(now, 0).Format("2006-01-02")})
		}
	}
}

func (e *Engine) closeOutage(now int64) {
	if e.outSince > 0 && e.ns != nil {
		e.ns.Outages = append(e.ns.Outages, [2]int64{e.outSince, now})
	}
	e.outSince = 0
}

/* ---------- Router ---------- */

var riskyFwd = map[int]string{21: "FTP", 22: "SSH", 23: "Telnet", 445: "file sharing", 139: "file sharing", 3389: "Remote Desktop", 5900: "screen sharing", 1883: "MQTT", 554: "a camera stream", 80: "a web page without encryption", 8080: "a web page without encryption", 3306: "a database", 5432: "a database", 6379: "a database", 27017: "a database"}

func (e *Engine) routerInfo(ns *NetState, r RouterInfo) {
	if !r.OK {
		if ns.Router.OK && r.At-ns.Router.At < 86400 {
			return // einmalige Nichtantwort
		}
		ns.Router = r
		return
	}
	first := !ns.Router.OK && ns.FwdSeen == nil
	ns.Router = r
	for _, m := range r.Maps {
		k := fmt.Sprintf("%s %d %s:%d", m.Proto, m.Ext, m.Client, m.Int)
		if slices.Contains(ns.FwdSeen, k) {
			continue
		}
		ns.FwdSeen = append(ns.FwdSeen, k)
		if !m.On || first && riskyFwd[m.Int] == "" {
			continue
		}
		mac := e.owner[m.Client]
		who := m.Client
		if d := ns.Devices[mac]; d != nil {
			who = d.name()
		}
		a := Alert{Sev: 1, Kind: "fwd", MAC: mac, Title: fmt.Sprintf("Router forwards port %d to %s", m.Ext, who), Text: fmt.Sprintf("Anyone on the Internet can reach port %d of this device.", m.Int), Dedup: "fwd|" + k,
			Advice: "Games and phone apps often set this up by themselves (UPnP). If you do not need it, delete the port forwarding in the router."}
		if m.Desc != "" {
			a.Text += " Label in the router: " + m.Desc + "."
		}
		if s := riskyFwd[m.Int]; s != "" {
			a.Sev, a.Text = 3, a.Text+" This is usually "+s+", which attackers constantly search for."
			a.Advice = "Delete the port forwarding in the router and use a VPN instead, for example WireGuard."
		}
		e.alert(a)
	}
	if ns.FwdSeen == nil {
		ns.FwdSeen = []string{}
	}
}

/* ---------- Sicherheitsprüfung ---------- */

func (e *Engine) startScan(macs []string, mode string) error {
	if mode != "full" {
		mode = "standard"
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.scan.On {
		return fmt.Errorf("A security scan is already running")
	}
	if !e.netOK || e.ns == nil {
		return fmt.Errorf("No network connection")
	}
	var todo []string
	for _, d := range e.ns.Devices {
		if d.online && d.MAC != e.net.MAC && len(d.IPs) > 0 && (len(macs) == 0 || slices.Contains(macs, d.MAC)) {
			todo = append(todo, d.MAC)
		}
	}
	if len(todo) == 0 {
		return fmt.Errorf("The device is not reachable right now")
	}
	slices.Sort(todo)
	ctx, cancel := context.WithCancel(e.ctx)
	e.scan = scanRun{On: true, Mode: mode, Start: time.Now().Unix(), Todo: todo, Part: map[string]float64{}, Total: len(todo), cancel: cancel}
	go e.runScan(ctx, e.ns, todo, mode)
	return nil
}

func (e *Engine) runScan(ctx context.Context, ns *NetState, todo []string, mode string) {
	par := 4
	if mode == "full" {
		par = 2
	}
	sem := make(chan struct{}, par)
	var wg sync.WaitGroup
	for _, m := range todo {
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
		}
		if ctx.Err() != nil {
			break
		}
		wg.Add(1)
		go func() {
			defer func() { <-sem; wg.Done() }()
			e.scanOneCtx(ctx, ns, m, mode, func(a, b int) {
				e.mu.Lock()
				e.scan.Part[m] = float64(a) / float64(max(b, 1))
				e.mu.Unlock()
			})
			e.mu.Lock()
			delete(e.scan.Part, m)
			if ctx.Err() == nil {
				e.scan.Done++
			}
			e.mu.Unlock()
		}()
	}
	wg.Wait()
	e.mu.Lock()
	done := e.scan.Done
	e.scan.On, e.scan.Part = false, map[string]float64{}
	if ctx.Err() == nil {
		e.event("scan", map[bool]string{true: todo[0]}[len(todo) == 1], fmt.Sprintf("Security scan finished, %d checked", done))
	}
	e.scan.cancel()
	e.devRev++
	e.mu.Unlock()
	e.Save()
}

func (e *Engine) scanOne(ns *NetState, mac, mode string, prog func(a, b int)) {
	e.scanOneCtx(e.ctx, ns, mac, mode, prog)
}

func (e *Engine) scanOneCtx(ctx context.Context, ns *NetState, mac, mode string, prog func(a, b int)) {
	e.mu.Lock()
	d := ns.Devices[mac]
	ip := e.net.IP
	ok := d != nil && len(d.IPs) > 0
	if ok {
		ip = mustAddr(d.IPs[0])
		// Nur eigene, private Adressen prüfen
		ok = ip.IsValid() && ip.IsPrivate() && e.net.prefix().Contains(ip) && e.ns == ns
	}
	e.mu.Unlock()
	if !ok {
		if d != nil {
			e.mu.Lock()
			d.light = false
			e.mu.Unlock()
		}
		return
	}
	r := e.plat.Scan(ctx, ip, mode, prog)
	e.mu.Lock()
	defer e.mu.Unlock()
	d.light = false
	if ctx.Err() != nil || e.ns != ns || e.owner[ip.String()] != mac {
		return // abgebrochen oder Adresse inzwischen vergeben
	}
	now := time.Now().Unix()
	for _, c := range r.Clues {
		d.learn(c)
	}
	e.portsChanged(d, r, mode)
	if mode == "light" {
		d.LightAt = now
	} else {
		d.ScanAt, d.ScanMode, d.LightAt = now, mode, now
		slices.SortStableFunc(r.Finds, func(a, b Finding) int {
			if a.Sev != b.Sev {
				return b.Sev - a.Sev
			}
			return a.Port - b.Port
		})
		// Gleiche Schwäche auf mehreren Anschlüssen nur einmal zeigen
		seen := map[string]bool{}
		r.Finds = slices.DeleteFunc(r.Finds, func(f Finding) bool {
			x := f.ID == "httplogin" && seen[f.ID]
			seen[f.ID] = true
			return x
		})
		for _, f := range r.Finds {
			if f.Sev >= 2 && !slices.Contains(d.Accepted, f.key()) && !slices.ContainsFunc(d.Finds, func(o Finding) bool { return o.key() == f.key() }) {
				e.alert(Alert{Sev: f.Sev, Kind: "find", MAC: mac, Title: d.name() + ": " + f.Title, Text: f.Text, Advice: f.Advice, Dedup: "find|" + mac + f.key()})
			}
		}
		d.Finds = r.Finds
	}
	e.devRev++
}

// portsChanged übernimmt die Anschlüsse. Nur was geprüft wurde, darf verschwinden.
func (e *Engine) portsChanged(d *Device, r ScanResult, mode string) {
	tried := map[int]bool{161: mode != "light"}
	for _, p := range portsFor(mode) {
		tried[p] = true
	}
	knownBefore := d.ScanAt > 0 && (mode == "light" || mode == d.ScanMode || d.ScanMode == "full")
	keep := []Port{}
	for _, p := range d.Ports {
		if !tried[p.Port] {
			keep = append(keep, p)
		}
	}
	for _, p := range r.Ports {
		i := slices.IndexFunc(d.Ports, func(o Port) bool { return o.Port == p.Port && o.Proto == p.Proto })
		if i >= 0 && mode == "light" && p.Info == "" {
			p.Info, p.Name = d.Ports[i].Info, d.Ports[i].Name // Einzelheiten der gründlichen Prüfung behalten
		}
		if i < 0 && knownBefore && e.st.Settings.PortWarn && p.Port < 49152 {
			e.event("port", d.MAC, fmt.Sprintf("New open port %d (%s)", p.Port, p.Name))
			e.alert(Alert{Sev: 1, Kind: "port", MAC: d.MAC, Title: fmt.Sprintf("%s now offers: %s", d.name(), p.Name), Text: fmt.Sprintf("Port %d was closed during the last scan and is open now.", p.Port),
				Advice: "Normal after an update or when a function was switched on. If you cannot explain it, scan the device.", Dedup: fmt.Sprintf("port|%s|%d", d.MAC, p.Port)})
		}
		keep = append(keep, p)
	}
	slices.SortFunc(keep, func(a, b Port) int { return a.Port - b.Port })
	d.Ports = keep
}
