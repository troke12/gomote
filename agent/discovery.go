package main

import (
	"log"

	"github.com/hashicorp/mdns"
)

// advertise publishes `_gomote._tcp` over mDNS so the Android app can
// discover this agent without hardcoded hosts (T10).
func advertise(port int, deviceName string) {
	s, err := mdns.NewMNSService(mdns.Service{
		Service: "gomote",
		Domain:  "local",
		Port:    uint16(port),
		TXT:     []string{"device=" + deviceName},
	})
	if err != nil {
		log.Printf("mdns advertise disabled: %v", err)
		return
	}
	if err := s.Register(); err != nil {
		log.Printf("mdns advertise failed: %v", err)
	}
}
