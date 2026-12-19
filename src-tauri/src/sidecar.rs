use rand::RngCore;
use serde::{Deserialize, Serialize};
use serde_json::Value;
use std::path::PathBuf;
use std::process::Stdio;
use std::sync::Arc;
use tauri::ipc::Channel;
use tauri::{AppHandle, Emitter};
use tauri_plugin_notification::NotificationExt;
use tokio::io::{AsyncBufReadExt, AsyncWriteExt, BufReader};
use tokio::net::UnixStream;
use tokio::process::{Child, ChildStdin, Command};
use tokio::sync::Mutex;

#[derive(Serialize)]
struct RpcRequest<'a> {
    id: String,
    token: &'a str,
    method: &'a str,
    params: Value,
}

#[derive(Deserialize)]
struct RpcResponse {
    #[allow(dead_code)]
    id: String,
    result: Option<Value>,
    error: Option<String>,
}

#[derive(Deserialize)]
struct EventPush {
    event: String,
    data: Value,
}

pub struct SidecarManager {
    pub sock_path: PathBuf,
    pub token: String,
    child: Mutex<Option<Child>>,
    _stdin_guard: Mutex<Option<ChildStdin>>,
    scan_channel: Arc<Mutex<Option<Channel<Value>>>>,
}

impl SidecarManager {
    pub fn new() -> Self {
        let mut bytes = [0u8; 32];
        rand::rng().fill_bytes(&mut bytes);
        let token = bytes.iter().map(|b| format!("{:02x}", b)).collect::<String>();

        let uid = unsafe { libc_geteuid() };
        let sock_path = std::env::temp_dir().join(format!("diskforge-{}-{}.sock", uid, std::process::id()));

        Self {
            sock_path,
            token,
            child: Mutex::new(None),
            _stdin_guard: Mutex::new(None),
            scan_channel: Arc::new(Mutex::new(None)),
        }
    }

    pub async fn set_scan_channel(&self, ch: Channel<Value>) {
        let mut guard = self.scan_channel.lock().await;
        *guard = Some(ch);
    }

    fn resolve_sidecar_binary() -> PathBuf {
        if let Ok(exe) = std::env::current_exe() {
            if let Some(dir) = exe.parent() {
                let bundled = dir.join("diskforge-core");
                if bundled.exists() {
                    return bundled;
                }
                let arch_bin = dir.join("diskforge-core-aarch64-apple-darwin");
                if arch_bin.exists() {
                    return arch_bin;
                }
            }
        }
        // Fallback for dev / cargo run
        let manifest_dir = PathBuf::from(env!("CARGO_MANIFEST_DIR"));
        let dev_arm = manifest_dir.join("binaries/diskforge-core-aarch64-apple-darwin");
        if dev_arm.exists() {
            return dev_arm;
        }
        manifest_dir.join("binaries/diskforge-core-x86_64-apple-darwin")
    }

