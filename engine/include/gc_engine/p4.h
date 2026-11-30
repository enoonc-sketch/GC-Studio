#ifndef GC_ENGINE_P4_H
#define GC_ENGINE_P4_H

#include <stdint.h>
#include "gc_engine/array.h"
#include "gc_engine/m0.h"
#include "gc_engine/version.h"

#ifdef __cplusplus
extern "C" {
#endif

// Pressure drop calculation modes for gc_p4_pressure_drop.
//   GC_P4_PRESSURE_FORWARD (1): given (L, dc, eta, u_bar) -> incompressible Delta_p
//   GC_P4_PRESSURE_INVERSE (2): given (L, dc, eta, Pi, Po) -> compressible u0, j, u_bar
#define GC_P4_PRESSURE_FORWARD 1
#define GC_P4_PRESSURE_INVERSE 2

// 1. James-Martin compressibility correction (isothermal capillary column, SI units).
// When Pi == Po (P == 1), j = 1.0, avg_velocity_m_s = u0, corrected_dead_time_s = L / u0.
typedef struct GcP4JamesMartinInput {
    double column_length_m;     // Column length L [m], must be > 0
    double inlet_pressure_pa;   // Absolute inlet pressure Pi [Pa], must be >= outlet_pressure_pa
    double outlet_pressure_pa;  // Absolute outlet pressure Po [Pa], must be > 0
    double outlet_velocity_m_s; // Carrier outlet linear velocity u0 [m/s], must be > 0
} GcP4JamesMartinInput;

typedef struct GcP4JamesMartinResult {
    double pressure_ratio;        // P = Pi / Po [dimensionless]
    double compressibility_j;     // j = 3*(P^2 - 1) / (2*(P^3 - 1)) [dimensionless], j = 1 at P = 1
    double avg_velocity_m_s;      // u_bar = u0 * j [m/s]
    double corrected_dead_time_s; // tM = L / u_bar [s]
} GcP4JamesMartinResult;

// 2. Capillary column pressure drop / velocity model (Hagen-Poiseuille / Golay, SI units).
// Forward mode (mode == 1):
//   Incompressible laminar approximation: Delta_p = 32 * eta * L * u_bar / dc^2
//   (Note: valid when P = Pi/Po ~ 1; for large pressure ratios use inverse compressible mode.)
// Inverse mode (mode == 2):
//   Isothermal ideal-gas compressible laminar flow:
//     u0    = dc^2 * (Pi^2 - Po^2) / (64 * eta * L * Po)
//     u_bar = j * u0
//   When Pi == Po (Delta_p == 0): returns Delta_p = 0, j = 1, u0 = 0, u_bar = 0, u_incomp = 0.
typedef struct GcP4PressureDropInput {
    double column_length_m;     // Column length L [m], must be > 0
    double inner_diameter_m;    // Capillary inner diameter dc [m], must be > 0
    double viscosity_pa_s;      // Carrier gas dynamic viscosity eta(T) [Pa*s], must be > 0
    double avg_velocity_m_s;    // Average linear velocity u_bar [m/s] (required > 0 in forward mode)
    double inlet_pressure_pa;   // Absolute inlet pressure Pi [Pa] (required >= Po in inverse mode)
    double outlet_pressure_pa;  // Absolute outlet pressure Po [Pa] (required > 0 in inverse mode; optional >= 0 in forward mode)
    int32_t mode;               // GC_P4_PRESSURE_FORWARD (1) or GC_P4_PRESSURE_INVERSE (2)
    int32_t reserved;           // Padding for 8-byte alignment; set to 0
} GcP4PressureDropInput;

typedef struct GcP4PressureDropResult {
    double pressure_drop_pa;            // Delta_p [Pa] (incompressible in forward mode; Pi - Po in inverse mode)
    double inlet_pressure_pa;           // Pi [Pa] (Po + Delta_p in forward mode if Po > 0; input Pi in inverse mode)
    double outlet_velocity_m_s;         // Compressible outlet velocity u0 [m/s] (inverse mode; 0 in forward mode)
    double compressibility_j;           // James-Martin j (inverse mode; 1 in forward mode)
    double avg_velocity_m_s;            // Compressible average velocity u_bar = j * u0 [m/s] (inverse mode; input u_bar in forward mode)
    double incompressible_velocity_m_s; // Reference u_incomp = dc^2 * Delta_p / (32 * eta * L) [m/s]
} GcP4PressureDropResult;

// 3. Isothermal Kovats retention index (SI units).
//   I = 100 * [ n + (ln(tR'(x)) - ln(tR'(n))) / (ln(tR'(n+1)) - ln(tR'(n))) ]
typedef struct GcP4KovatsInput {
    int32_t alkane_carbon_n;      // Carbon number n of lower bracketing n-alkane, must be >= 1
    int32_t reserved;             // Padding for 8-byte alignment; set to 0
    double adjusted_tr_n_s;       // Adjusted retention time tR'(n) [s], must be > 0
    double adjusted_tr_n1_s;      // Adjusted retention time tR'(n+1) [s], must be > adjusted_tr_n_s
    double adjusted_tr_target_s;  // Adjusted retention time tR'(x) [s], must satisfy tR'(n) <= tR'(x) <= tR'(n+1)
} GcP4KovatsInput;

// 4. Pressure-corrected retention time (isothermal, consistent with B1.1 M0).
//   tM = L / (u0 * j),  tR = tM * (1 + k'),  tR' = tM * k'
typedef struct GcP4RetentionInput {
    double column_length_m;     // Column length L [m], must be > 0
    double inlet_pressure_pa;   // Absolute inlet pressure Pi [Pa], must be >= outlet_pressure_pa
    double outlet_pressure_pa;  // Absolute outlet pressure Po [Pa], must be > 0
    double outlet_velocity_m_s; // Carrier outlet linear velocity u0 [m/s], must be > 0
    double capacity_factor;     // Retention/capacity factor k' [dimensionless], must be >= 0
} GcP4RetentionInput;

typedef struct GcP4RetentionResult {
    double pressure_ratio;          // P = Pi / Po
    double compressibility_j;       // James-Martin factor j
    double avg_velocity_m_s;        // u_bar = u0 * j [m/s]
    double corrected_dead_time_s;   // tM = L / u_bar [s]
    double adjusted_retention_s;    // tR' = tM * k' [s]
    double retention_time_s;        // tR = tM * (1 + k') [s]
} GcP4RetentionResult;

// 5. Isothermal Kovats index inversion (P4.5, SI units).
//   f = (I - 100*n) / 100
//   ln tR'(x) = ln tR'(n) + f * (ln tR'(n+1) - ln tR'(n))
//   tR(x)     = tM + tR'(x)
typedef struct GcP4KovatsInvertInput {
    int32_t alkane_carbon_n;     // Lower bracketing n-alkane carbon number n >= 1
    int32_t reserved;            // Padding for 8-byte alignment; set to 0
    double kovats_index;         // Target Kovats index I, must satisfy I >= 100 and 100*n <= I <= 100*(n+1)
    double adjusted_tr_n_s;      // Measured tR'(n) [s], must be > 0
    double adjusted_tr_n1_s;     // Measured tR'(n+1) [s], must be > adjusted_tr_n_s
    double dead_time_s;          // Column dead time tM [s], must be >= 0
} GcP4KovatsInvertInput;

typedef struct GcP4KovatsInvertResult {
    double interpolation_fraction; // f = (I - 100*n) / 100 in [0, 1]
    double adjusted_tr_target_s;   // Inverted adjusted retention time tR'(x) [s]
    double retention_time_s;       // Inverted total retention time tR(x) = tM + tR'(x) [s]
} GcP4KovatsInvertResult;

// 6. Temperature-programmed Linear Retention Index (van den Dool - Kratz) inversion (P4.5, SI units).
//   f     = (I^T - 100*n) / 100
//   tR(x) = tR(n) + f * (tR(n+1) - tR(n))
typedef struct GcP4LriInvertInput {
    int32_t alkane_carbon_n;     // Lower bracketing n-alkane carbon number n >= 1
    int32_t reserved;            // Padding for 8-byte alignment; set to 0
    double lri_index;            // Target LRI I^T, must satisfy I^T >= 100 and 100*n <= I^T <= 100*(n+1)
    double tr_n_s;               // Measured unadjusted retention time tR(n) [s], must be > 0
    double tr_n1_s;              // Measured unadjusted retention time tR(n+1) [s], must be > tr_n_s
} GcP4LriInvertInput;

GC_ENGINE_API int gc_p4_james_martin(
    const GcP4JamesMartinInput* in,
    GcP4JamesMartinResult* out
) GC_ENGINE_NOEXCEPT;

GC_ENGINE_API int gc_p4_pressure_drop(
    const GcP4PressureDropInput* in,
    GcP4PressureDropResult* out
) GC_ENGINE_NOEXCEPT;

GC_ENGINE_API int gc_p4_kovats_index(
    const GcP4KovatsInput* in,
    double* out_kovats_index
) GC_ENGINE_NOEXCEPT;

GC_ENGINE_API int gc_p4_retention_corrected(
    const GcP4RetentionInput* in,
    GcP4RetentionResult* out
) GC_ENGINE_NOEXCEPT;

GC_ENGINE_API int gc_p4_kovats_invert(
    const GcP4KovatsInvertInput* in,
    GcP4KovatsInvertResult* out
) GC_ENGINE_NOEXCEPT;

GC_ENGINE_API int gc_p4_lri_invert(
    const GcP4LriInvertInput* in,
    double* out_retention_time_s
) GC_ENGINE_NOEXCEPT;

#ifdef __cplusplus
}
#endif

#endif // GC_ENGINE_P4_H
