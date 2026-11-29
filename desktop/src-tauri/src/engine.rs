use std::sync::Mutex;
use std::time::Duration;

use serde::{Deserialize, Serialize};
use tauri::{AppHandle, Emitter, Manager, State};
use tauri_plugin_shell::process::{CommandChild, CommandEvent};
use tauri_plugin_shell::ShellExt;
use tokio::sync::watch;

const STARTUP_TIMEOUT: Duration = Duration::from_secs(10);

#[derive(Clone, Serialize)]
pub struct EngineInfo {
    pub port: u16,
    pub token: String,
}

#[derive(Deserialize)]
struct ReadyEvent {
    event: String,
    port: u16,
}

#[derive(Clone)]
enum BootStatus {
    Starting,
    Ready(EngineInfo),
    Failed(String),
}

struct EngineInner {
    child: Option<CommandChild>,
    shutting_down: bool,
}

pub struct EngineState {
    inner: Mutex<EngineInner>,
    status_tx: watch::Sender<BootStatus>,
    status_rx: watch::Receiver<BootStatus>,
}

impl EngineState {
    pub fn new() -> Self {
        let (status_tx, status_rx) = watch::channel(BootStatus::Starting);
        Self {
            inner: Mutex::new(EngineInner {
                child: None,
                shutting_down: false,
            }),
            status_tx,
            status_rx,
        }
    }

    /// Spawns the bundled Go engine binary, awaits its `ready` stdout line,
    /// and monitors stderr/exit events in the background.
    pub fn start(&self, app: AppHandle) {
        let token = match generate_token() {
            Ok(t) => t,
            Err(err) => {
                let _ = self.status_tx.send(BootStatus::Failed(err));
                return;
            }
        };

        let sidecar = match app.shell().sidecar("engine") {
            Ok(cmd) => cmd.args(["--port", "0", "--token", &token]),
            Err(err) => {
                let _ = self.status_tx.send(BootStatus::Failed(format!(
                    "engine binary unavailable: {err}"
                )));
                return;
            }
        };

        let (mut rx, child) = match sidecar.spawn() {
            Ok(pair) => pair,
            Err(err) => {
                let _ = self
                    .status_tx
                    .send(BootStatus::Failed(format!("failed to start engine: {err}")));
                return;
            }
        };

        if let Ok(mut guard) = self.inner.lock() {
            guard.shutting_down = false;
            guard.child = Some(child);
        }

        let status_tx = self.status_tx.clone();
        tauri::async_runtime::spawn(async move {
            let mut stdout_buf = String::new();
            let mut ready_sent = false;
            let deadline = tokio::time::Instant::now() + STARTUP_TIMEOUT;

            loop {
                let next_event = if ready_sent {
                    rx.recv().await
                } else {
                    match tokio::time::timeout_at(deadline, rx.recv()).await {
                        Ok(ev) => ev,
                        Err(_) => {
                            let _ = status_tx.send(BootStatus::Failed(
                                "engine timed out waiting for ready handshake".to_string(),
                            ));
                            let state = app.state::<EngineState>();
                            state.kill_child_only();
                            return;
                        }
                    }
                };

                let Some(event) = next_event else {
                    if !ready_sent {
                        let _ = status_tx.send(BootStatus::Failed(
                            "engine exited before becoming ready".to_string(),
                        ));
                    }
                    return;
                };

                match event {
                    CommandEvent::Stdout(bytes) => {
                        if ready_sent {
                            continue;
                        }
                        stdout_buf.push_str(&String::from_utf8_lossy(&bytes));
                        while let Some(newline_idx) = stdout_buf.find('\n') {
                            let line = stdout_buf[..newline_idx].trim().to_string();
                            stdout_buf.drain(..=newline_idx);
                            if line.is_empty() {
                                continue;
                            }
                            if let Ok(ready) = serde_json::from_str::<ReadyEvent>(&line) {
                                if ready.event == "ready" && ready.port > 0 {
                                    ready_sent = true;
                                    let _ = status_tx.send(BootStatus::Ready(EngineInfo {
                                        port: ready.port,
                                        token: token.clone(),
                                    }));
                                    break;
                                }
                            }
                        }
                    }
                    CommandEvent::Stderr(bytes) => {
                        eprint!("[engine] {}", String::from_utf8_lossy(&bytes));
                    }
                    CommandEvent::Error(err) => {
                        eprintln!("[engine] process error: {err}");
                        if !ready_sent {
                            let _ = status_tx.send(BootStatus::Failed(err));
                        }
                    }
                    CommandEvent::Terminated(payload) => {
                        let state = app.state::<EngineState>();
                        let expected = state.mark_terminated();
                        if !ready_sent {
                            let _ = status_tx.send(BootStatus::Failed(format!(
                                "engine exited early (code {:?})",
                                payload.code
                            )));
                        } else if !expected {
                            let _ = status_tx.send(BootStatus::Failed(
                                "engine stopped unexpectedly".to_string(),
                            ));
                            let _ = app.emit("engine-crashed", payload.code);
                        }
                        return;
                    }
                    _ => {}
                }
            }
        });
    }

    fn kill_child_only(&self) {
        let child = self.inner.lock().ok().and_then(|mut g| g.child.take());
        if let Some(child) = child {
            let _ = child.kill();
        }
    }

    fn mark_terminated(&self) -> bool {
        if let Ok(mut guard) = self.inner.lock() {
            guard.child = None;
            return guard.shutting_down;
        }
        false
    }

    /// Terminates the running engine child process immediately. Safe to call multiple times.
    pub fn shutdown(&self) {
        let child = self.inner.lock().ok().and_then(|mut guard| {
            guard.shutting_down = true;
            guard.child.take()
        });
        if let Some(child) = child {
            let _ = child.kill();
        }
    }

    pub async fn wait_for_info(&self, app: &AppHandle) -> Result<EngineInfo, String> {
        let mut rx = self.status_rx.clone();
        if matches!(&*rx.borrow(), BootStatus::Failed(_)) {
            let _ = self.status_tx.send(BootStatus::Starting);
            self.start(app.clone());
        }

        loop {
            let status = rx.borrow_and_update().clone();
            match status {
                BootStatus::Ready(info) => return Ok(info),
                BootStatus::Failed(msg) => return Err(msg),
                BootStatus::Starting => {
                    if rx.changed().await.is_err() {
                        return Err("engine state channel closed".to_string());
                    }
                }
            }
        }
    }
}

impl Drop for EngineState {
    fn drop(&mut self) {
        self.shutdown();
    }
}

#[tauri::command]
pub async fn get_engine_info(
    app: AppHandle,
    state: State<'_, EngineState>,
) -> Result<EngineInfo, String> {
    state.wait_for_info(&app).await
}

fn generate_token() -> Result<String, String> {
    let mut bytes = [0u8; 32];
    getrandom::getrandom(&mut bytes).map_err(|e| format!("failed to generate token: {e}"))?;
    Ok(bytes.iter().map(|b| format!("{b:02x}")).collect())
}
