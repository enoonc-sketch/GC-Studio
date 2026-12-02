#include "backend_controller.hpp"

#include <sstream>

namespace gcstudio::desktop {

BackendController::BackendController(BackendConfig config, BackendHooks hooks)
    : config_(std::move(config)), hooks_(std::move(hooks)) {}

StartupResult BackendController::EnsureReady() {
    if (hooks_.check_health && hooks_.check_health()) {
        owned_ = false;
        shutdown_token_.clear();
        return StartupResult{
            StartupStatus::ReadyExternal,
            false,
            "检测到本地后端已在运行，桌面窗口将直接连接且退出时不关闭已有后端。",
        };
    }

    if (hooks_.generate_token) {
        shutdown_token_ = hooks_.generate_token();
    } else {
        shutdown_token_ = "gcstudio-desktop-local-token";
    }

    std::string spawn_err;
    if (!hooks_.spawn_backend || !hooks_.spawn_backend(shutdown_token_, spawn_err)) {
        owned_ = false;
        shutdown_token_.clear();
        return StartupResult{
            StartupStatus::SpawnFailed,
            false,
            spawn_err.empty() ? "无法拉起本地后端进程 gcstudio.exe" : spawn_err,
        };
    }

    owned_ = true;
    const int64_t start_ms = hooks_.now_ms ? hooks_.now_ms() : 0;
    const int64_t deadline_ms = start_ms + config_.start_timeout_ms;

    while (true) {
        if (hooks_.check_health && hooks_.check_health()) {
            return StartupResult{
                StartupStatus::ReadyOwned,
                true,
                "本地后端已由桌面窗口拉起并就绪。",
            };
        }

        if (hooks_.is_process_alive && !hooks_.is_process_alive()) {
            if (hooks_.close_process_handle) {
                hooks_.close_process_handle();
            }
            owned_ = false;
            shutdown_token_.clear();
            return StartupResult{
                StartupStatus::ExitedEarly,
                false,
                "后端进程 gcstudio.exe 在就绪前已提前退出。",
            };
        }

        const int64_t now = hooks_.now_ms ? hooks_.now_ms() : deadline_ms;
        if (now >= deadline_ms) {
            if (hooks_.terminate_process) {
                hooks_.terminate_process();
            }
            if (hooks_.close_process_handle) {
                hooks_.close_process_handle();
            }
            owned_ = false;
            shutdown_token_.clear();
            return StartupResult{
                StartupStatus::Timeout,
                false,
                "等待 10 秒后后端仍未通过健康检查。",
            };
        }

        if (hooks_.sleep_ms) {
            int64_t remaining = deadline_ms - now;
            int64_t step = config_.poll_interval_ms;
            if (step <= 0) {
                step = kDefaultPollIntervalMs;
            }
            if (remaining < step) {
                step = remaining;
            }
            hooks_.sleep_ms(step);
        } else {
            break;
        }
    }

    if (hooks_.terminate_process) {
        hooks_.terminate_process();
    }
    if (hooks_.close_process_handle) {
        hooks_.close_process_handle();
    }
    owned_ = false;
    shutdown_token_.clear();
    return StartupResult{
        StartupStatus::Timeout,
        false,
        "等待 10 秒后后端仍未通过健康检查。",
    };
}

void BackendController::ShutdownIfOwned() {
    if (!owned_) {
        return;
    }

    if (hooks_.request_shutdown) {
        hooks_.request_shutdown(shutdown_token_);
    }

    const int64_t start_ms = hooks_.now_ms ? hooks_.now_ms() : 0;
    const int64_t deadline_ms = start_ms + config_.stop_timeout_ms;

    bool exited = false;
    while (true) {
        if (hooks_.is_process_alive && !hooks_.is_process_alive()) {
            exited = true;
            break;
        }
        const int64_t now = hooks_.now_ms ? hooks_.now_ms() : deadline_ms;
        if (now >= deadline_ms) {
            break;
        }
        if (hooks_.sleep_ms) {
            int64_t remaining = deadline_ms - now;
            int64_t step = config_.poll_interval_ms;
            if (step <= 0) {
                step = kDefaultPollIntervalMs;
            }
            if (remaining < step) {
                step = remaining;
            }
            hooks_.sleep_ms(step);
        } else {
            break;
        }
    }

    if (!exited && hooks_.terminate_process) {
        hooks_.terminate_process();
    }
    if (hooks_.close_process_handle) {
        hooks_.close_process_handle();
    }
    owned_ = false;
    shutdown_token_.clear();
}

bool IsAllowedLocalUrl(std::string_view url, std::string_view allowed_origin) {
    if (url.size() < allowed_origin.size()) {
        return false;
    }
    if (url.substr(0, allowed_origin.size()) != allowed_origin) {
        return false;
    }
    if (url.size() == allowed_origin.size()) {
        return true;
    }
    const char next = url[allowed_origin.size()];
    return next == '/' || next == '?' || next == '#';
}

std::string BuildWebView2MissingMessage() {
    std::ostringstream oss;
    oss << "未检测到 Microsoft Edge WebView2 Runtime："
        << "GC Studio 桌面窗口依赖系统 WebView2 组件渲染离线界面（本程序不会静默改用系统浏览器打开）；"
        << "正确做法：请前往微软官方下载页安装 Evergreen WebView2 Runtime 后重新双击 GC Studio.exe：\n"
        << kWebView2DownloadUrl;
    return oss.str();
}

std::string BuildStartupFailureMessage(const StartupResult& res, std::string_view addr) {
    std::ostringstream oss;
    switch (res.status) {
        case StartupStatus::SpawnFailed:
            oss << "无法启动本地后端服务（" << addr << "）："
                << res.detail
                << "；正确做法：请确认安装目录下存在 gcstudio.exe 与 gc_engine.dll，且未被安全软件拦截。";
            break;
        case StartupStatus::ExitedEarly:
            oss << "本地后端服务（" << addr << "）启动后提前退出："
                << res.detail
                << "；正确做法：请检查端口 18080 是否被占用、data 目录是否可写，或运行 gcstudio-launcher.exe status 排查日志。";
            break;
        case StartupStatus::Timeout:
        default:
            oss << "本地后端服务（" << addr << "）在 10 秒内未就绪："
                << res.detail
                << "；正确做法：请确认端口 18080 未被其他程序占用、gc_engine.dll 完好，稍后重试或用 gcstudio-launcher.exe 排查。";
            break;
    }
    return oss.str();
}

}  // namespace gcstudio::desktop
