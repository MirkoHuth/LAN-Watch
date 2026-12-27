package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/netip"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	checkEvery = 25 * time.Second // Abstand der Anwesenheitsprüfung
	maxMiss    = 6                // so viele Fehlversuche bis „nicht mehr da“
	learnFor   = 15 * 60          // Sekunden, in denen neue Geräte als bekannt gelten
)

type progress struct {
	On    bool   `json:"on"`
	Done  int    `json:"done"`
	Total int    `json:"total"`
	Step  string `json:"step"`
}

type scanRun struct {
	On     bool               `json:"on"`
	Mode   string             `json:"mode"`
	Start  int64              `json:"start"`
	Todo   []string           `json:"-"`
	Part   map[string]float64 `json:"part"` // laufende Geräte → Anteil
	Done   int                `json:"done"`
	Total  int                `json:"total"`
	cancel context.CancelFunc
}

type Engine struct {
	plat  Platform
	store *Store

	mu       sync.Mutex
	st       *State
	net      Net
	netOK    bool
	netSince int64
	ns       *NetState
	nets     []Net
	sweep    progress
	scan     scanRun
	series   [][2]int // Antwortzeit Router und Internet in µs, -1 = keine Antwort
	gwRTT    int
	inRTT    int
	gwFail   int
	inFail   int
	outSince int64 // Beginn einer laufenden Störung
	owner    map[string]string
	flips    map[string][]int64
	alertRev int
	evRev    int
	devRev   int
	warnings []string
	lastTick time.Time

	now     chan bool
	ctx     context.Context
	stop    context.CancelFunc
	once    sync.Once
	lightQ  chan struct{}
	OnTick  func([]byte)
	OnAlert func(*Alert)
}

func NewEngine(p Platform, dir string) *Engine {
	e := &Engine{plat: p, store: &Store{dir: dir}, owner: map[string]string{}, flips: map[string][]int64{}, now: make(chan bool, 1), lightQ: make(chan struct{}, 5)}
	e.ctx, e.stop = context.WithCancel(context.Background())
	e.st = e.store.Load()
	return e
}

func (e *Engine) Start() {
	e.warnings = e.plat.Start()
	e.lastTick = time.Now()
	e.loop(time.Second, func(n int) {
		e.Tick(time.Now())
		if n%60 == 59 {
			e.Save()
		}
	})
	e.loop(2*time.Second, func(int) { e.pingTick() })
	go func() { // Netz bestimmen, suchen, Anwesenheit prüfen
		e.refreshNet()
		e.Sweep(true)
		next := time.Now()
		for {
			full := false
			select {
			case <-e.ctx.Done():
				return
			case full = <-e.now:
			case <-time.After(checkEvery):
			}
			changed := e.refreshNet()
			e.mu.Lock()
			every := time.Duration(max(1, e.st.Settings.SweepMin)) * time.Minute
			e.mu.Unlock()
			if full || changed || time.Since(next) >= every {
				e.Sweep(full || changed)
				next = time.Now()
			} else {
				e.checkPresence()
			}
		}
	}()
}

func (e *Engine) loop(d time.Duration, f func(n int)) {
	go func() {
		t := time.NewTicker(d)
		defer t.Stop()
		for n := 0; ; n++ {
			select {
			case <-e.ctx.Done():
				return
			case <-t.C:
				f(n)
			}
		}
	}()
}

func (e *Engine) Stop() {
	e.once.Do(func() { e.stop(); e.plat.Stop(); e.Save() })
}

func (e *Engine) Save() {
	e.mu.Lock()
	e.prune(time.Now().Unix())
	b, err := json.Marshal(e.st)
	e.mu.Unlock()
	if err == nil {
		err = e.store.Save(b)
	}
	if err != nil {
		log.Println("Save:", err)
	}
}

