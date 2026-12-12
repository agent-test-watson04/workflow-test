# Reelix

Reelix is a Linux desktop video player built with Rust, eframe/egui, and GStreamer. It plays local files supported by the installed GStreamer plugins and discovers same-basename `.srt` subtitles automatically.

## Requirements

- Rust stable and Cargo
- GStreamer development libraries and runtime plugins
- GTK 3 development libraries (used by the native file/folder picker)
- X11 or Wayland development libraries for the eframe windowing backend

On Ubuntu or Debian, install the common build dependencies with:

```sh
sudo apt update
sudo apt install build-essential pkg-config libgtk-3-dev \
  libgstreamer1.0-dev libgstreamer-plugins-base1.0-dev \
  libxkbcommon-dev libwayland-dev libx11-dev libxrandr-dev libxi-dev \
  libxcursor-dev libxinerama-dev libgl1-mesa-dev \
  gstreamer1.0-plugins-base gstreamer1.0-plugins-good \
  gstreamer1.0-plugins-bad gstreamer1.0-plugins-ugly gstreamer1.0-libav
```

Available video codecs depend on the GStreamer plugins installed on the system. The application does not bundle codecs.

## Build and run

```sh
cargo build --release
cargo run --release
cargo run --release -- /path/to/video-or-folder
```

When a file is opened, Reelix builds a sorted playlist from supported videos in its containing folder. Opening a folder uses the videos directly inside it. Use the file/folder buttons to choose media; Previous/Next and the playlist selector navigate the current list.

Supported extensions: `.3gp`, `.avi`, `.flv`, `.m4v`, `.mkv`, `.mov`, `.mp4`, `.mpeg`, `.mpg`, `.ogv`, `.webm`, and `.wmv`.

## Controls

- Space: play/pause
- Left/Right arrows: seek backward/forward by five seconds
- M: mute/unmute
- F11 or the fullscreen button: toggle fullscreen
- The transport bar supports direct seeking, volume adjustment, and playback speeds from 0.5× to 2×

Playback positions are saved per canonical file path in `$XDG_CONFIG_HOME/reelix/playback_positions.json`, or `$HOME/.config/reelix/playback_positions.json` when `XDG_CONFIG_HOME` is unset.
