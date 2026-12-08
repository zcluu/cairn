// release 下声明成 Windows GUI 子系统，否则双击会挂一个黑框控制台。
// debug 保留控制台，方便看 println 和 panic 输出。
#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

fn main() {
    cairn_lib::run()
}
