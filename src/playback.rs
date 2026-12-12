use std::path::PathBuf;
use std::sync::mpsc::{self, Sender};
use std::sync::{Arc, Mutex, RwLock};
use std::thread::{self, JoinHandle};
use std::time::Duration;

use gstreamer as gst;
use gstreamer::prelude::*;
use gstreamer_app as gst_app;
use url::Url;

use crate::playlist::matching_subtitle;

#[derive(Clone, Debug, Default)]
pub struct PlaybackSnapshot {
    pub position_seconds: f64,
    pub duration_seconds: f64,
    pub current_file: Option<PathBuf>,
    pub position_ready: bool,
    pub volume: f64,
    pub speed: f64,
    pub playing: bool,
    pub muted: bool,
    pub error: Option<String>,
}

pub struct VideoFrame {
    pub width: usize,
    pub height: usize,
    pub rgb: Vec<u8>,
}

enum PlaybackCommand {
    Load(PathBuf, f64),
    Toggle,
    Seek(f64),
    Volume(f64),
    Mute(bool),
    Speed(f64),
    Shutdown,
}

pub struct Playback {
    commands: Sender<PlaybackCommand>,
    snapshot: Arc<RwLock<PlaybackSnapshot>>,
    frame: Arc<Mutex<Option<VideoFrame>>>,
    worker: Option<JoinHandle<()>>,
}

impl Playback {
    pub fn new() -> Result<Self, String> {
        gst::init().map_err(|error| format!("Could not initialize GStreamer: {error}"))?;
        let (commands, receiver) = mpsc::channel();
        let snapshot = Arc::new(RwLock::new(PlaybackSnapshot {
            volume: 0.8,
            speed: 1.0,
            ..Default::default()
        }));
        let frame = Arc::new(Mutex::new(None));
        let worker_snapshot = Arc::clone(&snapshot);
        let worker_frame = Arc::clone(&frame);
        let worker = thread::Builder::new()
            .name("reelix-playback".into())
            .spawn(move || playback_worker(receiver, worker_snapshot, worker_frame))
            .map_err(|error| format!("Could not start playback worker: {error}"))?;
        Ok(Self {
            commands,
            snapshot,
            frame,
            worker: Some(worker),
        })
    }

    pub fn load(&self, path: PathBuf, resume_seconds: f64) {
        let _ = self
            .commands
            .send(PlaybackCommand::Load(path, resume_seconds));
    }

    pub fn toggle(&self) {
        let _ = self.commands.send(PlaybackCommand::Toggle);
    }

    pub fn seek(&self, seconds: f64) {
        let _ = self.commands.send(PlaybackCommand::Seek(seconds.max(0.0)));
    }

    pub fn set_volume(&self, volume: f64) {
        let _ = self
            .commands
            .send(PlaybackCommand::Volume(volume.clamp(0.0, 1.0)));
    }

    pub fn set_muted(&self, muted: bool) {
        let _ = self.commands.send(PlaybackCommand::Mute(muted));
    }

    pub fn set_speed(&self, speed: f64) {
        let _ = self
            .commands
            .send(PlaybackCommand::Speed(speed.clamp(0.25, 4.0)));
    }

    pub fn snapshot(&self) -> PlaybackSnapshot {
        self.snapshot
            .read()
            .map(|snapshot| snapshot.clone())
            .unwrap_or_default()
    }

    pub fn take_frame(&self) -> Option<VideoFrame> {
        self.frame.lock().ok()?.take()
    }
}

impl Drop for Playback {
    fn drop(&mut self) {
        let _ = self.commands.send(PlaybackCommand::Shutdown);
        if let Some(worker) = self.worker.take() {
            let _ = worker.join();
        }
    }
}

