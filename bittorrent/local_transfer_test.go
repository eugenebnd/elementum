package bittorrent

import (
	"bytes"
	"crypto/sha1"
	"encoding/binary"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	lt "github.com/ElementumOrg/libtorrent-go"
	"github.com/zeebo/bencode"
)

// A tracker result is not a working transfer. Keep both libtorrent sessions,
// their only tracker and the fixture on loopback. No public swarm or DNS.
func TestLocalTrackerTransfer(t *testing.T) {
	data := bytes.Repeat([]byte("elementum-test!\n"), 1024)
	hash := sha1.Sum(data) // BitTorrent v1 piece checksum
	seedDir, downDir := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(seedDir, "sample.bin"), data, 0600); err != nil {
		t.Fatal(err)
	}
	probe, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	port := probe.Addr().(*net.TCPAddr).Port
	probe.Close()
	peer := binary.BigEndian.AppendUint16([]byte{127, 0, 0, 1}, uint16(port))
	var announces atomic.Int32
	tracker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peers := ""
		if r.URL.Query().Get("port") != strconv.Itoa(port) && r.URL.Query().Get("event") != "stopped" {
			announces.Add(1)
			peers = string(peer)
		}
		b, err := bencode.EncodeBytes(map[string]any{"interval": 60, "peers": peers})
		if err != nil {
			t.Error(err)
			return
		}
		w.Write(b)
	}))
	t.Cleanup(tracker.Close)
	meta, err := bencode.EncodeBytes(map[string]any{"announce": tracker.URL + "/announce",
		"info": map[string]any{
			"name": "sample.bin", "length": len(data), "piece length": 16384,
			"pieces": string(hash[:]), "private": 1,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "sample.torrent")
	if err := os.WriteFile(path, meta, 0600); err != nil {
		t.Fatal(err)
	}
	start := func(dir string, listen int) {
		t.Helper()
		s := &Service{}
		s.q = NewQueue(s)
		settings := testSettings(0)
		settings.SetStr("listen_interfaces", net.JoinHostPort("127.0.0.1", strconv.Itoa(listen)))
		applyNetworkRestrictions(settings, "android")
		if !s.setSessionSettings(settings) {
			t.Fatal("cannot start local session")
		}
		t.Cleanup(func() { s.Closer.Set(); s.CloseSession() })
		ec := lt.NewErrorCode()
		defer lt.DeleteErrorCode(ec)
		params := lt.NewAddTorrentParams()
		defer lt.DeleteAddTorrentParams(params)
		params.SetTorrentInfo(lt.NewTorrentInfo(path, ec))
		if ec.Failed() {
			t.Fatal(ec.Message())
		}
		params.SetSavePath(dir)
		s.withSession(func(h lt.SessionHandle) {
			th, err := h.AddTorrent(params, ec)
			if err != nil || ec.Failed() {
				t.Fatalf("add: %v %s", err, ec.Message())
			}
			th.Resume()
			deadline := time.Now().Add(20 * time.Second)
			for {
				st := th.Status()
				done := st.GetTotalDone()
				lt.DeleteTorrentStatus(st)
				if int64(done) == int64(len(data)) {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("port %d: %d bytes, %d downloader announces", listen, done, announces.Load())
				}
				time.Sleep(50 * time.Millisecond)
			}
		})
	}
	start(seedDir, port)
	start(downDir, 0)
	if announces.Load() == 0 {
		t.Fatal("no local tracker announce")
	}
	// Piece verification can finish before the disk cache has been flushed.
	deadline := time.Now().Add(5 * time.Second)
	for {
		got, err := os.ReadFile(filepath.Join(downDir, "sample.bin"))
		if err == nil && bytes.Equal(got, data) {
			t.Logf("verified %d downloaded bytes via loopback tracker", len(got))
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("download mismatch (%d bytes): %v", len(got), err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
