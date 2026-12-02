#pragma once

#include <cstdint>
#include <functional>
#include <string>
#include <string_view>

namespace gcstudio::desktop {

constexpr int kDefaultWindowWidth = 1280;
constexpr int kDefaultWindowHeight = 800;
constexpr std::string_view kDefaultBackendAddr = "127.0.0.1:18080";
constexpr std::string_view kDefaultOrigin = "http://127.0.0.1:18080";
constexpr std::string_view kDefaultStartUrl = "http://127.0.0.1:18080/";
constexpr std::string_view kWebView2DownloadUrl =
    "https://developer.microsoft.com/microsoft-edge/webview2/";

constexpr int64_t kDefaultStartTimeoutMs = 10000;
constexpr int64_t kDefaultPollIntervalMs = 100;
constexpr int64_t kDefaultStopTimeoutMs = 5000;

enum class StartupStatus {
    ReadyOwned,
    ReadyExternal,
    SpawnFailed,
    ExitedEarly,
    Timeout,
};

struct StartupResult {
    StartupStatus status = StartupStatus::Timeout;
    bool owned_backend = false;
    std::string detail;
};

struct BackendConfig {
    std::string addr = std::string(kDefaultBackendAddr);
    int64_t start_timeout_ms = kDefaultStartTimeoutMs;
    int64_t poll_interval_ms = kDefaultPollIntervalMs;
    int64_t stop_timeout_ms = kDefaultStopTimeoutMs;
};

// Platform hooks injected by main_win32.cpp (real Win32/WinHTTP) or unit tests (fakes).
struct BackendHooks {
    // Returns true if backend responds HTTP 200 on /api/v1/health, /healthz, or /.
    std::function<bool()> check_health;
    // Spawns gcstudio.exe with the given shutdown token. Returns true on process creation.
    std::function<bool(const std::string& shutdown_token, std::string& err_out)> spawn_backend;
    // Returns true if the spawned backend child process is still alive.
    std::function<bool()> is_process_alive;
    // Sends graceful POST /api/v1/internal/shutdown with X-Shutdown-Token.
    std::function<bool(const std::string& shutdown_token)> request_shutdown;
    // Force-terminates the spawned backend child process.
    std::function<void()> terminate_process;
    // Releases OS process handles after the process has exited or been terminated.
    std::function<void()> close_process_handle;
    // Monotonic clock in milliseconds.
    std::function<int64_t()> now_ms;
    // Sleeps for the specified milliseconds.
    std::function<void(int64_t)> sleep_ms;
    // Generates a random shutdown token.
    std::function<std::string()> generate_token;
};

// Pure-C++ lifecycle controller for the desktop shell's local backend process.
class BackendController {
public:
    BackendController(BackendConfig config, BackendHooks hooks);

    // Checks whether backend is already running; if not, launches it and waits up to
    // start_timeout_ms (default 10 s) for health readiness.
    StartupResult EnsureReady();

    // Stops the backend ONLY if this controller spawned it. External backends are untouched.
    void ShutdownIfOwned();

    bool OwnsBackend() const { return owned_; }
    const std::string& ShutdownToken() const { return shutdown_token_; }

private:
    BackendConfig config_;
    BackendHooks hooks_;
    bool owned_ = false;
    std::string shutdown_token_;
};

// Returns true iff url belongs strictly to allowed_origin (e.g. "http://127.0.0.1:18080").
// Prevents external navigation and prefix-spoofing such as "http://127.0.0.1:18080.evil.com/".
bool IsAllowedLocalUrl(std::string_view url,
                       std::string_view allowed_origin = kDefaultOrigin);

// Three-part Chinese message shown when WebView2 Runtime is missing (never opens a browser).
std::string BuildWebView2MissingMessage();

// Three-part Chinese message shown when the local backend fails to start or become ready.
std::string BuildStartupFailureMessage(const StartupResult& res,
                                       std::string_view addr = kDefaultBackendAddr);

}  // namespace gcstudio::desktop