    pub async fn start(&self, app: AppHandle) -> Result<(), String> {
        let bin = Self::resolve_sidecar_binary();
        if !bin.exists() {
            return Err(format!("diskforge-core binary not found at {:?}", bin));
        }

        let _ = std::fs::remove_file(&self.sock_path);

        let mut cmd = Command::new(&bin);
        cmd.arg("--socket")
            .arg(&self.sock_path)
            .env("DISKFORGE_SESSION_TOKEN", &self.token)
            .stdin(Stdio::piped())
            .stdout(Stdio::null())
            .stderr(Stdio::inherit());

        let mut child = cmd.spawn().map_err(|e| format!("failed to spawn sidecar: {}", e))?;
        let stdin = child.stdin.take();

        *self.child.lock().await = Some(child);
        *self._stdin_guard.lock().await = stdin;

        // Wait for UDS socket readiness
        for _ in 0..60 {
            if self.sock_path.exists() {
                if UnixStream::connect(&self.sock_path).await.is_ok() {
                    break;
                }
            }
            tokio::time::sleep(std::time::Duration::from_millis(50)).await;
        }

        // Start event subscriber loop
        let sock = self.sock_path.clone();
        let tok = self.token.clone();
        let scan_ch = self.scan_channel.clone();

        tokio::spawn(async move {
            loop {
                match UnixStream::connect(&sock).await {
                    Ok(mut stream) => {
                        let req = serde_json::json!({
                            "id": "sub-1",
                            "token": tok,
                            "method": "subscribe_events",
                            "params": {}
                        });
                        let mut line = serde_json::to_vec(&req).unwrap_or_default();
                        line.push(b'\n');
                        if stream.write_all(&line).await.is_err() {
                            tokio::time::sleep(std::time::Duration::from_millis(300)).await;
                            continue;
                        }

                        let mut reader = BufReader::new(stream).lines();
                        while let Ok(Some(msg)) = reader.next_line().await {
                            if let Ok(push) = serde_json::from_str::<EventPush>(&msg) {
                                match push.event.as_str() {
                                    "scan_progress" => {
                                        if let Some(ch) = scan_ch.lock().await.as_ref() {
                                            let _ = ch.send(serde_json::json!({
                                                "event": "progress",
                                                "data": push.data
                                            }));
                                        }
                                    }
                                    "scan_complete" => {
                                        if let Some(ch) = scan_ch.lock().await.as_ref() {
                                            let _ = ch.send(serde_json::json!({
                                                "event": "complete",
                                                "data": push.data
                                            }));
                                        }
                                        let _ = app.emit("diskforge://scan-complete", &push.data);
                                    }
                                    "trash_event" => {
                                        let _ = app.emit("diskforge://trash-event", &push.data);
                                        if let Some(app_name) = push.data.get("appName").and_then(|v| v.as_str()) {
                                            let bytes = push.data.get("leftoverBytes").and_then(|v| v.as_u64()).unwrap_or(0);
                                            if bytes > 0 {
                                                let mb = (bytes as f64) / 1_000_000.0;
                                                let _ = app.notification()
                                                    .builder()
                                                    .title(format!("{} moved to Trash", app_name))
                                                    .body(format!("{:.1} MB of orphaned Library leftovers detected. Open Duplicates & Apps to review.", mb))
                                                    .show();
                                            }
                                        }
                                    }
                                    _ => {}
                                }
                            }
                        }
                    }
                    Err(_) => {
                        tokio::time::sleep(std::time::Duration::from_millis(300)).await;
                    }
                }
            }
        });

        Ok(())
    }

    pub async fn call(&self, method: &str, params: Value) -> Result<Value, String> {
        let mut stream = UnixStream::connect(&self.sock_path)
            .await
            .map_err(|e| format!("sidecar UDS connect error: {}", e))?;

        let req = RpcRequest {
            id: uuid::Uuid::new_v4().to_string(),
            token: &self.token,
            method,
            params,
        };
        let mut payload = serde_json::to_vec(&req).map_err(|e| e.to_string())?;
        payload.push(b'\n');

        stream.write_all(&payload).await.map_err(|e| e.to_string())?;

        let mut reader = BufReader::new(stream);
        let mut resp_line = String::new();
        reader.read_line(&mut resp_line).await.map_err(|e| e.to_string())?;

        let resp: RpcResponse = serde_json::from_str(&resp_line)
            .map_err(|e| format!("invalid sidecar response: {}", e))?;
        if let Some(err) = resp.error {
            if !err.is_empty() {
                return Err(err);
            }
        }
        Ok(resp.result.unwrap_or(Value::Null))
    }

    pub async fn shutdown(&self) {
        *self._stdin_guard.lock().await = None;
        if let Some(mut ch) = self.child.lock().await.take() {
            let _ = ch.kill().await;
        }
        let _ = std::fs::remove_file(&self.sock_path);
    }
}

extern "C" {
    fn geteuid() -> u32;
}

unsafe fn libc_geteuid() -> u32 {
    geteuid()
}
