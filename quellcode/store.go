package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

type Settings struct {
	Theme     string `json:"theme"`  // auto, hell, dunkel
	Notify    string `json:"notify"` // aus, wichtig, alles
	Tray      bool   `json:"tray"`
	Adapter   string `json:"adapter"`  // "" = automatisch
	SweepMin  int    `json:"sweepMin"` // Abstand der vollständigen Suche
	Ask       bool   `json:"ask"`      // Geräte nach Namen und Diensten fragen
	NewWarn   bool   `json:"newWarn"`
	PortWarn  bool   `json:"portWarn"`
	InetCheck bool   `json:"inetCheck"`
	KeepDays  int    `json:"keepDays"`
}

type Alert struct {
	ID     int64  `json:"id"`
	Time   int64  `json:"time"`
	Last   int64  `json:"last"`
	Count  int    `json:"count"`
	Sev    int    `json:"sev"` // 0 Info, 1 Hinweis, 2 Warnung, 3 Kritisch
	Kind   string `json:"kind"`
	Title  string `json:"title"`
	Text   string `json:"text"`
	Advice string `json:"advice"`
	MAC    string `json:"mac"`
	Read   bool   `json:"read"`
	Dedup  string `json:"dedup"`
}

type Device struct {
	MAC      string            `json:"mac"`
	IPs      []string          `json:"ips"`
	IP6      []string          `json:"ip6"`
	Names    map[string]string `json:"names"` // Quelle → Name
	Maker    string            `json:"maker"`
	Model    string            `json:"model"`
	Services []string          `json:"services"`
	URL      string            `json:"url"` // vom Gerät genannte Webseite
	UserName string            `json:"userName"`
	UserKind string            `json:"userKind"`
	Note     string            `json:"note"`
	Known    bool              `json:"known"`
	Watch    bool              `json:"watch"`
	First    int64             `json:"first"`
	Last     int64             `json:"last"`
	Spans    [][2]int64        `json:"spans"` // Zeiten im Netz
	Ports    []Port            `json:"ports"`
	Finds    []Finding         `json:"finds"`
	Accepted []string          `json:"accepted"` // hingenommene Befunde
	ScanAt   int64             `json:"scanAt"`
	ScanMode string            `json:"scanMode"`
	LightAt  int64             `json:"lightAt"`

	online bool
	joined int64
	miss   int
	rtt    int // µs, 0 = unbekannt
	spark  []int
	light  bool // Kurzprüfung läuft
}

// NetState: alles, was zu einem Netz gehört. Ein Laptop kennt mehrere.
type NetState struct {
	ID      string             `json:"id"`
	Subnet  string             `json:"subnet"`
	GW      string             `json:"gw"`
	GwMACs  []string           `json:"gwMacs"`
	Born    int64              `json:"born"`
	Swept   int64              `json:"swept"`
	Devices map[string]*Device `json:"devices"`
	Watched [][2]int64         `json:"watched"` // Zeiten, in denen LAN Watch lief
	Router  RouterInfo         `json:"router"`
	Outages [][2]int64         `json:"outages"`
	FwdSeen []string           `json:"fwdSeen"`
}

type Event struct {
	T    int64  `json:"t"`
	Kind string `json:"kind"` // new, join, leave, net, inet, scan, port, name
	MAC  string `json:"mac"`
	Text string `json:"text"`
	Net  string `json:"net"`
}

type State struct {
	Version  int                  `json:"version"`
	Settings Settings             `json:"settings"`
	Nets     map[string]*NetState `json:"nets"`
	Alerts   []*Alert             `json:"alerts"`
	Events   []Event              `json:"events"`
	NextID   int64                `json:"nextId"`
}

type Store struct {
	dir string
	mu  sync.Mutex
}

func (s *Store) path() string { return filepath.Join(s.dir, "state.json") }

func (s *Store) Load() *State {
	st := &State{}
	b, err := os.ReadFile(s.path())
	if err == nil && json.Unmarshal(b, st) != nil {
		// Beschädigte Datei nicht überschreiben, sondern zur Seite legen
		_ = os.Rename(s.path(), s.path()+".defekt-"+time.Now().Format("20060102-150405"))
		st = &State{}
	}
	if st.Version == 0 {
		st.Version = 1
		st.Settings = Settings{Theme: "auto", Notify: "wichtig", Tray: true, SweepMin: 5, Ask: true, NewWarn: true, PortWarn: true, InetCheck: true, KeepDays: 30}
	}
	if st.Nets == nil {
		st.Nets = map[string]*NetState{}
	}
	for _, n := range st.Nets {
		if n.Devices == nil {
			n.Devices = map[string]*Device{}
		}
		for k, d := range n.Devices {
			if d == nil {
				delete(n.Devices, k)
			} else if d.Names == nil {
				d.Names = map[string]string{}
			}
		}
	}
	st.Alerts = slices.DeleteFunc(st.Alerts, func(a *Alert) bool { return a == nil })
	return st
}

func (s *Store) Save(b []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = os.MkdirAll(s.dir, 0o755)
	tmp := s.path() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path())
}
