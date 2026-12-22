package iplocation

import (
	"context"
	"net"
)

// InternalNetwork is the country label of every non-public address, which tells internal from external entries in the audit log
const InternalNetwork = "Internal Network"

type Resolver interface {
	GetLocationByIP(ctx context.Context, ipAddress string) (country string, city string, err error)
}

// LocalLocation returns the labels shared by all providers for non-public addresses
func LocalLocation(ip net.IP) (country string, city string) {
	if ip == nil {
		return "", ""
	}

	switch {
	case isLocalIPv6(ip):
		return InternalNetwork, "LAN"
	case isTailscaleIP(ip):
		return InternalNetwork, "Tailscale"
	case isPrivateIP(ip):
		return InternalNetwork, "LAN"
	case isLocalhostIP(ip):
		return InternalNetwork, "localhost"
	default:
		return "", ""
	}
}
