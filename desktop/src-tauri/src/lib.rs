use serde::{Deserialize, Serialize};
use std::fs;
use std::path::PathBuf;
use std::process::{Child, Command};
use std::collections::HashMap;
use std::sync::Mutex;
use std::time::{Duration, Instant};
use tauri::menu::{CheckMenuItem, Menu, MenuItem, PredefinedMenuItem};
use tauri::image::Image;
use tauri::tray::TrayIconBuilder;
use tauri::{AppHandle, Emitter, Manager, WebviewUrl, WebviewWindowBuilder};
use tauri_plugin_autostart::{MacosLauncher, ManagerExt as AutostartExt};
use tauri_plugin_notification::NotificationExt;

/* ==========================================================================
   Cairn 桌面壳
   --------------------------------------------------------------------------
   两个入口，一套界面：
     local  —— 拉起同目录的 researchd，指向 127.0.0.1:<port>
     remote —— 直接指向 config.json 里的 remote_url
   浮窗和托盘灯读的是当前入口的 /api/agent/live，切换后一秒内就跟着变。
   便携版在 exe 同目录保存配置和数据；安装版使用用户数据目录。

   关主窗口只隐藏，不退出；要退出走托盘菜单。
   ========================================================================== */

#[derive(Clone, Serialize, Deserialize)]
struct Config {
    mode: String,
    remote_url: String,
    port: u16,
    /// 远程入口的访问令牌，本地入口自动从 data/token.txt 读
    #[serde(default)]
    remote_token: String,
    /// 启动时是否打开看板窗口；关掉就只留托盘和浮窗
    #[serde(default = "default_true")]
    show_window: bool,
    /// 空闲多少分钟后自动隐藏浮窗（0 = 从不）；来任务时自动弹出
    #[serde(default)]
    overlay_idle_minutes: u32,
}

fn default_true() -> bool {
    true
}

/// 浮窗的空闲自动隐藏。只认四个档位，别的配置值一律当「从不」。
#[derive(Debug, PartialEq, Eq, Clone, Copy)]
enum OverlayAction { Show, Hide, Keep }

fn overlay_idle_action(state: &str, minutes: u32, idle_secs: u64, auto_hidden: bool) -> OverlayAction {
    if minutes == 0 || matches!(state, "work" | "wait" | "err") {
        return if auto_hidden { OverlayAction::Show } else { OverlayAction::Keep };
    }
    if idle_secs >= minutes as u64 * 60 {
        return if auto_hidden { OverlayAction::Keep } else { OverlayAction::Hide };
    }
    OverlayAction::Keep
}

impl Default for Config {
    fn default() -> Self {
        Self {
            mode: "local".into(),
            remote_url: String::new(),
            port: 20114,
            remote_token: String::new(),
            show_window: true,
            overlay_idle_minutes: 0,
        }
    }
}

#[derive(Clone, Default, Serialize, Deserialize)]
struct LiveSession {
    #[serde(default)]
    tool: String,
    #[serde(default)]
    name: String,
    #[serde(default)]
    state: String,
    #[serde(default)]
    age: String,
    /// 距最近一次上报多久，浮窗显示成「3m前」
    #[serde(default)]
    last: String,
    /// 哪台机器在跑，浮窗第一行显示「工具 · 机器」
    #[serde(default)]
    device: String,
    #[serde(default)]
    seen: i64,
}

#[derive(Clone, Deserialize)]
struct AgentAlert {
    id: i64,
    session_id: String,
    name: String,
    state: String,
}

#[derive(Clone, Deserialize)]
struct AlertBatch { cursor: i64, events: Vec<AgentAlert> }

#[derive(Clone, Default, Serialize, Deserialize)]
struct Live {
    state: String,
    text: String,
    #[serde(default)]
    main: String,
    #[serde(default)]
    sessions: Vec<LiveSession>,
    #[serde(default, skip_serializing)]
    alerts: Option<AlertBatch>,
    #[serde(default)]
    work: i64,
    #[serde(default)]
    wait: i64,
    #[serde(default)]
    err: i64,
    #[serde(default)]
    late: i64,
    #[serde(default)]
    due: String,
}

