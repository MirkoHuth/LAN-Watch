package main

import (
	"context"
	"net/netip"
)

// Net beschreibt eine Netzwerkverbindung dieses PCs.
type Net struct {
	Adapter string     `json:"adapter"`
	Desc    string     `json:"desc"`
	Index   uint32     `json:"-"`
	IP      netip.Addr `json:"ip"`
	Bits    int        `json:"bits"`
	MAC     string     `json:"mac"`
	GW      netip.Addr `json:"gw"`
	DNS     []string   `json:"dns"`
	Wifi    bool       `json:"wifi"`
	Speed   uint64     `json:"speed"` // Bit je Sekunde
	Virtual bool       `json:"virtual"`
	Domain  string     `json:"domain"`
}

func (n Net) prefix() netip.Prefix { return netip.PrefixFrom(n.IP, n.Bits).Masked() }

type Neigh struct {
	IP  netip.Addr
	MAC string
}

// Clue: was ein Gerät über sich selbst verraten hat.
type Clue struct {
	IP       string
	Src      string // mdns, ssdp, netbios, dns, wsd, http, snmp
	Name     string
	Model    string
	Maker    string
	Services []string
	URL      string
}

type Port struct {
	Port  int    `json:"port"`
	Proto string `json:"proto"`
	Name  string `json:"name"`
	Info  string `json:"info,omitempty"`
	Web   string `json:"web,omitempty"`
	Title string `json:"title,omitempty"`
	Login bool   `json:"login,omitempty"`
}

type Finding struct {
	ID     string `json:"id"`
	Port   int    `json:"port"`
	Sev    int    `json:"sev"` // 1 Hinweis, 2 Warnung, 3 Kritisch
	Title  string `json:"title"`
	Text   string `json:"text"`
	Advice string `json:"advice"`
	Proof  string `json:"proof,omitempty"`
}

type ScanResult struct {
	Ports []Port
	Finds []Finding
	Clues []Clue
	Tried int
}

type Forward struct {
	Proto  string `json:"proto"`
	Ext    int    `json:"ext"`
	Int    int    `json:"int"`
	Client string `json:"client"`
	Desc   string `json:"desc"`
	On     bool   `json:"on"`
}

// RouterInfo: was der Router per UPnP preisgibt.
type RouterInfo struct {
	OK    bool      `json:"ok"`
	Ext   string    `json:"ext"`
	Maps  []Forward `json:"maps"`
	Down  uint64    `json:"down"`
	Up    uint64    `json:"up"`
	Since int64     `json:"since"`
	At    int64     `json:"at"`
}

type Platform interface {
	Info() map[string]any
	Start() []string
	Stop()
	Nets() []Net
	Neigh() []Neigh
	Resolve(n Net, ip netip.Addr) string // Hardware-Adresse oder ""
	Ping(ip netip.Addr, ms int) (int, bool)
	Clues(ctx context.Context, n Net, ips []netip.Addr) []Clue
	Scan(ctx context.Context, ip netip.Addr, mode string, prog func(done, total int)) ScanResult
	Router(ctx context.Context, n Net) RouterInfo
	Wake(n Net, mac string) error
	Open(what, target string) error
	OpenPath(p string) error
	Autostart() bool
	SetAutostart(on bool) error
}
