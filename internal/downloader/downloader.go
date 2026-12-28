// Package downloader is MusicLe's unified download pipeline. yt-dlp is the
// primary extractor/downloader and the bundled FFmpeg converts audio to MP3;
// the pure-Go engine remains as a fallback.
package downloader

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	tddl "MusicLe/internal/td/download"
	tdyt "MusicLe/internal/td/youtube"
	"MusicLe/internal/tools"
)

// TrackMeta carries the metadata written to ID3 tags and the file name.
type TrackMeta struct {
	Title       string
	Artist      string
	Album       string
	DurationSec float64
	Thumbnail   string
	Playlist    string
	TrackNum    int
	Source      string
	ISRC        string
	Year        string
	VideoID     string
}

// Result describes one successfully downloaded/verified file.
type Result struct {
	File     string
	Meta     TrackMeta
	VideoID  string
	Engine   string // yt-dlp+ffmpeg, go-fallback, existing
	Duration float64
}

// PlaylistFailure describes one skipped/failed playlist entry.
type PlaylistFailure struct {
	Index int
	Title string
	URL   string
	Err   error
}

var coverClient = &http.Client{Timeout: 25 * time.Second}

func fileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

func callProgress(progress func(int, string), pct int, msg string) {
	if progress == nil {
		return
	}
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	progress(pct, msg)
}

// DownloadYouTube handles a single YouTube video/URL or a playlist URL.
func DownloadYouTube(ctx context.Context, input, outDir string, progress func(int, string)) error {
	target := tdyt.Classify(input)
	switch target.Kind {
	case tdyt.KindPlaylist:
		_, failures, err := DownloadYouTubePlaylist(ctx, input, outDir, progress)
		if err != nil {
			return err
		}
		if len(failures) > 0 && progress != nil {
			progress(100, fmt.Sprintf("Completed with %d skipped/failed item(s)", len(failures)))
		}
		return nil
	case tdyt.KindVideo:
		_, err := DownloadYouTubeVideo(ctx, input, outDir, nil, false, progress)
		return err
	default:
		// Keep the historic behaviour: free text is resolved through search.
		_, err := DownloadYouTubeVideo(ctx, input, outDir, nil, false, progress)
		return err
	}
}

// DownloadYouTubeVideo downloads one video to MP3. It uses yt-dlp + FFmpeg
// first and falls back to the pure-Go engine if the primary path fails.
func DownloadYouTubeVideo(ctx context.Context, target, outDir string, override *TrackMeta, skipExisting bool, progress func(int, string)) (*Result, error) {
	if target == "" {
		return nil, fmt.Errorf("bos indirme adresi")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, err
	}
	callProgress(progress, 0, "Downloading audio... 0%")

	// If we already know enough metadata to predict the file name, skip an
	// existing download before touching the network.
	predictedID := ""
	if override != nil {
		predictedID = override.VideoID
	}
	if predictedID == "" {
		if t := tdyt.Classify(target); t.Kind == tdyt.KindVideo {
			predictedID = t.VideoID
		}
	}
	if skipExisting && override != nil && override.Title != "" && override.Artist != "" && predictedID != "" {
		m := *override
		m.VideoID = predictedID
		final := filepath.Join(outDir, tddl.BuildFileName(m.Artist, m.Title, predictedID, "mp3"))
		if fileExists(final) {
			callProgress(progress, 100, "Already downloaded: "+filepath.Base(final))
			return &Result{File: final, Meta: m, VideoID: predictedID, Engine: "existing", Duration: m.DurationSec}, nil
		}
	}

	var primaryErr error
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			callProgress(progress, 0, "Retrying download...")
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(2 * time.Second):
			}
		}
		res, err := downloadViaYtDlp(ctx, target, outDir, override, skipExisting, progress)
		if err == nil && res != nil {
			return res, nil
		}
		primaryErr = err
	}

	fb, ferr := downloadViaGoFallback(ctx, target, outDir, override, skipExisting, progress)
	if ferr == nil && fb != nil {
		return fb, nil
	}
	if primaryErr != nil && ferr != nil {
		return nil, fmt.Errorf("yt-dlp yolu: %v; Go yedek yolu: %v", primaryErr, ferr)
	}
	if primaryErr != nil {
		return nil, primaryErr
	}
	return nil, ferr
}

