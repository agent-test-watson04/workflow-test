use std::collections::BTreeMap;
use std::path::PathBuf;
use std::time::{Duration, Instant};

use eframe::egui;
use egui::{ColorImage, Key, TextureHandle, TextureOptions, Vec2};
use rfd::FileDialog;

use crate::persistence::{load_positions, positions_path, save_positions};
use crate::playback::{Playback, PlaybackSnapshot};
use crate::playlist::playlist_for_input;

pub struct ReelixApp {
    playback: Option<Playback>,
    playlist: Vec<PathBuf>,
    selected: Option<usize>,
    texture: Option<TextureHandle>,
    texture_size: Vec2,
    positions: BTreeMap<String, f64>,
    status: String,
    fullscreen: bool,
    last_persist: Instant,
}

impl ReelixApp {
    pub fn new(input: Option<PathBuf>) -> Self {
        let (playback, status) = match Playback::new() {
            Ok(playback) => (Some(playback), "Open a video to begin".to_owned()),
            Err(error) => (None, error),
        };
        let mut app = Self {
            playback,
            playlist: Vec::new(),
            selected: None,
            texture: None,
            texture_size: Vec2::ZERO,
            positions: load_positions(&positions_path()),
            status,
            fullscreen: false,
            last_persist: Instant::now(),
        };
        if let Some(input) = input {
            app.open_input(input);
        }
        app
    }

    fn open_input(&mut self, input: PathBuf) {
        match playlist_for_input(&input) {
            Ok((playlist, selected)) => {
                let snapshot = self
                    .playback
                    .as_ref()
                    .map(Playback::snapshot)
                    .unwrap_or_default();
                self.save_current_position(&snapshot);
                self.playlist = playlist;
                self.selected = Some(selected);
                self.load_selected();
            }
            Err(error) => self.status = error,
        }
    }

    fn load_selected(&mut self) {
        let Some(index) = self.selected else {
            return;
        };
        let Some(path) = self.playlist.get(index).cloned() else {
            return;
        };
        let position = self.positions.get(&path_key(&path)).copied().unwrap_or(0.0);
        if let Some(playback) = &self.playback {
            playback.load(path.clone(), position);
            self.status = format!(
                "Playing {}",
                path.file_name().unwrap_or_default().to_string_lossy()
            );
        } else {
            self.status = "GStreamer is unavailable; playback cannot start".to_owned();
        }
        self.texture = None;
        self.texture_size = Vec2::ZERO;
    }

    fn move_selection(&mut self, offset: isize) {
        if self.playlist.is_empty() {
            return;
        }
        let current = self.selected.unwrap_or(0) as isize;
        let next = (current + offset).rem_euclid(self.playlist.len() as isize) as usize;
        let snapshot = self
            .playback
            .as_ref()
            .map(Playback::snapshot)
            .unwrap_or_default();
        self.save_current_position(&snapshot);
        self.selected = Some(next);
        self.load_selected();
    }

    fn save_current_position(&mut self, snapshot: &PlaybackSnapshot) {
        self.last_persist = Instant::now();
        if !snapshot.position_ready {
            return;
        }
        if let Some(path) = &snapshot.current_file {
            self.positions
                .insert(path_key(path), snapshot.position_seconds.max(0.0));
        }
        if let Err(error) = save_positions(&positions_path(), &self.positions) {
            self.status = format!("Could not save playback positions: {error}");
        }
    }

