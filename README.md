# LAN Watch

**Find every device in your home network, open its web page and check it for security weaknesses.**

[Deutsche Anleitung](LIESMICH.md) · [Build from source](#build-from-source) · [Privacy](#privacy) · Sister apps: [Net Watch](https://github.com/MirkoHuth/Net-Watch), [File Watch](https://github.com/MirkoHuth/File-Watch), [Process Watch](https://github.com/MirkoHuth/Process-Watch), [Defender Watch](https://github.com/MirkoHuth/Defender-Watch)

![Live view: map of the network with Internet, this PC, router and devices by type](docs/screenshots/live.png)

*All screenshots show the built-in demo mode with a made-up network.*

## Features

- **Live map:** Internet, this PC, router and all devices by type, with response times
- **Devices:** name, address, manufacturer and status. You can change the name and type and add notes
- **Web pages:** every device with its own page, opened in your normal browser
- **Security scan:** open services, missing passwords and outdated encryption, with advice and a report to save
- **Alerts:** new devices, new open ports, new port forwardings and Internet outages
- **History:** which device was there and when
- **Shortcuts:** open network shares, start Remote Desktop, wake devices (Wake-on-LAN), copy the SSH command
- **One file:** a single EXE, no installation, no administrator rights, light and dark theme

## Screenshots

| Devices | Web pages |
|---|---|
| ![Devices with address and manufacturer](docs/screenshots/devices.png) | ![Devices that offer a web page](docs/screenshots/web.png) |
| **Security** | **Alerts** |
| ![Findings of a security scan](docs/screenshots/security.png) | ![Alerts with explanation and actions](docs/screenshots/alerts.png) |
| **History** | **Dark theme** |
| ![Timeline of devices in the network](docs/screenshots/history.png) | ![Live view in the dark theme](docs/screenshots/live-dark.png) |

## Getting started

You need 64-bit Windows 10 or 11 with the Microsoft Edge WebView2 runtime, which Windows 11 already includes.

1. Get `LANWatch.exe` from the [Releases page](https://github.com/MirkoHuth/LAN-Watch/releases), or [build it yourself](#build-from-source).
2. Start it. The search begins by itself.

The EXE is not signed, so Windows SmartScreen may warn on first start.

To look around with a made-up network, start the demo:

```
LANWatch.exe --demo
```

Devices found in the first 15 minutes count as known. Go through the list once after that.

Closing the window keeps LAN Watch running in the notification area. To quit, right-click its icon.

## Security scan

**Scan only networks that belong to you or that you are responsible for.**

"Scan all devices" checks about 1,300 important ports per device, or all 65,535 if you choose (several minutes per device). Among other things it reports:

- **Critical:** Telnet, SMB version 1, and cameras, screens, databases (Redis), Docker or Android remote access without a password
- **Warning:** FTP or MQTT without a password, SNMP with the default password, Remote Desktop without prior sign-in
- **Notice:** sign-in without encryption, outdated TLS or SSH

What the scan does and does not do:

- It changes nothing and **does not guess passwords**. It only tries the usual anonymous sign-in for FTP and the default "public" password for SNMP.
- It sends no data to printer ports or industrial controllers.
- It checks only private addresses in your own network.

Other security software in the network may report the search as a port scan.

## Limits

- **"No findings" does not mean "secure".** The scan usually cannot detect weak passwords or missing updates.
- This PC is not scanned. [Net Watch](https://github.com/MirkoHuth/Net-Watch) shows its open ports.
- Some phones change their hardware address, so a known phone can appear as new.
- Sleeping devices do not always answer. They count as offline only after about two to three minutes.
- Device types are estimates, and you can change them.
- Guest networks and other subnets are not visible. In very large networks, only 1,024 addresses around your own are searched.
- Port forwardings are visible only if the router reports them over UPnP.

## Privacy

Everything LAN Watch records stays in `%LOCALAPPDATA%\LANWatch`. The only thing it sends to the Internet is a ping to 1.1.1.1 (or 9.9.9.9 as a fallback) to detect outages. To turn it off, open Settings and switch off "Watch the Internet connection".

Saved reports and CSV files describe your network. Check them before you share them.

## Troubleshooting

This checks all interfaces and writes a report without device names and device addresses. It takes about a minute, and the folder must exist:

```
LANWatch.exe --selbsttest=C:\Temp\report.txt
```

The report is in German.

## Build from source

You need [Go](https://go.dev/dl/) 1.26 or later. No C compiler is required, and all libraries are included.

```
cd quellcode
build.bat
```

This runs the tests and writes `LANWatch.exe` to the main folder.

On Linux or macOS, `go run .` in `quellcode` serves the interface with demo data at `http://127.0.0.1:8081`.

| Path | Contents |
|---|---|
| `quellcode/ui/` | Interface (HTML, CSS, JavaScript) |
| `quellcode/engine.go` | Core |
| `quellcode/discover.go` | Device search |
| `quellcode/classify.go` | Device types |
| `quellcode/scan.go` | Security scan |
| `quellcode/router.go` | Router and port forwardings |
| `quellcode/detect.go` | Alerts |
| `quellcode/win_*.go` | Windows integration |
| `quellcode/third_party/` | Included libraries |

Code comments are in German.

## License

[MIT](LICENSE). The libraries in `quellcode/third_party/` keep their own licenses: go-webview2 (MIT), go-ole (MIT), go-winloader (ISC), golang.org/x/sys (BSD) and the Microsoft WebView2 loader (BSD style).

The manufacturer list comes from the IEEE registry through the npm package [oui-data](https://www.npmjs.com/package/oui-data) (BSD-2-Clause, see `quellcode/third_party/LICENSE-oui-data.txt`).
