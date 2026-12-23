package bittorrent

import (
	"errors"
	"net"
	"os"
	"slices"
)

// Without an interface list libtorrent 1.2 expands 0.0.0.0 into zero
// listeners. Replace only that wildcard in the freshly parsed slice when
// Android denies enumeration. Leave explicit addresses and other OSes alone.
func restrictedListenIPs(goos string, ips []net.IP, err error, route func() net.IP) bool {
	if goos != "android" || !errors.Is(err, os.ErrPermission) {
		return false
	}
	wildcard := func(ip net.IP) bool { return ip.Equal(net.IPv4zero) }
	if !slices.ContainsFunc(ips, wildcard) {
		return false
	}
	ip := route().To4()
	if !ip.IsGlobalUnicast() {
		return false
	}
	for i, addr := range ips {
		if wildcard(addr) {
			ips[i] = ip
		}
	}
	return true
}

// UDP connect selects a source address without sending a datagram. Use a
// numeric TEST-NET address so this needs neither DNS nor a remote service.
func routeIPv4() net.IP {
	conn, err := net.DialUDP("udp4", nil, &net.UDPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 80})
	if err != nil {
		return nil
	}
	defer conn.Close()
	return conn.LocalAddr().(*net.UDPAddr).IP
}