func downloadViaYtDlp(ctx context.Context, target, outDir string, override *TrackMeta, skipExisting bool, progress func(int, string)) (*Result, error) {
	tempDir, err := os.MkdirTemp("", "musicle-dl-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tempDir)

	dl, err := tools.DownloadSource(ctx, target, tempDir, func(p float64) {
		callProgress(progress, int(p*0.68), fmt.Sprintf("Downloading audio... %d%%", int(p)))
	})
	if err != nil {
		return nil, err
	}
	info := dl.Info
	if info == nil {
		info = &tools.VideoInfo{}
	}
	meta := mergeMeta(override, info, target)
	if meta.VideoID == "" {
		meta.VideoID = videoIDFromTarget(target)
	}
	finalName := tddl.BuildFileName(meta.Artist, meta.Title, meta.VideoID, "mp3")
	finalPath := filepath.Join(outDir, finalName)
	if skipExisting && fileExists(finalPath) {
		callProgress(progress, 100, "Already downloaded: "+finalName)
		return &Result{File: finalPath, Meta: meta, VideoID: meta.VideoID, Engine: "existing", Duration: meta.DurationSec}, nil
	}

	tmpMP3 := filepath.Join(tempDir, "output.mp3")
	callProgress(progress, 70, "Converting to MP3... 0%")
	if err := tools.ConvertToMP3(ctx, dl.Path, tmpMP3, meta.DurationSec, func(p float64) {
		callProgress(progress, 70+int(p*0.20), fmt.Sprintf("Converting to MP3... %d%%", int(p)))
	}); err != nil {
		return nil, err
	}

	callProgress(progress, 91, "Writing tags and cover...")
	cover, mime := fetchCover(ctx, meta.Thumbnail)
	tags := tools.TagData{
		Title:     tagTitle(meta.Artist, meta.Title),
		Artist:    meta.Artist,
		Album:     meta.Album,
		Year:      meta.Year,
		ISRC:      meta.ISRC,
		Source:    meta.Source,
		Comment:   meta.Playlist,
		Cover:     cover,
		CoverMIME: mime,
	}
	if meta.TrackNum > 0 {
		tags.Track = strconv.Itoa(meta.TrackNum)
	}
	if err := tools.WriteMP3Tags(tmpMP3, tags); err != nil {
		return nil, fmt.Errorf("ID3 etiketi yazilamadi: %w", err)
	}
	if err := tools.ValidateAudio(ctx, tmpMP3); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, err
	}
	if err := os.Remove(finalPath); err != nil && !os.IsNotExist(err) && !skipExisting {
		// Best effort on Windows when overwriting; the rename below decides.
	}
	if err := os.Rename(tmpMP3, finalPath); err != nil {
		// Cross-device move (temp dir on another filesystem) or Windows rename
		// failure: copy then remove.
		if cerr := copyFile(tmpMP3, finalPath); cerr != nil {
			return nil, fmt.Errorf("dosya kutuphaneye tasinamadi: %w", cerr)
		}
		_ = os.Remove(tmpMP3)
	}
	callProgress(progress, 100, "Done: "+finalName)
	return &Result{File: finalPath, Meta: meta, VideoID: meta.VideoID, Engine: "yt-dlp+ffmpeg", Duration: meta.DurationSec}, nil
}

