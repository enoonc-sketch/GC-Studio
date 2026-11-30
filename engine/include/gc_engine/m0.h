#ifndef GC_ENGINE_M0_H
#define GC_ENGINE_M0_H

#include <stdint.h>
#include "gc_engine/array.h"
#include "gc_engine/version.h"

#ifdef __cplusplus
extern "C" {
#endif

#define GC_ERR_OUT_OF_RANGE -5

// Carrier gas flow control modes.
// Note: P1/M0 uses simplified isothermal average linear velocity dead time tM = L / u.
// Capillary columns have a pressure gradient and gas compressibility; full James-Martin
// compressibility factor (j) correction is deferred to P4, but constant-flow vs
// constant-pressure modes are distinguished explicitly in the interface from day one.
#define GC_FLOW_MODE_CONSTANT_FLOW     1
#define GC_FLOW_MODE_CONSTANT_PRESSURE 2

// Input parameters for M0 classic isothermal chromatography formulas.
// All physical quantities use strict SI units with explicit unit suffixes.
// Audit constraints:
//   - Van Deemter equation H = A + B/u + C*u applies strictly to isothermal operation.
//   - k' (capacity_factor) is a descriptive input (D5), not predicted.
//   - peak_area_signal_s is peak area A_i (NOT peak height).
//   - No shared detector sensitivity S_i is included here; TCD (concentration-sensitive)
//     and FID (mass-flow-sensitive) response models are kept separate in B1.3.
typedef struct GcM0ColumnInput {
    double column_length_m;      // Column length L [m], must be > 0
    double linear_velocity_m_s;  // Average carrier linear velocity u [m/s], must be > 0
    double van_deemter_a_m;      // Eddy diffusion term A [m], must be >= 0
    double van_deemter_b_m2_s;   // Longitudinal diffusion term B [m^2/s], must be > 0
    double van_deemter_c_s;      // Mass transfer resistance term C [s], must be > 0
    double capacity_factor;      // Retention/capacity factor k' [dimensionless], must be >= 0
    double peak_area_signal_s;   // Peak area A_i [signal*s], must be >= 0
    double sample_interval_s;    // Sampling interval dt [s], must be > 0
    int32_t flow_mode;           // GC_FLOW_MODE_CONSTANT_FLOW or GC_FLOW_MODE_CONSTANT_PRESSURE
    int32_t reserved;            // Reserved padding for 8-byte alignment; set to 0
} GcM0ColumnInput;

// Output metrics computed by M0 classic formulas (SI units).
typedef struct GcM0ColumnResult {
    double plate_height_m;       // H = A + B/u + C*u [m] (isothermal)
    double plate_number;         // N = L / H [dimensionless]
    double optimal_velocity_m_s; // u_opt = sqrt(B / C) [m/s]
    double min_plate_height_m;   // H_min = A + 2 * sqrt(B * C) [m]
    double dead_time_s;          // tM = L / u [s] (simplified isothermal dead time)
    double retention_time_s;     // tR = tM * (1 + k') [s]
    double sigma_s;              // Gaussian peak standard deviation sigma = tR / sqrt(N) [s]
    double peak_width_base_s;    // Baseline peak width wb = 4 * sigma [s]
    double peak_width_half_s;    // Half-height peak width wh = 2.355 * sigma [s]
    double peak_height_signal;   // Gaussian peak apex height h_i = A_i / (sigma * sqrt(2*pi)) [signal]
} GcM0ColumnResult;

// Input parameters for chromatographic resolution Rs between two peaks.
typedef struct GcM0ResolutionInput {
    double retention_time_1_s;   // tR,1 [s], must be > 0
    double peak_width_base_1_s;  // wb,1 [s], must be > 0
    double retention_time_2_s;   // tR,2 [s], must be > 0
    double peak_width_base_2_s;  // wb,2 [s], must be > 0
} GcM0ResolutionInput;

// Computes M0 isothermal column & single-peak classic metrics.
// Returns GC_OK (0) on success, or negative GC_ERR_* code on error.
GC_ENGINE_API int gc_m0_compute_column(
    const GcM0ColumnInput* in,
    GcM0ColumnResult* out
) GC_ENGINE_NOEXCEPT;

// Computes chromatographic resolution Rs = 2 * |tR,2 - tR,1| / (wb,1 + wb,2).
// Returns GC_OK (0) on success, or negative GC_ERR_* code on error.
GC_ENGINE_API int gc_m0_compute_resolution(
    const GcM0ResolutionInput* in,
    double* out_resolution
) GC_ENGINE_NOEXCEPT;

#ifdef __cplusplus
}
#endif

#endif // GC_ENGINE_M0_H
