mod engine;

use tauri::{Manager, RunEvent, WindowEvent};

use crate::engine::{get_engine_info, EngineState};

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    let app = tauri::Builder::default()
        .plugin(tauri_plugin_shell::init())
        .manage(EngineState::new())
        .setup(|app| {
            let state = app.state::<EngineState>();
            state.start(app.handle().clone());
            Ok(())
        })
        .on_window_event(|window, event| {
            if matches!(
                event,
                WindowEvent::CloseRequested { .. } | WindowEvent::Destroyed
            ) {
                window.app_handle().state::<EngineState>().shutdown();
            }
        })
        .invoke_handler(tauri::generate_handler![get_engine_info])
        .build(tauri::generate_context!())
        .expect("failed to build MaxOut application");

    app.run(|app_handle, event| {
        if matches!(event, RunEvent::ExitRequested { .. } | RunEvent::Exit) {
            app_handle.state::<EngineState>().shutdown();
        }
    });
}
