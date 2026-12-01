package main

import (
	"log"

	"github.com/grandcat/zeroconf"
)

// advertise publishes `_gomote._tcp` over mDNS so the Android app can
// discover this agent without hardcoded hosts (T10).
func advertise(port int, deviceName string) {
	srv, err := zeroconf.Register(
		deviceName,
		"gomote",
		"local.",
		port,
		[]string{"device=" + deviceName},
		nil,
	)
	if err != nil {
		log.Printf("mdns advertise disabled: %v", err)
		return
	}
	advertiseCleanup = srv.Shutdown
}

// advertiseCleanup is called on agent shutdown.
var advertiseCleanup = func() {}
