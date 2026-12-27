package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

const appVersion = "1.0.0"

// Call ist die einzige Schnittstelle der Oberfläche zum Kern.
func (e *Engine) Call(method string, raw json.RawMessage) (any, error) {
	var p struct {
		ID    int64    `json:"id"`
		On    bool     `json:"on"`
		Hours int      `json:"hours"`
		Kind  string   `json:"kind"`
		Path  string   `json:"path"`
		MAC   string   `json:"mac"`
		MACs  []string `json:"macs"`
		Mode  string   `json:"mode"`
		Text  string   `json:"text"`
		Key   string   `json:"key"`
		URL   string   `json:"url"`
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
	}
	dev := func(f func(d *Device) (any, error)) (any, error) {
		e.mu.Lock()
		defer e.mu.Unlock()
		if e.ns == nil || e.ns.Devices[p.MAC] == nil {
			return nil, fmt.Errorf("This device is no longer in the list")
		}
		e.devRev++
		return f(e.ns.Devices[p.MAC])
	}
	switch method {
	case "init":
		info := e.plat.Info()
		e.mu.Lock()
		defer e.mu.Unlock()
		info["version"] = appVersion
		info["warnings"] = nn(e.warnings)
		info["settings"] = e.st.Settings
		info["series"] = append([][2]int{}, e.series...)
		info["dataDir"] = e.store.dir
		info["kinds"] = kinds
		return info, nil

	case "alerts":
		e.mu.Lock()
		defer e.mu.Unlock()
		out := make([]Alert, 0, len(e.st.Alerts))
		for _, a := range e.st.Alerts {
			out = append(out, *a)
		}
		sort.SliceStable(out, func(i, j int) bool { return out[i].Last > out[j].Last })
		return out, nil
	case "alerts.read":
		e.mu.Lock()
		defer e.mu.Unlock()
		for _, a := range e.st.Alerts {
			if p.ID == 0 || a.ID == p.ID {
				a.Read = true
			}
		}
		e.alertRev++
		return true, nil
	case "alerts.clear":
		e.mu.Lock()
		defer e.mu.Unlock()
		e.st.Alerts = nil
		e.alertRev++
		return true, nil

	case "sweep":
		e.mu.Lock()
		on, ok := e.sweep.On, e.netOK
		e.mu.Unlock()
		if on {
			return nil, fmt.Errorf("A search is already running")
		}
		if !ok {
			return nil, fmt.Errorf("No network connection")
		}
		select {
		case e.now <- true:
		default:
		}
		return true, nil

	case "device":
		return dev(func(d *Device) (any, error) {
			e.devRev--
			b, _ := json.Marshal(d) // Kopie, damit nichts gleichzeitig verändert wird
			m := map[string]any{}
			_ = json.Unmarshal(b, &m)
			l, _ := d.open()
			m["out"], m["open"], m["guess"] = e.out(d), nn(l), classify(d, e.isGW(d))
			return m, nil
		})
	case "device.name":
		return dev(func(d *Device) (any, error) { d.UserName = tidy(p.Text); return true, nil })
	case "device.note":
		return dev(func(d *Device) (any, error) { d.Note = tidy(p.Text); return true, nil })
	case "device.kind":
		return dev(func(d *Device) (any, error) {
			if p.Kind != "" && !kindOK(p.Kind) {
				return nil, fmt.Errorf("Unknown device type")
			}
			d.UserKind = p.Kind
			return true, nil
		})
	case "device.known":
		return dev(func(d *Device) (any, error) {
			d.Known = p.On
			if p.On {
				for _, a := range e.st.Alerts {
					if a.Kind == "new" && a.MAC == d.MAC {
						a.Read = true
					}
				}
				e.alertRev++
			}
			return true, nil
		})
	case "device.watch":
		return dev(func(d *Device) (any, error) { d.Watch = p.On; return true, nil })
	case "device.accept":
		return dev(func(d *Device) (any, error) {
			d.Accepted = slices.DeleteFunc(d.Accepted, func(s string) bool { return s == p.Key })
			if p.On {
				d.Accepted = append(d.Accepted, p.Key)
			}
			return true, nil
		})
	case "device.forget":
		return dev(func(d *Device) (any, error) {
			if d.online {
				return nil, fmt.Errorf("The device is in the network right now and would reappear at once")
			}
			delete(e.ns.Devices, d.MAC)
			return true, nil
		})
	case "allknown":
		e.mu.Lock()
		defer e.mu.Unlock()
		if e.ns != nil {
			for _, d := range e.ns.Devices {
				d.Known = true
			}
			for _, a := range e.st.Alerts {
				if a.Kind == "new" {
					a.Read = true
				}
			}
			e.alertRev++
		}
		return true, nil

	case "wake":
		e.mu.Lock()
		n := e.net
		ok := e.ns != nil && e.ns.Devices[p.MAC] != nil
		e.mu.Unlock()
		if !ok {
			return nil, fmt.Errorf("This device is no longer in the list")
		}
		return true, e.plat.Wake(n, p.MAC)
	case "web": // Webseite im normalen Browser öffnen
		return true, e.openWeb(p.URL)
	case "connect":
		ip, err := e.ipOf(p.MAC)
		if err != nil {
			return nil, err
		}
		if p.Kind != "smb" && p.Kind != "rdp" {
			return nil, fmt.Errorf("Unknown command")
		}
		return true, e.plat.Open(p.Kind, ip)

	case "scan":
		return true, e.startScan(p.MACs, p.Mode)
	case "scan.stop":
		e.mu.Lock()
		defer e.mu.Unlock()
		if e.scan.On {
			e.scan.cancel()
		}
		return true, nil
	case "security":
		return e.security(), nil

	case "history":
		return e.history(p.Hours), nil

	case "adapters":
		e.mu.Lock()
		defer e.mu.Unlock()
		return nn(e.nets), nil
	case "open":
		if p.Path == "" {
			p.Path = e.store.dir
			_ = os.MkdirAll(p.Path, 0o755)
		}
		return true, e.plat.OpenPath(p.Path)
	case "settings":
		e.mu.Lock()
		q := struct {
			Settings *Settings `json:"settings"`
		}{&Settings{}}
		*q.Settings = e.st.Settings
		if err := json.Unmarshal(raw, &q); err != nil || q.Settings == nil {
			e.mu.Unlock()
			return nil, fmt.Errorf("Invalid setting")
		}
		s := *q.Settings
		s.SweepMin = min(max(s.SweepMin, 1), 120)
		s.KeepDays = min(max(s.KeepDays, 1), 365)
		if e.st.Settings.InetCheck && !s.InetCheck {
			e.closeOutage(time.Now().Unix())
		}
		sw := s.Adapter != e.st.Settings.Adapter
		e.st.Settings = s
		e.mu.Unlock()
		if sw {
			select {
			case e.now <- true:
			default:
			}
		}
		e.Save()
		return s, nil
	case "autostart":
		return true, e.plat.SetAutostart(p.On)
	case "about":
		return map[string]any{"autostart": e.plat.Autostart()}, nil
	case "export":
		return e.export(p.Kind)
	case "wipe":
		e.mu.Lock()
		if e.ns != nil {
			now := time.Now().Unix()
			for _, d := range e.ns.Devices {
				d.Spans = nil
				if d.online {
					d.Spans = [][2]int64{{now, now}}
				}
			}
			e.ns.Outages, e.ns.Watched = nil, [][2]int64{{now, now}}
		}
		e.st.Events = nil
		e.evRev++
		e.mu.Unlock()
		e.Save()
		return true, nil
	}
	return nil, fmt.Errorf("Unknown command %s", method)
}

