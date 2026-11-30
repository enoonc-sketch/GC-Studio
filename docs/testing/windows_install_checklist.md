# GC Studio 干净 Windows 11 安装与验收测试清单（B3.1）

> 适用版本：`0.1.0`（V1.0 瘦身版）
> 冻结合规项：D2（仅监听 `127.0.0.1`、复用 Win11 自带 WebView2 Runtime）、D4（64 位安装至 `Program Files\GC Studio`、≤200MB、含开始菜单与卸载）

## 0. 验证环境边界说明

- **Linux 沙箱**：仅可对 `installer/windows/installer.iss`、`scripts/build_installer.ps1`、文件清单、Go/前端编译及单元测试做静态与离线核对，**无法执行 Inno Setup 打包与 Windows 真机安装测试**。
- **Windows 11 真机（待用户实测）**：以下所有打包、安装、启动、仿真预览、持久化复算与卸载验收项均需在 Windows 11 64 位真机环境实测并记录结果。

---

## 1. 打包前真机前置验证（打包机）

**执行步骤：**
在 Windows 11 打包机仓库根目录打开 PowerShell，执行：

```powershell
.\scripts\verify_b14_windows.ps1
```

**预期结果：**
- [ ] `gc_engine.dll` 64 位编译通过，`syscall.NewLazyDLL` 加载成功且返回版本号 `0.1.0`。
- [ ] `gc_version_copy`、`gc_add_scalar_ptr`、10 万点 `gc_process_array` 往返测试全部通过。
- [ ] M0 / M1 / M2、仿真 API `done` 路径与柱库单元测试全部通过，退出码为 `0`。

---

## 2. 离线安装包构建与哈希校验（打包机）

**执行步骤：**
在仓库根目录执行一键打包脚本，并独立复核哈希：

```powershell
.\scripts\build_installer.ps1
Get-Content .\build\installer\GC-Studio-Setup-0.1.0-x64.exe.sha256
Get-FileHash -Algorithm SHA256 .\build\installer\GC-Studio-Setup-0.1.0-x64.exe
```

**预期结果：**
- [ ] 产出 `build\installer\GC-Studio-Setup-0.1.0-x64.exe`，文件体积 `<= 200 MB`。
- [ ] 同目录产出 `GC-Studio-Setup-0.1.0-x64.exe.sha256`。
- [ ] `Get-FileHash` 输出的 SHA-256（忽略大小写）与 `.sha256` 文件内记录完全一致。

---

## 3. 干净 Windows 11 离线安装验收

**前置条件：**
一台未安装 Python / Node / Git / Docker 的干净 Windows 11 64 位机器（或干净虚拟机快照），**断开外网连接**，仅拷入 `GC-Studio-Setup-0.1.0-x64.exe` 与 `.sha256` 文件。

**执行步骤：**
1. 在目标机 PowerShell 校验安装包哈希：
   ```powershell
   Get-FileHash -Algorithm SHA256 .\GC-Studio-Setup-0.1.0-x64.exe
   ```
2. 双击运行 `GC-Studio-Setup-0.1.0-x64.exe`，按向导完成安装（保持默认路径）。