func (e *Engine) prune(now int64) {
	cut := now - int64(max(1, e.st.Settings.KeepDays))*86400
	old := func(s [2]int64) bool { return s[1] < cut }
	for _, n := range e.st.Nets {
		n.Watched, n.Outages = slices.DeleteFunc(n.Watched, old), slices.DeleteFunc(n.Outages, old)
		for _, d := range n.Devices {
			d.Spans = slices.DeleteFunc(d.Spans, old)
		}
	}
	e.st.Events = slices.DeleteFunc(e.st.Events, func(x Event) bool { return x.T < cut })
	if len(e.st.Events) > 5000 {
		e.st.Events = slices.Clone(e.st.Events[len(e.st.Events)-5000:])
	}
}

func (e *Engine) event(kind, mac, text string) {
	id := ""
	if e.ns != nil {
		id = e.ns.ID
	}
	e.st.Events = append(e.st.Events, Event{T: time.Now().Unix(), Kind: kind, MAC: mac, Text: text, Net: id})
	e.evRev++
}

/* ---------- Netz ---------- */

// refreshNet wählt den Netzwerkanschluss und erkennt einen Netzwechsel.
func (e *Engine) refreshNet() bool {
	l := e.plat.Nets()
	e.mu.Lock()
	e.nets = l
	want := e.st.Settings.Adapter
	cur, had := e.net, e.netOK
	e.mu.Unlock()
	var n Net
	ok := false
	for _, x := range l {
		if want != "" && x.Adapter == want || want == "" && !x.Virtual && !ok {
			n, ok = x, true
		}
	}
	if !ok {
		e.mu.Lock()
		if had {
			e.event("net", "", "The network connection was lost.")
			e.allOffline()
		}
		e.netOK, e.ns = false, nil
		e.mu.Unlock()
		return false
	}
	gw := ""
	if n.GW.IsValid() {
		if gw = e.plat.Resolve(n, n.GW); gw == "" {
			e.plat.Ping(n.GW, 1000)
			gw = e.plat.Resolve(n, n.GW)
		}
	}
	same := had && cur.Adapter == n.Adapter && cur.IP == n.IP && cur.GW == n.GW && cur.Bits == n.Bits
	e.mu.Lock()
	defer e.mu.Unlock()
	e.net, e.netOK = n, true
	if same && e.ns != nil {
		if gw != "" && len(e.ns.GwMACs) == 0 {
			e.ns.GwMACs = []string{gw}
		} else if gw != "" && !slices.Contains(e.ns.GwMACs, gw) {
			e.gatewayChanged(gw)
		}
		return false
	}
	if had && e.ns != nil {
		e.allOffline()
	}
	e.openNet(n, gw)
	return true
}

func (e *Engine) allOffline() {
	if e.ns != nil {
		for _, d := range e.ns.Devices {
			d.online, d.miss, d.rtt = false, 0, 0
		}
	}
	e.owner = map[string]string{}
	e.series = nil
	e.closeOutage(time.Now().Unix())
	e.devRev++
}

func (e *Engine) openNet(n Net, gw string) {
	now := time.Now().Unix()
	sub := n.prefix().String()
	var ns *NetState
	for _, x := range e.st.Nets {
		if gw != "" && slices.Contains(x.GwMACs, gw) || gw == "" && x.Subnet == sub && x.GW == addrStr(n.GW) {
			ns = x
		}
	}
	if ns == nil {
		// Gleiches Adressnetz, aber anderer Router: Gehört es zu den bekannten Geräten?
		for _, x := range e.st.Nets {
			if gw != "" && x.Subnet == sub && x.GW == addrStr(n.GW) && e.sameHome(x, n) {
				ns = x
				if len(x.GwMACs) > 0 {
					e.ns = x
					e.newRouter(gw)
				}
				x.GwMACs = append(x.GwMACs, gw)
			}
		}
	}
	if ns == nil {
		id := gw
		if id == "" {
			id = sub
		}
		ns = &NetState{ID: id, Born: now, Devices: map[string]*Device{}}
		if gw != "" {
			ns.GwMACs = []string{gw}
		}
		e.st.Nets[id] = ns
		if s, ok := e.plat.(*Sim); ok {
			s.seed(ns, now)
		}
	}
	ns.Subnet, ns.GW = sub, addrStr(n.GW)
	e.ns, e.netSince = ns, now
	e.owner, e.series, e.gwFail, e.inFail = map[string]string{}, nil, 0, 0
	ns.Watched = append(ns.Watched, [2]int64{now, now})
	e.devRev++
	e.evRev++
}