/// 托盘里的三个勾选项。设置窗口改了入口或自启，勾选要跟着走，
/// 否则界面上显示的状态和实际配置会对不上。
struct TrayChecks {
    local: CheckMenuItem<tauri::Wry>,
    remote: CheckMenuItem<tauri::Wry>,
    autostart: CheckMenuItem<tauri::Wry>,
}

struct AppState {
    root: PathBuf,
    cfg: Mutex<Config>,
    base: Mutex<String>,
    child: Mutex<Option<Child>>,
    /// 当前 Agent 状态，给托盘闪灯线程读
    tray_state: Mutex<String>,
    checks: Mutex<Option<TrayChecks>>,
}

/* ---------------------------------------------------------------- 托盘图标
   状态灯用 128×128 的实心圆，本来就是给 16px 托盘用的，
   缩下去还是干净的圆点。闪烁靠一个「变暗版」来回切——不能用全透明帧，
   Windows 托盘遇到全透明会画成黑方块。 */

fn build_tray_icons() -> HashMap<String, Image<'static>> {
    let files: &[(&str, &[u8])] = &[
        ("work", include_bytes!("../icons/status/green.png")),
        ("wait", include_bytes!("../icons/status/yellow.png")),
        ("err", include_bytes!("../icons/status/red.png")),
        ("done", include_bytes!("../icons/status/blue.png")),
        ("idle", include_bytes!("../icons/status/gray.png")),
        ("offline", include_bytes!("../icons/status/gray.png")),
    ];

    let mut map = HashMap::new();
    for (key, data) in files {
        let img = image::load_from_memory(data).expect("状态图标解码失败");
        let rgba = img.to_rgba8();
        let (w, h) = (rgba.width(), rgba.height());

        map.insert(key.to_string(), Image::new_owned(rgba.clone().into_raw(), w, h));

        // 变暗版：只压 RGB，alpha 原样保留，轮廓才不塌
        let mut dim = rgba;
        for px in dim.pixels_mut() {
            px[0] = (px[0] as u32 * 2 / 5) as u8;
            px[1] = (px[1] as u32 * 2 / 5) as u8;
            px[2] = (px[2] as u32 * 2 / 5) as u8;
        }
        map.insert(format!("{}_dim", key), Image::new_owned(dim.into_raw(), w, h));
    }
    map
}

fn exe_dir() -> PathBuf {
    std::env::current_exe()
        .ok()
        .and_then(|p| p.parent().map(|p| p.to_path_buf()))
        .unwrap_or_else(|| PathBuf::from("."))
}

fn sidecar_path() -> PathBuf {
    exe_dir().join(if cfg!(windows) { "researchd.exe" } else { "researchd" })
}

fn live_token(root: &std::path::Path, cfg: &Config) -> String {
    if cfg.mode == "local" {
        fs::read_to_string(root.join("data").join("token.txt"))
            .map(|s| s.trim().to_string())
            .unwrap_or_default()
    } else {
        cfg.remote_token.trim().to_string()
    }
}

fn load_cfg(root: &std::path::Path) -> Config {
    fs::read_to_string(root.join("config.json"))
        .ok()
        .and_then(|s| serde_json::from_str(&s).ok())
        .unwrap_or_default()
}

fn save_cfg(root: &std::path::Path, c: &Config) -> Result<(), String> {
    let s = serde_json::to_string_pretty(c).map_err(|err| err.to_string())?;
    fs::write(root.join("config.json"), s).map_err(|err| format!("无法保存配置：{err}"))
}

fn stop_local(st: &AppState) {
    if let Some(mut child) = st.child.lock().unwrap().take() {
        let _ = child.kill();
        let _ = child.wait();
    }
}

