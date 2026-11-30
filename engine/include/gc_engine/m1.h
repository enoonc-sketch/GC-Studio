#ifndef GC_ENGINE_M1_H
#define GC_ENGINE_M1_H

#include <stddef.h>
#include <stdint.h>
#include "gc_engine/array.h"
#include "gc_engine/m0.h"
#include "gc_engine/version.h"

#ifdef __cplusplus
extern "C" {
#endif

// Returned when sample_interval_s > sigma_s / 5.0 (fewer than 20 points across wb = 4*sigma).
#define GC_ERR_SAMPLE_INTERVAL_TOO_COARSE -6

// Peak specification mode: caller provides either peak area A_i or peak height h_i.
#define GC_PEAK_SPEC_AREA   1
#define GC_PEAK_SPEC_HEIGHT 2

// Single Gaussian peak input (SI units).
// Relation: A_i = h_i * sigma_s * sqrt(2*pi), wb = 4*sigma_s, wh = 2.355*sigma_s.
typedef struct GcM1PeakInput {
    double retention_time_s;   // Peak retention time tR [s], must be >= 0
    double sigma_s;            // Peak standard deviation sigma [s], must be > 0
    double peak_area_signal_s; // Peak area A_i [signal*s] (used when spec_mode == GC_PEAK_SPEC_AREA), must be >= 0
    double peak_height_signal; // Peak height h_i [signal] (used when spec_mode == GC_PEAK_SPEC_HEIGHT), must be >= 0
    int32_t spec_mode;         // GC_PEAK_SPEC_AREA or GC_PEAK_SPEC_HEIGHT
    int32_t reserved;          // Padding for 8-byte alignment; set to 0
} GcM1PeakInput;

// Resolved analytical metrics for a single Gaussian peak (SI units).
typedef struct GcM1PeakMetrics {
    double retention_time_s;   // tR [s]
    double sigma_s;            // sigma [s]
    double peak_width_base_s;  // wb = 4 * sigma [s]
    double peak_width_half_s;  // wh = 2.355 * sigma [s]
    double peak_area_signal_s; // A_i = h_i * sigma * sqrt(2*pi) [signal*s]
    double peak_height_signal; // h_i = A_i / (sigma * sqrt(2*pi)) [signal]
} GcM1PeakMetrics;

// Sampling grid, baseline, and deterministic white noise configuration (SI units).
typedef struct GcM1Config {
    double start_time_s;        // Start time t0 [s]
    double end_time_s;          // End time t1 [s], must be > start_time_s
    double sample_interval_s;   // Sampling interval dt [s], must be > 0 and <= min(sigma_s) / 5.0
    double baseline_signal;     // Constant baseline offset [signal]
    double noise_stddev_signal; // Gaussian white noise standard deviation [signal], must be >= 0
    uint64_t random_seed;       // Deterministic PRNG seed for reproducible white noise
} GcM1Config;

// Computes the exact number of sampling points for `cfg`.
// Returns GC_OK (0) on success, or negative GC_ERR_* code on error.
GC_ENGINE_API int gc_m1_required_points(
    const GcM1Config* cfg,
    size_t* out_num_points
) GC_ENGINE_NOEXCEPT;

// Generates a multi-component Gaussian chromatogram into caller-allocated buffers (D3 contract).
//   - Caller allocates `out_time_s` and `out_signal` with length `num_points` (matching gc_m1_required_points).
//   - `out_metrics` may be NULL or caller-allocated with length `num_peaks`.
//   - Overlapping peaks are summed linearly, plus baseline and seeded white noise.
//   - Rejects coarse sampling intervals (sample_interval_s > sigma_s / 5.0) with GC_ERR_SAMPLE_INTERVAL_TOO_COARSE.
GC_ENGINE_API int gc_m1_generate_chromatogram(
    const GcM1Config* cfg,
    const GcM1PeakInput* peaks,
    size_t num_peaks,
    double* out_time_s,
    double* out_signal,
    size_t num_points,
    GcM1PeakMetrics* out_metrics
) GC_ENGINE_NOEXCEPT;

// Integrates signal(t) over time_s[0..num_points) using the trapezoidal rule.
// Returns GC_OK (0) on success, or negative GC_ERR_* code on error.
GC_ENGINE_API int gc_m1_integrate_trapezoid(
    const double* time_s,
    const double* signal,
    size_t num_points,
    double* out_area_signal_s
) GC_ENGINE_NOEXCEPT;

#ifdef __cplusplus
}
#endif

#endif // GC_ENGINE_M1_H