func (e *Engine) ipOf(mac string) (string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.ns != nil {
		if d := e.ns.Devices[mac]; d != nil && len(d.IPs) > 0 && mustAddr(d.IPs[0]).IsPrivate() {
			return d.IPs[0], nil
		}
	}
	return "", fmt.Errorf("The address of this device is not known")
}

// openWeb öffnet nur Adressen, die zu einem gefundenen Gerät gehören.
func (e *Engine) openWeb(s string) error {
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.User != nil {
		return fmt.Errorf("Invalid address")
	}
	e.mu.Lock()
	ok := false
	if e.ns != nil {
		for _, d := range e.ns.Devices {
			ok = ok || slices.Contains(d.IPs, u.Hostname())
		}
	}
	e.mu.Unlock()
	if !ok {
		return fmt.Errorf("This address does not belong to a device in your network")
	}
	return e.plat.Open("url", u.String())
}

type findOut struct {
	Finding
	Key      string `json:"key"`
	MAC      string `json:"mac"`
	Accepted bool   `json:"accepted"`
}

func (e *Engine) security() map[string]any {
	e.mu.Lock()
	defer e.mu.Unlock()
	finds, unseen, last, scanned := []findOut{}, 0, int64(0), 0
	var r RouterInfo
	if e.ns != nil {
		r = e.ns.Router
		for _, d := range e.ns.Devices {
			if d.MAC == e.net.MAC {
				continue
			}
			if d.ScanAt > 0 {
				scanned++
				last = max(last, d.ScanAt)
			} else if d.online {
				unseen++
			}
			for _, f := range d.Finds {
				finds = append(finds, findOut{f, f.key(), d.MAC, slices.Contains(d.Accepted, f.key())})
			}
		}
	}
	sort.Slice(finds, func(i, j int) bool {
		a, b := finds[i], finds[j]
		if a.Sev != b.Sev {
			return a.Sev > b.Sev
		}
		if a.ID != b.ID {
			return a.ID < b.ID
		}
		if a.MAC != b.MAC {
			return a.MAC < b.MAC
		}
		return a.Port < b.Port
	})
	type fwd struct {
		Forward
		MAC   string `json:"mac"`
		Risky string `json:"risky"`
	}
	maps := []fwd{}
	for _, m := range r.Maps {
		maps = append(maps, fwd{m, e.owner[m.Client], riskyFwd[m.Int]})
	}
	return map[string]any{"finds": finds, "router": r, "maps": maps, "unseen": unseen, "scanned": scanned, "last": last}
}

