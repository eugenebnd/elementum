package bittorrent

import (
	lt "github.com/ElementumOrg/libtorrent-go"
	"github.com/elgatito/elementum/config"
	"os"
	"path/filepath"
	"testing"
)

func TestRamIOReload(t *testing.T) {
	c := config.Get()
	old := c.ProfilePath
	defer func() { c.ProfilePath = old }()
	c.ProfilePath = t.TempDir()
	if err := os.WriteFile(filepath.Join(c.ProfilePath, "libtorrent.config"), []byte("aio_threads=6\nupload_rate_limit=185000\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []int{config.StorageMemory, config.StorageFile} {
		s := &Service{config: &config.Configuration{DownloadStorage: mode, UseLibtorrentConfig: true}}
		s.q = NewQueue(s)
		for i := range 2 {
			pack := testSettings(0)
			pack.SetInt("aio_threads", 4)
			if !s.setSessionSettings(pack) {
				t.Fatal("session creation or reload failed")
			}
			s.applyCustomSettings()
			if !s.withSession(func(h lt.SessionHandle) {
				p := h.GetSettings()
				defer lt.DeleteSettingsPack(p)
				want := 6
				if mode == config.StorageMemory {
					want = 0
				}
				got := p.GetInt("aio_threads")
				if got != want || p.GetInt("upload_rate_limit") != 185000 {
					t.Fatalf("mode %d round %d: aio=%d expected %d; upload=%d", mode, i, got, want, p.GetInt("upload_rate_limit"))
				}
				t.Logf("storage=%d round=%d effective aio_threads=%d", mode, i, got)
			}) {
				t.Fatal("readback failed")
			}
		}
		s.Closer.Set()
		s.CloseSession()
	}
}
