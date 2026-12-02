#ifndef WIN32_LEAN_AND_MEAN
#define WIN32_LEAN_AND_MEAN
#endif
#ifndef NOMINMAX
#define NOMINMAX
#endif

#include <windows.h>
#include <winhttp.h>
#include <bcrypt.h>
#include <objbase.h>
#include <WebView2.h>

#include <algorithm>
#include <atomic>
#include <chrono>
#include <cwctype>
#include <filesystem>
#include <iomanip>
#include <sstream>
#include <string>
#include <utility>
#include <vector>

#include "backend_controller.hpp"

#ifdef _MSC_VER
#define GC_IIDOF(T) __uuidof(T)
#else
#define GC_IIDOF(T) IID_##T
#endif

namespace fs = std::filesystem;
using namespace gcstudio::desktop;

namespace {

constexpr wchar_t kWindowClassName[] = L"GCStudioDesktopWindowClass";
constexpr wchar_t kWindowTitle[] = L"GC Studio";
constexpr wchar_t kLocalHost[] = L"127.0.0.1";
constexpr INTERNET_PORT kLocalPort = 18080;
constexpr wchar_t kStartUrlWide[] = L"http://127.0.0.1:18080/";

std::wstring Utf8ToWide(std::string_view utf8) {
    if (utf8.empty()) {
        return {};
    }
    const int needed = MultiByteToWideChar(
        CP_UTF8, 0, utf8.data(), static_cast<int>(utf8.size()), nullptr, 0);
    if (needed <= 0) {
        return {};
    }
    std::wstring out(static_cast<size_t>(needed), L'\0');
    MultiByteToWideChar(
        CP_UTF8, 0, utf8.data(), static_cast<int>(utf8.size()), out.data(), needed);
    return out;
}

std::string WideToUtf8(std::wstring_view wide) {
    if (wide.empty()) {
        return {};
    }
    const int needed = WideCharToMultiByte(
        CP_UTF8, 0, wide.data(), static_cast<int>(wide.size()), nullptr, 0, nullptr, nullptr);
    if (needed <= 0) {
        return {};
    }
    std::string out(static_cast<size_t>(needed), '\0');
    WideCharToMultiByte(
        CP_UTF8, 0, wide.data(), static_cast<int>(wide.size()), out.data(), needed, nullptr, nullptr);
    return out;
}

void ShowErrorDialog(HWND parent, std::string_view utf8_message) {
    const std::wstring wmsg = Utf8ToWide(utf8_message);
    MessageBoxW(parent, wmsg.c_str(), kWindowTitle, MB_OK | MB_ICONERROR);
}

int64_t MonotonicNowMs() {
    return static_cast<int64_t>(GetTickCount64());
}

std::string GenerateHexToken() {
    unsigned char buf[16]{};
    if (BCryptGenRandom(nullptr, buf, sizeof(buf), BCRYPT_USE_SYSTEM_PREFERRED_RNG) == 0) {
        std::ostringstream oss;
        oss << std::hex << std::setfill('0');
        for (unsigned char b : buf) {
            oss << std::setw(2) << static_cast<unsigned int>(b);
        }
        return oss.str();
    }
    std::ostringstream fallback;
    fallback << "tok-" << GetCurrentProcessId() << "-" << GetTickCount64();
    return fallback.str();
}

fs::path GetExecutableDir() {
    std::vector<wchar_t> buf(MAX_PATH, L'\0');
    while (true) {
        DWORD len = GetModuleFileNameW(nullptr, buf.data(), static_cast<DWORD>(buf.size()));
        if (len == 0) {
            return fs::current_path();
        }
        if (len < buf.size() - 1) {
            return fs::path(std::wstring(buf.data(), len)).parent_path();
        }
        buf.resize(buf.size() * 2);
    }
}

fs::path ResolveBackendExePath(const fs::path& exe_dir) {
    const fs::path same_dir = exe_dir / L"gcstudio.exe";
    if (fs::exists(same_dir)) {
        return same_dir;
    }
    const fs::path dev_layout = exe_dir / L"build" / L"backend" / L"gcstudio.exe";
    if (fs::exists(dev_layout)) {
        return dev_layout;
    }
    return same_dir;
}

fs::path ResolveWebView2UserDataDir(const fs::path& exe_dir) {
    std::error_code ec;
    const fs::path local_data = exe_dir / L"data" / L"webview2";
    fs::create_directories(local_data, ec);
    if (!ec) {
        return local_data;
    }
    wchar_t local_app[MAX_PATH]{};
    DWORD n = GetEnvironmentVariableW(L"LOCALAPPDATA", local_app, MAX_PATH);
    if (n > 0 && n < MAX_PATH) {
        fs::path fallback = fs::path(local_app) / L"GC Studio" / L"WebView2";
        fs::create_directories(fallback, ec);
        return fallback;
    }
    return local_data;
}

bool HttpGetStatus200(const wchar_t* path) {
    HINTERNET hSession = WinHttpOpen(
        L"GCStudioDesktop/1.0",
        WINHTTP_ACCESS_TYPE_NO_PROXY,
        WINHTTP_NO_PROXY_NAME,
        WINHTTP_NO_PROXY_BYPASS,
        0);
    if (!hSession) {
        return false;
    }
    WinHttpSetTimeouts(hSession, 1000, 1000, 1000, 1000);

    bool ok = false;
    HINTERNET hConnect = WinHttpConnect(hSession, kLocalHost, kLocalPort, 0);
    if (hConnect) {
        HINTERNET hRequest = WinHttpOpenRequest(
            hConnect, L"GET", path, nullptr, WINHTTP_NO_REFERER, WINHTTP_DEFAULT_ACCEPT_TYPES, 0);
        if (hRequest) {
            if (WinHttpSendRequest(hRequest, WINHTTP_NO_ADDITIONAL_HEADERS, 0,
                                   WINHTTP_NO_REQUEST_DATA, 0, 0, 0) &&
                WinHttpReceiveResponse(hRequest, nullptr)) {
                DWORD status_code = 0;
                DWORD size = sizeof(status_code);
                if (WinHttpQueryHeaders(
                        hRequest,
                        WINHTTP_QUERY_STATUS_CODE | WINHTTP_QUERY_FLAG_NUMBER,
                        WINHTTP_HEADER_NAME_BY_INDEX,
                        &status_code,
                        &size,
                        WINHTTP_NO_HEADER_INDEX)) {
                    ok = (status_code == 200);
                }
            }
            WinHttpCloseHandle(hRequest);
        }
        WinHttpCloseHandle(hConnect);
    }
    WinHttpCloseHandle(hSession);
    return ok;
}

bool ProbeLocalHealth() {
    // Prefer GC Studio's native health endpoint, falling back to /healthz and / (HTTP 200).
    return HttpGetStatus200(L"/api/v1/health") ||
           HttpGetStatus200(L"/healthz") ||
           HttpGetStatus200(L"/");
}

bool SendLocalShutdown(const std::string& token) {
    HINTERNET hSession = WinHttpOpen(
        L"GCStudioDesktop/1.0",
        WINHTTP_ACCESS_TYPE_NO_PROXY,
        WINHTTP_NO_PROXY_NAME,
        WINHTTP_NO_PROXY_BYPASS,
        0);
    if (!hSession) {
        return false;
    }
    WinHttpSetTimeouts(hSession, 1500, 1500, 1500, 1500);

    bool ok = false;
    HINTERNET hConnect = WinHttpConnect(hSession, kLocalHost, kLocalPort, 0);
    if (hConnect) {
        HINTERNET hRequest = WinHttpOpenRequest(
            hConnect, L"POST", L"/api/v1/internal/shutdown", nullptr,
            WINHTTP_NO_REFERER, WINHTTP_DEFAULT_ACCEPT_TYPES, 0);
        if (hRequest) {
            std::wstring header = L"X-Shutdown-Token: " + Utf8ToWide(token) + L"\r\n";
            if (WinHttpSendRequest(hRequest, header.c_str(), static_cast<DWORD>(header.size()),
                                   WINHTTP_NO_REQUEST_DATA, 0, 0, 0) &&
                WinHttpReceiveResponse(hRequest, nullptr)) {
                ok = true;
            }
            WinHttpCloseHandle(hRequest);
        }
        WinHttpCloseHandle(hConnect);
    }
    WinHttpCloseHandle(hSession);
    return ok;
}

bool CaseInsensitiveLess(const std::wstring& a, const std::wstring& b) {
    const size_t n = std::min(a.size(), b.size());
    for (size_t i = 0; i < n; ++i) {
        const wint_t ca = std::towlower(a[i]);
        const wint_t cb = std::towlower(b[i]);
        if (ca != cb) {
            return ca < cb;
        }
    }
    return a.size() < b.size();
}

bool CaseInsensitiveEqual(const std::wstring& a, const std::wstring& b) {
    if (a.size() != b.size()) {
        return false;
    }
    for (size_t i = 0; i < a.size(); ++i) {
        if (std::towlower(a[i]) != std::towlower(b[i])) {
            return false;
        }
    }
    return true;
}

std::vector<wchar_t> BuildUnicodeEnvironmentBlock(
    const std::vector<std::pair<std::wstring, std::wstring>>& overrides) {
    std::vector<std::pair<std::wstring, std::wstring>> entries;
    LPWCH raw = GetEnvironmentStringsW();
    if (raw) {
        const wchar_t* cur = raw;
        while (*cur != L'\0') {
            std::wstring entry(cur);
            cur += entry.size() + 1;
            const size_t eq = entry.find(L'=', 1);
            if (eq != std::wstring::npos) {
                entries.emplace_back(entry.substr(0, eq), entry.substr(eq + 1));
            }
        }
        FreeEnvironmentStringsW(raw);
    }

    for (const auto& kv : overrides) {
        bool replaced = false;
        for (auto& existing : entries) {
            if (CaseInsensitiveEqual(existing.first, kv.first)) {
                existing.second = kv.second;
                replaced = true;
                break;
            }
        }
        if (!replaced) {
            entries.push_back(kv);
        }
    }

    std::sort(entries.begin(), entries.end(), [](const auto& lhs, const auto& rhs) {
        return CaseInsensitiveLess(lhs.first, rhs.first);
    });

    std::vector<wchar_t> block;
    for (const auto& kv : entries) {
        block.insert(block.end(), kv.first.begin(), kv.first.end());
        block.push_back(L'=');
        block.insert(block.end(), kv.second.begin(), kv.second.end());
        block.push_back(L'\0');
    }
    block.push_back(L'\0');
    return block;
}

struct Win32BackendProcess {
    HANDLE process_handle = nullptr;
    fs::path exe_dir;
    fs::path backend_exe;
    fs::path config_path;

