package tools

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/dhowden/tag"
)

func supportedPlatform() bool {
	return (runtime.GOOS == "linux" || runtime.GOOS == "windows") &&
		(runtime.GOARCH == "amd64" || runtime.GOARCH == "arm64")
}

func isolateCache(t *testing.T) {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", tmp)
	t.Setenv("LOCALAPPDATA", tmp)
	t.Setenv("MUSICLE_FFMPEG", "")
	t.Setenv("MUSICLE_YTDLP", "")
	// Reset the process-wide resolution cache between tests.
	resolveMu.Lock()
	resolved = map[string]string{}
	resolveMu.Unlock()
}

func TestBundledToolsExtractAndRun(t *testing.T) {
	if !supportedPlatform() {
		t.Skip("platform icin gomulu arac yok")
	}
	isolateCache(t)

	ff, err := FFmpegPath()
	if err != nil {
		t.Fatalf("FFmpegPath: %v", err)
	}
	out, err := exec.Command(ff, "-version").CombinedOutput()
	if err != nil {
		t.Fatalf("ffmpeg -version: %v\n%s", err, out)
	}
	if !bytes.Contains(out, []byte("ffmpeg version")) {
		t.Fatalf("beklenmeyen ffmpeg cikti: %s", out)
	}
	// Second call must reuse the extracted cache without error.
	ff2, err := FFmpegPath()
	if err != nil || ff2 != ff {
		t.Fatalf("cache yeniden kullanilmadi: %q vs %q (%v)", ff, ff2, err)
	}

	yt, err := YtDlpPath()
	if err != nil {
		t.Fatalf("YtDlpPath: %v", err)
	}
	vout, err := exec.Command(yt, "--version").CombinedOutput()
	if err != nil {
		t.Fatalf("yt-dlp --version: %v\n%s", err, vout)
	}
	if strings.TrimSpace(string(vout)) != ytDlpVersion {
		t.Fatalf("yt-dlp surumu = %q, beklenen %q", strings.TrimSpace(string(vout)), ytDlpVersion)
	}
}

func writeSineWAV(path string) error {
	const (
		sampleRate = 44100
		seconds    = 1
		channels   = 2
		bits       = 16
	)
	samples := sampleRate * seconds
	dataSize := samples * channels * (bits / 8)
	var b bytes.Buffer
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, uint32(36+dataSize))
	b.WriteString("WAVEfmt ")
	binary.Write(&b, binary.LittleEndian, uint32(16))
	binary.Write(&b, binary.LittleEndian, uint16(1))
	binary.Write(&b, binary.LittleEndian, uint16(channels))
	binary.Write(&b, binary.LittleEndian, uint32(sampleRate))
	binary.Write(&b, binary.LittleEndian, uint32(sampleRate*channels*bits/8))
	binary.Write(&b, binary.LittleEndian, uint16(channels*bits/8))
	binary.Write(&b, binary.LittleEndian, uint16(bits))
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, uint32(dataSize))
	for i := 0; i < samples; i++ {
		// Simple sine wave at 440 Hz, low amplitude.
		phase := 2 * 3.14159265 * 440 * float64(i) / sampleRate
		v := int16(3000 * sinApprox(phase))
		for c := 0; c < channels; c++ {
			binary.Write(&b, binary.LittleEndian, v)
		}
	}
	return os.WriteFile(path, b.Bytes(), 0o644)
}

func sinApprox(x float64) float64 {
	// Keep tests dependency-free; Taylor series around 0 after range reduction.
	for x > 3.14159265 {
		x -= 2 * 3.14159265
	}
	for x < -3.14159265 {
		x += 2 * 3.14159265
	}
	term, sum := x, x
	x2 := x * x
	for n := 1; n < 12; n++ {
		term *= -x2 / float64((2*n)*(2*n+1))
		sum += term
	}
	return sum
}

func TestConvertToMP3TagsAndValidates(t *testing.T) {
	if !supportedPlatform() {
		t.Skip("platform icin gomulu arac yok")
	}
	isolateCache(t)
	dir := t.TempDir()
	wav := filepath.Join(dir, "in.wav")
	if err := writeSineWAV(wav); err != nil {
		t.Fatal(err)
	}
	mp3 := filepath.Join(dir, "out.mp3")
	var sawProgress bool
	if err := ConvertToMP3(context.Background(), wav, mp3, 1.0, func(p float64) {
		if p >= 0 && p <= 100 {
			sawProgress = true
		}
	}); err != nil {
		t.Fatalf("ConvertToMP3: %v", err)
	}
	if !sawProgress {
		t.Error("progress callback cagrilmadi")
	}
	// Minimal 1x1 PNG so APIC gets embedded.
	cover := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	if err := WriteMP3Tags(mp3, TagData{
		Title:     "Test Sarki",
		Artist:    "Test Sanatci",
		Album:     "Test Album",
		Track:     "2",
		Year:      "2026",
		Source:    "https://example.com/watch?v=test",
		Cover:     cover,
		CoverMIME: "image/png",
	}); err != nil {
		t.Fatalf("WriteMP3Tags: %v", err)
	}
	if err := ValidateAudio(context.Background(), mp3); err != nil {
		t.Fatalf("ValidateAudio: %v", err)
	}
	f, err := os.Open(mp3)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	meta, err := tag.ReadFrom(f)
	if err != nil {
		t.Fatalf("tag.ReadFrom: %v", err)
	}
	if meta.Title() != "Test Sarki" || meta.Artist() != "Test Sanatci" || meta.Album() != "Test Album" {
		t.Errorf("etiketler hatali: title=%q artist=%q album=%q", meta.Title(), meta.Artist(), meta.Album())
	}
	if meta.Picture() == nil {
		t.Error("kapak resmi gomulu degil")
	}
	raw, _ := os.ReadFile(mp3)
	if !bytes.HasPrefix(raw, []byte("ID3")) || !bytes.Contains(raw, []byte("APIC")) {
		t.Error("MP3 ID3/APIC basligi tasimiyor")
	}
}
