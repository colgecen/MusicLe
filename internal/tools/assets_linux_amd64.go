//go:build linux && amd64

package tools

import _ "embed"

//go:embed assets/ffmpeg_linux_amd64.gz
var embeddedFFmpegGZ []byte

//go:embed assets/yt-dlp_linux.gz
var embeddedYtDlpGZ []byte

const (
	ffmpegVersion    = "8.1.4-lgpl"
	ffmpegSHA256     = "42fbda36a9a6bd6ebf742bb6306b66e3cb4a7b7ce4a97d829991d3c0bae87324"
	ytDlpVersion     = "2026.12.12"
	ytDlpSHA256      = "57fb976d662123be366065e364f0f4a8924007c2988c7b1ca3b309201333cc7a"
	platformTag      = "linux_amd64"
	ffmpegExecutable = "ffmpeg"
	ytDlpExecutable  = "yt-dlp"
)
