package bittorrent

import (
	"net"
	"slices"
	"strconv"
)

// A wildcard suppresses explicit addresses only within its own family.
// For instance, :: must not hide an IPv4 listener recovered on Android.
func listenAddrs(listenIPs []net.IP, mapped map[string][]int, fallback int) []string {
	var any4, any6 bool
	for _, addr := range listenIPs {
		if addr.IsUnspecified() {
			if addr.To4() != nil {
				any4 = true
			} else {
				any6 = true
			}
		}
	}
	ret := []string{}
	for _, listenIP := range listenIPs {
		v4 := listenIP.To4() != nil
		if !listenIP.IsUnspecified() && ((v4 && any4) || (!v4 && any6)) {
			continue
		}
		ports := mapped[listenIP.String()]
		if len(ports) == 0 {
			ports = []int{fallback}
		}
		for _, port := range ports {
			ret = append(ret, net.JoinHostPort(listenIP.String(), strconv.Itoa(port)))
		}
	}

	slices.Sort(ret)
	return slices.Compact(ret)
}