/// 拉起本地服务并等端口通，返回可访问的 base url。
fn start_local(st: &AppState) -> String {
    stop_local(st);

    let cfg = st.cfg.lock().unwrap().clone();
    let url = format!("http://127.0.0.1:{}", cfg.port);
    let bin = sidecar_path();
    if !bin.exists() {
        return url;
    }
    let data = st.root.join("data");
    let _ = fs::create_dir_all(&data);

    let mut cmd = Command::new(&bin);
    cmd.arg("-addr")
        .arg(format!("127.0.0.1:{}", cfg.port))
        .arg("-data")
        .arg(&data)
        .arg("-parent")
        .arg(std::process::id().to_string());

    #[cfg(windows)]
    {
        use std::os::windows::process::CommandExt;
        cmd.creation_flags(0x0800_0000); // 不弹控制台
    }

    if let Ok(child) = cmd.spawn() {
        *st.child.lock().unwrap() = Some(child);
    }

    for _ in 0..100 {
        if std::net::TcpStream::connect(("127.0.0.1", cfg.port)).is_ok() {
            break;
        }
        std::thread::sleep(Duration::from_millis(100));
    }
    url
}

/// 打开看板：页面是本地打包的，入口（本地 / 远程）只决定接口地址。
/// 窗口已经开着就只唤到前面，换入口由页面收到事件后自己刷新。
fn open_main(app: &AppHandle) {
    if let Some(w) = app.get_webview_window("main") {
        let _ = w.show();
        let _ = w.unminimize();
        let _ = w.set_focus();
        return;
    }

    let _ = WebviewWindowBuilder::new(app, "main", WebviewUrl::App("index.html".into()))
        .title("Cairn")
        .inner_size(1440.0, 940.0)
        .min_inner_size(1000.0, 680.0)
        .build();
}

/// 建窗口不能在 IPC / 事件线程上同步做，否则窗口停在 about:blank 且调用不返回。
fn open_main_async(app: &AppHandle) {
    let a = app.clone();
    std::thread::spawn(move || open_main(&a));
}

/// 页面启动时问一次：接口地址、令牌、当前入口。
#[derive(Serialize)]
struct BootInfo {
    api: String,
    key: String,
    mode: String,
}

#[tauri::command]
fn boot_info(app: AppHandle) -> BootInfo {
    let st = app.state::<AppState>();
    let cfg = st.cfg.lock().unwrap().clone();
    let key = live_token(&st.root, &cfg);
    let api = st.base.lock().unwrap().clone();
    BootInfo {
        api,
        key,
        mode: cfg.mode,
    }
}

/// 把托盘勾选拉回实际状态：入口看配置，自启问系统。
fn sync_checks(app: &AppHandle) {
    let st = app.state::<AppState>();
    let mode = st.cfg.lock().unwrap().mode.clone();
    let auto = app.autolaunch().is_enabled().unwrap_or(false);
    let guard = st.checks.lock().unwrap();
    if let Some(c) = guard.as_ref() {
        let _ = c.local.set_checked(mode == "local");
        let _ = c.remote.set_checked(mode == "remote");
        let _ = c.autostart.set_checked(auto);
    }
}

fn apply_mode(app: &AppHandle, mode: &str) {
    let st = app.state::<AppState>();

    let cfg_snapshot = {
        let mut cfg = st.cfg.lock().unwrap();
        let mut s = cfg.clone();
        s.mode = mode.to_string();
        if let Err(err) = save_cfg(&st.root, &s) {
            eprintln!("{err}");
            return;
        }
        *cfg = s.clone();
        s
    };

    let base = if mode == "local" {
        start_local(&st)
    } else {
        stop_local(&st);
        cfg_snapshot.remote_url.clone()
    };

    *st.base.lock().unwrap() = base.clone();
    open_main(app);

    // 窗口已经开着：让它重新问一次入口，页面自己刷新
    if let Some(w) = app.get_webview_window("main") {
        let _ = w.emit("boot-changed", base);
    }
    sync_checks(app);
}

#[tauri::command]
fn get_autostart(app: AppHandle) -> bool {
    app.autolaunch().is_enabled().unwrap_or(false)
}

