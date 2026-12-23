package bittorrent

import (
	"net"
	"testing"
	"time"
)

// A non-paused session alone does not prove that libtorrent opened a socket.
// Exercise the real session (including the platform policy) without an
// external tracker, torrent or Kodi instance. Repeat after reconfiguration.
func TestLocalSessionAcceptsTCP(t *testing.T) {
	s := &Service{}
	s.q = NewQueue(s)
	defer s.CloseSession()
	defer s.Closer.Set()
	for attempt := 1; attempt <= 2; attempt++ {
		probe, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addr := probe.Addr().String()
		if err := probe.Close(); err != nil {
			t.Fatal(err)
		}
		settings := testSettings(0)
		settings.SetStr("listen_interfaces", addr)
		settings.SetInt("max_retry_port_bind", 0)
		if !s.setSessionSettings(settings) {
			t.Fatal("cannot configure session")
		}
		deadline := time.Now().Add(5 * time.Second)
		for {
			if s.IsPaused() {
				t.Fatalf("pass %d: libtorrent paused", attempt)
			}
			conn, err := net.DialTimeout("tcp4", addr, 200*time.Millisecond)
			if err == nil {
				conn.Close()
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("pass %d: no listener: %v", attempt, err)
			}
			time.Sleep(25 * time.Millisecond)
		}
	}
}