func (e *Engine) history(hours int) map[string]any {
	if hours <= 0 {
		hours = 24
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	now := time.Now().Unix()
	t0 := now - int64(hours)*3600
	clip := func(l [][2]int64) [][2]int64 {
		out := [][2]int64{}
		for _, s := range l {
			if s[1] > t0 {
				out = append(out, [2]int64{max(s[0], t0), s[1]})
			}
		}
		return out
	}
	type row struct {
		MAC   string     `json:"mac"`
		Name  string     `json:"name"`
		Kind  string     `json:"kind"`
		On    bool       `json:"on"`
		Spans [][2]int64 `json:"spans"`
	}
	rows, evs := []row{}, []map[string]any{}
	watched, outs := [][2]int64{}, [][2]int64{}
	if e.ns != nil {
		watched, outs = clip(e.ns.Watched), clip(e.ns.Outages)
		if e.outSince > 0 {
			outs = append(outs, [2]int64{max(t0, e.outSince), now})
		}
		for _, d := range e.ns.Devices {
			if s := clip(d.Spans); len(s) > 0 {
				rows = append(rows, row{d.MAC, d.name(), e.kind(d), d.online, s})
			}
		}
		for i := len(e.st.Events) - 1; i >= 0 && len(evs) < 600; i-- {
			x := e.st.Events[i]
			if x.T < t0 || x.Net != e.ns.ID && x.Net != "" {
				continue
			}
			name := ""
			if d := e.ns.Devices[x.MAC]; d != nil {
				name = d.name()
			}
			evs = append(evs, map[string]any{"t": x.T, "kind": x.Kind, "mac": x.MAC, "text": x.Text, "name": name})
		}
	}
	sort.Slice(rows, func(i, j int) bool { return strings.ToLower(rows[i].Name) < strings.ToLower(rows[j].Name) })
	return map[string]any{"rows": rows, "events": evs, "watched": watched, "outages": outs, "from": t0, "to": now}
}

func csvSafe(s string) string {
	// Verhindert, dass Tabellenprogramme fremde Namen als Formel ausführen
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func kindName(k string) string {
	for _, x := range kinds {
		if x.Key == k {
			return x.Name
		}
	}
	return k
}

func (e *Engine) export(kind string) (any, error) {
	dir := filepath.Join(e.store.dir, "Export")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	tf := func(t int64) string {
		if t == 0 {
			return ""
		}
		return time.Unix(t, 0).Format("2006-01-02 15:04")
	}
	stamp := time.Now().Format("2006-01-02_150405")
	if kind == "report" {
		f := filepath.Join(dir, "SecurityReport_"+stamp+".html")
		return f, os.WriteFile(f, []byte(e.report(tf)), 0o600)
	}
	var rows [][]string
	name := "Devices"
	if kind == "events" {
		name = "History"
		rows = [][]string{{"Time", "Type", "Device", "Text"}}
		for _, x := range e.history(24 * 365)["events"].([]map[string]any) {
			rows = append(rows, []string{tf(x["t"].(int64)), x["kind"].(string), csvSafe(x["name"].(string)), csvSafe(x["text"].(string))})
		}
	} else {
		rows = [][]string{{"Name", "Type", "In network", "Known", "IPv4", "IPv6", "Hardware address", "Manufacturer", "Model", "Open ports", "Web pages", "Open findings", "First seen", "Last seen", "Note"}}
		yes := map[bool]string{true: "yes", false: "no"}
		e.mu.Lock()
		for _, o := range e.devs() {
			d := e.ns.Devices[o.MAC]
			var ps, ws []string
			for _, p := range d.Ports {
				ps = append(ps, fmt.Sprintf("%d/%s %s", p.Port, p.Proto, p.Name))
			}
			for _, w := range o.Web {
				ws = append(ws, w.URL)
			}
			rows = append(rows, []string{csvSafe(o.Name), kindName(o.Kind), yes[o.On], yes[o.Known], strings.Join(o.IPs, ", "), strings.Join(o.IP6, ", "), o.MAC, csvSafe(o.Maker), csvSafe(o.Model), strings.Join(ps, "; "), strings.Join(ws, " "), fmt.Sprint(o.Finds), tf(o.First), tf(o.Last), csvSafe(o.Note)})
		}
		e.mu.Unlock()
	}
	f := filepath.Join(dir, name+"_"+stamp+".csv")
	w, err := os.OpenFile(f, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, err
	}
	defer w.Close()
	_, _ = w.WriteString("\ufeff")
	c := csv.NewWriter(w)
	c.Comma = ';'
	if err := c.WriteAll(rows); err != nil {
		return nil, err
	}
	return f, nil
}

// report: Sicherheitsbericht als druckbare Seite.
func (e *Engine) report(tf func(int64) string) string {
	s := e.security()
	h := html.EscapeString
	e.mu.Lock()
	defer e.mu.Unlock()
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html lang="en"><meta charset="utf-8"><title>LAN Watch security report</title><style>body{font:15px/1.5 "Segoe UI",sans-serif;color:#1b2a33;max-width:860px;margin:40px auto;padding:0 20px}h1,h2{font-family:Bahnschrift,"Segoe UI",sans-serif}h2{margin-top:32px}table{border-collapse:collapse;width:100%}td,th{text-align:left;padding:6px 10px 6px 0;border-bottom:1px solid #dbe1e4;vertical-align:top}.f{border-left:5px solid #1f6fb5;padding-left:14px;margin:16px 0;break-inside:avoid}.s2{border-color:#8f5b00}.s3{border-color:#b3261e}.f p{margin:4px 0}small{color:#52636d}</style>`)
	fmt.Fprintf(&b, "<h1>Security report</h1><p>%s, network %s. %d devices scanned, last scan %s.</p>", time.Now().Format("2006-01-02 15:04"), h(e.net.prefix().String()), s["scanned"], h(first(tf(s["last"].(int64)), "never")))
	b.WriteString("<h2>Findings</h2>")
	fs := s["finds"].([]findOut)
	if len(fs) == 0 {
		b.WriteString("<p>None.</p>")
	}
	for _, f := range fs {
		acc := ""
		if f.Accepted {
			acc = " (accepted)"
		}
		fmt.Fprintf(&b, `<div class="f s%d"><b>%s: %s</b>%s<p><small>%s, port %d</small></p><p>%s</p><p>%s</p></div>`, f.Sev, []string{"Info", "Notice", "Warning", "Critical"}[f.Sev], h(f.Title), acc, h(e.ns.Devices[f.MAC].name()), f.Port, h(f.Text), h(f.Advice))
	}
	r := s["router"].(RouterInfo)
	b.WriteString("<h2>Port forwardings in the router</h2>")
	if !r.OK {
		b.WriteString("<p>The router does not disclose them (UPnP switched off).</p>")
	} else if len(r.Maps) == 0 {
		b.WriteString("<p>None reported.</p>")
	} else {
		b.WriteString("<table><tr><th>Internet port<th>Device<th>Port<th>Label</tr>")
		for _, m := range r.Maps {
			fmt.Fprintf(&b, "<tr><td>%s %d<td>%s<td>%d<td>%s</tr>", h(m.Proto), m.Ext, h(m.Client), m.Int, h(m.Desc))
		}
		b.WriteString("</table>")
	}
	b.WriteString("<h2>Devices</h2><table><tr><th>Name<th>Address<th>Manufacturer<th>Open ports<th>Scanned</tr>")
	for _, o := range e.devs() {
		var ps []string
		for _, p := range e.ns.Devices[o.MAC].Ports {
			ps = append(ps, fmt.Sprintf("%d %s", p.Port, p.Name))
		}
		fmt.Fprintf(&b, "<tr><td>%s<td>%s<br><small>%s</small><td>%s<td>%s<td>%s</tr>", h(o.Name), h(o.IP), h(o.MAC), h(o.Maker), h(strings.Join(ps, ", ")), h(first(tf(o.ScanAt), "not yet")))
	}
	b.WriteString("</table></html>")
	return b.String()
}