// sameHome: Antworten im neuen Netz mindestens zwei schon bekannte Geräte?
func (e *Engine) sameHome(x *NetState, n Net) bool {
	hit := 0
	for _, g := range e.plat.Neigh() {
		if g.IP.Is4() && n.prefix().Contains(g.IP) && x.Devices[g.MAC] != nil && g.MAC != n.MAC && !slices.Contains(x.GwMACs, g.MAC) {
			hit++
		}
	}
	return hit >= 2
}

func mustAddr(s string) netip.Addr { a, _ := netip.ParseAddr(s); return a }

func addrStr(a netip.Addr) string {
	if a.IsValid() {
		return a.String()
	}
	return ""
}

/* ---------- Suche ---------- */

func hostsOf(n Net) []netip.Addr {
	p := n.prefix()
	if n.Bits < 22 { // sehr große Netze: nur die Umgebung der eigenen Adresse
		p = netip.PrefixFrom(n.IP, 22).Masked()
	}
	var l []netip.Addr
	bc := broadcast(n)
	for a := p.Addr(); p.Contains(a); a = a.Next() {
		if n.Bits < 31 && (a == n.prefix().Addr() || a == bc) || a == n.IP {
			continue
		}
		l = append(l, a)
	}
	return l
}

type hit struct {
	ip  netip.Addr
	mac string
}

// Sweep fragt jede Adresse im Netz ab.
func (e *Engine) Sweep(manual bool) {
	e.mu.Lock()
	n, ns, ok := e.net, e.ns, e.netOK
	if !ok || ns == nil || e.sweep.On {
		e.mu.Unlock()
		return
	}
	hosts := hostsOf(n)
	e.sweep = progress{On: true, Total: len(hosts), Step: "Looking for devices"}
	ask := e.st.Settings.Ask
	e.mu.Unlock()
	defer func() { e.mu.Lock(); e.sweep.On = false; e.devRev++; e.mu.Unlock() }()

	e.apply(ns, n, []hit{{n.IP, n.MAC}}, nil)
	if h, _ := e.plat.Info()["host"].(string); h != "" {
		e.mu.Lock()
		if d := ns.Devices[n.MAC]; d != nil {
			d.Names["mdns"] = h
		}
		e.mu.Unlock()
	}
	var mu sync.Mutex
	var batch []hit
	e.each(hosts, 110, func(ip netip.Addr) {
		mac := e.plat.Resolve(n, ip)
		if mac == "" {
			if _, ok := e.plat.Ping(ip, 600); ok {
				mac = e.plat.Resolve(n, ip)
			}
		}
		if mac != "" {
			e.apply(ns, n, []hit{{ip, mac}}, nil) // gleich anzeigen
			mu.Lock()
			batch = append(batch, hit{ip, mac})
			mu.Unlock()
		}
		e.mu.Lock()
		e.sweep.Done++
		e.mu.Unlock()
	})
	if e.ctx.Err() != nil {
		return
	}
	e.dropOld(ns, batch)
	e.neighbors(ns, n)
	e.checkPresence()
	if ask {
		e.step("Asking for names")
		var ips []netip.Addr
		for _, h := range batch {
			ips = append(ips, h.ip)
		}
		cl := e.plat.Clues(e.ctx, n, ips)
		e.applyClues(ns, cl)
		e.step("Looking for web pages")
		e.lightScans(ns, manual)
	}
	e.step("Asking the router")
	r := e.plat.Router(e.ctx, n)
	e.mu.Lock()
	ns.Swept = time.Now().Unix()
	e.routerInfo(ns, r)
	e.mu.Unlock()
	e.Save()
}

