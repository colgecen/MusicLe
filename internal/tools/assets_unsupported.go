//go:build !(linux && (amd64 || arm64)) && !(windows && (amd64 || arm64))

package tools

var embeddedFFmpegGZ []byte
var embeddedYtDlpGZ []byte

const (
	ffmpegVersion    = ""
	ffmpegSHA256     = ""
	ytDlpVersion     = ""
	ytDlpSHA256      = ""
	platformTag      = "unsupported"
	ffmpegExecutable = "ffmpeg"
	ytDlpExecutable  = "yt-dlp"
)
