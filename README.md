# GC Studio

离线、可复现的经典气相色谱仿真工作台（V1.0 瘦身版基线）。

## 当前状态

- 版本：`0.1.0`（Batch B0.2 C ABI 打通）
- 架构：
  - `frontend/`：Vue 3 + TypeScript + Vite
  - `backend/`：Go（仅监听 `127.0.0.1`，Windows 下通过 `syscall.NewLazyDLL` 调用 C++ 引擎，不使用 cgo）
  - `engine/`：C++20 + CMake 动态链接库（DLL/SO），C ABI 导出

## 目录结构

- `docs/`：架构、工程、数学、API 与测试文档
- `frontend/`：前端工程
- `backend/`：Go 后端工程（`internal/engineclient/` 为 DLL 调用薄层）
- `engine/`：C++20 计算引擎
- `shared/`：共享 Schema、API 契约与示例
- `database/`：数据库 Schema、迁移与种子数据
- `launcher/`：Windows 启动器
- `tests/`：API、E2E、部署测试与夹具
- `scripts/`：构建、测试、开发与打包脚本
- `installer/windows/`：Inno Setup 打包脚本
- `build/`：本地构建输出（不提交）

## 当前已实现 API（B0.2）

- `GET /api/v1/health`
- `GET /api/v1/engine/version`
- `GET /api/v1/engine/status`

## 快速构建与检查（Windows PowerShell）

```powershell
.\scripts\build.ps1
.\scripts\test.ps1
```
