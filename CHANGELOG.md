# Changelog

All notable changes to GC Studio will be documented in this file.

## [0.1.0] - 2026-11-30

### Added
- Batch B0.1: Initialize monorepo directory structure per V1.1 plan.
- Batch B0.1: Add minimal Vue 3 + TypeScript + Vite frontend skeleton.
- Batch B0.1: Add minimal Go module backend skeleton (`cmd/gcstudio`, `internal/engineclient`).
- Batch B0.1: Add minimal C++20 + CMake shared library (`gc_engine`) with C ABI version export.
- Batch B0.1: Add PowerShell build and test scripts (`scripts/build.ps1`, `scripts/test.ps1`).
- Batch B0.2: Export `gc_version()`, `gc_add_scalar(double, double)`, and `gc_add_scalar_ptr(...)` from C++ engine.
- Batch B0.2: Implement `backend/internal/engineclient` using `syscall.NewLazyDLL` on Windows (no cgo) with structured error codes.
- Batch B0.2: Add `/api/v1/health`, `/api/v1/engine/version`, and `/api/v1/engine/status` endpoints with unified error envelope and `request_id`.
- Batch B0.2: Add Go smoke tests for `engineclient` and `api`.