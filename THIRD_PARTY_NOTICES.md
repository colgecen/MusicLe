# Third-party binaries

MusicLe embeds compressed copies of the following executables for Linux
(x86_64/aarch64) and Windows (x86_64/arm64). They are extracted into the user
cache directory on first use and verified by SHA-256 before execution.

## FFmpeg

- Version: `n8.1-latest` LGPL static build (`8.1.4-lgpl`) from
  [FFmpeg-Builds](https://github.com/FFmpeg-Builds/FFmpeg-Builds)
- License: GNU Lesser General Public License (LGPL), see
  [`internal/tools/assets/FFMPEG_LICENSE.txt`](internal/tools/assets/FFMPEG_LICENSE.txt)
- Source: https://github.com/FFmpeg/FFmpeg

## yt-dlp

- Version: `2026.12.12` standalone executable from
  [yt-dlp releases](https://github.com/yt-dlp/yt-dlp/releases/tag/2026.12.12)
- License: Unlicense, see
  [`internal/tools/assets/YTDLP_LICENSE.txt`](internal/tools/assets/YTDLP_LICENSE.txt)
- Source: https://github.com/yt-dlp/yt-dlp

The embedded archives live in `internal/tools/assets/`. License texts are also
embedded into the application binary through `internal/tools`.
