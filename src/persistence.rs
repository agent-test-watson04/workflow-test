use std::collections::BTreeMap;
use std::fs;
use std::path::{Path, PathBuf};

pub fn positions_path() -> PathBuf {
    let config_root = std::env::var_os("XDG_CONFIG_HOME")
        .map(PathBuf::from)
        .or_else(|| std::env::var_os("HOME").map(|home| PathBuf::from(home).join(".config")))
        .unwrap_or_else(std::env::temp_dir);
    config_root.join("reelix").join("playback_positions.json")
}

pub fn load_positions(path: &Path) -> BTreeMap<String, f64> {
    fs::read(path)
        .ok()
        .and_then(|contents| serde_json::from_slice::<BTreeMap<String, f64>>(&contents).ok())
        .unwrap_or_default()
}

pub fn save_positions(path: &Path, positions: &BTreeMap<String, f64>) -> Result<(), String> {
    let parent = path
        .parent()
        .ok_or_else(|| format!("{} has no parent directory", path.display()))?;
    fs::create_dir_all(parent)
        .map_err(|error| format!("Could not create {}: {error}", parent.display()))?;
    let temporary = path.with_extension("json.tmp");
    let contents = serde_json::to_vec_pretty(positions)
        .map_err(|error| format!("Could not encode playback positions: {error}"))?;
    fs::write(&temporary, contents)
        .map_err(|error| format!("Could not write {}: {error}", temporary.display()))?;
    fs::rename(&temporary, path)
        .map_err(|error| format!("Could not replace {}: {error}", path.display()))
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
                "reelix-persistence-test-{}-{}",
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
    fn saves_and_restores_per_file_positions() {
        let temp = TempDir::new();
        let path = temp.0.join("nested").join("positions.json");
        let positions = BTreeMap::from([
            ("/media/movie-a.mkv".to_owned(), 42.5),
            ("/media/movie-b.mp4".to_owned(), 0.0),
        ]);

        save_positions(&path, &positions).unwrap();
        assert_eq!(load_positions(&path), positions);
    }

    #[test]
    fn missing_or_invalid_state_starts_empty() {
        let temp = TempDir::new();
        assert!(load_positions(&temp.0.join("missing.json")).is_empty());
        let invalid = temp.0.join("invalid.json");
        fs::write(&invalid, b"not json").unwrap();
        assert!(load_positions(&invalid).is_empty());
    }
}
