#include "gc_engine/version.h"

#include <cmath>
#include <cstring>

#ifndef GC_ENGINE_VERSION_STR
#define GC_ENGINE_VERSION_STR "0.1.0"
#endif

extern "C" {

GC_ENGINE_API const char* gc_version(void) noexcept {
    return GC_ENGINE_VERSION_STR;
}

GC_ENGINE_API const char* gc_engine_version(void) noexcept {
    return gc_version();
}

GC_ENGINE_API int gc_version_copy(char* out, size_t cap) noexcept {
    try {
        if (out == nullptr) {
            return -1;
        }
        const char* ver = gc_version();
        const size_t len = std::strlen(ver);
        if (cap <= len) {
            return -4;
        }
        std::memcpy(out, ver, len + 1);
        return 0;
    } catch (...) {
        return -3;
    }
}

GC_ENGINE_API double gc_add_scalar(double a, double b) noexcept {
    try {
        return a + b;
    } catch (...) {
        return std::nan("");
    }
}

GC_ENGINE_API int gc_add_scalar_ptr(const double* a, const double* b, double* out) noexcept {
    try {
        if (a == nullptr || b == nullptr || out == nullptr) {
            return -1;
        }
        if (!std::isfinite(*a) || !std::isfinite(*b)) {
            return -2;
        }
        const double sum = (*a) + (*b);
        if (!std::isfinite(sum)) {
            return -2;
        }
        *out = sum;
        return 0;
    } catch (...) {
        return -3;
    }
}

}