func downloadViaGoFallback(ctx context.Context, target, outDir string, override *TrackMeta, skipExisting bool, progress func(int, string)) (*Result, error) {
	tddl.SetMP3Output(true)
	tempDir, err := os.MkdirTemp("", "musicle-go-dl-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tempDir)
	playlist := ""
	trackNum := 0
	if override != nil {
		playlist, trackNum = override.Playlist, override.TrackNum
	}
	ti, filePath, err := tddl.DownloadYouTube(ctx, target, tempDir, playlist, trackNum, func(p float64) {
		phase := "Downloading audio..."
		if p >= tddl.EncodeProgressStart {
			phase = "Converting to MP3..."
		}
		callProgress(progress, int(p), fmt.Sprintf("%s %d%%", phase, int(p)))
	})
	if err != nil {
		return nil, err
	}
	if override == nil {
		meta := TrackMeta{
			Title:       ti.Title,
			Artist:      ti.Artist,
			Album:       ti.Album,
			DurationSec: float64(ti.DurationSec),
			Playlist:    playlist,
			TrackNum:    trackNum,
			Source:      ti.StreamURL,
			VideoID:     ti.Source,
		}
		if meta.VideoID == "" {
			meta.VideoID = videoIDFromTarget(target)
		}
		if meta.Artist == "" {
			meta.Artist = "Unknown"
		}
		final := filepath.Join(outDir, tddl.BuildFileName(meta.Artist, meta.Title, meta.VideoID, "mp3"))
		if skipExisting && fileExists(final) {
			callProgress(progress, 100, "Already downloaded: "+filepath.Base(final))
			return &Result{File: final, Meta: meta, VideoID: meta.VideoID, Engine: "existing", Duration: meta.DurationSec}, nil
		}
		if err := moveFile(filePath, final); err != nil {
			return nil, err
		}
		callProgress(progress, 100, "Done: "+filepath.Base(final))
		return &Result{File: final, Meta: meta, VideoID: meta.VideoID, Engine: "go-fallback", Duration: meta.DurationSec}, nil
	}

	info := &tools.VideoInfo{
		ID:         ti.Source,
		Title:      ti.Title,
		Uploader:   ti.Artist,
		Duration:   float64(ti.DurationSec),
		WebpageURL: ti.StreamURL,
		Thumbnail:  ti.Thumbnail,
	}
	meta := mergeMeta(override, info, target)
	if meta.VideoID == "" {
		meta.VideoID = videoIDFromTarget(target)
	}
	final := filepath.Join(outDir, tddl.BuildFileName(meta.Artist, meta.Title, meta.VideoID, "mp3"))
	if skipExisting && fileExists(final) {
		callProgress(progress, 100, "Already downloaded: "+filepath.Base(final))
		return &Result{File: final, Meta: meta, VideoID: meta.VideoID, Engine: "existing", Duration: meta.DurationSec}, nil
	}
	cover, mime := fetchCover(ctx, meta.Thumbnail)
	tags := tools.TagData{
		Title:     tagTitle(meta.Artist, meta.Title),
		Artist:    meta.Artist,
		Album:     meta.Album,
		Year:      meta.Year,
		ISRC:      meta.ISRC,
		Source:    meta.Source,
		Comment:   meta.Playlist,
		Cover:     cover,
		CoverMIME: mime,
	}
	if meta.TrackNum > 0 {
		tags.Track = strconv.Itoa(meta.TrackNum)
	}
	if err := tools.WriteMP3Tags(filePath, tags); err != nil {
		return nil, fmt.Errorf("Go yedek etiketi yazilamadi: %w", err)
	}
	if tools.FFmpegAvailable() {
		if err := tools.ValidateAudio(ctx, filePath); err != nil {
			return nil, err
		}
	}
	if err := moveFile(filePath, final); err != nil {
		return nil, err
	}
	callProgress(progress, 100, "Done: "+filepath.Base(final))
	return &Result{File: final, Meta: meta, VideoID: meta.VideoID, Engine: "go-fallback", Duration: meta.DurationSec}, nil
}

// DownloadYouTubePlaylist enumerates a playlist and downloads entries with a
// bounded worker pool. Individual failures are collected instead of aborting
// the whole playlist.
func DownloadYouTubePlaylist(ctx context.Context, input, outDir string, progress func(int, string)) ([]Result, []PlaylistFailure, error) {
	callProgress(progress, 0, "Playlist bilgisi aliniyor...")
	pl, err := tools.DumpPlaylist(ctx, input)
	if err != nil {
		return nil, nil, fmt.Errorf("playlist bilgisi alinamadi: %w", err)
	}
	entries := make([]tools.PlaylistEntry, 0, len(pl.Entries))
	for _, e := range pl.Entries {
		if e.ID == "" {
			continue
		}
		entries = append(entries, e)
	}
	total := len(entries)
	if total == 0 {
		return nil, nil, fmt.Errorf("playlist bos veya oynatilabilir video yok")
	}
	results := make([]*Result, total)
	failures := make([]*PlaylistFailure, total)
	workers := 2
	if total < workers {
		workers = total
	}
	jobs := make(chan int)
	var wg sync.WaitGroup
	var mu sync.Mutex
	completed := 0
	emit := func(pct int, msg string) {
		mu.Lock()
		defer mu.Unlock()
		callProgress(progress, pct, msg)
	}
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				e := entries[idx]
				title := e.Title
				if title == "" {
					title = e.ID
				}
				url := "https://www.youtube.com/watch?v=" + e.ID
				artist := e.Uploader
				if artist == "" {
					artist = e.Channel
				}
				meta := &TrackMeta{
					Title:       e.Title,
					Artist:      artist,
					DurationSec: e.Duration,
					Playlist:    pl.Title,
					TrackNum:    idx + 1,
					Source:      url,
					VideoID:     e.ID,
				}
				// Only override title/artist when the flat entry actually has
				// them; otherwise full yt-dlp metadata fills the gaps.
				if meta.Title == "" {
					meta.Title = ""
				}
				if meta.Artist == "" {
					meta.Artist = ""
				}
				itemProgress := func(p int, msg string) {
					emit(p, fmt.Sprintf("[%d/%d] %s... %d%%", idx+1, total, title, p))
				}
				res, derr := DownloadYouTubeVideo(ctx, url, outDir, meta, true, itemProgress)
				mu.Lock()
				if derr != nil {
					failures[idx] = &PlaylistFailure{Index: idx + 1, Title: title, URL: url, Err: derr}
				} else {
					results[idx] = res
				}
				completed++
				overall := completed * 100 / total
				callProgress(progress, overall, fmt.Sprintf("[%d/%d] tamamlandi", completed, total))
				mu.Unlock()
			}
		}()
	}
	for i := range entries {
		jobs <- i
	}
	close(jobs)
	wg.Wait()

	var outResults []Result
	var outFailures []PlaylistFailure
	for i := 0; i < total; i++ {
		if results[i] != nil {
			outResults = append(outResults, *results[i])
		}
		if failures[i] != nil {
			outFailures = append(outFailures, *failures[i])
		}
	}
	if len(outResults) == 0 {
		first := ""
		if len(outFailures) > 0 {
			first = outFailures[0].Err.Error()
		}
		return nil, outFailures, fmt.Errorf("playlistteki hicbir video indirilemedi (%s)", first)
	}
	return outResults, outFailures, nil
}

