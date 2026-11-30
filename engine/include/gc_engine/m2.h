#ifndef GC_ENGINE_M2_H
#define GC_ENGINE_M2_H

#include <stddef.h>
#include <stdint.h>
#include "gc_engine/array.h"
#include "gc_engine/m0.h"
#include "gc_engine/version.h"

#ifdef __cplusplus
extern "C" {
#endif

// TCD (Thermal Conductivity Detector) — concentration-sensitive model (SI units).
// Effective concentration gain:
//   k_tcd = tcd_sensitivity_per_w_m_k * (carrier_thermal_cond_w_m_k - component_thermal_cond_w_m_k)
// Output response has concentration-equivalent unit [mol/mol].
typedef struct GcM2TcdConfig {
    double carrier_thermal_cond_w_m_k;   // Carrier gas thermal conductivity lambda_carrier [W/(m*K)], must be > 0
    double component_thermal_cond_w_m_k; // Component thermal conductivity lambda_comp [W/(m*K)], must be > 0
    double tcd_sensitivity_per_w_m_k;    // TCD bridge sensitivity factor [(m*K)/W], must be > 0
    double time_constant_tau_s;          // First-order lag time constant tau [s], must be >= 0 (0 = no lag)
    double baseline_offset_mol_mol;      // Constant baseline offset [mol/mol]
    double baseline_drift_mol_mol_per_s; // Linear baseline drift rate [mol/(mol*s)]
    double saturation_limit_mol_mol;     // Symmetric saturation limit [mol/mol], must be > 0
} GcM2TcdConfig;

// FID (Flame Ionization Detector) — mass-flow-sensitive model (SI units).
// Effective mass-flow gain:
//   k_fid = fid_carbon_factor_per_ecn * effective_carbon_number * carrier_mass_flow_kg_s
// Output response has carbon mass-flow unit [kg/s].
typedef struct GcM2FidConfig {
    double carrier_mass_flow_kg_s;       // Carrier gas mass flow rate [kg/s], must be > 0
    double effective_carbon_number;      // Effective carbon number ECN [dimensionless], must be > 0
    double fid_carbon_factor_per_ecn;    // FID response factor per ECN [dimensionless], must be > 0
    double time_constant_tau_s;          // First-order lag time constant tau [s], must be >= 0 (0 = no lag)
    double baseline_offset_kg_s;         // Constant baseline offset [kg/s]
    double baseline_drift_kg_s_per_s;    // Linear baseline drift rate [kg/s^2]
    double saturation_limit_kg_s;        // Symmetric saturation limit [kg/s], must be > 0
} GcM2FidConfig;

// Detector run diagnostics (saturation flag, clamp count, and effective gain).
typedef struct GcM2DetectorStats {
    uint64_t saturated_count; // Number of samples clamped to +/- saturation limit
    int32_t saturated;        // 1 if any sample hit saturation limit, 0 otherwise
    int32_t reserved;         // Alignment padding
    double peak_output_max;   // Maximum absolute output magnitude after clamping
    double effective_gain;    // k_tcd [dimensionless] for TCD or k_fid [kg/s] for FID
} GcM2DetectorStats;

// Applies simplified TCD concentration-sensitive response to `in_mole_fraction_mol_mol[0..num_points)`.
// Memory contract (D3): caller allocates all arrays; engine only reads inputs and writes outputs.
GC_ENGINE_API int gc_m2_apply_tcd(
    const GcM2TcdConfig* cfg,
    const double* time_s,
    const double* in_mole_fraction_mol_mol,
    size_t num_points,
    double* out_response_mol_mol,
    GcM2DetectorStats* out_stats
) GC_ENGINE_NOEXCEPT;

// Applies simplified FID mass-flow-sensitive response to `in_mass_fraction_kg_kg[0..num_points)`.
// Memory contract (D3): caller allocates all arrays; engine only reads inputs and writes outputs.
GC_ENGINE_API int gc_m2_apply_fid(
    const GcM2FidConfig* cfg,
    const double* time_s,
    const double* in_mass_fraction_kg_kg,
    size_t num_points,
    double* out_response_kg_s,
    GcM2DetectorStats* out_stats
) GC_ENGINE_NOEXCEPT;

#ifdef __cplusplus
}
#endif

#endif // GC_ENGINE_M2_H