    bool Spawn(const std::string& token, std::string& err_out) {
        if (!fs::exists(backend_exe)) {
            err_out = "未找到后端可执行文件 " + WideToUtf8(backend_exe.wstring());
            return false;
        }
        std::wstring cmdline = L"\"" + backend_exe.wstring() + L"\"";
        std::vector<wchar_t> cmd_buf(cmdline.begin(), cmdline.end());
        cmd_buf.push_back(L'\0');

        auto env_block = BuildUnicodeEnvironmentBlock({
            {L"GCSTUDIO_ADDR", Utf8ToWide(kDefaultBackendAddr)},
            {L"GCSTUDIO_CONFIG", config_path.wstring()},
            {L"GCSTUDIO_SHUTDOWN_TOKEN", Utf8ToWide(token)},
        });

        STARTUPINFOW si{};
        si.cb = sizeof(si);
        PROCESS_INFORMATION pi{};

        BOOL ok = CreateProcessW(
            backend_exe.c_str(),
            cmd_buf.data(),
            nullptr,
            nullptr,
            FALSE,
            CREATE_NO_WINDOW | CREATE_UNICODE_ENVIRONMENT,
            env_block.data(),
            exe_dir.c_str(),
            &si,
            &pi);
        if (!ok) {
            err_out = "CreateProcessW 启动 gcstudio.exe 失败（错误码 " +
                      std::to_string(GetLastError()) + "）";
            return false;
        }
        CloseHandle(pi.hThread);
        process_handle = pi.hProcess;
        return true;
    }

