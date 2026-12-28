package playlist

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFetchSpotifyPlaylistMetadata(t *testing.T) {
	if os.Getenv("MUSICLE_INTEGRATION") == "" {
		t.Skip("MUSICLE_INTEGRATION=1 ile ag testleri calisir")
	}
	name, entries, err := FetchSpotifyPlaylist("https://open.spotify.com/playlist/2mmFNo9KVR18DoQjVN7Fny")
	if err != nil {
		t.Fatalf("FetchSpotifyPlaylist: %v", err)
	}
	if name == "" {
		t.Error("playlist adi bos")
	}
	if len(entries) != 2 {
		t.Fatalf("beklenen 2 sarki, gelen %d", len(entries))
	}
	for i, e := range entries {
		if e.Title == "" || e.Artist == "" {
			t.Errorf("entry %d metadata eksik: %+v", i, e)
		}
		if e.Index != i+1 {
			t.Errorf("entry %d Index=%d", i, e.Index)
		}
	}
}

func TestIntegrationDownloadSpotifyPlaylist(t *testing.T) {
	if os.Getenv("MUSICLE_INTEGRATION") == "" {
		t.Skip("MUSICLE_INTEGRATION=1 ile ag testleri calisir")
	}
	dir := t.TempDir()
	// Two-song playlist; the Rick Astley track is reachable from CI runners
	// too, so at least one file must always succeed.
	files, err := DownloadSpotifyPlaylist("https://open.spotify.com/playlist/2RP0kcydlI4HVKVrzL9cBH", dir, func(pct int, msg string) {
		t.Logf("%3d%% %s", pct, msg)
	})
	if err != nil {
		t.Fatalf("DownloadSpotifyPlaylist: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("hic dosya indirilmedi")
	}
	t.Logf("indirilen dosya sayisi: %d", len(files))
	for _, f := range files {
		if filepath.Ext(f) != ".mp3" {
			t.Errorf("uzanti .mp3 degil: %s", filepath.Base(f))
		}
		st, err := os.Stat(f)
		if err != nil {
			t.Errorf("dosya yok: %s (%v)", f, err)
			continue
		}
		if st.Size() < 500_000 {
			t.Errorf("dosya supheli kucuk: %s (%d bayt)", filepath.Base(f), st.Size())
		}
		raw, _ := os.ReadFile(f)
		if len(raw) < 3 || string(raw[:3]) != "ID3" {
			t.Errorf("ID3 basligi yok: %s", filepath.Base(f))
		}
	}
}

func TestIntegrationDownloadSpotifyAlbum(t *testing.T) {
	if os.Getenv("MUSICLE_INTEGRATION") == "" {
		t.Skip("MUSICLE_INTEGRATION=1 ile ag testleri calisir")
	}
	dir := t.TempDir()
	files, err := DownloadSpotifyPlaylist("https://open.spotify.com/album/5ipSxympaMW3maBRsJedxs", dir, func(pct int, msg string) {
		t.Logf("%3d%% %s", pct, msg)
	})
	if err != nil {
		t.Fatalf("DownloadSpotifyPlaylist (album): %v", err)
	}
	if len(files) != 1 {
		t.Fatalf("beklenen 1 dosya, gelen %d (%v)", len(files), files)
	}
	if _, err := os.Stat(files[0]); err != nil {
		t.Fatalf("dosya yok: %v", err)
	}
}
