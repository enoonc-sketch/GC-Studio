#include "gc_engine/p4.h"

#include <cmath>

namespace {

// Computes James-Martin compressibility factor j = 3*(P^2 - 1) / (2*(P^3 - 1)).
// At P == 1 (or within 1e-12 of 1), uses the analytical limit j = 1 - 0.5*(P - 1)
// to prevent 0/0 cancellation.
double compute_james_martin_j(double P) noexcept {
    const double dp = P - 1.0;
    if (std::fabs(dp) < 1e-12) {
        return 1.0 - 0.5 * dp;
    }
    const double num = 3.0 * (P * P - 1.0);
    const double den = 2.0 * (P * P * P - 1.0);
    return num / den;
}

} // namespace

extern "C" {

GC_ENGINE_API int gc_p4_james_martin(
    const GcP4JamesMartinInput* in,
    GcP4JamesMartinResult* out
) noexcept {
    try {
        if (in == nullptr || out == nullptr) {
            return GC_ERR_NULL_PTR;
        }
        if (!std::isfinite(in->column_length_m) ||
            !std::isfinite(in->inlet_pressure_pa) ||
            !std::isfinite(in->outlet_pressure_pa) ||
            !std::isfinite(in->outlet_velocity_m_s)) {
            return GC_ERR_INVALID_NUM;
        }
        if (in->column_length_m <= 0.0 ||
            in->outlet_pressure_pa <= 0.0 ||
            in->inlet_pressure_pa < in->outlet_pressure_pa ||
            in->outlet_velocity_m_s <= 0.0) {
            return GC_ERR_OUT_OF_RANGE;
        }

        const double P = in->inlet_pressure_pa / in->outlet_pressure_pa;
        if (!std::isfinite(P) || P <= 0.0) {
            return GC_ERR_INVALID_NUM;
        }

        const double j = compute_james_martin_j(P);
        const double u_bar = in->outlet_velocity_m_s * j;
        if (!std::isfinite(j) || !std::isfinite(u_bar) || u_bar <= 0.0) {
            return GC_ERR_INVALID_NUM;
        }

        const double tM = in->column_length_m / u_bar;
        if (!std::isfinite(tM) || tM <= 0.0) {
            return GC_ERR_INVALID_NUM;
        }

        GcP4JamesMartinResult res{};
        res.pressure_ratio = P;
        res.compressibility_j = j;
        res.avg_velocity_m_s = u_bar;
        res.corrected_dead_time_s = tM;
        *out = res;
        return GC_OK;
    } catch (...) {
        return GC_ERR_INTERNAL;
    }
}

GC_ENGINE_API int gc_p4_pressure_drop(
    const GcP4PressureDropInput* in,
    GcP4PressureDropResult* out
) noexcept {
    try {
        if (in == nullptr || out == nullptr) {
            return GC_ERR_NULL_PTR;
        }
        if (!std::isfinite(in->column_length_m) ||
            !std::isfinite(in->inner_diameter_m) ||
            !std::isfinite(in->viscosity_pa_s) ||
            !std::isfinite(in->avg_velocity_m_s) ||
            !std::isfinite(in->inlet_pressure_pa) ||
            !std::isfinite(in->outlet_pressure_pa)) {
            return GC_ERR_INVALID_NUM;
        }
        if (in->column_length_m <= 0.0 ||
            in->inner_diameter_m <= 0.0 ||
            in->viscosity_pa_s <= 0.0) {
            return GC_ERR_OUT_OF_RANGE;
        }

        const double L = in->column_length_m;
        const double dc = in->inner_diameter_m;
        const double dc2 = dc * dc;
        const double eta = in->viscosity_pa_s;

        GcP4PressureDropResult res{};

        if (in->mode == GC_P4_PRESSURE_FORWARD) {
            if (in->avg_velocity_m_s <= 0.0 || in->outlet_pressure_pa < 0.0) {
                return GC_ERR_OUT_OF_RANGE;
            }
            // Incompressible Hagen-Poiseuille approximation: Delta_p = 32 * eta * L * u_bar / dc^2
            const double dp = (32.0 * eta * L * in->avg_velocity_m_s) / dc2;
            if (!std::isfinite(dp) || dp <= 0.0) {
                return GC_ERR_INVALID_NUM;
            }
            res.pressure_drop_pa = dp;
            res.inlet_pressure_pa = in->outlet_pressure_pa > 0.0 ? (in->outlet_pressure_pa + dp) : dp;
            res.outlet_velocity_m_s = 0.0;
            res.compressibility_j = 1.0;
            res.avg_velocity_m_s = in->avg_velocity_m_s;
            res.incompressible_velocity_m_s = in->avg_velocity_m_s;
            *out = res;
            return GC_OK;
        }

        if (in->mode == GC_P4_PRESSURE_INVERSE) {
            if (in->outlet_pressure_pa <= 0.0 ||
                in->inlet_pressure_pa < in->outlet_pressure_pa) {
                return GC_ERR_OUT_OF_RANGE;
            }
            const double Pi = in->inlet_pressure_pa;
            const double Po = in->outlet_pressure_pa;
            const double P = Pi / Po;
            const double dp = Pi - Po;

            // Compressible isothermal ideal-gas laminar flow (Golay / Hagen-Poiseuille):
            //   u0    = dc^2 * (Pi^2 - Po^2) / (64 * eta * L * Po)
            //   u_bar = j * u0
            // At Pi == Po (Delta_p == 0), u0 = 0, j = 1, u_bar = 0, u_incomp = 0.
            const double u0 = (dc2 * (Pi * Pi - Po * Po)) / (64.0 * eta * L * Po);
            const double j = compute_james_martin_j(P);
            const double u_bar = j * u0;
            const double u_incomp = (dc2 * dp) / (32.0 * eta * L);

            if (!std::isfinite(u0) || !std::isfinite(j) ||
                !std::isfinite(u_bar) || !std::isfinite(u_incomp) || u_bar < 0.0) {
                return GC_ERR_INVALID_NUM;
            }

            res.pressure_drop_pa = dp;
            res.inlet_pressure_pa = Pi;
            res.outlet_velocity_m_s = u0;
            res.compressibility_j = j;
            res.avg_velocity_m_s = u_bar;
            res.incompressible_velocity_m_s = u_incomp;
            *out = res;
            return GC_OK;
        }

        return GC_ERR_OUT_OF_RANGE;
    } catch (...) {
        return GC_ERR_INTERNAL;
    }
}

GC_ENGINE_API int gc_p4_kovats_index(
    const GcP4KovatsInput* in,
    double* out_kovats_index
) noexcept {
    try {
        if (in == nullptr || out_kovats_index == nullptr) {
            return GC_ERR_NULL_PTR;
        }
        if (!std::isfinite(in->adjusted_tr_n_s) ||
            !std::isfinite(in->adjusted_tr_n1_s) ||
            !std::isfinite(in->adjusted_tr_target_s)) {
            return GC_ERR_INVALID_NUM;
        }
        if (in->alkane_carbon_n < 1 ||
            in->adjusted_tr_n_s <= 0.0 ||
            in->adjusted_tr_n1_s <= in->adjusted_tr_n_s ||
            in->adjusted_tr_target_s <= 0.0) {
            return GC_ERR_OUT_OF_RANGE;
        }
        // Reject target outside [tR'(n), tR'(n+1)]
        if (in->adjusted_tr_target_s < in->adjusted_tr_n_s ||
            in->adjusted_tr_target_s > in->adjusted_tr_n1_s) {
            return GC_ERR_OUT_OF_RANGE;
        }

        const double ln_n = std::log(in->adjusted_tr_n_s);
        const double ln_n1 = std::log(in->adjusted_tr_n1_s);
        const double ln_x = std::log(in->adjusted_tr_target_s);
        const double denom = ln_n1 - ln_n;
        if (!std::isfinite(denom) || denom <= 0.0) {
            return GC_ERR_INVALID_NUM;
        }

        const double I = 100.0 * (static_cast<double>(in->alkane_carbon_n) + (ln_x - ln_n) / denom);
        if (!std::isfinite(I)) {
            return GC_ERR_INVALID_NUM;
        }

        *out_kovats_index = I;
        return GC_OK;
    } catch (...) {
        return GC_ERR_INTERNAL;
    }
}

GC_ENGINE_API int gc_p4_retention_corrected(
    const GcP4RetentionInput* in,
    GcP4RetentionResult* out
) noexcept {
    try {
        if (in == nullptr || out == nullptr) {
            return GC_ERR_NULL_PTR;
        }
        if (!std::isfinite(in->capacity_factor)) {
            return GC_ERR_INVALID_NUM;
        }
        if (in->capacity_factor < 0.0) {
            return GC_ERR_OUT_OF_RANGE;
        }

        GcP4JamesMartinInput jm_in{};
        jm_in.column_length_m = in->column_length_m;
        jm_in.inlet_pressure_pa = in->inlet_pressure_pa;
        jm_in.outlet_pressure_pa = in->outlet_pressure_pa;
        jm_in.outlet_velocity_m_s = in->outlet_velocity_m_s;

        GcP4JamesMartinResult jm_res{};
        const int rc = gc_p4_james_martin(&jm_in, &jm_res);
        if (rc != GC_OK) {
            return rc;
        }

        const double tM = jm_res.corrected_dead_time_s;
        const double tR_prime = tM * in->capacity_factor;
        const double tR = tM * (1.0 + in->capacity_factor);
        if (!std::isfinite(tR_prime) || !std::isfinite(tR)) {
            return GC_ERR_INVALID_NUM;
        }

        GcP4RetentionResult res{};
        res.pressure_ratio = jm_res.pressure_ratio;
        res.compressibility_j = jm_res.compressibility_j;
        res.avg_velocity_m_s = jm_res.avg_velocity_m_s;
        res.corrected_dead_time_s = tM;
        res.adjusted_retention_s = tR_prime;
        res.retention_time_s = tR;
        *out = res;
        return GC_OK;
    } catch (...) {
        return GC_ERR_INTERNAL;
    }
}

GC_ENGINE_API int gc_p4_kovats_invert(
    const GcP4KovatsInvertInput* in,
    GcP4KovatsInvertResult* out
) noexcept {
    try {
        if (in == nullptr || out == nullptr) {
            return GC_ERR_NULL_PTR;
        }
        if (!std::isfinite(in->kovats_index) ||
            !std::isfinite(in->adjusted_tr_n_s) ||
            !std::isfinite(in->adjusted_tr_n1_s) ||
            !std::isfinite(in->dead_time_s)) {
            return GC_ERR_INVALID_NUM;
        }
        if (in->alkane_carbon_n < 1 ||
            in->kovats_index < 100.0 ||
            in->adjusted_tr_n_s <= 0.0 ||
            in->adjusted_tr_n1_s <= in->adjusted_tr_n_s ||
            in->dead_time_s < 0.0) {
            return GC_ERR_OUT_OF_RANGE;
        }

        const double lower_i = 100.0 * static_cast<double>(in->alkane_carbon_n);
        const double upper_i = 100.0 * static_cast<double>(in->alkane_carbon_n + 1);
        if (in->kovats_index < lower_i - 1e-12 || in->kovats_index > upper_i + 1e-12) {
            return GC_ERR_OUT_OF_RANGE;
        }

        double f = (in->kovats_index - lower_i) / 100.0;
        if (f <= 0.0) {
            f = 0.0;
        } else if (f >= 1.0) {
            f = 1.0;
        }

        double tr_prime_x = in->adjusted_tr_n_s;
        if (f == 0.0) {
            tr_prime_x = in->adjusted_tr_n_s;
        } else if (f == 1.0) {
            tr_prime_x = in->adjusted_tr_n1_s;
        } else {
            const double ln_n = std::log(in->adjusted_tr_n_s);
            const double ln_n1 = std::log(in->adjusted_tr_n1_s);
            const double ln_x = ln_n + f * (ln_n1 - ln_n);
            tr_prime_x = std::exp(ln_x);
        }

        const double tr_total_x = in->dead_time_s + tr_prime_x;
        if (!std::isfinite(tr_prime_x) || !std::isfinite(tr_total_x) || tr_prime_x <= 0.0) {
            return GC_ERR_INVALID_NUM;
        }

        GcP4KovatsInvertResult res{};
        res.interpolation_fraction = f;
        res.adjusted_tr_target_s = tr_prime_x;
        res.retention_time_s = tr_total_x;
        *out = res;
        return GC_OK;
    } catch (...) {
        return GC_ERR_INTERNAL;
    }
}

GC_ENGINE_API int gc_p4_lri_invert(
    const GcP4LriInvertInput* in,
    double* out_retention_time_s
) noexcept {
    try {
        if (in == nullptr || out_retention_time_s == nullptr) {
            return GC_ERR_NULL_PTR;
        }
        if (!std::isfinite(in->lri_index) ||
            !std::isfinite(in->tr_n_s) ||
            !std::isfinite(in->tr_n1_s)) {
            return GC_ERR_INVALID_NUM;
        }
        if (in->alkane_carbon_n < 1 ||
            in->lri_index < 100.0 ||
            in->tr_n_s <= 0.0 ||
            in->tr_n1_s <= in->tr_n_s) {
            return GC_ERR_OUT_OF_RANGE;
        }

        const double lower_i = 100.0 * static_cast<double>(in->alkane_carbon_n);
        const double upper_i = 100.0 * static_cast<double>(in->alkane_carbon_n + 1);
        if (in->lri_index < lower_i - 1e-12 || in->lri_index > upper_i + 1e-12) {
            return GC_ERR_OUT_OF_RANGE;
        }

        double f = (in->lri_index - lower_i) / 100.0;
        if (f <= 0.0) {
            f = 0.0;
        } else if (f >= 1.0) {
            f = 1.0;
        }

        const double tr_x = in->tr_n_s + f * (in->tr_n1_s - in->tr_n_s);
        if (!std::isfinite(tr_x) || tr_x <= 0.0) {
            return GC_ERR_INVALID_NUM;
        }

        *out_retention_time_s = tr_x;
        return GC_OK;
    } catch (...) {
        return GC_ERR_INTERNAL;
    }
}

}
