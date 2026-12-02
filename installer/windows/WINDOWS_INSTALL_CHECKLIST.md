# GC Studio Windows 64 位安装与真机验收清单

## 1. 安装包与目录核对

- [ ] 安装包格式为 64 位 Inno Setup 安装程序（`GC-Studio-Setup-<version>-x64.exe`），总体积 ≤ 200 MB，离线安装无需联网。
- [ ] 默认安装目录为 `C:\Program Files\GC Studio`（非 `Program Files (x86)`）。
- [ ] 安装目录包含：`GC Studio.exe`、`gcstudio.exe`、`gc_engine.dll`、`gcstudio-launcher.exe`、`VERSION`、`frontend\dist\` 与可写 `data\` 目录。
- [ ] 开始菜单主快捷方式为 `GC Studio`（指向 `GC Studio.exe`），不再包含指向浏览器的 `http://127.0.0.1:18080/` 快捷方式。

## 2. 桌面窗口运行核对

- [ ] 双击 `GC Studio.exe` 后自动拉起本地后端并在 10 秒内打开原生桌面窗口（标题 `GC Studio`，默认 `1280×800`、居中、可缩放、无地址栏与浏览器外壳）。
- [ ] 窗口内右键菜单与开发者工具（F12 / Ctrl+Shift+I）默认不可用。
- [ ] 窗口只加载 `http://127.0.0.1:18080/` 本地离线前端，断网状态下全部功能正常。
- [ ] 关闭桌面窗口后，任务管理器中由本窗口拉起的 `gcstudio.exe` 随之退出，无孤儿进程。
- [ ] 先用 `gcstudio-launcher.exe start` 单独启动后端，再双击 `GC Studio.exe` 并关闭窗口：确认外部后端未被关闭。

## 3. 异常与卸载核对

- [ ] 若 18080 端口被占或后端 10 秒内未就绪：弹出中文错误提示框并退出，不出现空白窗口。
- [ ] 若系统未安装 WebView2 Runtime：弹出中文提示框（含微软官方下载页文字链接）并退出，绝不静默改开系统浏览器。
- [ ] 执行卸载程序可干净停止残留后端并移除安装目录，无锁文件残留。