// dropOld entfernt Adressen, unter denen ein Gerät nicht mehr antwortet.
func (e *Engine) dropOld(ns *NetState, l []hit) {
	e.mu.Lock()
	defer e.mu.Unlock()
	now := map[string]map[string]bool{}
	for _, h := range l {
		if now[h.mac] == nil {
			now[h.mac] = map[string]bool{}
		}
		now[h.mac][h.ip.String()] = true
	}
	for m, ips := range now {
		if d := ns.Devices[m]; d != nil {
			d.IPs = slices.DeleteFunc(d.IPs, func(s string) bool { return !ips[s] })
		}
	}
}

func (e *Engine) step(s string) {
	e.mu.Lock()
	e.sweep.Step = s
	e.sweep.Done = e.sweep.Total
	e.mu.Unlock()
}

func (e *Engine) each(l []netip.Addr, workers int, f func(netip.Addr)) {
	ch := make(chan netip.Addr)
	var wg sync.WaitGroup
	for i := 0; i < min(workers, len(l)); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ip := range ch {
				f(ip)
			}
		}()
	}
	for _, ip := range l {
		if e.ctx.Err() != nil {
			break
		}
		ch <- ip
	}
	close(ch)
	wg.Wait()
}

// neighbors ergänzt IPv6-Adressen aus der Nachbartabelle von Windows.
func (e *Engine) neighbors(ns *NetState, n Net) {
	l := e.plat.Neigh()
	e.mu.Lock()
	defer e.mu.Unlock()
	v6 := map[string][]string{}
	for _, g := range l {
		if g.IP.Is6() && !g.IP.IsMulticast() && ns.Devices[g.MAC] != nil && len(v6[g.MAC]) < 6 {
			v6[g.MAC] = append(v6[g.MAC], g.IP.WithZone("").String())
		}
	}
	for m, x := range v6 {
		sort.Strings(x)
		ns.Devices[m].IP6 = slices.Compact(x)
	}
}

// apply verbucht Geräte, die gerade geantwortet haben.
func (e *Engine) apply(ns *NetState, n Net, l []hit, rtt map[string]int) {
	now := time.Now().Unix()
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.ns != ns {
		return
	}
	for _, h := range l {
		ip := h.ip.String()
		d := ns.Devices[h.mac]
		fresh := d == nil
		if fresh {
			d = &Device{MAC: h.mac, Names: map[string]string{}, First: now, Maker: maker(h.mac)}
			ns.Devices[h.mac] = d
			d.Known = ns.Swept == 0 || now-ns.Born < learnFor || h.mac == n.MAC || slices.Contains(ns.GwMACs, h.mac)
			e.devRev++
		}
		if d.Maker == "" {
			d.Maker = maker(h.mac)
		}
		if o := e.owner[ip]; o != "" && o != h.mac {
			e.conflict(ns, ip, o, h.mac, now)
			if x := ns.Devices[o]; x != nil {
				x.IPs = slices.DeleteFunc(x.IPs, func(s string) bool { return s == ip })
			}
		}
		e.owner[ip] = h.mac
		if i := slices.Index(d.IPs, ip); i < 0 || !d.online && i > 0 {
			rest := slices.DeleteFunc(slices.Clone(d.IPs), func(s string) bool { return s == ip })
			if d.online && ip != ns.GW {
				d.IPs = append(rest, ip) // zusätzliche Adresse, veraltete entfernt die nächste Suche
			} else {
				d.IPs = append([]string{ip}, rest...)
			}
			d.IPs = d.IPs[:min(len(d.IPs), 8)]
			e.devRev++
		}
		if t := rtt[ip]; t > 0 {
			e.setRTT(d, t)
		}
		d.miss = 0
		e.seen(ns, d, now, fresh)
	}
}

