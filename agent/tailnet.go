package main

import (
	"net"
	"os"
)

// tailscaleNet is the CGNAT range Tailscale hands out for IPv4 nodes.
var tailscaleNet = &net.IPNet{IP: net.IPv4(100, 64, 0, 0), Mask: net.CIDRMask(10, 32)}

// defaultBind picks the tailnet IPv4 address when present, so the agent
// is not reachable from the local LAN. Falls back to loopback.
func defaultBind() string {
	if v := os.Getenv("GOMOTE_BIND"); v != "" {
		return v
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return "127.0.0.1"
	}
	for _, a := range addrs {
		ipn, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		ip := ipn.IP.To4()
		if ip != nil && tailscaleNet.Contains(ip) {
			return ip.String()
		}
	}
	return "127.0.0.1"
}
