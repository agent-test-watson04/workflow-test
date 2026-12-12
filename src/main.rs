mod app;
mod persistence;
mod playback;
mod playlist;

use std::path::PathBuf;

use clap::Parser;

#[derive(Debug, Parser)]
#[command(
    name = "reelix",
    version,
    about = "A simple Linux desktop video player"
)]
struct Args {
    /// Video file or folder to open on startup
    input: Option<PathBuf>,
}

fn main() -> eframe::Result<()> {
    let args = Args::parse();
    let native_options = eframe::NativeOptions {
        viewport: eframe::egui::ViewportBuilder::default()
            .with_inner_size([1100.0, 760.0])
            .with_min_inner_size([640.0, 420.0])
            .with_title("Reelix"),
        ..Default::default()
    };

    eframe::run_native(
        "Reelix",
        native_options,
        Box::new(move |_creation_context| Ok(Box::new(app::ReelixApp::new(args.input)))),
    )
}