    bool IsAlive() const {
        if (!process_handle) {
            return false;
        }
        return WaitForSingleObject(process_handle, 0) == WAIT_TIMEOUT;
    }

    void Terminate() {
        if (process_handle) {
            TerminateProcess(process_handle, 1);
            WaitForSingleObject(process_handle, 2000);
        }
    }

    void Close() {
        if (process_handle) {
            CloseHandle(process_handle);
            process_handle = nullptr;
        }
    }
};

// --- Minimal zero-dependency COM callback helpers for WebView2 ---

struct WindowState {
    HWND hwnd = nullptr;
    ICoreWebView2Controller* controller = nullptr;
    ICoreWebView2* webview = nullptr;

    void ResizeWebView() const {
        if (controller && hwnd) {
            RECT bounds{};
            GetClientRect(hwnd, &bounds);
            controller->put_Bounds(bounds);
        }
    }

    void ReleaseWebView() {
        if (webview) {
            webview->Release();
            webview = nullptr;
        }
        if (controller) {
            controller->Close();
            controller->Release();
            controller = nullptr;
        }
    }
};

class NavigationStartingHandler final : public ICoreWebView2NavigationStartingEventHandler {
public:
    HRESULT STDMETHODCALLTYPE QueryInterface(REFIID riid, void** ppv) override {
        if (!ppv) return E_POINTER;
        if (IsEqualIID(riid, IID_IUnknown) ||
            IsEqualIID(riid, GC_IIDOF(ICoreWebView2NavigationStartingEventHandler))) {
            *ppv = static_cast<ICoreWebView2NavigationStartingEventHandler*>(this);
            AddRef();
            return S_OK;
        }
        *ppv = nullptr;
        return E_NOINTERFACE;
    }
    ULONG STDMETHODCALLTYPE AddRef() override { return ++ref_count_; }
    ULONG STDMETHODCALLTYPE Release() override {
        ULONG c = --ref_count_;
        if (c == 0) delete this;
        return c;
    }
    HRESULT STDMETHODCALLTYPE Invoke(
        ICoreWebView2*, ICoreWebView2NavigationStartingEventArgs* args) override {
        if (!args) return S_OK;
        LPWSTR uri = nullptr;
        if (SUCCEEDED(args->get_Uri(&uri)) && uri) {
            const std::string utf8_uri = WideToUtf8(uri);
            CoTaskMemFree(uri);
            if (!IsAllowedLocalUrl(utf8_uri, kDefaultOrigin)) {
                args->put_Cancel(TRUE);
            }
        }
        return S_OK;
    }

private:
    std::atomic<ULONG> ref_count_{1};
};

class NewWindowRequestedHandler final : public ICoreWebView2NewWindowRequestedEventHandler {
public:
    HRESULT STDMETHODCALLTYPE QueryInterface(REFIID riid, void** ppv) override {
        if (!ppv) return E_POINTER;
        if (IsEqualIID(riid, IID_IUnknown) ||
            IsEqualIID(riid, GC_IIDOF(ICoreWebView2NewWindowRequestedEventHandler))) {
            *ppv = static_cast<ICoreWebView2NewWindowRequestedEventHandler*>(this);
            AddRef();
            return S_OK;
        }
        *ppv = nullptr;
        return E_NOINTERFACE;
    }
    ULONG STDMETHODCALLTYPE AddRef() override { return ++ref_count_; }
    ULONG STDMETHODCALLTYPE Release() override {
        ULONG c = --ref_count_;
        if (c == 0) delete this;
        return c;
    }
    HRESULT STDMETHODCALLTYPE Invoke(
        ICoreWebView2*, ICoreWebView2NewWindowRequestedEventArgs* args) override {
        if (args) {
            args->put_Handled(TRUE);
        }
        return S_OK;
    }

private:
    std::atomic<ULONG> ref_count_{1};
};

class ControllerCompletedHandler final
    : public ICoreWebView2CreateCoreWebView2ControllerCompletedHandler {
public:
    explicit ControllerCompletedHandler(WindowState* state) : state_(state) {}

    HRESULT STDMETHODCALLTYPE QueryInterface(REFIID riid, void** ppv) override {
        if (!ppv) return E_POINTER;
        if (IsEqualIID(riid, IID_IUnknown) ||
            IsEqualIID(riid, GC_IIDOF(ICoreWebView2CreateCoreWebView2ControllerCompletedHandler))) {
            *ppv = static_cast<ICoreWebView2CreateCoreWebView2ControllerCompletedHandler*>(this);
            AddRef();
            return S_OK;
        }
        *ppv = nullptr;
        return E_NOINTERFACE;
    }
    ULONG STDMETHODCALLTYPE AddRef() override { return ++ref_count_; }
    ULONG STDMETHODCALLTYPE Release() override {
        ULONG c = --ref_count_;
        if (c == 0) delete this;
        return c;
    }
    HRESULT STDMETHODCALLTYPE Invoke(
        HRESULT result, ICoreWebView2Controller* controller) override {
        if (FAILED(result) || !controller) {
            ShowErrorDialog(state_->hwnd, BuildWebView2MissingMessage());
            PostMessageW(state_->hwnd, WM_CLOSE, 0, 0);
            return S_OK;
        }

        state_->controller = controller;
        state_->controller->AddRef();

        ICoreWebView2* wv = nullptr;
        if (SUCCEEDED(controller->get_CoreWebView2(&wv)) && wv) {
            state_->webview = wv;

            ICoreWebView2Settings* settings = nullptr;
            if (SUCCEEDED(wv->get_Settings(&settings)) && settings) {
                settings->put_AreDefaultContextMenusEnabled(FALSE);
                settings->put_AreDevToolsEnabled(FALSE);
                settings->put_IsStatusBarEnabled(FALSE);
                settings->put_IsBuiltInErrorPageEnabled(TRUE);

                ICoreWebView2Settings3* settings3 = nullptr;
                if (SUCCEEDED(settings->QueryInterface(
                        GC_IIDOF(ICoreWebView2Settings3),
                        reinterpret_cast<void**>(&settings3))) &&
                    settings3) {
                    settings3->put_AreBrowserAcceleratorKeysEnabled(FALSE);
                    settings3->Release();
                }
                settings->Release();
            }

            EventRegistrationToken nav_token{};
            auto* nav_handler = new NavigationStartingHandler();
            wv->add_NavigationStarting(nav_handler, &nav_token);
            nav_handler->Release();

            EventRegistrationToken nw_token{};
            auto* nw_handler = new NewWindowRequestedHandler();
            wv->add_NewWindowRequested(nw_handler, &nw_token);
            nw_handler->Release();

            state_->ResizeWebView();
            state_->controller->put_IsVisible(TRUE);
            wv->Navigate(kStartUrlWide);
        }
        return S_OK;
    }

private:
    WindowState* state_;
    std::atomic<ULONG> ref_count_{1};
};

class EnvironmentCompletedHandler final
    : public ICoreWebView2CreateCoreWebView2EnvironmentCompletedHandler {
public:
    explicit EnvironmentCompletedHandler(WindowState* state) : state_(state) {}

    HRESULT STDMETHODCALLTYPE QueryInterface(REFIID riid, void** ppv) override {
        if (!ppv) return E_POINTER;
        if (IsEqualIID(riid, IID_IUnknown) ||
            IsEqualIID(riid,
                       GC_IIDOF(ICoreWebView2CreateCoreWebView2EnvironmentCompletedHandler))) {
            *ppv = static_cast<ICoreWebView2CreateCoreWebView2EnvironmentCompletedHandler*>(this);
            AddRef();
            return S_OK;
        }
        *ppv = nullptr;
        return E_NOINTERFACE;
    }
    ULONG STDMETHODCALLTYPE AddRef() override { return ++ref_count_; }
    ULONG STDMETHODCALLTYPE Release() override {
        ULONG c = --ref_count_;
        if (c == 0) delete this;
        return c;
    }
    HRESULT STDMETHODCALLTYPE Invoke(
        HRESULT result, ICoreWebView2Environment* env) override {
        if (FAILED(result) || !env) {
            ShowErrorDialog(state_->hwnd, BuildWebView2MissingMessage());
            PostMessageW(state_->hwnd, WM_CLOSE, 0, 0);
            return S_OK;
        }
        auto* ctrl_handler = new ControllerCompletedHandler(state_);
        env->CreateCoreWebView2Controller(state_->hwnd, ctrl_handler);
        ctrl_handler->Release();
        return S_OK;
    }

private:
    WindowState* state_;
    std::atomic<ULONG> ref_count_{1};
};

LRESULT CALLBACK MainWindowProc(HWND hwnd, UINT msg, WPARAM wParam, LPARAM lParam) {
    auto* state = reinterpret_cast<WindowState*>(GetWindowLongPtrW(hwnd, GWLP_USERDATA));
    switch (msg) {
        case WM_NCCREATE: {
            auto* cs = reinterpret_cast<CREATESTRUCTW*>(lParam);
            SetWindowLongPtrW(hwnd, GWLP_USERDATA, reinterpret_cast<LONG_PTR>(cs->lpCreateParams));
            return TRUE;
        }
        case WM_SIZE:
            if (state) {
                state->ResizeWebView();
            }
            return 0;
        case WM_DESTROY:
            if (state) {
                state->ReleaseWebView();
            }
            PostQuitMessage(0);
            return 0;
        default:
            return DefWindowProcW(hwnd, msg, wParam, lParam);
    }
}

bool CheckWebView2RuntimeInstalled() {
    LPWSTR version_info = nullptr;
    const HRESULT hr = GetAvailableCoreWebView2BrowserVersionString(nullptr, &version_info);
    const bool installed = SUCCEEDED(hr) && version_info != nullptr && version_info[0] != L'\0';
    if (version_info) {
        CoTaskMemFree(version_info);
    }
    return installed;
}

void EnablePerMonitorDpiAwareness() {
    using SetDpiCtxFn = BOOL(WINAPI*)(DPI_AWARENESS_CONTEXT);
    HMODULE user32 = GetModuleHandleW(L"user32.dll");
    if (user32) {
        auto fn = reinterpret_cast<SetDpiCtxFn>(
            GetProcAddress(user32, "SetProcessDpiAwarenessContext"));
        if (fn) {
            fn(DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2);
        }
    }
}

}  // namespace

