// Package tools extracts and runs the media helpers bundled with MusicLe:
// a static LGPL FFmpeg build and the yt-dlp standalone executable.
//
// The compressed binaries are embedded at build time for each supported
// platform (Linux/Windows, amd64/arm64). On first use they are unpacked into
// the user cache directory, verified by SHA-256 and reused afterwards.
package tools

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

var (
	extractMu sync.Mutex
	resolveMu sync.Mutex
	resolved  = map[string]string{}
)

// CacheDir returns the directory where bundled tools are extracted.
func CacheDir() string {
	if dir, err := os.UserCacheDir(); err == nil && dir != "" {
		return filepath.Join(dir, "musicle", "bin")
	}
	return filepath.Join(os.TempDir(), "musicle", "bin")
}

func envOverride(key string) string {
	return strings.TrimSpace(os.Getenv(key))
}

func disabledValue(v string) bool {
	switch strings.ToLower(v) {
	case "off", "0", "false", "no", "none", "disabled":
		return true
	}
	return false
}

// FFmpegPath returns the path to the FFmpeg executable. The embedded binary
// is preferred; MUSICLE_FFMPEG=system forces a system install, an explicit
// path overrides everything, and off/0 disables FFmpeg use.
func FFmpegPath() (string, error) {
	return resolveTool("ffmpeg", "MUSICLE_FFMPEG", "ffmpeg", embeddedFFmpegGZ, ffmpegSHA256, ffmpegVersion, ffmpegExecutable)
}

// YtDlpPath returns the path to the yt-dlp executable.
func YtDlpPath() (string, error) {
	return resolveTool("yt-dlp", "MUSICLE_YTDLP", "yt-dlp", embeddedYtDlpGZ, ytDlpSHA256, ytDlpVersion, ytDlpExecutable)
}

func resolveTool(kind, envKey, systemName string, data []byte, wantSHA, version, exeName string) (string, error) {
	resolveMu.Lock()
	if p, ok := resolved[kind]; ok && fileExists(p) {
		resolveMu.Unlock()
		return p, nil
	}
	resolveMu.Unlock()

	override := envOverride(envKey)
	if disabledValue(override) {
		return "", fmt.Errorf("%s devre disi (%s=%s)", kind, envKey, override)
	}

	var path string
	var err error
	switch {
	case override == "" || strings.EqualFold(override, "auto") || strings.EqualFold(override, "embedded"):
		path, err = embeddedPath(kind, data, wantSHA, version, exeName)
		if err != nil {
			if p, lerr := exec.LookPath(systemName); lerr == nil {
				path, err = p, nil
			}
		}
	case strings.EqualFold(override, "system"):
		path, err = exec.LookPath(systemName)
		if err != nil {
			return "", fmt.Errorf("%s sistemde bulunamadi: %w", kind, err)
		}
	default:
		if fileExists(override) || strings.ContainsAny(override, `/\`) {
			if !fileExists(override) {
				return "", fmt.Errorf("%s yolu bulunamadi: %s", kind, override)
			}
			path = override
		} else if p, lerr := exec.LookPath(override); lerr == nil {
			path = p
		} else {
			return "", fmt.Errorf("%s bulunamadi: %s", kind, override)
		}
	}
	if err != nil {
		return "", err
	}

	resolveMu.Lock()
	resolved[kind] = path
	resolveMu.Unlock()
	return path, nil
}

func embeddedPath(kind string, data []byte, wantSHA, version, exeName string) (string, error) {
	if len(data) == 0 {
		return "", fmt.Errorf("%s bu platform (%s/%s) icin gomulu degil", kind, runtime.GOOS, runtime.GOARCH)
	}
	extractMu.Lock()
	defer extractMu.Unlock()

	dir := CacheDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("%s cache dizini olusturulamadi: %w", kind, err)
	}
	subdir := filepath.Join(dir, fmt.Sprintf("%s-%s-%s", kind, version, platformTag))
	if err := os.MkdirAll(subdir, 0o755); err != nil {
		return "", fmt.Errorf("%s cache dizini olusturulamadi: %w", kind, err)
	}
	dest := filepath.Join(subdir, exeName)

	if ok, _ := fileHasSHA256(dest, wantSHA); ok {
		return dest, nil
	}

	tmp, err := os.CreateTemp(subdir, ".tmp-"+exeName+"-*")
	if err != nil {
		return "", fmt.Errorf("%s gecici dosya olusturulamadi: %w", kind, err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		tmp.Close()
		return "", fmt.Errorf("%s gzip acilamadi: %w", kind, err)
	}
	hasher := sha256.New()
	if _, err := io.Copy(io.MultiWriter(tmp, hasher), gz); err != nil {
		gz.Close()
		tmp.Close()
		return "", fmt.Errorf("%s cikarilamadi: %w", kind, err)
	}
	if err := gz.Close(); err != nil {
		tmp.Close()
		return "", fmt.Errorf("%s gzip dogrulanamadi: %w", kind, err)
	}
	if err := tmp.Close(); err != nil {
		return "", fmt.Errorf("%s yazilamadi: %w", kind, err)
	}
	got := hex.EncodeToString(hasher.Sum(nil))
	if wantSHA != "" && !strings.EqualFold(got, wantSHA) {
		return "", fmt.Errorf("%s SHA-256 uyusmuyor: beklenen %s, gelen %s", kind, wantSHA, got)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(tmpName, 0o755); err != nil {
			return "", fmt.Errorf("%s calistirilabilir yapilamadi: %w", kind, err)
		}
	}
	if err := os.Rename(tmpName, dest); err != nil {
		// Another process may have extracted it concurrently (or Windows
		// refused to overwrite an existing file). Re-check the target.
		if ok, _ := fileHasSHA256(dest, wantSHA); ok {
			return dest, nil
		}
		_ = os.Remove(dest)
		if err2 := os.Rename(tmpName, dest); err2 != nil {
			return "", fmt.Errorf("%s cache'e tasinamadi: %w", kind, err2)
		}
	}
	cleanup = false
	return dest, nil
}

func fileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

func fileHasSHA256(path, want string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return false, err
	}
	if want == "" {
		return true, nil
	}
	return strings.EqualFold(hex.EncodeToString(h.Sum(nil)), want), nil
}

// FFmpegAvailable reports whether an FFmpeg executable can be resolved.
func FFmpegAvailable() bool {
	_, err := FFmpegPath()
	return err == nil
}

// YtDlpAvailable reports whether a yt-dlp executable can be resolved.
func YtDlpAvailable() bool {
	_, err := YtDlpPath()
	return err == nil
}

// VersionInfo is displayed in diagnostics/tests.
func VersionInfo() (string, string) {
	return fmt.Sprintf("ffmpeg %s (%s)", ffmpegVersion, platformTag), fmt.Sprintf("yt-dlp %s (%s)", ytDlpVersion, platformTag)
}

//go:embed assets/FFMPEG_LICENSE.txt
var FFmpegLicense string

//go:embed assets/YTDLP_LICENSE.txt
var YtDlpLicense string
