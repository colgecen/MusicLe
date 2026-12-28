//go:build windows && amd64

package tools

import _ "embed"

//go:embed assets/ffmpeg_windows_amd64.exe.gz
var embeddedFFmpegGZ []byte

//go:embed assets/yt-dlp_windows_amd64.exe.gz
var embeddedYtDlpGZ []byte

const (
	ffmpegVersion    = "8.1.4-lgpl"
	ffmpegSHA256     = "066971cfe269bf97351ced1385034254b8afd1c958607351a68b0d3b5a54829e"
	ytDlpVersion     = "2026.12.12"
	ytDlpSHA256      = "4ecf269cf8d492df9a1e5c8b52658a2b531bb18cb7739045229707fa3d8c76b6"
	platformTag      = "windows_amd64"
	ffmpegExecutable = "ffmpeg.exe"
	ytDlpExecutable  = "yt-dlp.exe"
)