func (e *Engine) setRTT(d *Device, t int) {
	d.rtt = t
	d.spark = append(d.spark, t)
	if len(d.spark) > 60 {
		d.spark = d.spark[1:]
	}
}

// seen führt die Anwesenheitszeiten und meldet Kommen.
func (e *Engine) seen(ns *NetState, d *Device, now int64, fresh bool) {
	if !d.online {
		// Kurz weg oder nur LAN Watch neu gestartet: Zeitraum fortsetzen
		if k := len(d.Spans); k > 0 && now-d.Spans[k-1][1] < 600 {
			d.Spans[k-1][1] = now
		} else {
			d.Spans = append(d.Spans, [2]int64{now, now})
		}
		away := now - d.Last
		d.online, d.joined = true, now
		e.devRev++
		settled := now-e.netSince > 180
		switch {
		case fresh && !d.Known:
			e.event("new", d.MAC, "New device")
			// Der Hinweis folgt, sobald Namen gesammelt sind (siehe Tick)
		case d.MAC == e.net.MAC: // dieser PC
		case fresh:
			if ns.Swept > 0 {
				e.event("join", d.MAC, "")
			}
		case settled && away > 120:
			e.event("join", d.MAC, "")
			if d.Watch {
				e.alert(Alert{Sev: 1, Kind: "back", MAC: d.MAC, Title: d.name() + " is back", Text: "It was not reachable for " + span(away) + ".", Dedup: "back|" + d.MAC + fmt.Sprint(now/600)})
			}
		}
	}
	d.Last = now
	d.Spans[len(d.Spans)-1][1] = now
}

func span(s int64) string {
	switch {
	case s < 90:
		return fmt.Sprintf("%d seconds", s)
	case s < 5400:
		return fmt.Sprintf("%d minutes", (s+30)/60)
	case s < 129600:
		return fmt.Sprintf("%d hours", (s+1800)/3600)
	}
	return fmt.Sprintf("%d days", (s+43200)/86400)
}

// checkPresence prüft alle bekannten Geräte einzeln: erst Ping, dann ARP,
// denn viele Smartphones und Windows-PCs beantworten keinen Ping.
func (e *Engine) checkPresence() {
	e.mu.Lock()
	n, ns, ok := e.net, e.ns, e.netOK
	if !ok || ns == nil {
		e.mu.Unlock()
		return
	}
	type job struct{ mac, ip string }
	jobs := map[netip.Addr]job{}
	var l []netip.Addr
	now := time.Now().Unix()
	for _, d := range ns.Devices {
		if d.MAC == n.MAC || len(d.IPs) == 0 || !d.online && now-d.Last > 3*86400 {
			continue
		}
		if ip, err := netip.ParseAddr(d.IPs[0]); err == nil && n.prefix().Contains(ip) {
			if _, twice := jobs[ip]; !twice || d.online {
				if !twice {
					l = append(l, ip)
				}
				jobs[ip] = job{d.MAC, d.IPs[0]}
			}
		}
	}
	e.mu.Unlock()
	e.apply(ns, n, []hit{{n.IP, n.MAC}}, nil)
	alive := map[string]bool{n.MAC: true}
	var mu sync.Mutex
	e.each(l, 40, func(ip netip.Addr) {
		us, pong := e.plat.Ping(ip, 900)
		mac := e.plat.Resolve(n, ip)
		if mac == "" && pong {
			mac = jobs[ip].mac
		}
		if mac == "" {
			return
		}
		r := map[string]int{}
		if pong {
			r[ip.String()] = max(us, 1)
		}
		e.apply(ns, n, []hit{{ip, mac}}, r)
		mu.Lock()
		alive[mac] = true
		mu.Unlock()
	})
	if e.ctx.Err() != nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.ns != ns {
		return
	}
	for _, d := range ns.Devices {
		if d.online && !alive[d.MAC] {
			if d.miss++; d.miss >= maxMiss {
				d.online, d.rtt = false, 0
				e.devRev++
				e.event("leave", d.MAC, "")
				if d.Watch {
					e.alert(Alert{Sev: 2, Kind: "gone", MAC: d.MAC, Title: d.name() + " is not reachable", Text: "No answer since " + time.Unix(d.Last, 0).Format("15:04") + ".", Dedup: "gone|" + d.MAC + fmt.Sprint(d.Last/600),
						Advice: "You asked to be told when this device disappears. Check its power supply and network connection."})
				}
			}
		}
	}
}