#[tauri::command]
fn set_autostart(app: AppHandle, enabled: bool) -> Result<bool, String> {
    let mgr = app.autolaunch();
    let res = if enabled { mgr.enable() } else { mgr.disable() };
    res.map_err(|err| format!("设置开机自启失败：{err}"))?;
    let on = mgr.is_enabled().unwrap_or(enabled);
    sync_checks(&app);
    Ok(on)
}

/// 贴着主屏右下角，留出任务栏的位置（和原项目一致）
fn position_overlay(win: &tauri::WebviewWindow) {
    let Ok(Some(monitor)) = win.primary_monitor() else {
        return;
    };
    let Ok(size) = win.outer_size() else {
        return;
    };
    let scale = monitor.scale_factor();
    let screen = monitor.size();
    let margin = (18.0 * scale).round() as i32;
    let taskbar = (60.0 * scale).round() as i32;
    let x = screen.width as i32 - size.width as i32 - margin;
    let y = screen.height as i32 - size.height as i32 - taskbar;
    let _ = win.set_position(tauri::PhysicalPosition::new(x, y));
}

// 内容变化只调整尺寸，保留用户拖动后的位置。
#[tauri::command]
fn resize_overlay(app: AppHandle, height: f64) {
    if let Some(w) = app.get_webview_window("overlay") {
        let h = height.clamp(96.0, 560.0);
        let _ = w.set_size(tauri::LogicalSize::new(300.0, h));
    }
}

fn open_settings(app: &AppHandle) {
    if let Some(w) = app.get_webview_window("settings") {
        let _ = w.show();
        let _ = w.set_focus();
        return;
    }
    let _ = WebviewWindowBuilder::new(app, "settings", WebviewUrl::App("desktop/settings.html".into()))
        .title("设置")
        .inner_size(520.0, 560.0)
        .resizable(false)
        .minimizable(false)
        .maximizable(false)
        .center()
        .build();
}

// 命令里同步建窗口会把 IPC 线程卡住（窗口停在 about:blank 且命令永不返回），
// 所以统一放到后台线程里建；托盘菜单那条路径也一样。
#[tauri::command]
fn open_settings_window(app: AppHandle) {
    std::thread::spawn(move || open_settings(&app));
}

// 保存配置并立即生效：改了端口或入口都会重启本地服务、重建主窗口
#[tauri::command]
fn save_config(app: AppHandle, config: Config) -> Result<String, String> {
    if config.mode != "local" && config.mode != "remote" {
        return Err("入口只能是 local 或 remote".into());
    }
    if config.port < 1024 {
        return Err("端口要大于 1024".into());
    }
    if config.mode == "remote" && config.remote_url.trim().is_empty() {
        return Err("远程入口要填地址".into());
    }
    if !matches!(config.overlay_idle_minutes, 0 | 1 | 5 | 10) {
        return Err("空闲隐藏只能选 1 / 5 / 10 分钟或从不".into());
    }

    let mode = config.mode.clone();
    {
        let st = app.state::<AppState>();
        let mut current = st.cfg.lock().unwrap();
        save_cfg(&st.root, &config)?;
        *current = config;
    }

    let a = app.clone();
    let next = mode.clone();
    std::thread::spawn(move || apply_mode(&a, &next));
    Ok(mode)
}

#[tauri::command]
fn close_settings(app: AppHandle) {
    if let Some(w) = app.get_webview_window("settings") {
        let _ = w.close();
    }
}

#[tauri::command]
fn get_config(state: tauri::State<'_, AppState>) -> Config {
    state.cfg.lock().unwrap().clone()
}

#[tauri::command]
fn set_mode(app: AppHandle, mode: String) {
    std::thread::spawn(move || apply_mode(&app, &mode));
}

#[tauri::command]
fn open_dashboard(app: AppHandle) {
    open_main_async(&app);
}

#[tauri::command]
fn toggle_overlay(app: AppHandle) {
    if let Some(w) = app.get_webview_window("overlay") {
        if w.is_visible().unwrap_or(false) {
            let _ = w.hide();
        } else {
            let _ = w.show();
        }
    }
}

