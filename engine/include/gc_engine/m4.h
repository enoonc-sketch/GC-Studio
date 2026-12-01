#ifndef GC_ENGINE_M4_H
#define GC_ENGINE_M4_H

#include <stddef.h>
#include <stdint.h>
#include "gc_engine/array.h"
#include "gc_engine/m1.h"
#include "gc_engine/version.h"

#ifdef __cplusplus
extern "C" {
#endif

// Single Exponentially Modified Gaussian (EMG) peak input (SI units).
// Models tailing peaks from slow desorption / extra-column / injection volume time constant tau_s >= 0.
// When tau_s == 0, degenerates identically to M1 Gaussian peak.
// Note: Fronting peaks from nonlinear (Langmuir) isotherms / column overload are excluded in P4.4.
typedef struct GcM4EmgPeakInput {
    double retention_time_s;   // Underlying Gaussian retention time tR_G [s], must be >= 0
    double sigma_s;            // Underlying Gaussian standard deviation sigma [s], must be > 0
    double tau_s;              // Exponential tailing time constant tau [s], must be >= 0
    double peak_area_signal_s; // Conserved peak area A_i [signal*s], must be >= 0
} GcM4EmgPeakInput;

// Analytical & 10%-height shape descriptors for a single EMG peak (SI units).
typedef struct GcM4PeakAnalysis {
    double area_m0_signal_s;     // Zeroth moment m0 = A_i [signal*s]
    double mean_time_m1_s;       // First moment m1 = tR_G + tau [s]
    double variance_mu2_s2;      // Second central moment mu2 = sigma^2 + tau^2 [s^2]
    double effective_sigma_s;    // sigma_eff = sqrt(sigma^2 + tau^2) [s]
    double skewness;             // Third standardized moment gamma1 = 2 * (tau / sigma_eff)^3
    double apex_time_s;          // Peak maximum time t_apex [s]
    double apex_height_signal;   // Peak maximum signal h_apex [signal]
    double asymmetry_factor_as;  // Asymmetry factor As = b10 / a10 at 10% peak height
    double tailing_factor_tf;    // USP tailing factor Tf = (a10 + b10) / (2 * a10) at 10% peak height
} GcM4PeakAnalysis;

// Analyzes moments, apex, As, and Tf for a single EMG peak.
GC_ENGINE_API int gc_m4_analyze_peak(
    const GcM4EmgPeakInput* peak,
    GcM4PeakAnalysis* out_analysis
) GC_ENGINE_NOEXCEPT;

// Generates a multi-component EMG chromatogram into caller-allocated buffers (D3 contract).
// Enforces sampling rule sample_interval_s <= min(sigma_eff) / 5.0.
GC_ENGINE_API int gc_m4_generate_chromatogram(
    const GcM1Config* cfg,
    const GcM4EmgPeakInput* peaks,
    size_t num_peaks,
    double* out_time_s,
    double* out_signal,
    size_t num_points,
    GcM4PeakAnalysis* out_analyses
) GC_ENGINE_NOEXCEPT;

#ifdef __cplusplus
}
#endif

#endif // GC_ENGINE_M4_H