    fn handle_keyboard(&mut self, ctx: &egui::Context, snapshot: &PlaybackSnapshot) {
        let (space, left, right, mute, fullscreen) = ctx.input(|input| {
            (
                input.key_pressed(Key::Space),
                input.key_pressed(Key::ArrowLeft),
                input.key_pressed(Key::ArrowRight),
                input.key_pressed(Key::M),
                input.key_pressed(Key::F11),
            )
        });
        if space {
            if let Some(playback) = &self.playback {
                playback.toggle();
            }
        }
        if left {
            if let Some(playback) = &self.playback {
                playback.seek((snapshot.position_seconds - 5.0).max(0.0));
            }
        }
        if right {
            if let Some(playback) = &self.playback {
                playback.seek((snapshot.position_seconds + 5.0).min(snapshot.duration_seconds));
            }
        }
        if mute {
            if let Some(playback) = &self.playback {
                playback.set_muted(!snapshot.muted);
            }
        }
        if fullscreen {
            self.fullscreen = !self.fullscreen;
            ctx.send_viewport_cmd(egui::ViewportCommand::Fullscreen(self.fullscreen));
        }
    }

    fn update_video_texture(&mut self, ctx: &egui::Context) {
        let Some(frame) = self.playback.as_ref().and_then(Playback::take_frame) else {
            return;
        };
        let image = ColorImage::from_rgb([frame.width, frame.height], &frame.rgb);
        self.texture_size = Vec2::new(frame.width as f32, frame.height as f32);
        if let Some(texture) = &mut self.texture {
            texture.set(image, TextureOptions::LINEAR);
        } else {
            self.texture = Some(ctx.load_texture("reelix-video", image, TextureOptions::LINEAR));
        }
    }
}

