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
	"github.com/elgatito/elementum/config"
	"github.com/zeebo/bencode"
)

// A tracker result is not a working transfer. Keep both libtorrent sessions,
// their only tracker and the fixture on loopback. No public swarm or DNS.
func TestRamIOTransfer(t *testing.T) {
	const count, size = 64, 65536
	data := make([]byte, count*size)
	var hashes []byte
	for i := range count {
		piece := data[i*size : (i+1)*size]
		for j := range piece {
			piece[j] = byte(i + 3*j)
		}
		sum := sha1.Sum(piece)
		hashes = append(hashes, sum[:]...)
	}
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
			"name": "sample.bin", "length": len(data), "piece length": size,
			"pieces": string(hashes), "private": 1,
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
		s := &Service{config: &config.Configuration{DownloadStorage: config.StorageFile}}
		if listen == 0 {
			s.config.DownloadStorage = config.StorageMemory
		}
		s.q = NewQueue(s)
		settings := testSettings(0)
		settings.SetStr("listen_interfaces", net.JoinHostPort("127.0.0.1", strconv.Itoa(listen)))
		settings.SetInt("aio_threads", 4)
		if listen == 0 {
			settings.SetInt("cache_size", 0)
			settings.SetBool("use_read_cache", false)
			settings.SetBool("close_redundant_connections", false)
		}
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
		if listen == 0 {
			params.SetMemoryStorage(12 * size)
		}
		if !s.withSession(func(h lt.SessionHandle) {
			th, err := h.AddTorrent(params, ec)
			if err != nil || ec.Failed() {
				t.Fatalf("add: %v %s", err, ec.Message())
			}
			pack := h.GetSettings()
			io := pack.GetInt("aio_threads")
			lt.DeleteSettingsPack(pack)
			if listen != 0 && io != 4 {
				t.Fatalf("file aio_threads=%d", io)
			}
			if listen == 0 {
				if io != 0 {
					t.Fatalf("RAM aio_threads=%d", io)
				}
				ms := th.GetMemoryStorage()
				ms.SetTorrentHandle(th)
				deadline := time.Now().Add(35 * time.Second)
				for start := 0; start < count; start += 8 {
					readers := lt.NewStdVectorInt()
					priority := lt.NewStdVectorDownloadPriority()
					for n := range count {
						if n >= start && n < start+8 {
							readers.Add(n)
							priority.Add(7)
						} else {
							priority.Add(0)
						}
					}
					ms.UpdateReaderPieces(readers)
					th.PrioritizePieces(priority)
					lt.DeleteStdVectorInt(readers)
					lt.DeleteStdVectorDownloadPriority(priority)
					if start == 0 {
						th.Resume()
					}
					for i := start; i < start+8; i++ {
						th.SetPieceDeadline(i, 50*(i-start))
					}
					for i := start; i < start+8; i++ {
						for {
							status := th.Status()
							bits := newTorrentStatus(status).Pieces
							lt.DeleteTorrentStatus(status)
							if len(bits)*8 > i && bits.GetBit(i) {
								break
							}
							if time.Now().After(deadline) {
								t.Fatalf("piece %d timed out, announces=%d", i, announces.Load())
							}
							time.Sleep(10 * time.Millisecond)
						}
						b := make([]byte, size)
						if n := ms.Read(b, len(b), i, 0); n != size || !bytes.Equal(b, data[i*size:(i+1)*size]) {
							t.Fatalf("piece %d mismatch, n=%d", i, n)
						}
					}
				}
				t.Logf("verified %d bytes, %d pieces in 14 RAM slots, aio_threads=%d", len(data), count, io)
				return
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
		}) {
			t.Fatal("session operation failed")
		}
	}
	start(seedDir, port)
	start(downDir, 0)
	if announces.Load() == 0 {
		t.Fatal("no local tracker announce")
	}
	if _, err := os.Stat(filepath.Join(downDir, "sample.bin")); !os.IsNotExist(err) {
		t.Fatal("download used file storage")
	}
}
