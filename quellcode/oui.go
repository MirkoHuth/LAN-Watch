package main

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"io"
	"sort"
	"strings"
	"sync"
)

//go:embed oui.txt.gz
var ouiGz []byte

var ouiLines = sync.OnceValue(func() []string {
	r, err := gzip.NewReader(bytes.NewReader(ouiGz))
	if err != nil {
		return nil
	}
	b, _ := io.ReadAll(r)
	return strings.Split(string(b), "\n")
})

// maker sucht den Hersteller zur Hardware-Adresse, längste Kennung zuerst.
func maker(mac string) string {
	h := strings.ToUpper(strings.ReplaceAll(mac, ":", ""))
	if len(h) != 12 || private(mac) {
		return ""
	}
	l := ouiLines()
	for _, n := range []int{9, 7, 6} {
		p := h[:n] + " "
		i := sort.SearchStrings(l, p)
		if i < len(l) && strings.HasPrefix(l[i], p) {
			if m := l[i][n+1:]; !strings.HasPrefix(m, "IEEE Registration") && m != "Private" {
				return m
			}
		}
	}
	return ""
}

// private: vom Gerät selbst gewählte Hardware-Adresse, wie sie Smartphones nutzen.
func private(mac string) bool {
	return len(mac) > 1 && strings.ContainsRune("26ae", rune(mac[1]))
}
