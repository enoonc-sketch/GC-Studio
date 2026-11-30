#ifndef GC_ENGINE_VERSION_H
#define GC_ENGINE_VERSION_H

#include <stddef.h>

#if defined(_WIN32) || defined(__CYGWIN__)
  #if defined(GC_ENGINE_EXPORTS)
    #define GC_ENGINE_API __declspec(dllexport)
  #else
    #define GC_ENGINE_API __declspec(dllimport)
  #endif
#else
  #if __GNUC__ >= 4
    #define GC_ENGINE_API __attribute__((visibility("default")))
  #else
    #define GC_ENGINE_API
  #endif
#endif

#ifdef __cplusplus
  #define GC_ENGINE_NOEXCEPT noexcept
#else
  #define GC_ENGINE_NOEXCEPT
#endif

#ifdef __cplusplus
extern "C" {
#endif

// Returns the null-terminated engine version string (static storage, do not free).
GC_ENGINE_API const char* gc_version(void) GC_ENGINE_NOEXCEPT;

// Compatibility alias kept from B0.1.
GC_ENGINE_API const char* gc_engine_version(void) GC_ENGINE_NOEXCEPT;

// Copies the null-terminated engine version string into caller-allocated `out` of capacity `cap`.
// Returns: 0 = OK, -1 = null pointer, -4 = buffer too small, -3 = internal error.
GC_ENGINE_API int gc_version_copy(char* out, size_t cap) GC_ENGINE_NOEXCEPT;

// Scalar addition probe (a + b). Exceptions never cross the C ABI boundary.
GC_ENGINE_API double gc_add_scalar(double a, double b) GC_ENGINE_NOEXCEPT;

// Pointer-based scalar addition for callers (e.g., Go syscall.NewLazyDLL on Windows x64)
// that pass arguments via integer registers rather than XMM registers.
// Returns: 0 = OK, -1 = null pointer, -2 = NaN/Inf input or result, -3 = internal error.
GC_ENGINE_API int gc_add_scalar_ptr(const double* a, const double* b, double* out) GC_ENGINE_NOEXCEPT;

#ifdef __cplusplus
}
#endif

#endif // GC_ENGINE_VERSION_H
