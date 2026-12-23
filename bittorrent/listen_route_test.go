package bittorrent

import (
	"errors"
	"net"
	"os"
	"syscall"
	"testing"
)

func TestRestrictedListenIPs(t *testing.T) {
	denied := &net.OpError{Op: "route", Net: "ip+net", Err: os.NewSyscallError("netlinkrib", syscall.EACCES)}
	for _, tt := range []struct {
		name, goos, input string
		err               error
		route, want       string
	}{
		{"blocked", "android", "0.0.0.0", denied, "192.168.0.7", "192.168.0.7"},
		{"VPN after refresh", "android", "0.0.0.0", syscall.EPERM, "10.8.0.3", "10.8.0.3"},
		{"offline", "android", "0.0.0.0", denied, "offline", "0.0.0.0"},
		{"loopback", "android", "0.0.0.0", denied, "127.0.0.1", "0.0.0.0"},
		{"explicit", "android", "10.1.0.2", denied, "", "10.1.0.2"},
		{"IPv6", "android", "::", denied, "", "::"},
		{"ordinary lookup", "android", "0.0.0.0", nil, "", "0.0.0.0"},
		{"unrelated error", "android", "0.0.0.0", errors.New("no VPN IP found"), "", "0.0.0.0"},
		{"other platform", "linux", "0.0.0.0", denied, "", "0.0.0.0"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ips := []net.IP{net.ParseIP(tt.input), net.ParseIP("fd00::7")}
			changed := restrictedListenIPs(tt.goos, ips, tt.err, func() net.IP {
				if tt.route == "" {
					t.Fatal("unexpected route lookup")
				}
				return net.ParseIP(tt.route)
			})
			if changed != (tt.input != tt.want) || ips[0].String() != tt.want || ips[1].String() != "fd00::7" {
				t.Fatalf("got %v changed=%t, want %s and fd00::7", ips, changed, tt.want)
			}
		})
	}
}

func TestRestrictedRouteRefresh(t *testing.T) {
	// Freshly parse the same inputs on each tick, as interfaceSettings does.
	for _, route := range []string{"192.168.10.5", "10.8.0.3", "192.168.10.5"} {
		ips := []net.IP{net.IPv4zero, net.IPv6zero}
		if !restrictedListenIPs("android", ips, syscall.EACCES, func() net.IP { return net.ParseIP(route) }) {
			t.Fatal("route not applied")
		}
		got := listenAddrs(ips, map[string][]int{route: {40001, 40001}}, 6891)
		if len(got) != 2 || got[0] != route+":40001" || got[1] != "[::]:6891" {
			t.Fatalf("address or mapping lost: %v", got)
		}
	}
}

func TestUnusableSourceAddresses(t *testing.T) {
	for _, addr := range []string{"::1", "fd00::7", "169.254.1.1", "0.0.0.0", "224.0.0.1", "255.255.255.255"} {
		ips := []net.IP{net.IPv4zero}
		if restrictedListenIPs("android", ips, syscall.EPERM, func() net.IP { return net.ParseIP(addr) }) || !ips[0].Equal(net.IPv4zero) {
			t.Fatalf("accepted %s", addr)
		}
	}
}
