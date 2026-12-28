package tools

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// Thumbnail is one image entry from yt-dlp's JSON output.
type Thumbnail struct {
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// VideoInfo is the subset of yt-dlp's JSON metadata MusicLe uses.
type VideoInfo struct {
	ID           string      `json:"id"`
	Title        string      `json:"title"`
	Uploader     string      `json:"uploader"`
	Channel      string      `json:"channel"`
	Artist       string      `json:"artist"`
	Album        string      `json:"album"`
	Track        string      `json:"track"`
	Description  string      `json:"description"`
	Duration     float64     `json:"duration"`
	WebpageURL   string      `json:"webpage_url"`
	UploadDate   string      `json:"upload_date"`
	ReleaseDate  string      `json:"release_date"`
	ISRC         string      `json:"isrc"`
	Thumbnail    string      `json:"thumbnail"`
	Thumbnails   []Thumbnail `json:"thumbnails"`
	ChannelURL   string      `json:"channel_url"`
	UploaderURL  string      `json:"uploader_url"`
	Availability string      `json:"availability"`
	LiveStatus   string      `json:"live_status"`
	IsLive       bool        `json:"is_live"`
}

// BestThumbnail returns the highest-resolution thumbnail URL available.
func (v *VideoInfo) BestThumbnail() string {
	best := v.Thumbnail
	bestArea := 0
	for _, t := range v.Thumbnails {
		area := t.Width * t.Height
		if t.URL != "" && area >= bestArea {
			best = t.URL
			bestArea = area
		}
	}
	if best == "" && v.ID != "" {
		best = "https://i.ytimg.com/vi/" + v.ID + "/hqdefault.jpg"
	}
	return best
}

// PlaylistEntry is one item of a flat playlist listing.
type PlaylistEntry struct {
	ID         string      `json:"id"`
	Title      string      `json:"title"`
	Duration   float64     `json:"duration"`
	Uploader   string      `json:"uploader"`
	Channel    string      `json:"channel"`
	WebpageURL string      `json:"webpage_url"`
	URL        string      `json:"url"`
	Thumbnails []Thumbnail `json:"thumbnails"`
}

// PlaylistInfo is yt-dlp's flat playlist metadata.
type PlaylistInfo struct {
	ID          string          `json:"id"`
	Title       string          `json:"title"`
	Uploader    string          `json:"uploader"`
	Channel     string          `json:"channel"`
	Description string          `json:"description"`
	WebpageURL  string          `json:"webpage_url"`
	Thumbnail   string          `json:"thumbnail"`
	Thumbnails  []Thumbnail     `json:"thumbnails"`
	Entries     []PlaylistEntry `json:"entries"`
}

// BestThumbnail returns the highest-resolution playlist cover URL.
func (p *PlaylistInfo) BestThumbnail() string {
	best := p.Thumbnail
	bestArea := 0
	for _, t := range p.Thumbnails {
		area := t.Width * t.Height
		if t.URL != "" && area >= bestArea {
			best = t.URL
			bestArea = area
		}
	}
	return best
}

// SearchEntry is one result from a yt-dlp ytsearchN query.
type SearchEntry struct {
	ID         string
	Title      string
	Channel    string
	Duration   float64
	Thumbnails []Thumbnail
	WebpageURL string
}

// DownloadedSource describes a single yt-dlp audio download.
type DownloadedSource struct {
	Path   string
	Info   *VideoInfo
	InfoJS string
}

var progressRe = regexp.MustCompile(`download:\s*([0-9]+(?:\.[0-9]+)?)\s*%`)

// ytdlpArgs builds the common deterministic argument prefix.
func ytdlpArgs() ([]string, error) {
	path, err := YtDlpPath()
	if err != nil {
		return nil, err
	}
	args := []string{"--ignore-config", "--no-warnings", "--no-color"}
	if ffDir, ferr := FFmpegDir(); ferr == nil && ffDir != "" {
		args = append(args, "--ffmpeg-location", ffDir)
	}
	if cookies := strings.TrimSpace(os.Getenv("MUSICLE_COOKIES")); cookies != "" {
		if !fileExists(cookies) {
			return nil, fmt.Errorf("MUSICLE_COOKIES dosyasi bulunamadi: %s", cookies)
		}
		args = append(args, "--cookies", cookies)
	}
	_ = path
	return args, nil
}

func runYtDlpCapture(ctx context.Context, args ...string) ([]byte, error) {
	path, err := YtDlpPath()
	if err != nil {
		return nil, err
	}
	prefix, err := ytdlpArgs()
	if err != nil {
		return nil, err
	}
	full := append(prefix, args...)
	cmd := exec.CommandContext(ctx, path, full...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if len(msg) > 2000 {
			msg = msg[:2000] + "..."
		}
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("yt-dlp basarisiz: %s", msg)
	}
	return stdout.Bytes(), nil
}

// DumpVideoInfo fetches full metadata for one video.
func DumpVideoInfo(ctx context.Context, target string) (*VideoInfo, error) {
	raw, err := runYtDlpCapture(ctx, "--dump-single-json", "--no-playlist", "--skip-download", target)
	if err != nil {
		return nil, err
	}
	var v VideoInfo
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, fmt.Errorf("yt-dlp metadata cozulemedi: %w", err)
	}
	return &v, nil
}

