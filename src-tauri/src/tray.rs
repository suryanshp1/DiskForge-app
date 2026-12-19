use tauri::menu::{Menu, MenuItem};
use tauri::tray::{MouseButton, MouseButtonState, TrayIconBuilder, TrayIconEvent};
use tauri::{AppHandle, Manager, WindowEvent};
use tauri_plugin_global_shortcut::{Code, GlobalShortcutExt, Modifiers, Shortcut, ShortcutState};
use tauri_plugin_positioner::{Position, WindowExt};

#[cfg(target_os = "macos")]
use window_vibrancy::{apply_vibrancy, NSVisualEffectMaterial};

pub fn toggle_hud(app: &AppHandle) {
    if let Some(hud) = app.get_webview_window("hud") {
        let is_vis = hud.is_visible().unwrap_or(false);
        if is_vis {
            let _ = hud.hide();
        } else {
            let _ = hud.move_window(Position::TrayCenter);
            let _ = hud.show();
            let _ = hud.set_focus();
        }
    }
}

pub fn show_main_window(app: &AppHandle) {
    if let Some(main_win) = app.get_webview_window("main") {
        let _ = main_win.show();
        let _ = main_win.set_focus();
    }
}

pub fn setup_tray_and_hud(app: &AppHandle) -> Result<(), String> {
    if let Some(hud) = app.get_webview_window("hud") {
        #[cfg(target_os = "macos")]
        {
            let _ = apply_vibrancy(&hud, NSVisualEffectMaterial::Popover, None, Some(14.0));
        }

        let hud_clone = hud.clone();
        hud.on_window_event(move |event| {
            if let WindowEvent::Focused(false) = event {
                let _ = hud_clone.hide();
            }
        });
    }

    let open_item = MenuItem::with_id(app, "open_main", "Open DiskForge Dashboard", true, None::<&str>)
        .map_err(|e| e.to_string())?;
    let toggle_item = MenuItem::with_id(app, "toggle_hud", "Toggle HUD Popover (⌘⇧D)", true, None::<&str>)
        .map_err(|e| e.to_string())?;
    let quit_item = MenuItem::with_id(app, "quit", "Quit DiskForge", true, None::<&str>)
        .map_err(|e| e.to_string())?;

    let menu = Menu::with_items(app, &[&open_item, &toggle_item, &quit_item])
        .map_err(|e| e.to_string())?;

    let tray_icon = tauri::include_image!("icons/tray-icon@2x.png");

    TrayIconBuilder::with_id("diskforge-tray")
        .icon_templated(tray_icon)
        .tooltip("DiskForge — APFS Storage Telemetry")
        .menu(&menu)
        .show_menu_on_left_click(false)
        .on_menu_event(|app, event| match event.id.as_ref() {
            "open_main" => show_main_window(app),
            "toggle_hud" => toggle_hud(app),
            "quit" => {
                app.exit(0);
            }
            _ => {}
        })
        .on_tray_icon_event(|tray, event| {
            tauri_plugin_positioner::on_tray_event(tray.app_handle(), &event);
            if let TrayIconEvent::Click {
                button: MouseButton::Left,
                button_state: MouseButtonState::Up,
                ..
            } = event
            {
                toggle_hud(tray.app_handle());
            }
        })
        .build(app)
        .map_err(|e| e.to_string())?;

    // Global shortcut Cmd+Shift+D to toggle HUD
    let shortcut = Shortcut::new(Some(Modifiers::SUPER | Modifiers::SHIFT), Code::KeyD);
    let app_handle = app.clone();
    let _ = app.global_shortcut().on_shortcut(shortcut, move |_app, _sc, event| {
        if event.state == ShortcutState::Pressed {
            toggle_hud(&app_handle);
        }
    });

    Ok(())
}