// SearchAndPick finds the best matching YouTube video for a song.
func SearchAndPick(ctx context.Context, title, artist string, durationSec float64) (*tdyt.SearchResult, error) {
	queries := []string{}
	q := strings.TrimSpace(artist + " - " + title)
	if q != "" {
		queries = append(queries, q)
	}
	if q2 := strings.TrimSpace(artist + " " + title); q2 != "" && q2 != q {
		queries = append(queries, q2)
	}
	if strings.TrimSpace(title) != "" && len(queries) == 0 {
		queries = append(queries, title)
	}
	var lastErr error
	for _, query := range queries {
		var candidates []tdyt.SearchResult
		if res, err := tdyt.SearchYouTubeContext(ctx, query, 8); err == nil && len(res) > 0 {
			candidates = res
		} else {
			if err != nil {
				lastErr = err
			}
			if entries, yerr := tools.SearchYouTube(ctx, query, 8); yerr == nil {
				for _, e := range entries {
					dur := int(e.Duration)
					candidates = append(candidates, tdyt.SearchResult{
						VideoID:     e.ID,
						Title:       e.Title,
						Channel:     e.Channel,
						DurationSec: dur,
					})
				}
			} else if lastErr == nil {
				lastErr = yerr
			}
		}
		if len(candidates) == 0 {
			continue
		}
		if best := tdyt.PickBest(candidates, title, artist, int(durationSec)); best != nil {
			return best, nil
		}
	}
	if lastErr != nil {
		return nil, fmt.Errorf("YouTube aramasi basarisiz: %w", lastErr)
	}
	return nil, fmt.Errorf("YouTube'da uygun eslesme bulunamadi: %s - %s", artist, title)
}

