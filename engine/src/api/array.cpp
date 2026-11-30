#include "gc_engine/array.h"

#include <cmath>

extern "C" {

GC_ENGINE_API int gc_process_array(const double* in, size_t n, double* out) noexcept {
    try {
        if (in == nullptr || out == nullptr) {
            return GC_ERR_NULL_PTR;
        }
        if (n == 0) {
            return GC_ERR_ZERO_LENGTH;
        }
        for (size_t i = 0; i < n; ++i) {
            const double v = in[i];
            if (!std::isfinite(v)) {
                return GC_ERR_INVALID_NUM;
            }
            const double y = v * 1.5 + 0.25;
            if (!std::isfinite(y)) {
                return GC_ERR_INVALID_NUM;
            }
            out[i] = y;
        }
        return GC_OK;
    } catch (...) {
        return GC_ERR_INTERNAL;
    }
}

}
