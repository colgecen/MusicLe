package playlist

import (
	"context"
	"fmt"
	"sync"

	"MusicLe/bridge/download"
	"MusicLe/bridge/download/music"
	"MusicLe/internal/downloader"
)

// SpotifyPlaylistEntry is a single track from a Spotify playlist with stored audio bytes.
type SpotifyPlaylistEntry struct {
	download.TrackInfo
	Index int
}

// FetchSpotifyPlaylist fetches a Spotify playlist's track metadata via web scraping.
func FetchSpotifyPlaylist(playlistURL string) (name string, entries []SpotifyPlaylistEntry, err error) {
	plName, tracks, err := music.FetchSpotifyPlaylistMetadata(playlistURL)
	if err != nil {
		return "", nil, err
	}

	entries = make([]SpotifyPlaylistEntry, 0, len(tracks))
	for i, t := range tracks {
		t.Playlist = plName
		entries = append(entries, SpotifyPlaylistEntry{
			TrackInfo: t,
			Index:     i + 1,
		})
	}
	return plName, entries, nil
}

// downloadSpotifyWorker handles one Spotify track: match it on YouTube using
// the unified downloader (yt-dlp + FFmpeg, Go fallback) and write the Spotify
// metadata into the MP3.
func downloadSpotifyWorker(entry SpotifyPlaylistEntry, outputDir string) (file string, err error) {
	meta := downloader.TrackMeta{
		Title:       entry.Title,
		Artist:      entry.Artist,
		Album:       entry.Album,
		DurationSec: entry.DurationSec,
		Thumbnail:   entry.Thumbnail,
		Playlist:    entry.Playlist,
		TrackNum:    entry.TrackNum,
		Source:      entry.StreamURL,
	}
	if meta.TrackNum == 0 {
		meta.TrackNum = entry.Index
	}
	res, derr := downloader.DownloadSpotifyTrack(context.Background(), meta, outputDir, nil)
	if derr != nil {
		return "", derr
	}
	if res == nil || res.File == "" {
		return "", fmt.Errorf("indirme sonucu bos")
	}
	return res.File, nil
}

// DownloadSpotifyPlaylist downloads a Spotify playlist with the default
// worker pool. (Sequential mode took hours on large playlists.)
func DownloadSpotifyPlaylist(playlistURL, outputDir string, progress func(pct int, msg string)) ([]string, error) {
	return DownloadSpotifyPlaylistParallel(playlistURL, outputDir, PlaylistConcurrency, progress)
}

// DownloadSpotifyPlaylistParallel downloads a Spotify playlist with a concurrent worker pool.
func DownloadSpotifyPlaylistParallel(playlistURL, outputDir string, workers int, progress func(pct int, msg string)) ([]string, error) {
	_, entries, err := FetchSpotifyPlaylist(playlistURL)
	if err != nil {
		return nil, fmt.Errorf("fetch playlist: %w", err)
	}

	total := len(entries)
	if workers <= 0 {
		workers = PlaylistConcurrency
	}
	if workers > total {
		workers = total
	}

	type spResult struct {
		file     string
		err      error
		entryIdx int
	}

	jobs := make(chan struct {
		entry SpotifyPlaylistEntry
		idx   int
	}, total)
	results := make(chan spResult, total)

	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobs {
				f, dErr := downloadSpotifyWorker(job.entry, outputDir)
				if dErr != nil {
					results <- spResult{err: dErr, entryIdx: job.idx}
				} else {
					results <- spResult{file: f, entryIdx: job.idx}
				}
			}
		}()
	}

	for i, entry := range entries {
		jobs <- struct {
			entry SpotifyPlaylistEntry
			idx   int
		}{entry, i + 1}
	}
	close(jobs)

	go func() {
		wg.Wait()
		close(results)
	}()

	files := make([]string, total)
	errs := make(map[int]string)
	doneIdx := make(map[int]bool)

	for res := range results {
		if res.err != nil {
			errs[res.entryIdx] = fmt.Sprintf("[%d/%d] Error: %v", res.entryIdx, total, res.err)
		} else {
			files[res.entryIdx-1] = res.file
		}
		doneIdx[res.entryIdx] = true
		completed := len(doneIdx)

		if progress != nil {
			pct := completed * 100 / total
			if pct > 100 {
				pct = 100
			}
			progress(pct, fmt.Sprintf("[%d/%d] %d done, %d errors", completed, total, completed-len(errs), len(errs)))
		}
	}

	var resultFiles []string
	for _, f := range files {
		if f != "" {
			resultFiles = append(resultFiles, f)
		}
	}

	if len(resultFiles) == 0 {
		return nil, fmt.Errorf("no tracks downloaded from playlist")
	}
	if len(errs) > 0 && progress != nil {
		progress(100, fmt.Sprintf("Completed with %d errors", len(errs)))
	}
	return resultFiles, nil
}
