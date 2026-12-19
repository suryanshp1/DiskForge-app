use crate::macos::{self, FdaStatus};
use crate::sidecar::SidecarManager;
use crate::tray;
use serde_json::{json, Value};
use std::sync::Arc;
use tauri::ipc::Channel;
use tauri::{AppHandle, Manager, State};

pub struct AppState {
    pub sidecar: Arc<SidecarManager>,
}

#[tauri::command]
pub async fn get_volume_metrics(state: State<'_, AppState>, path: Option<String>) -> Result<Value, String> {
    state
        .sidecar
        .call("get_volume_metrics", json!({ "path": path.unwrap_or_else(|| "/".to_string()) }))
        .await
}

#[tauri::command]
pub async fn start_scan(
    state: State<'_, AppState>,
    root_path: Option<String>,
    on_event: Channel<Value>,
) -> Result<Value, String> {
    state.sidecar.set_scan_channel(on_event).await;
    state
        .sidecar
        .call("start_scan", json!({ "rootPath": root_path.unwrap_or_default() }))
        .await
}

#[tauri::command]
pub async fn cancel_scan(state: State<'_, AppState>) -> Result<Value, String> {
    state.sidecar.call("cancel_scan", json!({})).await
}

#[tauri::command]
pub async fn query_tree_node(
    state: State<'_, AppState>,
    path: String,
    depth: Option<i32>,
    max_children: Option<i32>,
) -> Result<Value, String> {
    state
        .sidecar
        .call(
            "query_tree_node",
            json!({
                "path": path,
                "depth": depth.unwrap_or(2),
                "maxChildren": max_children.unwrap_or(48)
            }),
        )
        .await
}

#[tauri::command]
pub async fn get_dev_candidates(state: State<'_, AppState>) -> Result<Value, String> {
    state.sidecar.call("get_dev_candidates", json!({})).await
}

#[tauri::command]
pub async fn get_containers(state: State<'_, AppState>) -> Result<Value, String> {
    state.sidecar.call("get_containers", json!({})).await
}

#[tauri::command]
pub async fn get_system_data(state: State<'_, AppState>) -> Result<Value, String> {
    state.sidecar.call("get_system_data", json!({})).await
}

#[tauri::command]
pub async fn get_snapshots(state: State<'_, AppState>) -> Result<Value, String> {
    state.sidecar.call("get_snapshots", json!({})).await
}

#[tauri::command]
pub async fn get_ai_models(state: State<'_, AppState>) -> Result<Value, String> {
    state.sidecar.call("get_ai_models", json!({})).await
}

#[tauri::command]
pub async fn get_app_leftovers(state: State<'_, AppState>) -> Result<Value, String> {
    state.sidecar.call("get_app_leftovers", json!({})).await
}

#[tauri::command]
pub async fn get_clutter_candidates(
    state: State<'_, AppState>,
    min_age_days: Option<i32>,
) -> Result<Value, String> {
    state
        .sidecar
        .call(
            "get_clutter_candidates",
            json!({ "minAgeDays": min_age_days.unwrap_or(7) }),
        )
        .await
}

#[tauri::command]
pub async fn get_node_metadata(state: State<'_, AppState>, path: String) -> Result<Value, String> {
    state
        .sidecar
        .call("get_node_metadata", json!({ "path": path }))
        .await
}

#[tauri::command]
pub async fn find_duplicates(
    state: State<'_, AppState>,
    roots: Option<Vec<String>>,
    min_size_bytes: Option<u64>,
) -> Result<Value, String> {
    state
        .sidecar
        .call(
            "find_duplicates",
            json!({
                "roots": roots.unwrap_or_default(),
                "minSizeBytes": min_size_bytes.unwrap_or(1048576)
            }),
        )
        .await
}

#[tauri::command]
pub async fn replace_with_clone(
    state: State<'_, AppState>,
    canonical_path: String,
    target_path: String,
) -> Result<Value, String> {
    state
        .sidecar
        .call(
            "replace_with_clone",
            json!({
                "canonicalPath": canonical_path,
                "targetPath": target_path
            }),
        )
        .await
}

#[tauri::command]
pub async fn preview_cleanup(state: State<'_, AppState>, items: Value) -> Result<Value, String> {
    state
        .sidecar
        .call("preview_cleanup", json!({ "items": items }))
        .await
}

#[tauri::command]
pub async fn execute_cleanup_manifest(
    state: State<'_, AppState>,
    manifest: Value,
    confirm_danger: bool,
) -> Result<Value, String> {
    state
        .sidecar
        .call(
            "execute_cleanup",
            json!({
                "manifest": manifest,
                "confirmDanger": confirm_danger
            }),
        )
        .await
}

#[tauri::command]
pub async fn get_history(state: State<'_, AppState>) -> Result<Value, String> {
    state.sidecar.call("get_history", json!({})).await
}

#[tauri::command]
pub async fn get_growth_and_health(state: State<'_, AppState>) -> Result<Value, String> {
    state.sidecar.call("get_growth_and_health", json!({})).await
}

#[tauri::command]
pub fn check_fda_status() -> FdaStatus {
    macos::check_fda_status()
}

#[tauri::command]
pub fn open_fda_settings() -> Result<(), String> {
    macos::open_fda_settings()
}

#[tauri::command]
pub fn reveal_in_finder(path: String) -> Result<(), String> {
    macos::reveal_in_finder(&path)
}

#[tauri::command]
pub fn quick_look_preview(path: String) -> Result<(), String> {
    macos::quick_look_preview(&path)
}

#[tauri::command]
pub fn quit_app_process(app_name: String) -> Result<(), String> {
    macos::quit_app_process(&app_name)
}

#[tauri::command]
pub fn open_dashboard_from_hud(app: AppHandle) {
    if let Some(hud) = app.get_webview_window("hud") {
        let _ = hud.hide();
    }
    tray::show_main_window(&app);
}

#[tauri::command]
pub fn set_tray_badge(app: AppHandle, label: String) -> Result<(), String> {
    if let Some(tray_icon) = app.tray_by_id("diskforge-tray") {
        let title = if label.is_empty() { None } else { Some(label) };
        tray_icon.set_title(title).map_err(|e| e.to_string())?;
    }
    Ok(())
}
