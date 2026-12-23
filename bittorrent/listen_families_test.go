package bittorrent

import (
	"net"
	"slices"
	"testing"
)

func TestListenAddressFamilies(t *testing.T) {
	for _, tt := range []struct {
		name     string
		in, want []string
	}{
		{"v6 wildcard keeps recovered v4", []string{"10.8.0.2", "::"}, []string{"10.8.0.2:7000", "[::]:7000"}},
		{"v4 wildcard keeps explicit v6", []string{"0.0.0.0", "fd00::7"}, []string{"0.0.0.0:7000", "[fd00::7]:7000"}},
		{"each wildcard covers its own family", []string{"0.0.0.0", "10.0.0.1", "::", "fd00::1"}, []string{"0.0.0.0:7000", "[::]:7000"}},
		{"same family duplicate", []string{"10.0.0.1", "0.0.0.0", "0.0.0.0"}, []string{"0.0.0.0:7000"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var ips []net.IP
			for _, a := range tt.in {
				ips = append(ips, net.ParseIP(a))
			}
			got := listenAddrs(ips, nil, 7000)
			if !slices.Equal(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}
