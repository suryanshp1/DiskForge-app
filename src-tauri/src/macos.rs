use serde::Serialize;
use std::path::PathBuf;
use std::process::Command;

#[derive(Serialize)]
#[serde(rename_all = "camelCase")]
pub struct FdaStatus {
    pub granted: bool,
    pub probe_path: String,
    pub note: String,
}

/// Performs a benign read probe on ~/Library/Mail (TCC-protected under Full Disk Access)
/// without triggering any OS authorization prompts.
pub fn check_fda_status() -> FdaStatus {
    let home = std::env::var("HOME").unwrap_or_else(|_| "/tmp".into());
    let mail_dir = PathBuf::from(&home).join("Library/Mail");
    let granted = std::fs::read_dir(&mail_dir).is_ok();
    let note = if granted {
        "Full Disk Access active — System Data, Mail, Messages, and Safari caches inspectable."
    } else {
        "Running in FDA-Optional mode — Home, Xcode, Node, Docker, and AI scans work without FDA. Grant FDA in System Settings to inspect Mail/Messages/System Data."
    };
    FdaStatus {
        granted,
        probe_path: mail_dir.to_string_lossy().to_string(),
        note: note.to_string(),
    }
}

pub fn open_fda_settings() -> Result<(), String> {
    Command::new("open")
        .arg("x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles")
        .spawn()
        .map_err(|e| e.to_string())?;
    Ok(())
}

pub fn reveal_in_finder(path: &str) -> Result<(), String> {
    Command::new("open")
        .arg("-R")
        .arg(path)
        .spawn()
        .map_err(|e| e.to_string())?;
    Ok(())
}

pub fn quick_look_preview(path: &str) -> Result<(), String> {
    let p = PathBuf::from(path);
    if !p.exists() {
        return Err(format!("Path does not exist: {}", path));
    }
    Command::new("qlmanage")
        .arg("-p")
        .arg(path)
        .stdout(std::process::Stdio::null())
        .stderr(std::process::Stdio::null())
        .spawn()
        .map_err(|e| format!("Failed to launch Quick Look: {}", e))?;
    Ok(())
}

pub fn quit_app_process(app_name: &str) -> Result<(), String> {
    // Allowlist safe developer app names or clean process quit
    let safe_name: String = app_name
        .chars()
        .filter(|c| c.is_alphanumeric() || *c == ' ' || *c == '-' || *c == '_')
        .collect();
    if safe_name.is_empty() {
        return Err("invalid app name".into());
    }
    let script = format!("tell application \"{}\" to quit", safe_name);
    let out = Command::new("osascript")
        .arg("-e")
        .arg(&script)
        .output()
        .map_err(|e| e.to_string())?;
    if !out.status.success() {
        // Fallback SIGTERM by exact process name
        let _ = Command::new("pkill").arg("-x").arg(&safe_name).output();
    }
    Ok(())
}
