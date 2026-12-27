package main

import (
	"strconv"
	"strings"
)

func itoa(n int) string             { return strconv.Itoa(n) }
func replaceIP(s, ip string) string { return strings.Replace(s, "IP", ip, 1) }
func baseName(p string) string      { return p[strings.LastIndexAny(p, `\/`)+1:] }