#[tauri::command]
fn hide_overlay(app: AppHandle) {
    if let Some(w) = app.get_webview_window("overlay") {
        let _ = w.hide();
    }
}

fn notification_session(action: &tauri_plugin_notification::ActionPerformed, base: &str) -> Option<String> {
    if action.action_id() != "tap" { return None; }
    let extra = action.notification()?.extra();
    if extra.get("base")?.as_str()? != base { return None; }
    let id = extra.get("session_id")?.as_str()?;
    if !id.starts_with("s_") || !id.bytes().all(|b| b.is_ascii_alphanumeric() || b == b'_') { return None; }
    Some(id.to_string())
}

fn show_agent_alert(app: &AppHandle, event: &AgentAlert) -> Result<(), String> {
    let suffix = match event.state.as_str() {
        "wait" => "等待确认", "err" => "出错", "done" => "已完成", _ => return Ok(()),
    };
    app.notification().builder().title("Cairn")
        .extra("session_id", &event.session_id)
        .extra("base", app.state::<AppState>().base.lock().unwrap().clone())
        .body(format!("{} {}", event.name, suffix))
        .show().map_err(|err| err.to_string())
}

pub fn run() {
    tauri::Builder::default()
        .plugin(tauri_plugin_single_instance::init(|app, _args, _cwd| {
            if let Some(window) = app.get_webview_window("main") {
                let _ = window.show();
                let _ = window.unminimize();
                let _ = window.set_focus();
            }
        }))
        .plugin(tauri_plugin_notification::init())
        .plugin(tauri_plugin_autostart::init(MacosLauncher::LaunchAgent, None))
        .invoke_handler(tauri::generate_handler![
            boot_info,
            get_config,
            set_mode,
            open_dashboard,
            toggle_overlay,
            hide_overlay,
            open_settings_window,
            save_config,
            close_settings,
            resize_overlay,
            get_autostart,
            set_autostart
        ])
        .setup(|app| {
            #[cfg(feature = "installer")]
            let root = app.path().app_local_data_dir()?;
            #[cfg(not(feature = "installer"))]
            let root = exe_dir();
            fs::create_dir_all(&root)?;
            app.manage(AppState {
                cfg: Mutex::new(load_cfg(&root)),
                root,
                base: Mutex::new(String::new()),
                child: Mutex::new(None),
                tray_state: Mutex::new(String::from("offline")),
                checks: Mutex::new(None),
            });
            let handle = app.handle().clone();
            let click_app = handle.clone();
            handle.notification().on_action(move |action| {
                let current_base = click_app.state::<AppState>().base.lock().unwrap().clone();
                if let Some(id) = notification_session(action, &current_base) {
                    let a = click_app.clone();
                    std::thread::spawn(move || {
                        open_main(&a);
                        if let Some(w) = a.get_webview_window("main") {
                            if let Ok(mut url) = w.url() {
                                url.set_path("/index.html");
                                url.set_query(None);
                                url.set_fragment(Some(&format!("/agent?session={}", id)));
                                let _ = w.navigate(url);
                            }
                        }
                    });
                }
            })?;

            // 1) 决定入口 → 起服务 → 按配置决定要不要开主窗口
            let (mode, show_window) = {
                let st = handle.state::<AppState>();
                let cfg = st.cfg.lock().unwrap();
                (cfg.mode.clone(), cfg.show_window)
            };
            let base = if mode == "remote" {
                handle.state::<AppState>().cfg.lock().unwrap().remote_url.clone()
            } else {
                start_local(&handle.state::<AppState>())
            };
            *handle.state::<AppState>().base.lock().unwrap() = base.clone();
            if show_window {
                open_main(&handle);
            }

            // 2) 浮窗：无边框透明置顶，不占任务栏
            let overlay = WebviewWindowBuilder::new(
                &handle,
                "overlay",
                WebviewUrl::App("desktop/overlay.html".into()),
            )
            .title("Cairn")
            .inner_size(300.0, 300.0)
            .resizable(false)
            .maximizable(false)
            .minimizable(false)
            .decorations(false)
            .transparent(true)
            .always_on_top(true)
            .skip_taskbar(true)
            .shadow(false)
            .focused(false)
            .build()?;

            position_overlay(&overlay);

            // 3) 托盘菜单：打开 / 浮窗 / 本地 / 远程 / 退出
            let is_local = handle.state::<AppState>().cfg.lock().unwrap().mode == "local";
            let open_item = MenuItem::with_id(&handle, "open", "打开看板", true, None::<&str>)?;
            let overlay_item =
                MenuItem::with_id(&handle, "overlay", "显示 / 隐藏浮窗", true, None::<&str>)?;
            let settings_item =
                MenuItem::with_id(&handle, "settings", "设置…", true, None::<&str>)?;
            let sep1 = PredefinedMenuItem::separator(&handle)?;
            let local_item =
                CheckMenuItem::with_id(&handle, "local", "本地服务", true, is_local, None::<&str>)?;
            let remote_item =
                CheckMenuItem::with_id(&handle, "remote", "远程服务", true, !is_local, None::<&str>)?;
            let sep2 = PredefinedMenuItem::separator(&handle)?;
            let auto_on = handle.autolaunch().is_enabled().unwrap_or(false);
            let autostart_item =
                CheckMenuItem::with_id(&handle, "autostart", "开机自启", true, auto_on, None::<&str>)?;
            let sep3 = PredefinedMenuItem::separator(&handle)?;
            let quit_item = MenuItem::with_id(&handle, "quit", "退出", true, None::<&str>)?;

            let menu = Menu::with_items(
                &handle,
                &[
                    &open_item,
                    &overlay_item,
                    &settings_item,
                    &sep1,
                    &local_item,
                    &remote_item,
                    &sep2,
                    &autostart_item,
                    &sep3,
                    &quit_item,
                ],
            )?;

            let local_handle = local_item.clone();
            let remote_handle = remote_item.clone();
            *handle.state::<AppState>().checks.lock().unwrap() = Some(TrayChecks {
                local: local_item.clone(),
                remote: remote_item.clone(),
                autostart: autostart_item.clone(),
            });

            let tray_icons = build_tray_icons();
            let boot_icon = tray_icons
                .get("offline")
                .cloned()
                .unwrap_or_else(|| app.default_window_icon().unwrap().clone());

            let tray = TrayIconBuilder::with_id("main")
                .icon(boot_icon)
                .tooltip("Cairn")
                .menu(&menu)
                .show_menu_on_left_click(false)
                .on_menu_event(move |app, event| match event.id().as_ref() {
                    "open" => {
                        open_main_async(app);
                    }
                    "overlay" => {
                        if let Some(w) = app.get_webview_window("overlay") {
                            if w.is_visible().unwrap_or(false) {
                                let _ = w.hide();
                            } else {
                                let _ = w.show();
                            }
                        }
                    }
                    "settings" => {
                        let a = app.clone();
                        std::thread::spawn(move || open_settings(&a));
                    }
                    "local" => {
                        let _ = local_handle.set_checked(true);
                        let _ = remote_handle.set_checked(false);
                        let a = app.clone();
                        std::thread::spawn(move || apply_mode(&a, "local"));
                    }
                    "remote" => {
                        let _ = local_handle.set_checked(false);
                        let _ = remote_handle.set_checked(true);
                        let a = app.clone();
                        std::thread::spawn(move || apply_mode(&a, "remote"));
                    }
                    "autostart" => {
                        let mgr = app.autolaunch();
                        let want = !mgr.is_enabled().unwrap_or(false);
                        let _ = if want { mgr.enable() } else { mgr.disable() };
                        sync_checks(app);
                    }
                    "quit" => {
                        stop_local(&app.state::<AppState>());
                        app.exit(0);
                    }
                    _ => {}
                })
                .on_tray_icon_event(|tray, event| {
                    if let tauri::tray::TrayIconEvent::DoubleClick { .. } = event {
                        open_main_async(tray.app_handle());
                    }
                })
                .build(&handle)?;
            let _ = tray;

            // 3.5) 托盘闪灯：有活在跑时在「正常 / 变暗」之间来回切
            let blink_handle = handle.clone();
            let blink_icons = tray_icons;
            std::thread::spawn(move || {
                let mut on = true;
                loop {
                    std::thread::sleep(Duration::from_millis(620));

                    let state = blink_handle
                        .state::<AppState>()
                        .tray_state
                        .lock()
                        .unwrap()
                        .clone();

                    let active = matches!(state.as_str(), "work" | "wait" | "err");
                    if active {
                        on = !on;
                    } else {
                        on = true;
                    }

                    let key = if active && !on {
                        format!("{}_dim", state)
                    } else {
                        state.clone()
                    };

                    if let Some(icon) = blink_icons.get(&key) {
                        if let Some(tray) = blink_handle.tray_by_id("main") {
                            let _ = tray.set_icon(Some(icon.clone()));
                        }
                    }
                }
            });

            // 4) 每秒轮询当前入口，喂浮窗 + 托盘提示 + 状态通知
            //    远程走公网时偶尔会卡几秒，所以单次失败不算掉线，连续 3 次才标未连接。
            let poll_handle = handle.clone();
            std::thread::spawn(move || {
                let client = reqwest::blocking::Client::builder()
                    .connect_timeout(Duration::from_secs(5))
                    .timeout(Duration::from_secs(12))
                    .build()
                    .ok();

                let mut alert_base = String::new();
                let mut cursor: i64 = -1;
                let mut last_live = Live::default();
                let mut fails = 0u32;
                let mut idle_since: Option<Instant> = None;
                let mut auto_hidden = false;

                loop {
                    let st = poll_handle.state::<AppState>();
                    let base = st.base.lock().unwrap().clone();
                    let cfg = st.cfg.lock().unwrap().clone();
                    let token = live_token(&st.root, &cfg);

                    let mut got: Option<Live> = None;

                    if !base.is_empty() {
                        if cfg.mode == "remote" && token.is_empty() {
                            got = Some(Live {
                                state: "offline".into(),
                                text: "远程入口要在设置里填令牌".into(),
                                ..Default::default()
                            });
                        } else if let Some(c) = &client {
                            if alert_base != base { cursor = -1; alert_base = base.clone(); }
                            let req = c.get(format!("{}/api/agent/live", base.trim_end_matches('/')))
                                .query(&[("after", cursor)]);
                            let req = if token.is_empty() { req } else { req.bearer_auth(&token) };
                            if let Ok(resp) = req.send().and_then(|r| r.error_for_status()) {
                                if let Ok(v) = resp.json::<Live>() {
                                    got = Some(v);
                                }
                            }
                        }
                    }

                    if let Some(batch) = got.as_ref().and_then(|v| v.alerts.as_ref()) {
                        for event in &batch.events {
                            if event.id <= cursor { continue; }
                            if let Err(err) = show_agent_alert(&poll_handle, event) {
                                eprintln!("无法发送会话提醒：{err}");
                            }
                            cursor = event.id;
                        }
                        cursor = batch.cursor;
                    }
                    let live = match got {
                        Some(v) => {
                            fails = 0;
                            last_live = v.clone();
                            v
                        }
                        None => {
                            fails += 1;
                            if fails >= 3 {
                                Live {
                                    state: "offline".into(),
                                    text: "未连接".into(),
                                    ..Default::default()
                                }
                            } else {
                                last_live.clone()
                            }
                        }
                    };

                    *poll_handle
                        .state::<AppState>()
                        .tray_state
                        .lock()
                        .unwrap() = live.state.clone();

                    if let Some(tray) = poll_handle.tray_by_id("main") {
                        let _ = tray.set_tooltip(Some(&format!("Cairn · {}", live.text)));
                    }

                    let _ = poll_handle.emit_to("overlay", "agent", &live);

                    // 空闲自动隐藏：计时只看有没有活儿，切入口/改设置后下一轮就用新值。
                    // 手动用托盘开关过浮窗时不记 auto_hidden，绝不跟用户抢控制权。
                    let busy = matches!(live.state.as_str(), "work" | "wait" | "err");
                    if busy {
                        idle_since = None;
                    } else if idle_since.is_none() {
                        idle_since = Some(Instant::now());
                    }
                    let idle_secs = idle_since.map(|t| t.elapsed().as_secs()).unwrap_or(0);
                    let minutes = if matches!(cfg.overlay_idle_minutes, 1 | 5 | 10) {
                        cfg.overlay_idle_minutes
                    } else {
                        0
                    };
                    match overlay_idle_action(&live.state, minutes, idle_secs, auto_hidden) {
                        OverlayAction::Show => {
                            if let Some(w) = poll_handle.get_webview_window("overlay") {
                                let _ = w.show();
                            }
                            auto_hidden = false;
                        }
                        OverlayAction::Hide => {
                            if let Some(w) = poll_handle.get_webview_window("overlay") {
                                let _ = w.hide();
                            }
                            auto_hidden = true;
                        }
                        OverlayAction::Keep => {}
                    }

                    std::thread::sleep(Duration::from_millis(1000));
                }
            });

            Ok(())
        })
        .on_window_event(|window, event| {
            if let tauri::WindowEvent::CloseRequested { api, .. } = event {
                // 只有主窗口关掉是隐藏，托盘和浮窗继续跑；真退出走托盘菜单。
                // 设置窗口必须能真的关掉，否则下次打开还是上一次的表单内容。
                if window.label() == "main" {
                    api.prevent_close();
                    let _ = window.hide();
                }
            }
        })
        .run(tauri::generate_context!())
        .expect("启动桌面壳失败");
}

