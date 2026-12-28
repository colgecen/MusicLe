//go:build windows && arm64

package tools

import _ "embed"

//go:embed assets/ffmpeg_windows_arm64.exe.gz
var embeddedFFmpegGZ []byte

//go:embed assets/yt-dlp_windows_arm64.exe.gz
var embeddedYtDlpGZ []byte

const (
	ffmpegVersion    = "8.1.4-lgpl"
	ffmpegSHA256     = "8c93d85f3a7ce598a066cfdf36a128cbe2e2fa984294356c2013edf6b7ed96b6"
	ytDlpVersion     = "2026.12.12"
	ytDlpSHA256      = "3d672ebda85418e572033f6239c9f93f1c93b0db4f85460a84e62333e3e2a229"
	platformTag      = "windows_arm64"
	ffmpegExecutable = "ffmpeg.exe"
	ytDlpExecutable  = "yt-dlp.exe"
)
