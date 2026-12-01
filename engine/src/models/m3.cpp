#include "gc_engine/m3.h"

#include <cmath>

namespace {

int compute_plate_core(const GcM3PlateInput& in, double u, GcM3PlateResult& out) noexcept {
    if (in.has_ds == 0) {
        return GC_ERR_MISSING_DS;
    }
    if (!std::isfinite(in.column_length_m) ||
        !std::isfinite(in.inner_diameter_m) ||
        !std::isfinite(in.film_thickness_m) ||
        !std::isfinite(in.particle_diameter_m) ||
        !std::isfinite(in.packing_lambda) ||
        !std::isfinite(in.tortuosity_gamma_m) ||
        !std::isfinite(in.mobile_diffusivity_m2_s) ||
        !std::isfinite(in.stationary_diffusivity_m2_s) ||
        !std::isfinite(in.capacity_factor) ||
        !std::isfinite(u)) {
        return GC_ERR_INVALID_NUM;
    }

    if (in.column_length_m <= 0.0 ||
        in.film_thickness_m <= 0.0 ||
        in.mobile_diffusivity_m2_s <= 0.0 ||
        in.stationary_diffusivity_m2_s <= 0.0 ||
        in.capacity_factor < 0.0 ||
        u <= 0.0) {
        return GC_ERR_OUT_OF_RANGE;
    }

    const double k = in.capacity_factor;
    const double one_plus_k_sq = (1.0 + k) * (1.0 + k);
    const double Dm = in.mobile_diffusivity_m2_s;
    const double Ds = in.stationary_diffusivity_m2_s;
    const double df = in.film_thickness_m;

    // Stationary-phase mass transfer resistance: Cs = [2k' / (3*(1+k')^2)] * (df^2 / Ds)
    const double Cs = ((2.0 * k) / (3.0 * one_plus_k_sq)) * ((df * df) / Ds);

    double A = 0.0;
    double B = 0.0;
    double Cm = 0.0;

    if (in.column_geometry == GC_M3_COLUMN_CAPILLARY_WCOT) {
        if (in.inner_diameter_m <= 0.0) {
            return GC_ERR_OUT_OF_RANGE;
        }
        const double dc = in.inner_diameter_m;
        // WCOT Golay equation (inner diameter dc form -> denominator 96; radius r form -> denominator 24):
        //   A = 0, gamma_m = 1 => B = 2 * Dm
        //   Cm = [(1 + 6k' + 11k'^2) / (96 * (1 + k')^2)] * (dc^2 / Dm)
        A = 0.0;
        B = 2.0 * Dm;
        Cm = ((1.0 + 6.0 * k + 11.0 * k * k) / (96.0 * one_plus_k_sq)) * ((dc * dc) / Dm);
    } else if (in.column_geometry == GC_M3_COLUMN_PACKED) {
        if (in.particle_diameter_m <= 0.0 ||
            in.packing_lambda < 0.0 ||
            in.tortuosity_gamma_m <= 0.0) {
            return GC_ERR_OUT_OF_RANGE;
        }
        const double dp = in.particle_diameter_m;
        A = 2.0 * in.packing_lambda * dp;
        B = 2.0 * in.tortuosity_gamma_m * Dm;
        // Standard packed-bed interparticle mobile-phase resistance term (omega = 0.01):
        // Cm = [0.01 * k'^2 / (1 + k')^2] * (dp^2 / Dm)
        Cm = ((0.01 * k * k) / one_plus_k_sq) * ((dp * dp) / Dm);
    } else {
        return GC_ERR_OUT_OF_RANGE;
    }

    const double C = Cm + Cs;
    if (!std::isfinite(C) || C <= 0.0 || !std::isfinite(B) || B <= 0.0) {
        return GC_ERR_INVALID_NUM;
    }

    const double H = A + (B / u) + (C * u);
    if (!std::isfinite(H) || H <= 0.0) {
        return GC_ERR_INVALID_NUM;
    }

    const double N = in.column_length_m / H;
    const double u_opt = std::sqrt(B / C);
    const double H_min = A + 2.0 * std::sqrt(B * C);

    if (!std::isfinite(N) || !std::isfinite(u_opt) || !std::isfinite(H_min)) {
        return GC_ERR_INVALID_NUM;
    }

    out.eddy_a_m = A;
    out.longitudinal_b_m2_s = B;
    out.mobile_cm_s = Cm;
    out.stationary_cs_s = Cs;
    out.total_c_s = C;
    out.plate_height_m = H;
    out.plate_number = N;
    out.optimal_velocity_m_s = u_opt;
    out.min_plate_height_m = H_min;
    return GC_OK;
}

} // namespace

