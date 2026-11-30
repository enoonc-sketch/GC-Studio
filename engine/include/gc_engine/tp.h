#ifndef GC_ENGINE_TP_H
#define GC_ENGINE_TP_H

#include <stddef.h>
#include <stdint.h>
#include "gc_engine/array.h"
#include "gc_engine/m0.h"
#include "gc_engine/p4.h"
#include "gc_engine/version.h"

#ifdef __cplusplus
extern "C" {
#endif

#define GC_TP_MAX_RAMPS 8
#define GC_TP_MAX_DURATION_S 14400.0

// Single heating ramp segment: temperature increases linearly at `ramp_rate_k_per_min`
// from the current temperature until reaching `target_temp_k` (must be >= current temperature).
typedef struct GcTpRampSegment {
    double ramp_rate_k_per_min; // Heating rate [K/min], must be >= 0
    double target_temp_k;      // Target temperature [K], must be >= previous temperature and > 0
} GcTpRampSegment;

// Piecewise-linear temperature program (no cooling segments; total duration derived automatically).
typedef struct GcTpProgram {
    double initial_temp_k;     // T0 [K], must be > 0
    double initial_hold_s;     // Initial isothermal hold [s], must be >= 0
    size_t num_ramps;          // Number of ramp segments [0 .. GC_TP_MAX_RAMPS]
    GcTpRampSegment ramps[GC_TP_MAX_RAMPS];
    double final_hold_s;       // Final hold at last temperature [s], must be >= 0
} GcTpProgram;

// Van 't Hoff retention parameters per component (SI units):
//   ln k'(T) = ln(k_ref) - (delta_h_j_per_mol / R) * (1/T - 1/ref_temp_k)
// where R = 8.314462618 J/(mol*K).
typedef struct GcTpVanTHoffParams {
    double ref_temp_k;        // Reference temperature T_ref [K], must be > 0
    double ref_k_prime;       // Retention factor k'_ref at T_ref [dimensionless], must be >= 0
    double delta_h_j_per_mol; // Molar enthalpy change delta_H [J/mol], finite
    int32_t has_params;       // Non-zero if parameters are provided; 0 marks missing parameters
    int32_t reserved;         // Alignment padding
} GcTpVanTHoffParams;

// Column, carrier, viscosity, pressure, and Golay (A=0) parameters for programmed temperature.
typedef struct GcTpSimulationInput {
    double column_length_m;         // Column length L [m], must be > 0
    double inner_diameter_m;        // Capillary inner diameter dc [m], must be > 0
    double inlet_pressure_pa;       // Absolute inlet pressure Pi [Pa], must be >= outlet_pressure_pa
    double outlet_pressure_pa;      // Absolute outlet pressure Po [Pa], must be > 0
    double ref_temp_k;              // Reference temperature for viscosity & Golay B,C [K], must be > 0
    double ref_viscosity_pa_s;      // Carrier viscosity eta_ref at ref_temp_k [Pa*s], must be > 0
    double ref_outlet_velocity_m_s; // Reference outlet linear velocity u0_ref at ref_temp_k [m/s], must be > 0
    double ref_golay_b_m2_s;        // Reference longitudinal diffusion B_ref at ref_temp_k [m^2/s], must be > 0
    double ref_golay_c_s;           // Reference mass transfer C_ref at ref_temp_k [s], must be > 0
    double integration_step_s;      // Migration ODE integration step dt_int [s], must be > 0
    GcTpVanTHoffParams vth;         // Component van 't Hoff parameters
    GcTpProgram program;            // Temperature program
} GcTpSimulationInput;

typedef struct GcTpSimulationResult {
    double total_program_duration_s; // Total program duration [s]
    double retention_time_s;         // Elution retention time tR [s]
    double elution_temp_k;           // Column temperature T(tR) at elution [K]
    double k_prime_at_elution;       // Capacity factor k'(T(tR)) at elution
    double avg_velocity_at_elution_m_s; // Average carrier velocity u_bar(T(tR)) [m/s]
    double compressibility_j;        // James-Martin compressibility factor j
    double plate_height_m;           // Golay plate height H(T(tR)) [m] (A = 0)
    double plate_number;             // Theoretical plate number N = L / H
    double sigma_s;                  // Peak standard deviation sigma = tR / sqrt(N) [s]
    double peak_width_base_s;        // Baseline peak width wb = 4 * sigma [s]
    double peak_width_half_s;        // Half-height peak width wh = 2.355 * sigma [s]
} GcTpSimulationResult;

GC_ENGINE_API int gc_tp_total_duration(
    const GcTpProgram* prog,
    double* out_duration_s
) GC_ENGINE_NOEXCEPT;

GC_ENGINE_API int gc_tp_eval_temperature(
    const GcTpProgram* prog,
    double time_s,
    double* out_temp_k
) GC_ENGINE_NOEXCEPT;

GC_ENGINE_API int gc_tp_van_t_hoff(
    const GcTpVanTHoffParams* vth,
    double temp_k,
    double* out_k_prime
) GC_ENGINE_NOEXCEPT;

GC_ENGINE_API int gc_tp_simulate_peak(
    const GcTpSimulationInput* in,
    GcTpSimulationResult* out
) GC_ENGINE_NOEXCEPT;

#ifdef __cplusplus
}
#endif

#endif // GC_ENGINE_TP_H