fn playback_worker(
    commands: mpsc::Receiver<PlaybackCommand>,
    snapshot: Arc<RwLock<PlaybackSnapshot>>,
    frame: Arc<Mutex<Option<VideoFrame>>>,
) {
    let pipeline = match gst::ElementFactory::make("playbin").build() {
        Ok(pipeline) => pipeline,
        Err(error) => {
            set_error(
                &snapshot,
                format!("Could not create GStreamer playbin: {error}"),
            );
            return;
        }
    };

    let caps = gst::Caps::builder("video/x-raw")
        .field("format", "RGB")
        .build();
    let video_frame = Arc::clone(&frame);
    let sink = gst_app::AppSink::builder()
        .caps(&caps)
        .max_buffers(2)
        .drop(true)
        .sync(true)
        .callbacks(
            gst_app::AppSinkCallbacks::builder()
                .new_sample(move |appsink| {
                    let sample = appsink.pull_sample().map_err(|_| gst::FlowError::Eos)?;
                    let caps = sample.caps().ok_or(gst::FlowError::NotNegotiated)?;
                    let structure = caps.structure(0).ok_or(gst::FlowError::NotNegotiated)?;
                    let width = structure
                        .get::<i32>("width")
                        .map_err(|_| gst::FlowError::NotNegotiated)?
                        as usize;
                    let height = structure
                        .get::<i32>("height")
                        .map_err(|_| gst::FlowError::NotNegotiated)?
                        as usize;
                    let buffer = sample.buffer().ok_or(gst::FlowError::Error)?;
                    let map = buffer.map_readable().map_err(|_| gst::FlowError::Error)?;
                    let stride = (width * 3 + 3) & !3;
                    let required = stride.saturating_mul(height);
                    if width == 0 || height == 0 || map.size() < required {
                        return Err(gst::FlowError::NotNegotiated);
                    }
                    let mut rgb = Vec::with_capacity(width * height * 3);
                    for row in map.as_slice()[..required].chunks_exact(stride) {
                        rgb.extend_from_slice(&row[..width * 3]);
                    }
                    if let Ok(mut latest) = video_frame.lock() {
                        *latest = Some(VideoFrame { width, height, rgb });
                    }
                    Ok(gst::FlowSuccess::Ok)
                })
                .build(),
        )
        .build();
    pipeline.set_property("video-sink", &sink);
    pipeline.set_property("volume", 0.8_f64);

    let bus = match pipeline.bus() {
        Some(bus) => bus,
        None => {
            set_error(&snapshot, "GStreamer pipeline has no message bus".into());
            return;
        }
    };
    let mut active = false;
    let mut pending_resume = None;
    let mut current_speed = 1.0_f64;

    loop {
        match commands.recv_timeout(Duration::from_millis(80)) {
            Ok(PlaybackCommand::Load(path, resume)) => {
                let _ = pipeline.set_state(gst::State::Null);
                active = false;
                pending_resume = None;
                match path_to_uri(&path) {
                    Ok(uri) => {
                        clear_error(&snapshot);
                        pipeline.set_property("uri", uri.as_str());
                        if let Some(subtitle) = matching_subtitle(&path) {
                            match path_to_uri(&subtitle) {
                                Ok(subtitle_uri) => {
                                    pipeline.set_property("suburi", subtitle_uri.as_str())
                                }
                                Err(error) => set_error(
                                    &snapshot,
                                    format!("Could not open subtitle: {error}"),
                                ),
                            }
                        } else {
                            pipeline.set_property("suburi", Option::<&str>::None);
                        }
                        pending_resume = Some(resume.max(0.0));
                        match pipeline.set_state(gst::State::Playing) {
                            Ok(_) => active = true,
                            Err(error) => {
                                set_error(&snapshot, format!("Could not start playback: {error}"))
                            }
                        }
                        if let Ok(mut state) = snapshot.write() {
                            state.position_seconds = 0.0;
                            state.duration_seconds = 0.0;
                            state.current_file = Some(path.clone());
                            state.position_ready = false;
                            state.playing = active;
                        }
                    }
                    Err(error) => {
                        set_error(&snapshot, format!("Could not open video file: {error}"))
                    }
                }
            }
            Ok(PlaybackCommand::Toggle) if active => {
                let next = if snapshot.read().map(|state| state.playing).unwrap_or(false) {
                    gst::State::Paused
                } else {
                    gst::State::Playing
                };
                match pipeline.set_state(next) {
                    Ok(_) => {
                        if let Ok(mut state) = snapshot.write() {
                            state.playing = next == gst::State::Playing;
                        }
                    }
                    Err(error) => set_error(
                        &snapshot,
                        format!("Could not change playback state: {error}"),
                    ),
                }
            }
            Ok(PlaybackCommand::Seek(seconds)) if active => {
                pending_resume = Some(seconds);
                if let Ok(mut state) = snapshot.write() {
                    state.position_ready = false;
                }
            }
            Ok(PlaybackCommand::Volume(volume)) => {
                pipeline.set_property("volume", volume);
                if let Ok(mut state) = snapshot.write() {
                    state.volume = volume;
                }
            }
            Ok(PlaybackCommand::Mute(muted)) => {
                pipeline.set_property("mute", muted);
                if let Ok(mut state) = snapshot.write() {
                    state.muted = muted;
                }
            }
            Ok(PlaybackCommand::Speed(speed)) if active => {
                current_speed = speed;
                let position = pipeline
                    .query_position::<gst::ClockTime>()
                    .unwrap_or(gst::ClockTime::ZERO);
                let result = pipeline.seek(
                    speed,
                    gst::SeekFlags::FLUSH | gst::SeekFlags::ACCURATE,
                    gst::SeekType::Set,
                    position,
                    gst::SeekType::None,
                    gst::ClockTime::NONE,
                );
                if let Err(error) = result {
                    set_error(
                        &snapshot,
                        format!("Could not change playback speed: {error}"),
                    );
                }
                if let Ok(mut state) = snapshot.write() {
                    state.speed = speed;
                }
            }
            Ok(PlaybackCommand::Shutdown) | Err(mpsc::RecvTimeoutError::Disconnected) => break,
            Ok(_) | Err(mpsc::RecvTimeoutError::Timeout) => {}
        }

        while let Some(message) = bus.timed_pop(gst::ClockTime::ZERO) {
            use gst::MessageView;
            match message.view() {
                MessageView::Error(error) => {
                    set_error(
                        &snapshot,
                        format!("{}: {}", error.error(), error.debug().unwrap_or_default()),
                    );
                    active = false;
                }
                MessageView::Eos(..) => {
                    active = false;
                    if let Ok(mut state) = snapshot.write() {
                        state.playing = false;
                    }
                }
                _ => {}
            }
        }

        if active {
            if let Some(resume) = pending_resume {
                let duration = pipeline.query_duration::<gst::ClockTime>();
                if duration.is_some() {
                    if resume > 0.0 {
                        let position =
                            gst::ClockTime::from_nseconds((resume * 1_000_000_000.0) as u64);
                        if let Err(error) = pipeline
                            .seek_simple(gst::SeekFlags::FLUSH | gst::SeekFlags::KEY_UNIT, position)
                        {
                            set_error(
                                &snapshot,
                                format!("Could not seek to the requested position: {error}"),
                            );
                        }
                    }
                    pending_resume = None;
                    if let Ok(mut state) = snapshot.write() {
                        state.position_ready = true;
                    }
                }
            }
            if let Ok(mut state) = snapshot.write() {
                state.position_seconds = pipeline
                    .query_position::<gst::ClockTime>()
                    .map(|position| {
                        position.seconds() as f64 + position.nseconds() as f64 / 1_000_000_000.0
                    })
                    .unwrap_or(state.position_seconds);
                state.duration_seconds = pipeline
                    .query_duration::<gst::ClockTime>()
                    .map(|duration| {
                        duration.seconds() as f64 + duration.nseconds() as f64 / 1_000_000_000.0
                    })
                    .unwrap_or(state.duration_seconds);
                state.speed = current_speed;
            }
        }
    }
    let _ = pipeline.set_state(gst::State::Null);
}

fn set_error(snapshot: &RwLock<PlaybackSnapshot>, error: String) {
    if let Ok(mut state) = snapshot.write() {
        state.error = Some(error);
        state.playing = false;
    }
}

fn clear_error(snapshot: &RwLock<PlaybackSnapshot>) {
    if let Ok(mut state) = snapshot.write() {
        state.error = None;
    }
}

fn path_to_uri(path: &std::path::Path) -> Result<String, String> {
    Url::from_file_path(path)
        .map(String::from)
        .map_err(|()| format!("{} cannot be represented as a file URI", path.display()))
}
