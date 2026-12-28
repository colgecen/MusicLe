package tools

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/bogem/id3v2/v2"
)

// MP3Bitrate is the CBR bitrate used for converted MP3 files.
const MP3Bitrate = "320k"

// TagData is written as ID3v2.4 into an MP3 file.
type TagData struct {
	Title     string
	Artist    string
	Album     string
	Track     string // "3" or "3/12"
	Year      string
	ISRC      string
	Source    string // original page/URL
	Comment   string
	Cover     []byte
	CoverMIME string
}

// ConvertToMP3 transcodes src to MP3 using the bundled FFmpeg. totalSec is
// only used to report progress; a value <= 0 skips progress callbacks.
func ConvertToMP3(ctx context.Context, src, dst string, totalSec float64, progress func(float64)) error {
	ff, err := FFmpegPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	args := []string{
		"-hide_banner", "-loglevel", "error", "-nostdin", "-y",
		"-progress", "pipe:1", "-nostats",
		"-i", src,
		"-vn", "-map", "0:a:0",
		"-codec:a", "libmp3lame", "-b:a", MP3Bitrate,
		"-f", "mp3", dst,
	}
	cmd := exec.CommandContext(ctx, ff, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("ffmpeg baslatilamadi: %w", err)
	}

	lastPct := -1
	sc := bufio.NewScanner(stdout)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "out_time_us=") && !strings.HasPrefix(line, "out_time_ms=") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		us, perr := strconv.ParseInt(parts[1], 10, 64)
		if perr != nil || totalSec <= 0 {
			continue
		}
		pct := int(float64(us) / 1e6 / totalSec * 100)
		if pct < 0 {
			pct = 0
		}
		if pct > 100 {
			pct = 100
		}
		if pct != lastPct && progress != nil {
			lastPct = pct
			progress(float64(pct))
		}
	}
	waitErr := cmd.Wait()
	if waitErr != nil {
		_ = os.Remove(dst)
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = waitErr.Error()
		}
		return fmt.Errorf("ffmpeg donusturme basarisiz: %s", msg)
	}
	if progress != nil {
		progress(100)
	}
	return nil
}

// ValidateAudio decodes path completely with FFmpeg and fails on any decoder
// error. It uses the bundled FFmpeg when available and falls back to the
// system one.
func ValidateAudio(ctx context.Context, path string) error {
	ff, err := FFmpegPath()
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, ff, "-v", "error", "-nostdin", "-i", path, "-vn", "-sn", "-dn", "-f", "null", "-")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.Stdout = io.Discard
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("medya dogrulanamadi: %s", msg)
	}
	if msg := strings.TrimSpace(stderr.String()); msg != "" {
		return fmt.Errorf("medya dogrulanamadi: %s", msg)
	}
	return nil
}

// WriteMP3Tags writes ID3v2.4 text/comment/cover frames to path.
func WriteMP3Tags(path string, t TagData) error {
	tag, err := id3v2.Open(path, id3v2.Options{Parse: false})
	if err != nil {
		return err
	}
	defer tag.Close()
	tag.SetVersion(4)
	if t.Title != "" {
		tag.SetTitle(t.Title)
	}
	if t.Artist != "" {
		tag.SetArtist(t.Artist)
	}
	if t.Album != "" {
		tag.SetAlbum(t.Album)
	}
	if t.Year != "" {
		tag.SetYear(t.Year)
	}
	if t.Track != "" {
		tag.AddTextFrame("TRCK", id3v2.EncodingUTF8, t.Track)
	}
	if t.ISRC != "" {
		tag.AddTextFrame("TSRC", id3v2.EncodingUTF8, t.ISRC)
	}
	if t.Source != "" {
		tag.AddUserDefinedTextFrame(id3v2.UserDefinedTextFrame{
			Encoding:    id3v2.EncodingUTF8,
			Description: "SOURCE",
			Value:       t.Source,
		})
	}
	if t.Comment != "" {
		tag.AddCommentFrame(id3v2.CommentFrame{
			Encoding:    id3v2.EncodingUTF8,
			Language:    "eng",
			Description: "",
			Text:        t.Comment,
		})
	}
	if len(t.Cover) > 0 {
		mime := t.CoverMIME
		if mime == "" {
			mime = "image/jpeg"
		}
		tag.AddAttachedPicture(id3v2.PictureFrame{
			Encoding:    id3v2.EncodingUTF8,
			MimeType:    mime,
			PictureType: id3v2.PTFrontCover,
			Description: "Cover",
			Picture:     t.Cover,
		})
	}
	return tag.Save()
}

// FFmpegDir returns the directory containing the resolved FFmpeg binary, for
// tools such as yt-dlp that accept a --ffmpeg-location directory.
func FFmpegDir() (string, error) {
	p, err := FFmpegPath()
	if err != nil {
		return "", err
	}
	return filepath.Dir(p), nil
}
