package main

import (
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"MusicLe/state"
	"MusicLe/ui"
)

// TestRenderScreenshotViews writes the real, unmodified View() output of the
// application to ANSI text files for scripts/make_screenshots.py. It only runs
// when MUSICLE_SCREENSHOT_DIR is set; normal `go test` runs skip it.
func TestRenderScreenshotViews(t *testing.T) {
	outDir := os.Getenv("MUSICLE_SCREENSHOT_DIR")
	if outDir == "" {
		t.Skip("MUSICLE_SCREENSHOT_DIR not set")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}

	lipgloss.SetColorProfile(termenv.TrueColor)

	state.Current.Language = state.LangEnglish
	state.Current.Theme = "green"
	state.Current.SpectrumPalette = "RGB"
	state.Current.NetworkOnline = true
	state.Current.ConfigDir = t.TempDir()
	state.Current.RootDir = t.TempDir()

	ui.InitStyles()
	ui.ApplyTheme("green")
	ui.SetSpectrumPalette("RGB")

	profile, _ := demoLibrary()
	state.Current.Profiles = []state.Profile{profile}
	state.Current.CurrentProfile = &state.Current.Profiles[0]
	state.Current.CurrentPlaylist = &state.Current.CurrentProfile.Playlists[0]

	ps := &state.Current.Player
	ps.CurrentSong = &state.Current.CurrentPlaylist.Songs[2]
	ps.IsPlaying = true
	ps.IsPaused = false
	ps.Position = 103
	ps.Duration = 218
	ps.Volume = 0.7
	ps.Format = "MP3"
	ps.SampleRate = 48000
	ps.Bitrate = 320
	ps.AudioLevelL = 0.72
	ps.AudioLevelR = 0.64
	ps.Spectrum = [17]float64{0.22, 0.38, 0.55, 0.71, 0.62, 0.83, 0.47, 0.66, 0.74, 0.58, 0.69, 0.51, 0.78, 0.61, 0.44, 0.57, 0.35}

	m := NewMainModel()
	m.showLangModal = false
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 34})

	m.view = ViewHome
	m.activeNav = "home"
	m.home.focusIdx = 6
	m.home.sectionFocus = 2
	m.home.songFocusIdx = 2
	m.home.songActionFocus = -1
	m.home.fadeLevel = 1
	m.home.smoothBands = ps.Spectrum
	m.home.logLines = []string{
		"> 20:41:02 Library loaded: 10 songs",
		"v 20:41:03 Playing: Resonance - HOME",
		"> 20:41:04 Spectrum palette: RGB",
		"> 20:41:05 Profile: Demo Listener",
	}
	m.home.coverPath = ps.CurrentSong.FilePath
	m.home.coverImg = demoCover()
	writeView(t, outDir, "home.ansi", m.View())

	m.view = ViewDownloads
	m.activeNav = "downloads"
	m.downloads.Init()
	m.downloads.sectionIdx = dlSectionMusic
	m.downloads.focusIdx = 0
	m.downloads.musicInput.SetValue("https://open.spotify.com/track/6dGnYIeXmHdcikdzNNDMm2")
	for _, entry := range []struct{ level, msg string }{
		{"info", "Spotify track resolved"},
		{"ok", "Saved: Resonance.mp3"},
		{"info", "MP3 320 kbps, 48 kHz"},
		{"ok", "Cover art embedded"},
		{"ok", "Added to Night Drive"},
		{"info", "Playlist: 24 tracks"},
		{"ok", "Saved: Nightcall.mp3"},
		{"ok", "Saved: A Real Hero"},
	} {
		m.downloads.addLog(entry.level, entry.msg)
	}
	writeView(t, outDir, "downloads.ansi", m.View())
}

func writeView(t *testing.T, dir, name, view string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(view), 0o644); err != nil {
		t.Fatal(err)
	}
	fmt.Printf("wrote %s (%d bytes)\n", path, len(view))
}

func demoLibrary() (state.Profile, state.Playlist) {
	songs := []state.Song{
		{Filename: "midnight-city.mp3", Title: "Midnight City", Artist: "M83", Duration: "04:03", DateAdded: "2025-11-02"},
		{Filename: "nightcall.mp3", Title: "Nightcall", Artist: "Kavinsky", Duration: "04:18", DateAdded: "2025-11-02"},
		{Filename: "resonance.mp3", Title: "Resonance", Artist: "HOME", Duration: "03:38", DateAdded: "2025-11-02"},
		{Filename: "sunset.mp3", Title: "Sunset", Artist: "The Midnight", Duration: "05:14", DateAdded: "2025-11-02"},
		{Filename: "a-real-hero.mp3", Title: "A Real Hero", Artist: "College", Duration: "04:27", DateAdded: "2025-11-03"},
		{Filename: "odd-look.mp3", Title: "Odd Look", Artist: "Kavinsky", Duration: "04:08", DateAdded: "2025-11-03"},
		{Filename: "bloom.mp3", Title: "Bloom", Artist: "ODESZA", Duration: "03:41", DateAdded: "2025-11-03"},
		{Filename: "genesis.mp3", Title: "Genesis", Artist: "Grimes", Duration: "04:16", DateAdded: "2025-11-04"},
		{Filename: "runaway.mp3", Title: "Runaway", Artist: "Electric Youth", Duration: "04:51", DateAdded: "2025-11-04"},
		{Filename: "tech-noir.mp3", Title: "Tech Noir", Artist: "Gunship", Duration: "04:57", DateAdded: "2025-11-04"},
	}
	for i := range songs {
		songs[i].FilePath = "/demo/music/profiles/demo/playlists/night-drive/" + songs[i].Filename
		songs[i].Source = "https://open.spotify.com/track/demo" + fmt.Sprint(i+1)
	}
	playlist := state.Playlist{
		FolderName: "night-drive",
		Name:       "Night Drive",
		Bio:        "Synthwave and late-night electronics",
		CreatedAt:  "2025-11-02 21:40",
		Songs:      songs,
	}
	profile := state.Profile{
		FolderName:  "demo",
		DisplayName: "Demo Listener",
		Bio:         "A small reference library",
		Language:    state.LangEnglish,
		Playlists:   []state.Playlist{playlist},
	}
	return profile, playlist
}

// demoCover builds a deterministic abstract cover so the real cover-art
// renderer has representative artwork to draw.
func demoCover() image.Image {
	const size = 320
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			fx := float64(x) / size
			fy := float64(y) / size
			r := uint8(30 + 190*fx)
			g := uint8(20 + 90*fy)
			b := uint8(90 + 120*(1-fx)*fy)
			if (x/20+y/20)%2 == 0 {
				r = uint8(float64(r) * 0.82)
				b = uint8(float64(b) * 0.9)
			}
			img.Set(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
		}
	}
	return img
}
