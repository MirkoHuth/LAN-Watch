package main

import (
	"regexp"
	"slices"
	"strings"
)

// Gerätearten: Kürzel → Bezeichnung und Zone in der Ansicht.
var kinds = []struct{ Key, Name, Zone string }{
	{"router", "Router", "other"}, {"net", "Network device", "other"},
	{"pc", "Computer", "comp"}, {"laptop", "Laptop", "comp"}, {"server", "Server", "comp"}, {"nas", "Network storage", "comp"},
	{"phone", "Phone", "mobile"}, {"tablet", "Tablet", "mobile"}, {"watch", "Watch", "mobile"},
	{"tv", "TV or streaming box", "media"}, {"speaker", "Speaker", "media"}, {"console", "Game console", "media"},
	{"camera", "Camera", "home"}, {"smart", "Smart home", "home"}, {"printer", "Printer", "home"}, {"board", "Maker board", "home"}, {"voip", "Telephone", "home"},
	{"unknown", "Unknown device", "other"},
}

func kindOK(k string) bool {
	return slices.ContainsFunc(kinds, func(x struct{ Key, Name, Zone string }) bool { return x.Key == k })
}

type rule struct {
	re   *regexp.Regexp
	kind string
}

func rx(s, k string) rule { return rule{regexp.MustCompile(`(?i)` + s), k} }

// Regeln auf Name, Modell und Titel, die erste passende gewinnt.
var textRules = []rule{
	rx(`\bprinter\b|laserjet|officejet|deskjet|envy \d|pixma|ecotank|workforce|\bMFC-|\bDCP-|\bHL-|xerox|kyocera|ecosys|drucker|lexmark`, "printer"),
	rx(`ipcam|\bcamera\b|\bkamera\b|webcam|doorbell|reolink|hikvision|dahua|\bIPC-|esp32-?cam|\bONVIF\b|foscam|instar\b|nest cam|surveillance`, "camera"),
	rx(`fritz!?\.?(repeater|powerline|wlan repeater)|\brepeater\b|powerline|devolo|access ?point|\bUAP\b|\bU6-|unifi|\bswitch (\d|pro|flex)|managed switch|\bGS\d{3}|TL-SG|\bdeco\b|\borbi\b|velop|omada|mikrotik`, "net"),
	rx(`fritz!?fon|\bsnom\b|yealink|gigaset|cisco ip phone`, "voip"),
	rx(`fritz!?box|speedport|easybox|\brouter\b|vodafone station|connect box|livebox|openwrt|edgerouter|home hub`, "router"),
	rx(`playstation|\bPS[345]\b|\bxbox|nintendo|steam ?deck`, "console"),
	rx(`apple ?tv|chromecast|fire ?tv|\broku\b|bravia|\baft[a-z]{1,4}\b|google tv|android ?tv|\bshield\b|smart ?tv|\btv\b|\[tv\]|webos|tizen|viera|\bOLED\d|\bQLED|philips.*(pus|oled)|vu\+|dreambox|kodi|sky q|magenta ?tv|projector`, "tv"),
	rx(`sonos|homepod|\becho\b|google home|nest (mini|hub|audio)|soundbar|\bsoundtouch|\bbose\b|\bdenon|\bmarantz|yamaha|\bheos\b|teufel|raumfeld|speaker|onkyo|\baudioaccessory|\bbluesound`, "speaker"),
	rx(`diskstation|rackstation|synology|\bqnap\b|\bTS-\d{3}|my ?cloud|readynas|truenas|unraid|terramaster|\bnas\b|openmediavault`, "nas"),
	rx(`home ?assistant|homeassistant|proxmox|\besxi\b|\bserver\b|raspbian|\bpi-?hole|adguard|jellyfin|\bplex\b|octoprint|\bmsi-?cubi\b`, "server"),
	rx(`ipad|\btablet\b|galaxy tab|\bSM-[TX]\d|kindle|fire hd|surface go`, "tablet"),
	rx(`apple ?watch|galaxy watch|wear ?os`, "watch"),
	rx(`iphone|\bpixel[ -]?\d|\bgalaxy[ -]|\bSM-[ASGNF]\d|\bredmi\b|oneplus|\bphone\b|\bhandy\b|\bhuawei p\d|xperia|\bmi \d|fairphone|\bpoco\b`, "phone"),
	rx(`macbook|\blaptop\b|notebook|thinkpad|\bxps\b|latitude|ideapad|zenbook|vivobook`, "laptop"),
	rx(`imac|mac ?mini|mac ?studio|\bmac ?pro\b|\bmacos\b|desktop-|\bpc\b|workstation|\bwindows\b|\bnuc\b|\boptiplex`, "pc"),
	rx(`shelly|tasmota|sonoff|\bhue\b|philips hue|tradfri|dirigera|\bikea\b|homematic|\bccu\d|tado|netatmo|\bnuki\b|wled|esphome|\bplug\b|steckdose|thermostat|smartthings|nanoleaf|lifx|yeelight|meross|\bkasa\b|\btapo\b|roomba|roborock|dreame|vacuum|saugroboter|miele|bosch.*(smart|home)|homeconnect|siemens.*home|eufy|govee|wallbox|solar|inverter|wechselrichter|kostal|fronius|\bsma\b|victron|loxone|knx|switchbot|\bbridge\b|gateway`, "smart"),
	rx(`esp32|esp8266|\besp[_-][0-9a-f]{6}|espressif|arduino|wemos|nodemcu|raspberry`, "board"),
}

