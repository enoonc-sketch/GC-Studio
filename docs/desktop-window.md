# GC Studio 原生桌面窗口设计说明（Windows Win32 + WebView2）

> 适用范围：`desktop/` 原生桌面窗口程序、`installer/windows/installer.iss` 及 Windows 安装说明文档。不改动 Go 后端、前端业务与 `launcher/` CLI。

## 1. 启动流程

1. **WebView2 Runtime 预检**：调用 `GetAvailableCoreWebView2BrowserVersionString` 校验系统是否已安装 Evergreen WebView2 Runtime。未安装时直接弹出三段式中文提示框（附官方下载页 `https://developer.microsoft.com/microsoft-edge/webview2/` 文字链接）并退出，**绝不静默改开系统默认浏览器**。
2. **后端就绪检查与拉起**：
   - 先通过 WinHTTP（`WINHTTP_ACCESS_TYPE_NO_PROXY`，避免系统代理劫持环回地址）探测 `127.0.0.1:18080`（依次检查 `/api/v1/health`、`/healthz`、`/` 返回 HTTP `200`）。
   - 若后端已在运行，记录 `owned_backend = false`，直接复用而不重复拉起。
   - 若后端未运行，生成随机 16 字节十六进制关闭令牌，以 `CREATE_NO_WINDOW` 拉起 `gcstudio.exe`（传入 `GCSTUDIO_ADDR=127.0.0.1:18080`、`GCSTUDIO_CONFIG=<exe_dir>\data\config.json`、`GCSTUDIO_SHUTDOWN_TOKEN`），每 `100 ms` 轮询健康状态，上限 `10 s`。
   - 若启动失败、提前退出或 10 秒超时：终止子进程、弹出三段式中文提示框并退出，不开空白窗口。
3. **窗口创建与内嵌加载**：后端就绪后创建 `1280×800` 可缩放居中 Win32 窗口（标题 `GC Studio`），加载固定本地地址 `http://127.0.0.1:18080/`。

## 2. 窗口行为与安全约束

- 无地址栏、无浏览器标签页或工具栏外壳；窗口随 `WM_SIZE` 自适应缩放 WebView2 区域。
- 默认禁用右键菜单（`AreDefaultContextMenusEnabled=FALSE`）、开发者工具（`AreDevToolsEnabled=FALSE`）、状态栏与浏览器快捷键（`AreBrowserAcceleratorKeysEnabled=FALSE`）。
- 通过 `NavigationStarting` 白名单校验（`IsAllowedLocalUrl`）限制仅允许访问 `http://127.0.0.1:18080` 及其子路径，拦截一切外网地址与前缀欺骗；通过 `NewWindowRequested` 阻止弹出新浏览器窗口。
- WebView2 用户数据目录位于 `<安装目录>\data\webview2`（若不可写则回退至 `%LOCALAPPDATA%\GC Studio\WebView2`）。

## 3. 退出与 `launcher/` CLI 分工

- **关闭窗口**：若 `owned_backend == true`，向 `POST http://127.0.0.1:18080/api/v1/internal/shutdown` 发送带 `X-Shutdown-Token` 的优雅关闭请求，最多等待 `5 s`，超时后兜底 `TerminateProcess`；若后端为外部事先启动（`owned_backend == false`），仅关闭窗口，不杀外部后端。
- **与 `launcher/` 的分工**：`GC Studio.exe` 是面向最终用户的默认双击打开入口；`gcstudio-launcher.exe`（`start`/`stop`/`status`/`restart`）保持一字不动，专供无界面脚本、排障和卸载前停服使用。

## 4. 诚实分界与真机未验清单

- **已验证项（Linux 沙箱实测）**：`desktop/backend_controller.cpp` + `desktop/backend_controller_test.cpp` 已通过 `g++ -std=c++20 -Wall -Wextra -Werror` 编译并运行 6/6 单元测试（覆盖拉起等待、10 s 超时、提前退出、已运行复用、优雅关闭超时兜底、URL 白名单与 WebView2 缺失提示文案）。
- **安装包构建与 `WEBVIEW2_SDK_DIR` 取得方式**：`scripts/build_installer.ps1` 已新增第 `[3/7]` 步调用 CMake 编译 `desktop/` 并将 `GC Studio.exe`（及动态链接时的 `WebView2Loader.dll`）送入 `build\staging\`；执行脚本前须通过 `-WebView2SdkDir <路径>` 或环境变量 `WEBVIEW2_SDK_DIR` 指定本机 `Microsoft.Web.WebView2` NuGet 包根目录（含 `build\native\include\WebView2.h`，可从 `nuget.org` 下载 `Microsoft.Web.WebView2.<版本>.nupkg` 解压取得，或指向本机 NuGet 缓存 `%USERPROFILE%\.nuget\packages\microsoft.web.webview2\<版本>`）。
- **真机未验清单（须在 Windows 10/11 64 位实机验证）**：
  1. MSVC / CMake 配合 `Microsoft.Web.WebView2` SDK 编译产出 `GC Studio.exe`（**真机未验**）。
  2. Inno Setup 6 编译 `installer/windows/installer.iss` 生成安装程序并完成离线安装（**真机未验**）。
  3. 双击 `GC Studio.exe` 在真实 Windows 桌面渲染本地前端、缩放窗口、验证右键菜单与 F12 禁用、关闭窗口后核对任务管理器无孤儿 `gcstudio.exe`（**真机未验**）。
  4. 卸载或禁用 WebView2 Runtime 环境下核对中文提示框弹出且未拉起默认浏览器（**真机未验**）。
