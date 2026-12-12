use std::fs;
use std::path::{Path, PathBuf};

const VIDEO_EXTENSIONS: &[&str] = &[
    "3gp", "avi", "flv", "m4v", "mkv", "mov", "mp4", "mpeg", "mpg", "ogv", "webm", "wmv",
];

pub fn is_supported_video(path: &Path) -> bool {
    path.extension()
        .and_then(|extension| extension.to_str())
        .is_some_and(|extension| {
            VIDEO_EXTENSIONS
                .iter()
                .any(|supported| extension.eq_ignore_ascii_case(supported))
        })
}

pub fn matching_subtitle(path: &Path) -> Option<PathBuf> {
    let mut subtitle = path.file_stem()?.to_os_string();
    subtitle.push(".srt");
    let subtitle = path.with_file_name(subtitle);
    subtitle.is_file().then_some(subtitle)
}

pub fn playlist_for_input(input: &Path) -> Result<(Vec<PathBuf>, usize), String> {
    let (directory, selected) = if input.is_dir() {
        (input, None)
    } else if input.is_file() {
        if !is_supported_video(input) {
            return Err(format!("{} is not a supported video file", input.display()));
        }
        let directory = input
            .parent()
            .ok_or_else(|| format!("{} has no parent directory", input.display()))?;
        (directory, Some(input))
    } else {
        return Err(format!("{} does not exist", input.display()));
    };

    let mut videos = fs::read_dir(directory)
        .map_err(|error| format!("Could not read {}: {error}", directory.display()))?
        .filter_map(Result::ok)
        .map(|entry| entry.path())
        .filter(|path| path.is_file() && is_supported_video(path))
        .collect::<Vec<_>>();
    videos.sort_by(|left, right| {
        left.file_name()
            .unwrap_or_default()
            .to_string_lossy()
            .to_lowercase()
            .cmp(
                &right
                    .file_name()
                    .unwrap_or_default()
                    .to_string_lossy()
                    .to_lowercase(),
            )
    });

    let selected_index = selected
        .and_then(|selected| {
            videos.iter().position(|candidate| {
                candidate == selected
                    || (candidate.canonicalize().ok() == selected.canonicalize().ok())
            })
        })
        .unwrap_or(0);

    if videos.is_empty() {
        return Err(format!(
            "No supported video files found in {}",
            directory.display()
        ));
    }
    Ok((videos, selected_index))
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::sync::atomic::{AtomicU64, Ordering};

    static NEXT_TEMP: AtomicU64 = AtomicU64::new(0);

    struct TempDir(PathBuf);

    impl TempDir {
        fn new() -> Self {
            let path = std::env::temp_dir().join(format!(
                "reelix-playlist-test-{}-{}",
                std::process::id(),
                NEXT_TEMP.fetch_add(1, Ordering::Relaxed)
            ));
            fs::create_dir_all(&path).expect("create temp dir");
            Self(path)
        }
    }

    impl Drop for TempDir {
        fn drop(&mut self) {
            let _ = fs::remove_dir_all(&self.0);
        }
    }

    #[test]
    fn recognizes_supported_extensions_case_insensitively() {
        assert!(is_supported_video(Path::new("clip.MKV")));
        assert!(is_supported_video(Path::new("clip.3gp")));
        assert!(!is_supported_video(Path::new("clip.srt")));
        assert!(!is_supported_video(Path::new("clip")));
    }

    #[test]
    fn selects_startup_file_in_sorted_sibling_playlist() {
        let directory = TempDir::new();
        for name in ["zeta.mp4", "alpha.MKV", "notes.txt"] {
            fs::write(directory.0.join(name), b"test").expect("write fixture");
        }

        let (playlist, selected) = playlist_for_input(&directory.0.join("zeta.mp4")).unwrap();
        assert_eq!(playlist.len(), 2);
        assert_eq!(playlist[selected].file_name().unwrap(), "zeta.mp4");
        assert_eq!(playlist[0].file_name().unwrap(), "alpha.MKV");
    }

    #[test]
    fn rejects_unsupported_files_instead_of_opening_a_sibling_video() {
        let directory = TempDir::new();
        let video = directory.0.join("movie.mp4");
        let text = directory.0.join("notes.txt");
        fs::write(&video, b"video").unwrap();
        fs::write(&text, b"not a video").unwrap();

        assert!(
            playlist_for_input(&text)
                .unwrap_err()
                .contains("not a supported video file")
        );
    }

    #[test]
    fn finds_only_a_same_basename_srt_subtitle() {
        let directory = TempDir::new();
        let video = directory.0.join("movie.mkv");
        fs::write(&video, b"video").unwrap();
        assert_eq!(matching_subtitle(&video), None);
        let subtitle = directory.0.join("movie.srt");
        fs::write(&subtitle, b"subtitle").unwrap();
        assert_eq!(matching_subtitle(&video), Some(subtitle));
    }
}