func (e *Engine) applyClues(ns *NetState, l []Clue) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, c := range l {
		if d := ns.Devices[e.owner[c.IP]]; d != nil && e.ns == ns {
			d.learn(c)
		}
	}
	e.devRev++
}

// Reihenfolge, in der Namen bevorzugt werden
var nameOrder = []string{"mdns", "ssdp", "wsd", "netbios", "snmp", "dns", "host", "http"}

func (d *Device) learn(c Clue) {
	if c.Name != "" && !noName(c.Name) {
		// Mehrere mDNS-Dienste nennen oft verschiedene Namen, der kürzere ist meist der lesbare
		if o := d.Names[c.Src]; o == "" || c.Src != "mdns" && c.Src != "http" || c.Src == "mdns" && len(c.Name) < len(o) {
			d.Names[c.Src] = c.Name
		}
	}
	if c.Model != "" && (d.Model == "" || c.Src == "ssdp" || c.Src == "mdns" && len(c.Model) > len(d.Model)) {
		d.Model = c.Model
	}
	if c.Maker != "" && d.Maker == "" {
		d.Maker = c.Maker
	}
	if c.URL != "" {
		d.URL = c.URL
	}
	for _, s := range c.Services {
		if !slices.Contains(d.Services, s) && len(d.Services) < 40 {
			d.Services = append(d.Services, s)
		}
	}
}

func (d *Device) name() string {
	if d.UserName != "" {
		return d.UserName
	}
	for _, s := range nameOrder {
		if n := d.Names[s]; n != "" {
			return n
		}
	}
	if d.Maker != "" {
		return d.Maker + " device"
	}
	if len(d.IPs) > 0 {
		return "Device " + d.IPs[0]
	}
	return d.MAC
}

func (e *Engine) kind(d *Device) string {
	if d.UserKind != "" {
		return d.UserKind
	}
	if d.MAC == e.net.MAC {
		return "pc"
	}
	return classify(d, e.isGW(d))
}

func (e *Engine) isGW(d *Device) bool {
	return e.ns != nil && e.ns.GW != "" && slices.Contains(d.IPs, e.ns.GW)
}

// lightScans sieht bei neuen Geräten sofort und sonst einmal am Tag nach, ob es
// eine Webseite gibt.
func (e *Engine) lightScans(ns *NetState, manual bool) {
	now := time.Now().Unix()
	age := int64(86400)
	if manual {
		age = 600
	}
	var macs []string
	e.mu.Lock()
	for _, d := range ns.Devices {
		if d.online && d.MAC != e.net.MAC && len(d.IPs) > 0 && !d.light && now-max(d.LightAt, d.ScanAt) > age {
			d.light = true
			macs = append(macs, d.MAC)
		}
	}
	e.mu.Unlock()
	var wg sync.WaitGroup
	for _, m := range macs {
		wg.Add(1)
		e.lightQ <- struct{}{}
		go func() {
			defer func() { <-e.lightQ; wg.Done() }()
			e.scanOne(ns, m, "light", func(int, int) {})
		}()
	}
	wg.Wait()
}

/* ---------- Takt ---------- */

