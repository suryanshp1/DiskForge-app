mod commands;
mod macos;
mod sidecar;
mod tray;

use commands::AppState;
use sidecar::SidecarManager;
use std::sync::Arc;

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    let sidecar = Arc::new(SidecarManager::new());
    let sidecar_setup = sidecar.clone();
    let sidecar_exit = sidecar.clone();

    let app = tauri::Builder::default()
        .plugin(tauri_plugin_positioner::init())
        .plugin(tauri_plugin_notification::init())
        .plugin(tauri_plugin_global_shortcut::Builder::new().build())
        .manage(AppState { sidecar })
        .setup(move |app| {
            let handle = app.handle().clone();
            tauri::async_runtime::spawn(async move {
                if let Err(e) = sidecar_setup.start(handle).await {
                    eprintln!("Failed to start diskforge-core sidecar: {}", e);
                }
            });

            if let Err(e) = tray::setup_tray_and_hud(app.handle()) {
                eprintln!("Tray setup warning: {}", e);
            }
            Ok(())
        })
        .invoke_handler(tauri::generate_handler![
            commands::get_volume_metrics,
            commands::start_scan,
            commands::cancel_scan,
            commands::query_tree_node,
            commands::get_dev_candidates,
            commands::get_containers,
            commands::get_system_data,
            commands::get_snapshots,
            commands::get_ai_models,
            commands::get_app_leftovers,
            commands::get_clutter_candidates,
            commands::get_node_metadata,
            commands::find_duplicates,
            commands::replace_with_clone,
            commands::preview_cleanup,
            commands::execute_cleanup_manifest,
            commands::get_history,
            commands::get_growth_and_health,
            commands::check_fda_status,
            commands::open_fda_settings,
            commands::reveal_in_finder,
            commands::quick_look_preview,
            commands::quit_app_process,
            commands::open_dashboard_from_hud,
            commands::set_tray_badge,
        ])
        .build(tauri::generate_context!())
        .expect("error while building DiskForge");

    app.run(move |_app_handle, event| {
        if let tauri::RunEvent::Exit = event {
            let sc = sidecar_exit.clone();
            tauri::async_runtime::block_on(async move {
                sc.shutdown().await;
            });
        }
    });
}
