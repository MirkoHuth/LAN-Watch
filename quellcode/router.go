package main

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Router liest per UPnP die öffentliche Adresse und alle Portweiterleitungen.
func (lanCore) Router(ctx context.Context, n Net) RouterInfo {
	r := RouterInfo{At: time.Now().Unix()}
	if !n.GW.IsValid() {
		return r
	}
	locs := ssdpFind(ctx, n, "urn:schemas-upnp-org:device:InternetGatewayDevice:1", "urn:schemas-upnp-org:device:InternetGatewayDevice:2", "urn:schemas-upnp-org:service:WANIPConnection:1")[n.GW]
	for _, l := range append(locs, "http://"+n.GW.String()+":49000/igddesc.xml") {
		d, err := fetchDesc(ctx, n.GW, l)
		if err != nil {
			continue
		}
		base, _ := url.Parse(l)
		readIGD(ctx, n.GW, base, d.Device.upnpNode, &r)
		if r.OK {
			break
		}
	}
	return r
}

func readIGD(ctx context.Context, gw netip.Addr, base *url.URL, nd upnpNode, r *RouterInfo) {
	for _, s := range nd.Services {
		if r.OK || !strings.Contains(s.Type, ":WANIPConnection:") && !strings.Contains(s.Type, ":WANPPPConnection:") {
			continue
		}
		u, err := base.Parse(s.Ctrl)
		if err != nil || u.Hostname() != gw.String() {
			continue
		}
		call := func(action, args string) map[string]string { return soap(ctx, gw, u.String(), s.Type, action, args) }
		st := call("GetExternalIPAddress", "")
		if st == nil {
			continue
		}
		r.OK, r.Ext = true, st["NewExternalIPAddress"]
		if x := call("GetStatusInfo", ""); x != nil {
			if up, _ := strconv.ParseInt(x["NewUptime"], 10, 64); up > 0 {
				r.Since = time.Now().Unix() - up
			}
		}
		for i := 0; i < 200; i++ {
			m := call("GetGenericPortMappingEntry", fmt.Sprintf("<NewPortMappingIndex>%d</NewPortMappingIndex>", i))
			if m == nil {
				break
			}
			e, _ := strconv.Atoi(m["NewExternalPort"])
			p, _ := strconv.Atoi(m["NewInternalPort"])
			r.Maps = append(r.Maps, Forward{Proto: strings.ToUpper(tidy(m["NewProtocol"])), Ext: e, Int: p, Client: tidy(m["NewInternalClient"]), Desc: tidy(m["NewPortMappingDescription"]), On: m["NewEnabled"] != "0"})
		}
	}
	for _, d := range nd.Devices {
		readIGD(ctx, gw, base, d, r)
	}
}

// soap liefert nil, wenn der Router die Anfrage ablehnt.
func soap(ctx context.Context, gw netip.Addr, ctrl, service, action, args string) map[string]string {
	body := `<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body><u:` + action + ` xmlns:u="` + service + `">` + args + `</u:` + action + `></s:Body></s:Envelope>`
	rq, err := http.NewRequestWithContext(ctx, "POST", ctrl, strings.NewReader(body))
	if err != nil {
		return nil
	}
	rq.Header.Set("Content-Type", `text/xml; charset="utf-8"`)
	rq.Header["SOAPAction"] = []string{`"` + service + "#" + action + `"`}
	r, err := lanClient(gw, 2*time.Second).Do(rq)
	if err != nil {
		return nil
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<16))
	if r.StatusCode != 200 {
		return nil
	}
	out, name := map[string]string{}, ""
	d := xml.NewDecoder(bytes.NewReader(b))
	for {
		t, err := d.Token()
		if err != nil {
			return out
		}
		switch t := t.(type) {
		case xml.StartElement:
			name = t.Name.Local
		case xml.CharData:
			if strings.HasPrefix(name, "New") {
				out[name] += string(t)
			}
		case xml.EndElement:
			name = ""
		}
	}
}

// Wake schickt das Weckpaket (Wake-on-LAN).
func (lanCore) Wake(n Net, mac string) error {
	h, err := net.ParseMAC(mac)
	if err != nil || len(h) != 6 {
		return fmt.Errorf("No valid hardware address")
	}
	p := append(bytes.Repeat([]byte{0xff}, 6), bytes.Repeat(h, 16)...)
	c, err := net.ListenPacket("udp4", net.JoinHostPort(n.IP.String(), "0"))
	if err != nil {
		return err
	}
	defer c.Close()
	for i := 0; i < 3; i++ {
		for _, port := range []int{9, 7} {
			if _, err = c.WriteTo(p, &net.UDPAddr{IP: broadcast(n).AsSlice(), Port: port}); err != nil {
				return err
			}
		}
	}
	return nil
}

func broadcast(n Net) netip.Addr {
	a := n.prefix().Addr().As4()
	for i := n.Bits; i < 32; i++ {
		a[i/8] |= 1 << (7 - i%8)
	}
	return netip.AddrFrom4(a)
}
