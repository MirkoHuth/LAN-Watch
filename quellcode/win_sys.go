//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	user32  = windows.NewLazySystemDLL("user32.dll")
	shell32 = windows.NewLazySystemDLL("shell32.dll")
)

type winPlatform struct{ lanCore }

func newWinPlatform() *winPlatform { return &winPlatform{} }

func (w *winPlatform) Info() map[string]any {
	host, _ := windows.ComputerName()
	return map[string]any{"demo": false, "host": host}
}
func (w *winPlatform) Start() []string { return nil }
func (w *winPlatform) Stop()           {}

func sysTool(name string) string {
	d, err := windows.GetSystemDirectory()
	if err != nil {
		d = `C:\Windows\System32`
	}
	return filepath.Join(d, name)
}

// Open öffnet Webseite, Netzwerkfreigabe oder Remotedesktop. Die Ziele sind
// vorher geprüft und gehören zu gefundenen Geräten.
func (w *winPlatform) Open(what, target string) error {
	file, args := target, ""
	switch what {
	case "url":
	case "smb":
		file = `\\` + target
	case "rdp":
		file, args = sysTool("mstsc.exe"), "/v:"+target
	default:
		return fmt.Errorf("Unknown command")
	}
	verb, _ := windows.UTF16PtrFromString("open")
	f, err := windows.UTF16PtrFromString(file)
	if err != nil {
		return err
	}
	var a *uint16
	if args != "" {
		a, _ = windows.UTF16PtrFromString(args)
	}
	if err := windows.ShellExecute(0, verb, f, a, nil, 1); err != nil {
		return fmt.Errorf("Windows could not open %s: %v", target, err)
	}
	return nil
}

func (w *winPlatform) OpenPath(p string) error {
	if strings.ContainsAny(p, "\"") {
		return fmt.Errorf("Invalid path")
	}
	fi, err := os.Stat(p)
	if err != nil {
		return fmt.Errorf("The file no longer exists: %s", p)
	}
	win, _ := windows.GetWindowsDirectory()
	c := exec.Command(filepath.Join(win, "explorer.exe"))
	arg := `"` + p + `"`
	if !fi.IsDir() {
		arg = `/select,"` + p + `"`
	}
	c.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe ` + arg}
	return c.Start()
}

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

func (w *winPlatform) Autostart() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetStringValue("LANWatch")
	exe, _ := os.Executable()
	return err == nil && strings.Contains(strings.ToLower(v), strings.ToLower(exe))
}

func (w *winPlatform) SetAutostart(on bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !on {
		if err = k.DeleteValue("LANWatch"); err == registry.ErrNotExist {
			err = nil
		}
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return k.SetStringValue("LANWatch", `"`+exe+`" --tray`)
}