var makerRules = []rule{
	rx(`^(sonos|bose|harman|d&m|denon|teufel|bang ?& ?olufsen|libratone)`, "speaker"),
	rx(`^(nintendo|sony interactive|valve)`, "console"),
	rx(`^(synology|qnap|asustor|terramaster|buffalo)`, "nas"),
	rx(`^(hangzhou hikvision|hikvision|zhejiang dahua|reolink|axis comm|arlo|ring|shenzhen reecam|amcrest|lorex|wyze)`, "camera"),
	rx(`^(brother|canon|seiko epson|epson|kyocera|lexmark|xerox|ricoh|zebra)`, "printer"),
	rx(`^(roku|vizio|tcl|hisense|tp vision|vestel|skyworth|funai|loewe)`, "tv"),
	rx(`^(ubiquiti|netgear|zyxel|aruba|ruckus|mikrotik|devolo|cisco|juniper|d-link|allnet|lancom|hewlett packard enterprise)`, "net"),
	rx(`^(signify|philips lighting|shelly|allterco|tuya|netatmo|nuki|eq-3|tado|ikea|lifx|nanoleaf|yeelight|irobot|roborock|beijing roborock|ecovacs|dreame|dyson|bsh |miele|somfy|velux|solaredge|sma solar|fronius|kostal|enphase|wallbox|gree|midea|daikin|resideo|ecobee|sonoff|itead|hamilton beach|lumi united|switchbot|woan|gree|vorwerk|bosch)`, "smart"),
	rx(`^(espressif|raspberry|arduino|adafruit|ai-thinker|seeed)`, "board"),
	rx(`^(snom|yealink|gigaset|grandstream)`, "voip"),
	rx(`^(super ?micro|proxmox)`, "server"),
	rx(`^(asustek|micro-star|giga-byte|gigabyte|asrock|dell|lenovo|intel|acer|elitegroup|biostar|shuttle|framework|hewlett|hp$|hp |clevo|azurewave|liteon|lite-on|hon hai|wistron|compal|quanta|msi|microsoft|fujitsu|pegatron|realtek)`, "pc"),
	rx(`^(motorola mobility|oneplus|oppo|guangdong oppo|vivo|xiaomi|huawei device|honor|fairphone|hmd|nothing|realme)`, "phone"),
}

var hapKind = map[string]string{"hap:2": "smart", "hap:17": "camera", "hap:18": "camera", "hap:24": "tv", "hap:26": "speaker", "hap:31": "tv", "hap:33": "net", "hap:35": "tv", "hap:36": "tv"}

// classify schätzt die Geräteart aus allen Hinweisen.
func classify(d *Device, gw bool) string {
	if gw {
		return "router"
	}
	has := func(l ...string) bool {
		for _, s := range l {
			if slices.Contains(d.Services, s) {
				return true
			}
		}
		return false
	}
	port := func(l ...int) bool {
		return slices.ContainsFunc(d.Ports, func(p Port) bool { return slices.Contains(l, p.Port) })
	}
	switch {
	case has("wsd:camera", "_axis-video"):
		return "camera"
	case has("wsd:printer", "_ipp", "_ipps", "_printer", "_pdl-datastream"):
		if !has("_workstation", "wsd:computer") {
			return "printer"
		}
	case has("_home-assistant", "_plexmediasvr", "_octoprint"):
		return "server"
	case has("_apple-mobdev2"):
		return "phone"
	}
	for _, s := range d.Services {
		if k := hapKind[s]; k != "" {
			return k
		}
	}
	text := d.Model
	for _, s := range nameOrder {
		if n := d.Names[s]; n != "" {
			text += " | " + n
		}
	}
	for _, r := range textRules {
		if r.re.MatchString(text) {
			// „raspberry“ mit Freigaben oder Webseiten arbeitet als Server
			if r.kind == "board" && port(445, 8123, 3389) {
				return "server"
			}
			return r.kind
		}
	}
	switch {
	case has("_androidtvremote2", "_viziocast", "_amzn-wplay"):
		return "tv"
	case has("_sonos", "_soundtouch", "_bose"):
		return "speaker"
	case has("_hap", "_hue", "_shelly", "_esphomelib", "_wled", "_miio", "_lifx", "_nanoleafapi", "_ewelink", "_matter", "_elg"):
		return "smart"
	case has("_googlecast"):
		return "tv"
	case has("upnp:MediaRenderer") && !has("netbios"):
		return "tv"
	case has("wsd:computer"):
		return "pc"
	}
	for _, r := range makerRules {
		if r.re.MatchString(d.Maker) {
			return r.kind
		}
	}
	switch {
	case port(62078):
		return "phone"
	case port(9100, 515):
		return "printer"
	case port(554, 37777, 34567):
		return "camera"
	case port(3389) || has("netbios"):
		return "pc"
	case port(6668, 6053):
		return "smart"
	case port(22) && port(80, 443, 8080, 445):
		return "server"
	case strings.HasPrefix(d.Maker, "Apple"):
		if has("_companion-link", "_smb") {
			return "pc"
		}
		return "phone"
	case private(d.MAC) && len(d.Ports) == 0:
		return "phone"
	case strings.HasPrefix(d.Maker, "Samsung"):
		return "phone"
	}
	return "unknown"
}
