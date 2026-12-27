package main

import (
	"testing"
	"unsafe"
)

func TestLayout(t *testing.T) {
	var n notifyData
	var r netRow
	for k, v := range map[string][2]uintptr{
		"notify": {unsafe.Sizeof(n), 976}, "balloon": {unsafe.Offsetof(n.BalloonIcon), 968},
		"row": {unsafe.Sizeof(r), 88}, "luid": {unsafe.Offsetof(r.Luid), 32}, "phys": {unsafe.Offsetof(r.Phys), 40}, "len": {unsafe.Offsetof(r.PhysLen), 72}, "state": {unsafe.Offsetof(r.State), 76},
	} {
		if v[0] != v[1] {
			t.Errorf("%s: %d statt %d", k, v[0], v[1])
		}
	}
}
