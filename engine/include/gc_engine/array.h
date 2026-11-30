#ifndef GC_ENGINE_ARRAY_H
#define GC_ENGINE_ARRAY_H

#include <stddef.h>
#include "gc_engine/version.h"

#ifdef __cplusplus
extern "C" {
#endif

#define GC_OK                0
#define GC_ERR_NULL_PTR     -1
#define GC_ERR_INVALID_NUM  -2
#define GC_ERR_INTERNAL     -3
#define GC_ERR_ZERO_LENGTH  -4

// Deterministic array transform for B0.4 large-array C ABI spike verification:
//   out[i] = in[i] * 1.5 + 0.25   for i in [0, n)
// Memory ownership contract (D3):
//   - Caller allocates `in` and `out` with at least `n` elements.
//   - Engine only reads `in` and writes `out`.
//   - Engine never allocates, frees, or retains caller pointers.
// Returns:
//    0 (GC_OK)              on success
//   -1 (GC_ERR_NULL_PTR)    if `in` or `out` is null
//   -4 (GC_ERR_ZERO_LENGTH) if `n == 0`
//   -2 (GC_ERR_INVALID_NUM) if any input or output element is NaN or Inf
//   -3 (GC_ERR_INTERNAL)    on unexpected internal error
GC_ENGINE_API int gc_process_array(const double* in, size_t n, double* out) GC_ENGINE_NOEXCEPT;

#ifdef __cplusplus
}
#endif

#endif // GC_ENGINE_ARRAY_H