#[cfg(test)]
mod notification_tests {
    use super::*;
    #[test]
    fn overlay_hides_after_idle_and_pops_on_new_work() {
        assert_eq!(overlay_idle_action("idle", 5, 299, false), OverlayAction::Keep);
        assert_eq!(overlay_idle_action("idle", 5, 300, false), OverlayAction::Hide);
        assert_eq!(overlay_idle_action("done", 5, 300, false), OverlayAction::Hide);
        assert_eq!(overlay_idle_action("idle", 1, 60, false), OverlayAction::Hide);
        assert_eq!(overlay_idle_action("idle", 0, 99999, false), OverlayAction::Keep);
        assert_eq!(overlay_idle_action("idle", 0, 99999, true), OverlayAction::Show);
        assert_eq!(overlay_idle_action("idle", 5, 900, true), OverlayAction::Keep);
        for state in ["work", "wait", "err"] {
            assert_eq!(overlay_idle_action(state, 5, 9999, true), OverlayAction::Show);
        }
    }

    #[test]
    fn live_payload_keeps_the_device() {
        let live: Live = serde_json::from_str(
            r#"{"state":"work","text":"RUNNING","sessions":[{"tool":"codebuddy","name":"x","state":"work","device":"demo-device"}]}"#,
        ).unwrap();
        assert_eq!(live.sessions[0].device, "demo-device");
    }

    #[test]
    fn click_targets_only_the_original_service_and_session() {
        let action: tauri_plugin_notification::ActionPerformed = serde_json::from_value(serde_json::json!({
            "actionId":"tap", "notification": {"id":1,"extra":{"session_id":"s_123","base":"local"}}
        })).unwrap();
        assert_eq!(notification_session(&action,"local"),Some("s_123".into()));
        assert_eq!(notification_session(&action,"remote"),None);
        let invalid: tauri_plugin_notification::ActionPerformed = serde_json::from_value(serde_json::json!({
            "actionId":"tap", "notification": {"id":1,"extra":{"session_id":"s_1&evil=1","base":"local"}}
        })).unwrap();
        assert_eq!(notification_session(&invalid,"local"),None);
    }
}