// DumpPlaylist fetches playlist metadata and its entries (flat: no per-video
// format extraction, so even huge playlists are quick to enumerate).
func DumpPlaylist(ctx context.Context, target string) (*PlaylistInfo, error) {
	raw, err := runYtDlpCapture(ctx, "--dump-single-json", "--flat-playlist", "--skip-download", target)
	if err != nil {
		return nil, err
	}
	var p PlaylistInfo
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("yt-dlp playlist cozulemedi: %w", err)
	}
	return &p, nil
}

// SearchYouTube asks yt-dlp to run a YouTube search (flat playlist mode) and
// returns the entries. It is used as a fallback when the Go scraper is blocked.
func SearchYouTube(ctx context.Context, query string, limit int) ([]SearchEntry, error) {
	if limit <= 0 {
		limit = 8
	}
	target := fmt.Sprintf("ytsearch%d:%s", limit, query)
	raw, err := runYtDlpCapture(ctx, "--dump-single-json", "--flat-playlist", "--skip-download", target)
	if err != nil {
		return nil, err
	}
	var p PlaylistInfo
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("yt-dlp arama cozulemedi: %w", err)
	}
	out := make([]SearchEntry, 0, len(p.Entries))
	for _, e := range p.Entries {
		ch := e.Uploader
		if ch == "" {
			ch = e.Channel
		}
		out = append(out, SearchEntry{
			ID:         e.ID,
			Title:      e.Title,
			Channel:    ch,
			Duration:   e.Duration,
			Thumbnails: e.Thumbnails,
			WebpageURL: e.WebpageURL,
		})
	}
	return out, nil
}

// DownloadSource downloads the best audio (or best combined stream if audio
// only is unavailable) for one video into tempDir and returns its path plus
// parsed metadata. tempDir must be dedicated to this one download.
func DownloadSource(ctx context.Context, target, tempDir string, progress func(float64)) (*DownloadedSource, error) {
	path, err := YtDlpPath()
	if err != nil {
		return nil, err
	}
	prefix, err := ytdlpArgs()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(tempDir, 0o755); err != nil {
		return nil, err
	}
	args := append(prefix,
		"--newline",
		"--no-playlist",
		"--write-info-json",
		"--retries", "5",
		"--fragment-retries", "5",
		"--socket-timeout", "30",
		"--progress-template", "download:%(progress._percent_str)s",
		"-f", "bestaudio/best",
		"-o", filepath.Join(tempDir, "source.%(ext)s"),
		target,
	)
	cmd := exec.CommandContext(ctx, path, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("yt-dlp baslatilamadi: %w", err)
	}
	lastPct := -1
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		loc := progressRe.FindStringSubmatch(line)
		if len(loc) != 2 {
			continue
		}
		var pct float64
		fmt.Sscanf(loc[1], "%f", &pct)
		if pct < 0 {
			pct = 0
		}
		if pct > 100 {
			pct = 100
		}
		ip := int(pct)
		if ip != lastPct && progress != nil {
			lastPct = ip
			progress(pct)
		}
	}
	waitErr := cmd.Wait()
	if waitErr != nil {
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > 2000 {
			msg = msg[:2000] + "..."
		}
		if msg == "" {
			msg = waitErr.Error()
		}
		return nil, fmt.Errorf("yt-dlp indirme basarisiz: %s", msg)
	}

	entries, err := os.ReadDir(tempDir)
	if err != nil {
		return nil, err
	}
	var infoPath, mediaPath string
	var mediaSize int64
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasSuffix(name, ".info.json") {
			infoPath = filepath.Join(tempDir, name)
			continue
		}
		if strings.HasSuffix(name, ".part") || strings.HasSuffix(name, ".ytdl") || strings.HasSuffix(name, ".temp") {
			continue
		}
		if !strings.HasPrefix(name, "source.") {
			continue
		}
		if st, serr := e.Info(); serr == nil && st.Size() > mediaSize {
			mediaSize = st.Size()
			mediaPath = filepath.Join(tempDir, name)
		}
	}
	if mediaPath == "" {
		return nil, fmt.Errorf("yt-dlp medya dosyasi uretmedi")
	}
	if progress != nil {
		progress(100)
	}
	var info VideoInfo
	if infoPath != "" {
		if raw, rerr := os.ReadFile(infoPath); rerr == nil {
			_ = json.Unmarshal(raw, &info)
		}
	}
	return &DownloadedSource{Path: mediaPath, Info: &info, InfoJS: infoPath}, nil
}
