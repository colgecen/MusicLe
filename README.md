<h1 align="center">MusicLe</h1>

<p align="center">A terminal music player and library manager with Spotify and YouTube downloads, playlist tools and a live spectrum visualizer.</p>

## Screenshots

<p align="center">
  <img src="docs/img/app-home.svg" alt="MusicLe main screen" width="800">
</p>

<p align="center">
  <img src="docs/img/app-downloads.svg" alt="MusicLe downloads screen" width="800">
</p>

## Features

- Download tracks and playlists from Spotify and YouTube links as MP3 with cover art, using the built-in pure-Go engine
- Manage profiles and playlists; the library index is stored in `song_list.txt`
- Home screen with a console log, playlist cover and song table
- Spectrum visualizer, volume bars and scrolling lyrics
- 11 languages: Turkish, English, Spanish, German, French, Arabic, Portuguese, Chinese, Japanese, Italian, Russian
- Theme and spectrum palette options, audio output device and volume limit settings
- Browser connector: import playlists from an open Spotify or YouTube Music tab
- Keyboard shortcuts: `↑↓` navigate, `Enter` select, `F1` focus the player bar, `F2` switch tabs, `Esc` back home

## Installation

Build and run from source:

```bash
git clone https://github.com/colgecen/MusicLe.git
cd MusicLe
./musicle --install
```

`--install` is a one-time step that lets you type `musicle` (no `./`) to open the build menu:

```bash
musicle
```

Prebuilt binaries are available on the [Releases](https://github.com/colgecen/MusicLe/releases) page.

## Usage

Run the app straight from source (press `Ctrl+C` to stop):

```bash
./musicle
```

The first launch asks for a language and creates a default profile and playlist. Paste a Spotify or YouTube link into the Downloads tab, choose the target playlist and press `Enter` to download; finished tracks appear on the Home screen. Use `↑↓` to browse songs, `Enter` to play, `F1` to focus the player bar, `Space` to pause and `Esc` to return home. Language, theme and audio output live in General (`F3` switches settings tabs).

Configuration lives in `~/.config/musicle/config.json`, the music archive under `~/Music/MusicLe/`.

## License

This project is licensed under the [Apache-2.0](LICENSE) license.