impl eframe::App for ReelixApp {
    fn ui(&mut self, ui: &mut egui::Ui, _frame: &mut eframe::Frame) {
        let ctx = ui.ctx().clone();
        let snapshot = self
            .playback
            .as_ref()
            .map(Playback::snapshot)
            .unwrap_or_default();
        if let Some(error) = &snapshot.error {
            self.status = error.clone();
        }
        self.handle_keyboard(&ctx, &snapshot);
        self.update_video_texture(&ctx);

        ui.horizontal(|ui| {
            ui.heading("Reelix");
            ui.separator();
            if ui.button("Open file…").clicked()
                && let Some(path) = FileDialog::new()
                    .add_filter(
                        "Video",
                        &[
                            "mp4", "mkv", "avi", "mov", "webm", "m4v", "mpg", "mpeg", "wmv", "flv",
                            "ogv", "3gp",
                        ],
                    )
                    .pick_file()
            {
                self.open_input(path);
            }
            if ui.button("Open folder…").clicked()
                && let Some(path) = FileDialog::new().pick_folder()
            {
                self.open_input(path);
            }
            if ui.button("⛶ Fullscreen").clicked() {
                self.fullscreen = !self.fullscreen;
                ctx.send_viewport_cmd(egui::ViewportCommand::Fullscreen(self.fullscreen));
            }
            ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                ui.label("Linux video player");
            });
        });

        ui.separator();
        ui.add_space(4.0);
        let video_height = (ui.available_height() - 158.0).max(160.0);
        let video_width = ui.available_width();
        ui.allocate_ui_with_layout(
            Vec2::new(video_width, video_height),
            egui::Layout::centered_and_justified(egui::Direction::LeftToRight),
            |ui| {
                ui.painter()
                    .rect_filled(ui.max_rect(), 6.0, egui::Color32::BLACK);
                if let Some(texture) = &self.texture {
                    let scale = (ui.available_width() / self.texture_size.x.max(1.0))
                        .min(ui.available_height() / self.texture_size.y.max(1.0));
                    ui.add(egui::Image::new((texture.id(), self.texture_size * scale)));
                } else {
                    ui.vertical_centered(|ui| {
                        ui.heading("Reelix");
                        ui.label(&self.status);
                        ui.label("Open a video file or folder to start playback.");
                    });
                }
            },
        );

        ui.add_space(8.0);
        ui.horizontal(|ui| {
            if ui.button("⏮ Previous").clicked() {
                self.move_selection(-1);
            }
            let play_label = if snapshot.playing {
                "⏸ Pause"
            } else {
                "▶ Play"
            };
            if ui.button(play_label).clicked() {
                if let Some(playback) = &self.playback {
                    playback.toggle();
                }
            }
            if ui.button("Next ⏭").clicked() {
                self.move_selection(1);
            }
            if let Some(index) = self.selected {
                let current = self.playlist.get(index).cloned();
                let mut new_selection = self.selected;
                egui::ComboBox::from_id_salt("playlist")
                    .selected_text(current.as_ref().map_or("Playlist", |path| {
                        path.file_name()
                            .unwrap_or_default()
                            .to_str()
                            .unwrap_or("Video")
                    }))
                    .show_ui(ui, |ui| {
                        for (item_index, path) in self.playlist.iter().enumerate() {
                            let name = path.file_name().unwrap_or_default().to_string_lossy();
                            ui.selectable_value(&mut new_selection, Some(item_index), name);
                        }
                    });
                if new_selection != self.selected {
                    let snapshot = self
                        .playback
                        .as_ref()
                        .map(Playback::snapshot)
                        .unwrap_or_default();
                    self.save_current_position(&snapshot);
                    self.selected = new_selection;
                    self.load_selected();
                }
            } else {
                ui.label("No video selected");
            }
            ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                ui.label(&self.status);
            });
        });

        ui.horizontal(|ui| {
            ui.label(format_time(snapshot.position_seconds));
            let mut position = snapshot.position_seconds;
            let max = snapshot.duration_seconds.max(0.01);
            let seek = ui.add_enabled(
                snapshot.duration_seconds > 0.0,
                egui::Slider::new(&mut position, 0.0..=max).show_value(false),
            );
            if seek.changed() {
                if let Some(playback) = &self.playback {
                    playback.seek(position);
                }
            }
            ui.label(format_time(snapshot.duration_seconds));
        });

        ui.horizontal(|ui| {
            ui.label(if snapshot.muted { "Muted" } else { "Volume" });
            let mut volume = snapshot.volume;
            if ui
                .add(egui::Slider::new(&mut volume, 0.0..=1.0).show_value(false))
                .changed()
            {
                if let Some(playback) = &self.playback {
                    playback.set_volume(volume);
                }
            }
            if ui
                .button(if snapshot.muted { "Unmute" } else { "Mute" })
                .clicked()
            {
                if let Some(playback) = &self.playback {
                    playback.set_muted(!snapshot.muted);
                }
            }
            ui.separator();
            ui.label("Speed");
            egui::ComboBox::from_id_salt("speed")
                .selected_text(format!("{:.2}×", snapshot.speed))
                .show_ui(ui, |ui| {
                    for speed in [0.5_f64, 0.75, 1.0, 1.25, 1.5, 2.0] {
                        if ui
                            .selectable_label(
                                (snapshot.speed - speed).abs() < 0.01,
                                format!("{speed:.2}×"),
                            )
                            .clicked()
                        {
                            if let Some(playback) = &self.playback {
                                playback.set_speed(speed);
                            }
                        }
                    }
                });
            ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                ui.label("Space: play/pause · ←/→: seek 5s · M: mute · F11: fullscreen");
            });
        });
        if self.last_persist.elapsed() >= Duration::from_secs(5) {
            self.save_current_position(&snapshot);
        }
        if snapshot.playing || self.texture.is_some() {
            ctx.request_repaint_after(Duration::from_millis(33));
        } else {
            ctx.request_repaint_after(Duration::from_millis(150));
        }
    }
}

impl Drop for ReelixApp {
    fn drop(&mut self) {
        let snapshot = self
            .playback
            .as_ref()
            .map(Playback::snapshot)
            .unwrap_or_default();
        self.save_current_position(&snapshot);
    }
}

fn path_key(path: &PathBuf) -> String {
    path.canonicalize()
        .unwrap_or_else(|_| path.clone())
        .to_string_lossy()
        .into_owned()
}

fn format_time(seconds: f64) -> String {
    let total = seconds.max(0.0) as u64;
    format!(
        "{:02}:{:02}:{:02}",
        total / 3600,
        (total / 60) % 60,
        total % 60
    )
}
