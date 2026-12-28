package downloader

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	tdyt "MusicLe/internal/td/youtube"
)

func TestTagTitle(t *testing.T) {
	cases := []struct{ artist, title, want string }{
		{"Rick Astley", "Rick Astley - Never Gonna Give You Up", "Never Gonna Give You Up"},
		{"jawed", "Me at the zoo", "Me at the zoo"},
		{"Artist", "Artist: Song", "Song"},
		{"", "Title", "Title"},
	}
	for _, c := range cases {
		if got := tagTitle(c.artist, c.title); got != c.want {
			t.Errorf("tagTitle(%q,%q) = %q, want %q", c.artist, c.title, got, c.want)
		}
	}
}

func TestVideoIDFromTarget(t *testing.T) {
	if got := videoIDFromTarget("https://www.youtube.com/watch?v=jNQXAC9IVRw"); got != "jNQXAC9IVRw" {
		t.Errorf("videoID = %q", got)
	}
	if got := videoIDFromTarget("https://youtu.be/dQw4w9WgXcQ"); got != "dQw4w9WgXcQ" {
		t.Errorf("videoID = %q", got)
	}
	if got := videoIDFromTarget("https://www.youtube.com/playlist?list=PL1234567890abcdef"); got != "" {
		t.Errorf("playlist videoID = %q", got)
	}
}

func TestMergeMetaPrefersOverride(t *testing.T) {
	ov := &TrackMeta{Title: "Sarki", Artist: "Sanatci", Album: "Album", DurationSec: 123}
	m := mergeMeta(ov, nil, "https://www.youtube.com/watch?v=jNQXAC9IVRw")
	if m.Title != "Sarki" || m.Artist != "Sanatci" || m.Album != "Album" || m.DurationSec != 123 {
		t.Fatalf("override korunmadi: %+v", m)
	}
	if m.VideoID != "jNQXAC9IVRw" {
		t.Errorf("videoid = %q", m.VideoID)
	}
}

func TestIntegrationYouTubeSingle(t *testing.T) {
	if os.Getenv("MUSICLE_INTEGRATION") == "" {
		t.Skip("MUSICLE_INTEGRATION=1 ile ag testleri calisir")
	}
	dir := t.TempDir()
	var lastPct int
	res, err := DownloadYouTubeVideo(context.Background(), "https://www.youtube.com/watch?v=dQw4w9WgXcQ", dir, nil, false, func(pct int, msg string) {
		lastPct = pct
	})
	if err != nil {
		t.Fatalf("DownloadYouTubeVideo: %v", err)
	}
	if lastPct != 100 {
		t.Errorf("son progress = %d, beklenen 100", lastPct)
	}
	if res == nil || res.File == "" {
		t.Fatal("indirme sonucu bos")
	}
	if filepath.Ext(res.File) != ".mp3" {
		t.Fatalf("uzanti .mp3 degil: %s", res.File)
	}
	st, err := os.Stat(res.File)
	if err != nil || st.Size() < 50_000 {
		t.Fatalf("dosya gecersiz: %v %v", st, err)
	}
	raw, _ := os.ReadFile(res.File)
	if string(raw[:3]) != "ID3" {
		t.Errorf("ID3 basligi yok")
	}
	if res.Meta.Title == "" || res.Meta.Artist == "" {
		t.Errorf("metadata eksik: %+v", res.Meta)
	}
	if res.Meta.VideoID != "dQw4w9WgXcQ" {
		t.Errorf("beklenmeyen video: %q", res.Meta.VideoID)
	}
}

func TestIntegrationYouTubePlaylist(t *testing.T) {
	if os.Getenv("MUSICLE_INTEGRATION") == "" {
		t.Skip("MUSICLE_INTEGRATION=1 ile ag testleri calisir")
	}
	dir := t.TempDir()
	// Single-video playlist using a widely reachable video; works on GitHub
	// Actions runners too (where YouTube blocks most other videos by IP).
	results, failures, err := DownloadYouTubePlaylist(context.Background(), "https://www.youtube.com/playlist?list=PL_V9bKH3dlaMxq5tzFD3jPMGxRt-JWuAe", dir, nil)
	if err != nil {
		t.Fatalf("DownloadYouTubePlaylist: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("hic dosya indirilmedi")
	}
	for _, r := range results {
		if _, err := os.Stat(r.File); err != nil {
			t.Errorf("dosya yok: %s (%v)", r.File, err)
		}
	}
	t.Logf("indirilen=%d atlanan/hatali=%d", len(results), len(failures))
}

func TestSearchAndPick(t *testing.T) {
	if os.Getenv("MUSICLE_INTEGRATION") == "" {
		t.Skip("MUSICLE_INTEGRATION=1 ile ag testleri calisir")
	}
	res, err := SearchAndPick(context.Background(), "Never Gonna Give You Up", "Rick Astley", 213)
	if err != nil {
		t.Fatalf("SearchAndPick: %v", err)
	}
	if res == nil || len(res.VideoID) != 11 {
		t.Fatalf("gecersiz sonuc: %+v", res)
	}
	if tdyt.Classify(res.URL()).Kind != tdyt.KindVideo {
		t.Errorf("URL gecerli video degil: %s", res.URL())
	}
}

func TestIntegrationSpotifyTrackDownload(t *testing.T) {
	if os.Getenv("MUSICLE_INTEGRATION") == "" {
		t.Skip("MUSICLE_INTEGRATION=1 ile ag testleri calisir")
	}
	dir := t.TempDir()
	meta := TrackMeta{
		Title:       "Never Gonna Give You Up",
		Artist:      "Rick Astley",
		Album:       "Whenever You Need Somebody",
		DurationSec: 213,
		Source:      "https://open.spotify.com/track/4uLU6hMCjMI75M1A2tKUQC",
	}
	res, err := DownloadSpotifyTrack(context.Background(), meta, dir, nil)
	if err != nil {
		t.Fatalf("DownloadSpotifyTrack: %v", err)
	}
	if res == nil || res.File == "" {
		t.Fatal("bos sonuc")
	}
	if filepath.Base(res.File) == "" {
		t.Fatal("dosya adi bos")
	}
	raw, _ := os.ReadFile(res.File)
	if string(raw[:3]) != "ID3" {
		t.Error("ID3 yok")
	}
}
