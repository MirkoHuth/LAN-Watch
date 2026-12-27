//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
)

func msgBox(text string, flags uint32) int32 {
	t, _ := windows.UTF16PtrFromString(text)
	c, _ := windows.UTF16PtrFromString(windowTitle)
	r, _ := windows.MessageBox(0, t, c, flags)
	return r
}

func main() {
	runtime.LockOSThread()
	demo, hiddenStart, check := false, false, ""
	for _, a := range os.Args[1:] {
		switch {
		case a == "--demo":
			demo = true
		case a == "--tray":
			hiddenStart = true
		case strings.HasPrefix(a, "--selbsttest="):
			check = strings.TrimPrefix(a, "--selbsttest=")
		}
	}
	base, err := os.UserCacheDir() // %LOCALAPPDATA%
	if err != nil {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "LANWatch")
	if demo {
		dir = filepath.Join(base, "LANWatch-Demo")
	}
	_ = os.MkdirAll(dir, 0o755)
	if fi, e := os.Stat(filepath.Join(dir, "lanwatch.log")); e == nil && fi.Size() > 1<<20 {
		_ = os.Remove(filepath.Join(dir, "lanwatch.log"))
	}
	if lf, e := os.OpenFile(filepath.Join(dir, "lanwatch.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); e == nil {
		log.SetOutput(lf)
		_ = debug.SetCrashOutput(lf, debug.CrashOptions{})
	}
	if check != "" {
		selfTest(check)
		return
	}

	mn, _ := windows.UTF16PtrFromString(`Local\LANWatch-Einzelinstanz` + map[bool]string{true: "-Demo"}[demo])
	if _, e := windows.CreateMutex(nil, false, mn); e == windows.ERROR_ALREADY_EXISTS {
		cls, _ := windows.UTF16PtrFromString("webview")
		t, _ := windows.UTF16PtrFromString(windowTitle)
		if h, _, _ := pFindWindow.Call(uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(t))); h != 0 {
			pPostMessage.Call(h, wmShowMe, 0, 0)
		}
		return
	}
	if v, e := webviewloader.GetInstalledVersion(); e != nil || v == "" {
		if msgBox("LAN Watch needs the Microsoft Edge WebView2 runtime to show its window. It is missing on this PC.\n\nOpen Microsoft's download page?", 0x4|0x30) == 6 {
			verb, _ := windows.UTF16PtrFromString("open")
			u, _ := windows.UTF16PtrFromString("https://developer.microsoft.com/microsoft-edge/webview2/")
			_ = windows.ShellExecute(0, verb, u, nil, nil, 1)
		}
		return
	}

	var plat Platform
	if demo {
		plat = NewSim()
	} else {
		plat = newWinPlatform()
	}
	eng := NewEngine(plat, dir)

	// Fenstergröße an Skalierung und Arbeitsfläche anpassen
	dpi := uintptr(96)
	if pDpiForSystem.Find() == nil {
		dpi, _, _ = pDpiForSystem.Call()
	}
	var area struct{ l, t, r, b int32 }
	pSysParams.Call(0x30, 0, uintptr(unsafe.Pointer(&area)), 0)
	ww, hh := int32(1380*int(dpi)/96), int32(880*int(dpi)/96)
	if aw := area.r - area.l; aw > 0 {
		ww, hh = min(ww, aw), min(hh, area.b-area.t)
	}
	wv := webview2.NewWithOptions(webview2.WebViewOptions{DataPath: filepath.Join(dir, "WebView"), AutoFocus: true,
		WindowOptions: webview2.WindowOptions{Title: windowTitle, Width: uint(ww), Height: uint(hh), IconId: 1, Center: true}})
	if wv == nil {
		msgBox("The window could not be opened. Details are in "+filepath.Join(dir, "lanwatch.log"), 0x10)
		return
	}
	hwnd := uintptr(wv.Window())
	pSetWindowPos.Call(hwnd, 0, uintptr(area.l+(area.r-area.l-ww)/2), uintptr(area.t+(area.b-area.t-hh)/2), uintptr(ww), uintptr(hh), 0x14)
	wv.SetSize(980*int(dpi)/96, 620*int(dpi)/96, webview2.HintMin)

	quit := func() {}
	t := &tray{tip: windowTitle}
	t.HideOnClose = func() bool { eng.mu.Lock(); defer eng.mu.Unlock(); return eng.st.Settings.Tray }
	t.OnSearch = func() { _, _ = eng.Call("sweep", nil) }
	t.OnEnd = eng.Stop
	t.OnBalloon = func() { wv.Eval("window.__goto&&__goto('alerts')") }
	quit = func() { t.remove(); wv.Terminate() }
	t.OnQuit = func() { quit() }
	t.attach(hwnd)
	if hiddenStart {
		pShowWindow.Call(hwnd, 0)
	}

	_ = wv.Bind("lwCall", func(id float64, method, params string) {
		if method == "ui.dark" {
			v := uint32(0)
			if params == "true" {
				v = 1
			}
			_ = windows.DwmSetWindowAttribute(windows.HWND(hwnd), 20, unsafe.Pointer(&v), 4)
			return
		}
		go func() {
			defer func() {
				if r := recover(); r != nil {
					log.Printf("Call %s: %v\n%s", method, r, debug.Stack())
				}
			}()
			v, err := eng.Call(method, json.RawMessage(params))
			out := map[string]any{"v": v}
			if err != nil {
				out["e"] = err.Error()
			}
			b, _ := json.Marshal(out)
			js := fmt.Sprintf("__reply(%d,%s)", int64(id), b)
			wv.Dispatch(func() { wv.Eval(js) })
		}()
	})
	eng.OnTick = func(b []byte) {
		wv.Dispatch(func() {
			if t.visible() {
				wv.Eval("window.__tick&&__tick(" + string(b) + ")")
			}
		})
		tip := eng.Tip()
		wv.Dispatch(func() { t.setTip(tip) })
	}
	eng.OnAlert = func(a *Alert) { wv.Dispatch(func() { t.balloon(a.Title, a.Text, a.Sev) }) }

	eng.Start()
	for _, x := range eng.warnings {
		log.Println(x)
	}
	wv.SetHtml(page())
	wv.Run()
	t.remove()
	eng.Stop()
}