int WINAPI wWinMain(HINSTANCE hInstance, HINSTANCE, PWSTR, int nCmdShow) {
    EnablePerMonitorDpiAwareness();

    if (FAILED(CoInitializeEx(nullptr, COINIT_APARTMENTTHREADED))) {
        ShowErrorDialog(nullptr, "初始化 Windows COM 线程失败：无法加载桌面窗口组件；正确做法：请重启系统后重试。");
        return 1;
    }

    // 1. Verify WebView2 Runtime before starting backend or opening any window.
    if (!CheckWebView2RuntimeInstalled()) {
        ShowErrorDialog(nullptr, BuildWebView2MissingMessage());
        CoUninitialize();
        return 1;
    }

    // 2. Ensure local backend is ready (10 s timeout); do NOT open a blank window on failure.
    const fs::path exe_dir = GetExecutableDir();
    Win32BackendProcess proc;
    proc.exe_dir = exe_dir;
    proc.backend_exe = ResolveBackendExePath(exe_dir);
    proc.config_path = exe_dir / L"data" / L"config.json";

    BackendHooks hooks;
    hooks.check_health = ProbeLocalHealth;
    hooks.spawn_backend = [&proc](const std::string& token, std::string& err_out) {
        return proc.Spawn(token, err_out);
    };
    hooks.is_process_alive = [&proc]() { return proc.IsAlive(); };
    hooks.request_shutdown = SendLocalShutdown;
    hooks.terminate_process = [&proc]() { proc.Terminate(); };
    hooks.close_process_handle = [&proc]() { proc.Close(); };
    hooks.now_ms = MonotonicNowMs;
    hooks.sleep_ms = [](int64_t ms) { Sleep(static_cast<DWORD>(ms)); };
    hooks.generate_token = GenerateHexToken;

    BackendController backend_ctrl(BackendConfig{}, hooks);
    const StartupResult startup = backend_ctrl.EnsureReady();
    if (startup.status != StartupStatus::ReadyOwned &&
        startup.status != StartupStatus::ReadyExternal) {
        ShowErrorDialog(nullptr, BuildStartupFailureMessage(startup));
        CoUninitialize();
        return 1;
    }

    // 3. Create centered 1280x800 resizable native Win32 window.
    WNDCLASSEXW wc{};
    wc.cbSize = sizeof(wc);
    wc.style = CS_HREDRAW | CS_VREDRAW;
    wc.lpfnWndProc = MainWindowProc;
    wc.hInstance = hInstance;
    wc.hCursor = LoadCursorW(nullptr, IDC_ARROW);
    wc.hbrBackground = reinterpret_cast<HBRUSH>(COLOR_WINDOW + 1);
    wc.lpszClassName = kWindowClassName;
    if (!RegisterClassExW(&wc)) {
        backend_ctrl.ShutdownIfOwned();
        CoUninitialize();
        return 1;
    }

    RECT work_area{0, 0, kDefaultWindowWidth, kDefaultWindowHeight};
    SystemParametersInfoW(SPI_GETWORKAREA, 0, &work_area, 0);
    const int work_w = work_area.right - work_area.left;
    const int work_h = work_area.bottom - work_area.top;
    const int win_w = std::min(kDefaultWindowWidth, work_w);
    const int win_h = std::min(kDefaultWindowHeight, work_h);
    const int pos_x = work_area.left + (work_w - win_w) / 2;
    const int pos_y = work_area.top + (work_h - win_h) / 2;

    WindowState state;
    HWND hwnd = CreateWindowExW(
        0,
        kWindowClassName,
        kWindowTitle,
        WS_OVERLAPPEDWINDOW,
        pos_x,
        pos_y,
        win_w,
        win_h,
        nullptr,
        nullptr,
        hInstance,
        &state);
    if (!hwnd) {
        backend_ctrl.ShutdownIfOwned();
        CoUninitialize();
        return 1;
    }
    state.hwnd = hwnd;

    ShowWindow(hwnd, nCmdShow);
    UpdateWindow(hwnd);

    // 4. Initialize WebView2 pointing exclusively to http://127.0.0.1:18080/.
    const fs::path user_data_dir = ResolveWebView2UserDataDir(exe_dir);
    auto* env_handler = new EnvironmentCompletedHandler(&state);
    const HRESULT hr = CreateCoreWebView2EnvironmentWithOptions(
        nullptr,
        user_data_dir.c_str(),
        nullptr,
        env_handler);
    env_handler->Release();
    if (FAILED(hr)) {
        ShowErrorDialog(hwnd, BuildWebView2MissingMessage());
        DestroyWindow(hwnd);
        backend_ctrl.ShutdownIfOwned();
        CoUninitialize();
        return 1;
    }

    MSG msg{};
    while (GetMessageW(&msg, nullptr, 0, 0) > 0) {
        TranslateMessage(&msg);
        DispatchMessageW(&msg);
    }

    // 5. Stop backend ONLY if spawned by this desktop app.
    backend_ctrl.ShutdownIfOwned();
    CoUninitialize();
    return static_cast<int>(msg.wParam);
}
