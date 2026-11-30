#include "gc_engine/m2.h"

#include <cmath>

namespace {

int run_detector_pipeline(
    const double* time_s,
    const double* in_signal,
    size_t num_points,
    double effective_gain,
    double tau_s,
    double baseline_offset,
    double baseline_drift_per_s,
    double saturation_limit,
    double* out_response,
    GcM2DetectorStats* out_stats
) noexcept {
    if (time_s == nullptr || in_signal == nullptr || out_response == nullptr) {
        return GC_ERR_NULL_PTR;
    }
    if (num_points < 2) {
        return GC_ERR_OUT_OF_RANGE;
    }
    if (!std::isfinite(effective_gain) ||
        !std::isfinite(tau_s) ||
        !std::isfinite(baseline_offset) ||
        !std::isfinite(baseline_drift_per_s) ||
        !std::isfinite(saturation_limit)) {
        return GC_ERR_INVALID_NUM;
    }
    if (tau_s < 0.0 || saturation_limit <= 0.0) {
        return GC_ERR_OUT_OF_RANGE;
    }

    // Validate time axis and input signal finiteness before writing outputs.
    for (size_t i = 0; i < num_points; ++i) {
        if (!std::isfinite(time_s[i]) || !std::isfinite(in_signal[i])) {
            return GC_ERR_INVALID_NUM;
        }
        if (i > 0 && time_s[i] <= time_s[i - 1]) {
            return GC_ERR_OUT_OF_RANGE;
        }
    }

    const double t0 = time_s[0];
    double y_lag = effective_gain * in_signal[0];
    if (!std::isfinite(y_lag)) {
        return GC_ERR_INVALID_NUM;
    }

    uint64_t sat_count = 0;
    double max_abs = 0.0;

    for (size_t i = 0; i < num_points; ++i) {
        const double u_i = effective_gain * in_signal[i];
        if (!std::isfinite(u_i)) {
            return GC_ERR_INVALID_NUM;
        }

        if (i == 0 || tau_s == 0.0) {
            y_lag = u_i;
        } else {
            const double dt = time_s[i] - time_s[i - 1];
            const double alpha = 1.0 - std::exp(-dt / tau_s);
            y_lag = y_lag + alpha * (u_i - y_lag);
        }

        const double drifted = y_lag + baseline_offset + baseline_drift_per_s * (time_s[i] - t0);
        if (!std::isfinite(drifted)) {
            return GC_ERR_INVALID_NUM;
        }

        double clamped = drifted;
        if (clamped > saturation_limit) {
            clamped = saturation_limit;
            ++sat_count;
        } else if (clamped < -saturation_limit) {
            clamped = -saturation_limit;
            ++sat_count;
        }

        out_response[i] = clamped;
        const double abs_val = std::fabs(clamped);
        if (abs_val > max_abs) {
            max_abs = abs_val;
        }
    }

    if (out_stats != nullptr) {
        out_stats->saturated_count = sat_count;
        out_stats->saturated = sat_count > 0 ? 1 : 0;
        out_stats->reserved = 0;
        out_stats->peak_output_max = max_abs;
        out_stats->effective_gain = effective_gain;
    }

    return GC_OK;
}

} // namespace

extern "C" {

GC_ENGINE_API int gc_m2_apply_tcd(
    const GcM2TcdConfig* cfg,
    const double* time_s,
    const double* in_mole_fraction_mol_mol,
    size_t num_points,
    double* out_response_mol_mol,
    GcM2DetectorStats* out_stats
) noexcept {
    try {
        if (cfg == nullptr) {
            return GC_ERR_NULL_PTR;
        }
        if (!std::isfinite(cfg->carrier_thermal_cond_w_m_k) ||
            !std::isfinite(cfg->component_thermal_cond_w_m_k) ||
            !std::isfinite(cfg->tcd_sensitivity_per_w_m_k)) {
            return GC_ERR_INVALID_NUM;
        }
        if (cfg->carrier_thermal_cond_w_m_k <= 0.0 ||
            cfg->component_thermal_cond_w_m_k <= 0.0 ||
            cfg->tcd_sensitivity_per_w_m_k <= 0.0) {
            return GC_ERR_OUT_OF_RANGE;
        }

        const double delta_lambda = cfg->carrier_thermal_cond_w_m_k - cfg->component_thermal_cond_w_m_k;
        const double tcd_gain = cfg->tcd_sensitivity_per_w_m_k * delta_lambda;

        return run_detector_pipeline(
            time_s,
            in_mole_fraction_mol_mol,
            num_points,
            tcd_gain,
            cfg->time_constant_tau_s,
            cfg->baseline_offset_mol_mol,
            cfg->baseline_drift_mol_mol_per_s,
            cfg->saturation_limit_mol_mol,
            out_response_mol_mol,
            out_stats
        );
    } catch (...) {
        return GC_ERR_INTERNAL;
    }
}

GC_ENGINE_API int gc_m2_apply_fid(
    const GcM2FidConfig* cfg,
    const double* time_s,
    const double* in_mass_fraction_kg_kg,
    size_t num_points,
    double* out_response_kg_s,
    GcM2DetectorStats* out_stats
) noexcept {
    try {
        if (cfg == nullptr) {
            return GC_ERR_NULL_PTR;
        }
        if (!std::isfinite(cfg->carrier_mass_flow_kg_s) ||
            !std::isfinite(cfg->effective_carbon_number) ||
            !std::isfinite(cfg->fid_carbon_factor_per_ecn)) {
            return GC_ERR_INVALID_NUM;
        }
        if (cfg->carrier_mass_flow_kg_s <= 0.0 ||
            cfg->effective_carbon_number <= 0.0 ||
            cfg->fid_carbon_factor_per_ecn <= 0.0) {
            return GC_ERR_OUT_OF_RANGE;
        }

        const double fid_gain = cfg->fid_carbon_factor_per_ecn *
                                cfg->effective_carbon_number *
                                cfg->carrier_mass_flow_kg_s;

        return run_detector_pipeline(
            time_s,
            in_mass_fraction_kg_kg,
            num_points,
            fid_gain,
            cfg->time_constant_tau_s,
            cfg->baseline_offset_kg_s,
            cfg->baseline_drift_kg_s_per_s,
            cfg->saturation_limit_kg_s,
            out_response_kg_s,
            out_stats
        );
    } catch (...) {
        return GC_ERR_INTERNAL;
    }
}

}
