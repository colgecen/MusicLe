//go:build linux && arm64

package tools

import _ "embed"

//go:embed assets/ffmpeg_linux_arm64.gz
var embeddedFFmpegGZ []byte

//go:embed assets/yt-dlp_linux_aarch64.gz
var embeddedYtDlpGZ []byte

const (
	ffmpegVersion    = "8.1.4-lgpl"
	ffmpegSHA256     = "0afebad704ea0a448ef938555b33e0fdb8c62572c0ddf8d4ed7dc927fcdd143c"
	ytDlpVersion     = "2026.12.12"
	ytDlpSHA256      = "13bfe554bc33a4c476a57f95484ddc3003a67d57381002ce2193005b84cbb81a"
	platformTag      = "linux_arm64"
	ffmpegExecutable = "ffmpeg"
	ytDlpExecutable  = "yt-dlp"
)
