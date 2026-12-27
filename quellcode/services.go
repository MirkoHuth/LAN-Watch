package main

import "sort"

var portNames = map[int]string{
	20: "FTP data", 21: "FTP", 22: "SSH", 23: "Telnet", 25: "Mail (SMTP)", 53: "DNS", 80: "Web page", 81: "Web page", 88: "Kerberos", 102: "Siemens S7", 110: "Mail (POP3)", 111: "RPC", 135: "Windows RPC", 139: "File sharing (NetBIOS)",
	143: "Mail (IMAP)", 161: "SNMP", 389: "LDAP", 443: "Secure web page", 445: "File sharing (SMB)", 465: "Mail (SMTPS)", 502: "Modbus", 515: "Printing (LPD)", 548: "File sharing (AFP)", 554: "Camera stream (RTSP)", 587: "Mail (submission)", 631: "Printing (IPP)", 636: "LDAPS", 873: "rsync", 990: "FTPS",
	993: "Mail (IMAPS)", 995: "Mail (POP3S)", 1080: "Proxy (SOCKS)", 1400: "Sonos", 1433: "SQL Server", 1521: "Oracle database", 1723: "VPN (PPTP)", 1883: "MQTT", 2049: "File sharing (NFS)", 2323: "Telnet", 2375: "Docker control", 2376: "Docker control (TLS)", 3000: "Web page", 3128: "Proxy", 3260: "iSCSI", 3306: "MySQL database",
	3389: "Remote Desktop", 3689: "Music sharing (DAAP)", 4070: "Spotify Connect", 5000: "Web page or AirPlay", 5001: "Web page", 5060: "Telephony (SIP)", 5061: "Telephony (SIPS)", 5353: "mDNS", 5357: "Windows device discovery", 5432: "PostgreSQL database", 5555: "Android debugging (ADB)", 5672: "AMQP", 5683: "CoAP", 5900: "Screen sharing (VNC)", 5901: "Screen sharing (VNC)", 5985: "Windows remote management", 5986: "Windows remote management", 6053: "ESPHome", 6379: "Redis database", 6668: "Tuya smart home", 7000: "AirPlay", 7547: "Provider maintenance (TR-069)", 8000: "Web page", 8008: "Google Cast", 8009: "Google Cast", 8060: "Roku", 8080: "Web page", 8081: "Web page", 8086: "InfluxDB", 8089: "Web page",
	8123: "Home Assistant", 8200: "Media server (DLNA)", 8443: "Secure web page", 8554: "Camera stream (RTSP)", 8883: "MQTT (TLS)", 8888: "Web page", 9000: "Web page", 9090: "Web page", 9100: "Printing (raw)", 9200: "Elasticsearch", 9443: "Secure web page", 10000: "Web page", 11211: "Memcached", 27017: "MongoDB database", 32400: "Plex", 32469: "Plex", 37777: "Camera control (Dahua)", 34567: "Camera control (XMeye)", 49000: "UPnP", 49152: "UPnP", 51820: "WireGuard", 62078: "iPhone or iPad sync",
	32764: "Router backdoor", 5040: "Windows", 7680: "Windows Update sharing", 3702: "Device discovery", 1900: "UPnP", 6466: "Android TV remote", 6467: "Android TV remote", 8001: "Samsung TV", 8002: "Samsung TV", 3001: "LG TV", 55443: "Yeelight", 9999: "TP-Link Kasa", 1935: "Video stream (RTMP)", 5556: "Android debugging",
}

func portName(p int) string {
	if n := portNames[p]; n != "" {
		return n
	}
	return "Unknown service"
}

// Kleine Auswahl, um Geräte einzuordnen und Webseiten zu finden
var lightPorts = []int{21, 22, 23, 53, 80, 81, 139, 443, 445, 515, 548, 554, 631, 1400, 1883, 3000, 3389, 4070, 5000, 5001, 5357, 5900, 6053, 6668, 7000, 8000, 8001, 8006, 8008, 8009, 8060, 8080, 8081, 8083, 8088, 8089, 8096, 8123, 8200, 8443, 8883, 8888, 9000, 9090, 9100, 9443, 10000, 32400, 49000, 62078}

var highPorts = []int{1080, 1194, 1433, 1434, 1521, 1723, 1880, 1900, 1935, 2000, 2049, 2082, 2083, 2121, 2181, 2222, 2323, 2375, 2376, 2379, 2404, 3001, 3128, 3260, 3306, 3333, 3478, 3493, 3689, 3690, 4000, 4040, 4100, 4200, 4242, 4433, 4443, 4444, 4500, 4567, 4711, 4840, 4848, 4899, 5002, 5005, 5006, 5010, 5040, 5050, 5060, 5061, 5080, 5100, 5222, 5269, 5280, 5432, 5500, 5540, 5555, 5556, 5601, 5666, 5672, 5678, 5683, 5800, 5901, 5902, 5903, 5938, 5984, 5985, 5986, 6000, 6001, 6052, 6379, 6443, 6466, 6467, 6600, 6666, 6667, 6881, 7001, 7002, 7070, 7080, 7100, 7125, 7443, 7474, 7547, 7676, 7680, 7681, 7777, 7878, 8002, 8003, 8004, 8005, 8007, 8010, 8020, 8042, 8082, 8084, 8085, 8086, 8087, 8090, 8091, 8092, 8095, 8099, 8100, 8112, 8118, 8126, 8161, 8180, 8181, 8188, 8222, 8291, 8333, 8384, 8444, 8445, 8500, 8545, 8554, 8580, 8686, 8728, 8787, 8800, 8834, 8840, 8880, 8889, 8899, 8900, 8920, 8989, 9001, 9002, 9009, 9042, 9050, 9080, 9091, 9092, 9093, 9101, 9117, 9120, 9160, 9197, 9200, 9295, 9300, 9418, 9500, 9527, 9696, 9876, 9898, 9981, 9987, 9993, 9999, 10001, 10002, 10080, 10243, 10250, 10443, 11211, 11434, 12345, 15672, 16992, 16993, 17000, 18789, 19999, 20000, 21064, 22000, 25565, 27015, 27017, 28017, 30005, 32764, 32469, 34567, 37215, 37777, 40000, 44818, 47808, 47984, 47989, 48010, 49001, 49152, 49153, 49154, 49443, 50000, 50001, 50002, 50070, 51413, 52323, 52869, 54321, 55443, 56789, 60000, 61208, 65000}

func portsFor(mode string) []int {
	switch mode {
	case "light":
		return lightPorts
	case "full":
		l := make([]int, 65535)
		for i := range l {
			l[i] = i + 1
		}
		return l
	}
	m := map[int]bool{}
	for i := 1; i <= 1024; i++ {
		m[i] = true
	}
	for _, x := range [][]int{lightPorts, highPorts} {
		for _, p := range x {
			m[p] = true
		}
	}
	l := make([]int, 0, len(m))
	for p := range m {
		l = append(l, p)
	}
	sort.Ints(l)
	return l
}

// Diese Anschlüsse werden nur auf „offen“ geprüft. Drucker würden gesendete
// Daten ausdrucken, Steuerungen könnten sich verschlucken.
func fragile(p int) bool {
	return p == 102 || p == 502 || p == 515 || p >= 9100 && p <= 9107 || p == 2404 || p == 4840 || p == 20000 || p == 44818 || p == 47808
}