func (e *Engine) pingTick() {
	e.mu.Lock()
	n, ok, inet := e.net, e.netOK, e.st.Settings.InetCheck
	e.mu.Unlock()
	if !ok {
		return
	}
	g, i := -1, -1
	var wg sync.WaitGroup
	if n.GW.IsValid() {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if t, ok := e.plat.Ping(n.GW, 1500); ok {
				g = t
			}
		}()
	}
	if inet {
		for _, a := range []string{"1.1.1.1", "9.9.9.9"} {
			if t, ok := e.plat.Ping(netip.MustParseAddr(a), 1500); ok {
				i = t
				break
			}
		}
	}
	wg.Wait()
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.net.IP != n.IP || !e.netOK {
		return
	}
	e.gwRTT, e.inRTT = g, i
	e.series = append(e.series, [2]int{g, i})
	if len(e.series) > 300 {
		e.series = e.series[1:]
	}
	e.gwFail = count(e.gwFail, g < 0 && n.GW.IsValid())
	e.inFail = count(e.inFail, i < 0 && inet)
	e.inetState(time.Now().Unix())
}

func count(n int, bad bool) int {
	if bad {
		return n + 1
	}
	return 0
}

type outDev struct {
	MAC    string   `json:"mac"`
	Name   string   `json:"name"`
	Kind   string   `json:"kind"`
	IP     string   `json:"ip"`
	IPs    []string `json:"ips"`
	IP6    []string `json:"ip6"`
	Maker  string   `json:"maker"`
	Model  string   `json:"model"`
	RTT    int      `json:"rtt"`
	Spark  []int    `json:"spark"`
	On     bool     `json:"on"`
	Known  bool     `json:"known"`
	Watch  bool     `json:"watch"`
	Own    bool     `json:"own"`
	GW     bool     `json:"gw"`
	Priv   bool     `json:"priv"`
	Named  bool     `json:"named"`
	Note   string   `json:"note"`
	First  int64    `json:"first"`
	Last   int64    `json:"last"`
	Web    []web    `json:"web"`
	Ports  int      `json:"ports"`
	Sev    int      `json:"sev"`
	Finds  int      `json:"finds"`
	ScanAt int64    `json:"scanAt"`
	Smb    bool     `json:"smb"`
	Rdp    bool     `json:"rdp"`
	Ssh    bool     `json:"ssh"`
}
type web struct {
	URL   string `json:"url"`
	Title string `json:"title"`
	Info  string `json:"info"`
	Login bool   `json:"login"`
}

func (d *Device) webs() []web {
	out := []web{}
	secure := false
	for _, p := range d.Ports {
		secure = secure || p.Port == 443 && p.Web != ""
	}
	for _, p := range d.Ports {
		if p.Web != "" {
			out = append(out, web{p.Web, p.Title, p.Info, p.Login})
		}
	}
	rank := func(w web) int {
		switch {
		case !strings.Contains(strings.TrimPrefix(strings.TrimPrefix(w.URL, "http://"), "https://"), ":"):
			if strings.HasPrefix(w.URL, "https") {
				return 1
			}
			return 0
		}
		return 2
	}
	sort.SliceStable(out, func(i, j int) bool { return rank(out[i]) < rank(out[j]) })
	if d.URL != "" && !slices.ContainsFunc(out, func(w web) bool { return strings.TrimSuffix(w.URL, "/") == strings.TrimSuffix(d.URL, "/") }) && len(out) == 0 {
		out = append(out, web{URL: d.URL, Title: "Page named by the device"})
	}
	return out
}

// open liefert die Befunde, die nicht hingenommen wurden.
func (d *Device) open() (l []Finding, sev int) {
	for _, f := range d.Finds {
		if !slices.Contains(d.Accepted, f.key()) {
			l = append(l, f)
			sev = max(sev, f.Sev)
		}
	}
	return
}

func (f Finding) key() string { return fmt.Sprintf("%s:%d", f.ID, f.Port) }

