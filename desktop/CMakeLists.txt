cmake_minimum_required(VERSION 3.20)
project(gcstudio_desktop LANGUAGES CXX)

set(CMAKE_CXX_STANDARD 20)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_CXX_EXTENSIONS OFF)

# Portable core controller library (builds & tests on Linux and Windows).
add_library(gcstudio_desktop_core STATIC
    backend_controller.cpp
    backend_controller.hpp
)
target_include_directories(gcstudio_desktop_core PUBLIC "${CMAKE_CURRENT_SOURCE_DIR}")

# Cross-platform unit test executable.
enable_testing()
add_executable(gcstudio_desktop_tests
    backend_controller_test.cpp
)
target_link_libraries(gcstudio_desktop_tests PRIVATE gcstudio_desktop_core)
add_test(NAME gcstudio_desktop_tests COMMAND gcstudio_desktop_tests)

# Native Windows Win32 + WebView2 desktop window executable ("GC Studio.exe").
if(WIN32)
    set(WEBVIEW2_SDK_DIR "" CACHE PATH "Path to Microsoft.Web.WebView2 NuGet package root")
    if(NOT WEBVIEW2_SDK_DIR)
        message(FATAL_ERROR "WEBVIEW2_SDK_DIR must point to the Microsoft.Web.WebView2 SDK directory (containing build/native/include/WebView2.h).")
    endif()

    set(WEBVIEW2_INCLUDE_DIR "${WEBVIEW2_SDK_DIR}/build/native/include")
    set(WEBVIEW2_LIB_DIR "${WEBVIEW2_SDK_DIR}/build/native/x64")

    add_executable(gcstudio_desktop WIN32
        main_win32.cpp
    )
    set_target_properties(gcstudio_desktop PROPERTIES OUTPUT_NAME "GC Studio")
    target_compile_definitions(gcstudio_desktop PRIVATE UNICODE _UNICODE)
    target_include_directories(gcstudio_desktop PRIVATE "${WEBVIEW2_INCLUDE_DIR}")
    target_link_libraries(gcstudio_desktop PRIVATE
        gcstudio_desktop_core
        winhttp
        bcrypt
        ole32
        user32
        gdi32
    )

    if(EXISTS "${WEBVIEW2_LIB_DIR}/WebView2LoaderStatic.lib")
        target_link_libraries(gcstudio_desktop PRIVATE "${WEBVIEW2_LIB_DIR}/WebView2LoaderStatic.lib")
    else()
        target_link_libraries(gcstudio_desktop PRIVATE "${WEBVIEW2_LIB_DIR}/WebView2Loader.dll.lib")
    endif()
endif()
