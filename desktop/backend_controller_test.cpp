#include "backend_controller.hpp"

#include <cassert>
#include <iostream>
#include <string>

using namespace gcstudio::desktop;

namespace {

void TestSpawnWaitReadyAndStopOwned() {
    int64_t fake_now = 0;
    int health_calls = 0;
    int spawn_calls = 0;
    int shutdown_calls = 0;
    int terminate_calls = 0;
    int close_calls = 0;
    bool alive = false;
    std::string captured_token;

    BackendHooks hooks;
    hooks.now_ms = [&]() { return fake_now; };
    hooks.sleep_ms = [&](int64_t ms) { fake_now += ms; };
    hooks.generate_token = []() { return std::string("tok-owned-01"); };
    hooks.check_health = [&]() {
        health_calls++;
        // Call 1 (pre-check): false; Call 2..3 (polling): false; Call 4: healthy
        return health_calls >= 4;
    };
    hooks.spawn_backend = [&](const std::string& token, std::string&) {
        spawn_calls++;
        captured_token = token;
        alive = true;
        return true;
    };
    hooks.is_process_alive = [&]() { return alive; };
    hooks.request_shutdown = [&](const std::string& token) {
        shutdown_calls++;
        assert(token == "tok-owned-01");
        alive = false;
        return true;
    };
    hooks.terminate_process = [&]() {
        terminate_calls++;
        alive = false;
    };
    hooks.close_process_handle = [&]() { close_calls++; };

    BackendController ctrl(BackendConfig{}, hooks);
    StartupResult res = ctrl.EnsureReady();

    assert(res.status == StartupStatus::ReadyOwned);
    assert(res.owned_backend == true);
    assert(ctrl.OwnsBackend() == true);
    assert(spawn_calls == 1);
    assert(captured_token == "tok-owned-01");

    ctrl.ShutdownIfOwned();
    assert(shutdown_calls == 1);
    assert(terminate_calls == 0);
    assert(close_calls == 1);
    assert(ctrl.OwnsBackend() == false);
}

void TestAlreadyRunningDoesNotSpawnAndDoesNotStopOnClose() {
    int spawn_calls = 0;
    int shutdown_calls = 0;
    int terminate_calls = 0;

    BackendHooks hooks;
    hooks.check_health = []() { return true; };
    hooks.spawn_backend = [&](const std::string&, std::string&) {
        spawn_calls++;
        return true;
    };
    hooks.request_shutdown = [&](const std::string&) {
        shutdown_calls++;
        return true;
    };
    hooks.terminate_process = [&]() { terminate_calls++; };

    BackendController ctrl(BackendConfig{}, hooks);
    StartupResult res = ctrl.EnsureReady();

    assert(res.status == StartupStatus::ReadyExternal);
    assert(res.owned_backend == false);
    assert(ctrl.OwnsBackend() == false);
    assert(spawn_calls == 0);

    ctrl.ShutdownIfOwned();
    assert(shutdown_calls == 0);
    assert(terminate_calls == 0);
}

void TestStartupTimeoutTerminatesSpawnedProcess() {
    int64_t fake_now = 0;
    int spawn_calls = 0;
    int terminate_calls = 0;
    int close_calls = 0;
    bool alive = false;

    BackendHooks hooks;
    hooks.now_ms = [&]() { return fake_now; };
    hooks.sleep_ms = [&](int64_t ms) { fake_now += ms; };
    hooks.generate_token = []() { return std::string("tok-timeout"); };
    hooks.check_health = []() { return false; };
    hooks.spawn_backend = [&](const std::string&, std::string&) {
        spawn_calls++;
        alive = true;
        return true;
    };
    hooks.is_process_alive = [&]() { return alive; };
    hooks.terminate_process = [&]() {
        terminate_calls++;
        alive = false;
    };
    hooks.close_process_handle = [&]() { close_calls++; };

    BackendConfig cfg;
    cfg.start_timeout_ms = 10000;
    cfg.poll_interval_ms = 100;

    BackendController ctrl(cfg, hooks);
    StartupResult res = ctrl.EnsureReady();

    assert(res.status == StartupStatus::Timeout);
    assert(res.owned_backend == false);
    assert(ctrl.OwnsBackend() == false);
    assert(spawn_calls == 1);
    assert(terminate_calls == 1);
    assert(close_calls == 1);
    assert(fake_now == 10000);

    const std::string msg = BuildStartupFailureMessage(res);
    assert(msg.find("10 秒内未就绪") != std::string::npos);
    assert(msg.find("正确做法") != std::string::npos);
}

void TestBackendExitsEarlyFailsImmediately() {
    int64_t fake_now = 0;
    int close_calls = 0;
    bool alive = false;

    BackendHooks hooks;
    hooks.now_ms = [&]() { return fake_now; };
    hooks.sleep_ms = [&](int64_t ms) { fake_now += ms; };
    hooks.check_health = []() { return false; };
    hooks.spawn_backend = [&](const std::string&, std::string&) {
        alive = false;  // exits immediately
        return true;
    };
    hooks.is_process_alive = [&]() { return alive; };
    hooks.close_process_handle = [&]() { close_calls++; };

    BackendController ctrl(BackendConfig{}, hooks);
    StartupResult res = ctrl.EnsureReady();

    assert(res.status == StartupStatus::ExitedEarly);
    assert(res.owned_backend == false);
    assert(close_calls == 1);
    assert(fake_now == 0);
}

void TestGracefulShutdownTimeoutFallsBackToTerminate() {
    int64_t fake_now = 0;
    int shutdown_calls = 0;
    int terminate_calls = 0;
    int close_calls = 0;
    bool alive = false;
    int health_calls = 0;

    BackendHooks hooks;
    hooks.now_ms = [&]() { return fake_now; };
    hooks.sleep_ms = [&](int64_t ms) { fake_now += ms; };
    hooks.check_health = [&]() {
        health_calls++;
        return health_calls >= 2;
    };
    hooks.spawn_backend = [&](const std::string&, std::string&) {
        alive = true;
        return true;
    };
    hooks.is_process_alive = [&]() { return alive; };
    hooks.request_shutdown = [&](const std::string&) {
        shutdown_calls++;
        return true;  // process ignores graceful shutdown
    };
    hooks.terminate_process = [&]() {
        terminate_calls++;
        alive = false;
    };
    hooks.close_process_handle = [&]() { close_calls++; };

    BackendConfig cfg;
    cfg.stop_timeout_ms = 5000;
    cfg.poll_interval_ms = 100;

    BackendController ctrl(cfg, hooks);
    StartupResult res = ctrl.EnsureReady();
    assert(res.status == StartupStatus::ReadyOwned);

    ctrl.ShutdownIfOwned();
    assert(shutdown_calls == 1);
    assert(terminate_calls == 1);
    assert(close_calls == 1);
    assert(fake_now == 5000);
}

void TestLocalUrlAllowlistAndWebView2Message() {
    assert(IsAllowedLocalUrl("http://127.0.0.1:18080"));
    assert(IsAllowedLocalUrl("http://127.0.0.1:18080/"));
    assert(IsAllowedLocalUrl("http://127.0.0.1:18080/diagnosis?tab=1"));
    assert(IsAllowedLocalUrl("http://127.0.0.1:18080#top"));

    assert(!IsAllowedLocalUrl("https://example.com/"));
    assert(!IsAllowedLocalUrl("http://127.0.0.1:18080.evil.com/"));
    assert(!IsAllowedLocalUrl("http://127.0.0.1:18081/"));
    assert(!IsAllowedLocalUrl("http://localhost:18080/"));
    assert(!IsAllowedLocalUrl("file:///C:/Windows/win.ini"));

    const std::string wv2 = BuildWebView2MissingMessage();
    assert(wv2.find("WebView2 Runtime") != std::string::npos);
    assert(wv2.find(std::string(kWebView2DownloadUrl)) != std::string::npos);
    assert(wv2.find("不会静默改用系统浏览器") != std::string::npos);
    assert(wv2.find("正确做法") != std::string::npos);
}

}  // namespace

int main() {
    TestSpawnWaitReadyAndStopOwned();
    TestAlreadyRunningDoesNotSpawnAndDoesNotStopOnClose();
    TestStartupTimeoutTerminatesSpawnedProcess();
    TestBackendExitsEarlyFailsImmediately();
    TestGracefulShutdownTimeoutFallsBackToTerminate();
    TestLocalUrlAllowlistAndWebView2Message();
    std::cout << "All desktop backend_controller unit tests passed (6/6).\n";
    return 0;
}