**预期结果：**
- [ ] 安装向导默认目标目录为 `C:\Program Files\GC Studio`（**不是** `C:\Program Files (x86)\GC Studio`）。
- [ ] 安装全程无外网请求、无依赖缺失提示、无报错退出。
- [ ] 安装目录包含 `gcstudio.exe`、`gc_engine.dll`、`gcstudio-launcher.exe`、`VERSION`、`frontend\dist\index.html` 与 `data\` 目录。
- [ ] 开始菜单出现 `GC Studio` 目录，包含启动后端、打开编辑器、停止后端与卸载快捷方式。

---

## 4. 启动与首次自动建库验证

**执行步骤：**
1. 通过开始菜单点击 `GC Studio (Start Backend)`。
2. 在 PowerShell 检查监听端口、健康状态、引擎状态与柱库种子数据：
   ```powershell
   netstat -ano | findstr 18080
   Invoke-RestMethod [http://127.0.0.1:18080/api/v1/health](http://127.0.0.1:18080/api/v1/health)
   Invoke-RestMethod [http://127.0.0.1:18080/api/v1/engine/status](http://127.0.0.1:18080/api/v1/engine/status)
   (Invoke-RestMethod [http://127.0.0.1:18080/api/v1/columns).data.count](http://127.0.0.1:18080/api/v1/columns).data.count)
   ```

**预期结果：**
- [ ] `netstat` 显示仅绑定 `127.0.0.1:18080`，未暴露 `0.0.0.0:18080`。
- [ ] `C:\Program Files\GC Studio\data\gcstudio.db` 自动创建完成。
- [ ] `/api/v1/health` 返回 `ok: true`，`app_version: "0.1.0"`。
- [ ] `/api/v1/engine/status` 返回 `loaded: true`，`version: "0.1.0"`，`probe_passed: true`。
- [ ] `/api/v1/columns` 返回 `count: 30`（30 根种子柱已自动写入）。

---

## 5. 打开实验编辑器与 Preview 预览计算

**执行步骤：**
1. 通过开始菜单点击 `GC Studio (Open Editor)`（或在浏览器打开 `http://127.0.0.1:18080/`）。
2. 打开浏览器开发者工具（Network 面板），确认无外网请求失败。
3. 保持默认参数（等温 C1-C3 基线，TCD），点击 **“预览计算（不落库）”**。

**预期结果：**
- [ ] 实验编辑器正常加载，顶部状态栏显示“后端：在线 (127.0.0.1)”与“C++ 引擎：已加载 (0.1.0)”。
- [ ] 离线 ECharts 正常绘制双峰色谱曲线，支持缩放与悬停查看坐标，Network 面板无任何 CDN/外网请求。
- [ ] 状态栏提示预览完成（未持久化），结果区显示 `tR`、峰高、积分峰面积与分离度 `Rs`。

---

## 6. 两次持久化运行与复现性校验（SHA-256 一致）

**执行步骤：**
1. 不修改参数与随机种子（默认 `random_seed = 42`），点击 **“运行并持久化（可重开复算）”** 完成 Run 1。
2. 不修改参数与随机种子，再次点击 **“运行并持久化（可重开复算）”** 完成 Run 2。
3. 在“运行历史”表格中确认 Run 1 与 Run 2 均存在，并将二者分别设为 `Run A` 与 `Run B`。

**预期结果：**
- [ ] 两次运行生成两个不同的运行 ID，Run 2 **未覆盖** Run 1 记录，持久化状态均为 `已落库 (done)`。
- [ ] 对比面板顶部显示绿色标识：`[一致] SHA-256 校验和完全一致（满足 1e-9 复现要求）`。
- [ ] 对照表中各组分 `tR`、峰高、积分峰面积相对差均为 `0.00e+0%`。

---

## 7. 卸载与无残留进程/文件检查

**执行步骤：**
1. 通过“开始菜单 → 卸载 GC Studio”（或 Windows 设置 → 应用 → 已安装的应用）执行卸载。
2. 卸载完成后，在 PowerShell 检查进程、端口与安装目录：
   ```powershell
   Get-Process gcstudio, gcstudio-launcher -ErrorAction SilentlyContinue
   netstat -ano | findstr 18080
   Test-Path "C:\Program Files\GC Studio\gcstudio.exe"
   Test-Path "C:\Program Files\GC Studio\gc_engine.dll"
   ```

**预期结果：**
- [ ] 卸载过程自动调用 `gcstudio-launcher.exe stop` 停止后端，无文件占用报错。
- [ ] `Get-Process` 无任何 `gcstudio` 或 `gcstudio-launcher` 残留进程。
- [ ] `netstat` 无 `18080` 端口占用。
- [ ] `gcstudio.exe`、`gc_engine.dll`、`gcstudio-launcher.exe`、`frontend\dist` 及开始菜单快捷方式均已清除。