// selfTest prüft alle Windows-Schnittstellen und schreibt einen Bericht ohne
// Namen und vollständige Adressen.
func selfTest(file string) {
	var b strings.Builder
	p := func(f string, a ...any) { fmt.Fprintf(&b, f+"\r\n", a...) }
	p("LAN Watch %s, Selbsttest %s", appVersion, time.Now().Format(time.DateTime))
	v, err := webviewloader.GetInstalledVersion()
	p("WebView2: %s %v", v, err)
	w := newWinPlatform()
	l := w.Nets()
	for _, n := range l {
		p("Anschluss %q (%s): /%d, WLAN %v, virtuell %v, Router %v, DNS %d, %d MBit/s", n.Adapter, n.Desc, n.Bits, n.Wifi, n.Virtual, n.GW.IsValid(), len(n.DNS), n.Speed/1e6)
	}
	for _, n := range l {
		if n.Virtual {
			continue
		}
		gw := ""
		for i := 0; i < 3 && n.GW.IsValid(); i++ {
			us, ok := w.Ping(n.GW, 1000)
			p("Router-Ping: %d µs, %v", us, ok)
		}
		if n.GW.IsValid() {
			gw = w.Resolve(n, n.GW)
			p("Router: Hersteller %q, Vergleich SendARP gleich: %v", maker(gw), sendARP(n, n.GW) == gw)
		}
		us, ok := w.Ping(netip.MustParseAddr("1.1.1.1"), 1500)
		p("Internet-Ping: %d µs, %v", us, ok)
		p("Nachbartabelle: %d Einträge", len(w.Neigh()))
		e := NewEngine(w, "")
		var mu sync.Mutex
		var ips []netip.Addr
		macs, slow := map[string]bool{}, time.Duration(0)
		t0 := time.Now()
		hosts := hostsOf(n)
		e.each(hosts, 110, func(ip netip.Addr) {
			t := time.Now()
			m := w.Resolve(n, ip)
			mu.Lock()
			defer mu.Unlock()
			slow = max(slow, time.Since(t))
			if m != "" {
				ips = append(ips, ip)
				macs[m] = true
			}
		})
		p("Suche: %d Adressen in %v, längste Anfrage %v, %d Antworten, %d Geräte", len(hosts), time.Since(t0).Round(time.Millisecond), slow.Round(time.Millisecond), len(ips), len(macs))
		pong := 0
		e.each(ips, 40, func(ip netip.Addr) {
			if _, ok := w.Ping(ip, 1000); ok {
				mu.Lock()
				pong++
				mu.Unlock()
			}
		})
		p("Ping: %d von %d Geräten antworten", pong, len(ips))
		src, named := map[string]int{}, map[string]bool{}
		t0 = time.Now()
		for _, c := range w.Clues(e.ctx, n, ips) {
			src[c.Src]++
			if c.Name != "" {
				named[c.IP] = true
			}
		}
		p("Hinweise in %v: %v, Geräte mit Namen %d", time.Since(t0).Round(time.Millisecond), src, len(named))
		webs := 0
		t0 = time.Now()
		e.each(ips, 5, func(ip netip.Addr) {
			for _, x := range w.Scan(e.ctx, ip, "light", func(int, int) {}).Ports {
				if x.Web != "" {
					mu.Lock()
					webs++
					mu.Unlock()
				}
			}
		})
		p("Kurzprüfung in %v: %d Webseiten", time.Since(t0).Round(time.Millisecond), webs)
		if n.GW.IsValid() {
			t0 = time.Now()
			r := w.Scan(e.ctx, n.GW, "standard", func(int, int) {})
			p("Sicherheitsprüfung des Routers in %v: %d offene Anschlüsse, %d Befunde", time.Since(t0).Round(time.Millisecond), len(r.Ports), len(r.Finds))
		}
		r := w.Router(e.ctx, n)
		p("Router per UPnP: %v, öffentliche Adresse %v, Weiterleitungen %d", r.OK, r.Ext != "", len(r.Maps))
		break
	}
	_ = os.WriteFile(file, []byte(b.String()), 0o644)
}