func nn[T any](l []T) []T {
	if l == nil {
		return []T{}
	}
	return l
}

func (e *Engine) out(d *Device) outDev {
	has := func(p int) bool { return slices.ContainsFunc(d.Ports, func(x Port) bool { return x.Port == p }) }
	l, sev := d.open()
	o := outDev{MAC: d.MAC, Name: d.name(), Kind: e.kind(d), IPs: nn(d.IPs), IP6: nn(d.IP6), Maker: d.Maker, Model: d.Model, RTT: d.rtt, Spark: nn(d.spark), On: d.online, Known: d.Known, Watch: d.Watch, Own: d.MAC == e.net.MAC, GW: e.isGW(d),
		Priv: private(d.MAC), Named: d.UserName != "", Note: d.Note, First: d.First, Last: d.Last, Web: d.webs(), Ports: len(d.Ports), Sev: sev, Finds: len(l), ScanAt: d.ScanAt, Smb: has(445), Rdp: has(3389), Ssh: slices.ContainsFunc(d.Ports, func(x Port) bool { return x.Name == "SSH" })}
	if len(d.IPs) > 0 {
		o.IP = d.IPs[0]
	}
	return o
}

func (e *Engine) devs() []outDev {
	l := []outDev{}
	if e.ns != nil {
		for _, d := range e.ns.Devices {
			l = append(l, e.out(d))
		}
	}
	sort.Slice(l, func(i, j int) bool {
		a, b := strings.ToLower(l[i].Name), strings.ToLower(l[j].Name)
		return a < b || a == b && l[i].MAC < l[j].MAC
	})
	return l
}

func (e *Engine) Tick(now time.Time) {
	e.mu.Lock()
	t := now.Unix()
	gap := now.Round(0).Sub(e.lastTick.Round(0))
	e.lastTick = now
	if gap > 90*time.Second && e.ns != nil { // PC war im Energiesparmodus
		for _, d := range e.ns.Devices {
			d.miss = 0
		}
		e.netSince = t
		e.outSince, e.inFail, e.gwFail = 0, 0, 0
		e.ns.Watched = append(e.ns.Watched, [2]int64{t, t})
		select {
		case e.now <- false:
		default:
		}
	}
	if e.ns != nil {
		if k := len(e.ns.Watched); k > 0 {
			e.ns.Watched[k-1][1] = t
		}
		e.reportNew(t)
	}
	unread, worst := 0, 0
	for _, a := range e.st.Alerts {
		if !a.Read && a.Sev > 0 {
			unread++
			worst = max(worst, a.Sev)
		}
	}
	m := map[string]any{"t": t, "netOK": e.netOK, "net": e.net, "devs": e.devs(), "sweep": e.sweep, "scan": e.scan, "gwMs": e.gwRTT, "inMs": e.inRTT, "gwOK": e.gwFail < 5, "inOK": e.outSince == 0 && e.inFail < 5, "outSince": e.outSince,
		"inetCheck": e.st.Settings.InetCheck, "unread": unread, "worst": worst, "alertRev": e.alertRev, "evRev": e.evRev, "devRev": e.devRev, "n": len(e.series)}
	if e.ns != nil {
		m["router"], m["swept"], m["learning"] = e.ns.Router, e.ns.Swept, t-e.ns.Born < learnFor
	}
	b, _ := json.Marshal(m)
	e.mu.Unlock()
	if e.OnTick != nil {
		e.OnTick(b)
	}
}

func (e *Engine) Tip() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.netOK || e.ns == nil {
		return "LAN Watch\nNo network connection"
	}
	n := 0
	for _, d := range e.ns.Devices {
		if d.online {
			n++
		}
	}
	s := fmt.Sprintf("LAN Watch\n%d devices in the network", n)
	if e.outSince > 0 {
		s += "\nInternet not reachable"
	}
	return s
}
