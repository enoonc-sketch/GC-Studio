#ifndef GC_ENGINE_M3_H
#define GC_ENGINE_M3_H

#include <stddef.h>
#include <stdint.h>
#include "gc_engine/array.h"
#include "gc_engine/m0.h"
#include "gc_engine/version.h"

#ifdef __cplusplus
extern "C" {
#endif

// Returned when stationary-phase diffusion coefficient Ds is missing (has_ds == 0).
#define GC_ERR_MISSING_DS -7

// Column packing geometry mode for M3 mass-transfer model.
// Note: PLOT adsorption-layer mass transfer is excluded from P4.4.
#define GC_M3_COLUMN_CAPILLARY_WCOT 1
#define GC_M3_COLUMN_PACKED         2

// Fuller-Schettler-Giddings binary gas diffusion estimation input (SI units).
// Formula:
//   Dm = 1.00e-7 * T^1.75 * sqrt(1/M_a + 1/M_b) / (P_atm * (V_a^(1/3) + V_b^(1/3))^2) [m^2/s]
// where P_atm = pressure_pa / 101325.0, M in g/mol (converted from molar_mass_*_kg_mol * 1000),
// and V_a, V_b are Fuller atomic diffusion volumes [cm^3/mol].
typedef struct GcM3FullerInput {
    double temperature_k;             // Absolute column temperature T [K], must be > 0
    double pressure_pa;               // Absolute column average pressure P [Pa], must be > 0
    double carrier_molar_mass_kg_mol; // Carrier gas molar mass M_a [kg/mol], must be > 0
    double solute_molar_mass_kg_mol;  // Analyte molar mass M_b [kg/mol], must be > 0
    double carrier_diffusion_vol_cm3; // Fuller diffusion volume V_a [cm^3/mol], must be > 0
    double solute_diffusion_vol_cm3;  // Fuller diffusion volume V_b [cm^3/mol], must be > 0
} GcM3FullerInput;

// Input parameters for M3 physical plate height H(u) calculation (SI units).
typedef struct GcM3PlateInput {
    int32_t column_geometry;          // GC_M3_COLUMN_CAPILLARY_WCOT (1) or GC_M3_COLUMN_PACKED (2)
    int32_t has_ds;                   // 1 if stationary-phase diffusion Ds is supplied; 0 -> GC_ERR_MISSING_DS
    double column_length_m;           // Column length L [m], must be > 0
    double inner_diameter_m;          // Capillary inner diameter dc [m] (required > 0 for WCOT)
    double film_thickness_m;          // Stationary film thickness df [m], must be > 0
    double particle_diameter_m;       // Packing particle diameter dp [m] (required > 0 for packed column)
    double packing_lambda;            // Eddy diffusion packing factor lambda [dimensionless] (default 1.0, packed)
    double tortuosity_gamma_m;        // Obstruction/tortuosity factor gamma_m [dimensionless] (1.0 WCOT; default 0.6 packed)
    double mobile_diffusivity_m2_s;   // Gas-phase diffusion coefficient Dm [m^2/s], must be > 0
    double stationary_diffusivity_m2_s; // Stationary-phase diffusion coefficient Ds [m^2/s], must be > 0
    double capacity_factor;           // Retention factor k' [dimensionless], must be >= 0
    double linear_velocity_m_s;       // Average carrier linear velocity u [m/s], must be > 0
} GcM3PlateInput;

// Output physical Van Deemter / Golay coefficients and plate metrics (SI units).
typedef struct GcM3PlateResult {
    double eddy_a_m;                  // A [m] (0 for WCOT; 2 * lambda * dp for packed)
    double longitudinal_b_m2_s;       // B = 2 * gamma_m * Dm [m^2/s]
    double mobile_cm_s;               // Cm [s]
    double stationary_cs_s;           // Cs [s]
    double total_c_s;                 // C = Cm + Cs [s]
    double plate_height_m;            // H(u) = A + B/u + (Cm + Cs)*u [m]
    double plate_number;              // N = L / H(u) [dimensionless]
    double optimal_velocity_m_s;      // u_opt = sqrt(B / C) [m/s]
    double min_plate_height_m;        // H_min = A + 2 * sqrt(B * C) [m]
} GcM3PlateResult;

GC_ENGINE_API int gc_m3_estimate_dm_fuller(
    const GcM3FullerInput* in,
    double* out_dm_m2_s
) GC_ENGINE_NOEXCEPT;

GC_ENGINE_API int gc_m3_compute_plate_height(
    const GcM3PlateInput* in,
    GcM3PlateResult* out
) GC_ENGINE_NOEXCEPT;

// Evaluates H(u_i) curve for caller-allocated velocity array `velocities_m_s[0..n)`.
GC_ENGINE_API int gc_m3_compute_curve(
    const GcM3PlateInput* base_in,
    const double* velocities_m_s,
    size_t n,
    double* out_plate_heights_m
) GC_ENGINE_NOEXCEPT;

#ifdef __cplusplus
}
#endif

#endif // GC_ENGINE_M3_H