// DownloadSpotifyTrack matches Spotify metadata to a YouTube video and
// downloads it, writing the Spotify metadata into the resulting MP3.
func DownloadSpotifyTrack(ctx context.Context, meta TrackMeta, outDir string, progress func(int, string)) (*Result, error) {
	if strings.TrimSpace(meta.Title) == "" {
		return nil, fmt.Errorf("Spotify parca adi bos")
	}
	callProgress(progress, 0, "YouTube'da araniyor: "+strings.TrimSpace(meta.Artist+" - "+meta.Title))
	best, err := SearchAndPick(ctx, meta.Title, meta.Artist, meta.DurationSec)
	if err != nil {
		return nil, err
	}
	meta.VideoID = best.VideoID
	if meta.Source == "" {
		meta.Source = best.URL()
	}
	url := "https://www.youtube.com/watch?v=" + best.VideoID
	return DownloadYouTubeVideo(ctx, url, outDir, &meta, true, progress)
}

func mergeMeta(override *TrackMeta, info *tools.VideoInfo, target string) TrackMeta {
	m := TrackMeta{}
	if override != nil {
		m = *override
	}
	if info == nil {
		info = &tools.VideoInfo{}
	}
	if m.Title == "" {
		m.Title = info.Title
	}
	if m.Title == "" {
		m.Title = videoIDFromTarget(target)
	}
	if m.Artist == "" {
		m.Artist = info.Artist
	}
	if m.Artist == "" {
		m.Artist = info.Uploader
	}
	if m.Artist == "" {
		m.Artist = info.Channel
	}
	if m.Artist == "" {
		m.Artist = "Unknown"
	}
	if m.Album == "" {
		m.Album = info.Album
	}
	if m.DurationSec <= 0 {
		m.DurationSec = info.Duration
	}
	if m.Thumbnail == "" {
		m.Thumbnail = info.BestThumbnail()
	}
	if m.Year == "" && len(info.UploadDate) >= 4 {
		m.Year = info.UploadDate[:4]
	}
	if m.ISRC == "" {
		m.ISRC = info.ISRC
	}
	if m.Source == "" {
		if info.WebpageURL != "" {
			m.Source = info.WebpageURL
		} else {
			m.Source = target
		}
	}
	if m.VideoID == "" {
		m.VideoID = info.ID
	}
	if m.VideoID == "" {
		m.VideoID = videoIDFromTarget(target)
	}
	return m
}

func videoIDFromTarget(target string) string {
	if t := tdyt.Classify(target); t.Kind == tdyt.KindVideo {
		return t.VideoID
	}
	return ""
}

func tagTitle(artist, title string) string {
	title = strings.TrimSpace(title)
	artist = strings.TrimSpace(artist)
	if artist == "" || !strings.HasPrefix(strings.ToLower(title), strings.ToLower(artist)) {
		return title
	}
	rest := strings.TrimSpace(title[len(artist):])
	rest = strings.TrimLeft(rest, "-–—:|,")
	return strings.TrimSpace(rest)
}

func fetchCover(ctx context.Context, url string) ([]byte, string) {
	url = strings.TrimSpace(url)
	if url == "" {
		return nil, ""
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, ""
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
	resp, err := coverClient.Do(req)
	if err != nil {
		return nil, ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, ""
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil || len(data) == 0 {
		return nil, ""
	}
	mime := http.DetectContentType(data)
	if i := strings.IndexByte(mime, ';'); i >= 0 {
		mime = mime[:i]
	}
	if !strings.HasPrefix(mime, "image/") {
		return nil, ""
	}
	return data, mime
}

func moveFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if filepath.Clean(src) == filepath.Clean(dst) {
		return nil
	}
	_ = os.Remove(dst)
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	if err := copyFile(src, dst); err != nil {
		return err
	}
	_ = os.Remove(src)
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		_ = tmp.Close()
		if !ok {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := io.Copy(tmp, in); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, dst); err != nil {
		_ = os.Remove(dst)
		if err2 := os.Rename(tmpName, dst); err2 != nil {
			return err2
		}
	}
	ok = true
	return nil
}