extern "C" {

GC_ENGINE_API int gc_m3_estimate_dm_fuller(
    const GcM3FullerInput* in,
    double* out_dm_m2_s
) noexcept {
    try {
        if (in == nullptr || out_dm_m2_s == nullptr) {
            return GC_ERR_NULL_PTR;
        }
        if (!std::isfinite(in->temperature_k) ||
            !std::isfinite(in->pressure_pa) ||
            !std::isfinite(in->carrier_molar_mass_kg_mol) ||
            !std::isfinite(in->solute_molar_mass_kg_mol) ||
            !std::isfinite(in->carrier_diffusion_vol_cm3) ||
            !std::isfinite(in->solute_diffusion_vol_cm3)) {
            return GC_ERR_INVALID_NUM;
        }
        if (in->temperature_k <= 0.0 ||
            in->pressure_pa <= 0.0 ||
            in->carrier_molar_mass_kg_mol <= 0.0 ||
            in->solute_molar_mass_kg_mol <= 0.0 ||
            in->carrier_diffusion_vol_cm3 <= 0.0 ||
            in->solute_diffusion_vol_cm3 <= 0.0) {
            return GC_ERR_OUT_OF_RANGE;
        }

        const double m_a_g_mol = in->carrier_molar_mass_kg_mol * 1000.0;
        const double m_b_g_mol = in->solute_molar_mass_kg_mol * 1000.0;
        const double p_atm = in->pressure_pa / 101325.0;
        const double v_sum = std::cbrt(in->carrier_diffusion_vol_cm3) + std::cbrt(in->solute_diffusion_vol_cm3);

        const double dm = (1.00e-7 * std::pow(in->temperature_k, 1.75) *
                           std::sqrt((1.0 / m_a_g_mol) + (1.0 / m_b_g_mol))) /
                          (p_atm * v_sum * v_sum);
        if (!std::isfinite(dm) || dm <= 0.0) {
            return GC_ERR_INVALID_NUM;
        }

        *out_dm_m2_s = dm;
        return GC_OK;
    } catch (...) {
        return GC_ERR_INTERNAL;
    }
}

GC_ENGINE_API int gc_m3_compute_plate_height(
    const GcM3PlateInput* in,
    GcM3PlateResult* out
) noexcept {
    try {
        if (in == nullptr || out == nullptr) {
            return GC_ERR_NULL_PTR;
        }
        return compute_plate_core(*in, in->linear_velocity_m_s, *out);
    } catch (...) {
        return GC_ERR_INTERNAL;
    }
}

GC_ENGINE_API int gc_m3_compute_curve(
    const GcM3PlateInput* base_in,
    const double* velocities_m_s,
    size_t n,
    double* out_plate_heights_m
) noexcept {
    try {
        if (base_in == nullptr || velocities_m_s == nullptr || out_plate_heights_m == nullptr) {
            return GC_ERR_NULL_PTR;
        }
        if (n == 0) {
            return GC_ERR_ZERO_LENGTH;
        }

        for (size_t i = 0; i < n; ++i) {
            GcM3PlateResult res{};
            const int rc = compute_plate_core(*base_in, velocities_m_s[i], res);
            if (rc != GC_OK) {
                return rc;
            }
            out_plate_heights_m[i] = res.plate_height_m;
        }
        return GC_OK;
    } catch (...) {
        return GC_ERR_INTERNAL;
    }
}

}
