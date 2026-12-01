#include "gc_engine/tp.h"

#include <cmath>
#include <vector>

namespace {

constexpr double kGasConstantR = 8.314462618; // J / (mol * K)
constexpr double kWhFactor = 2.355;

struct TempSegment {
    double t_start;
    double t_end;
    double temp_start_k;
    double slope_k_per_s;
};

int build_segments(const GcTpProgram& prog, std::vector<TempSegment>& segs, double& total_dur) noexcept {
    segs.clear();
    if (!std::isfinite(prog.initial_temp_k) || prog.initial_temp_k <= 0.0) {
        return GC_ERR_OUT_OF_RANGE;
    }
    if (!std::isfinite(prog.initial_hold_s) || prog.initial_hold_s < 0.0 ||
        !std::isfinite(prog.final_hold_s) || prog.final_hold_s < 0.0) {
        return GC_ERR_OUT_OF_RANGE;
    }
    if (prog.num_ramps > GC_TP_MAX_RAMPS) {
        return GC_ERR_OUT_OF_RANGE;
    }

    double t_cur = 0.0;
    double temp_cur = prog.initial_temp_k;

    if (prog.initial_hold_s > 0.0) {
        segs.push_back(TempSegment{t_cur, t_cur + prog.initial_hold_s, temp_cur, 0.0});
        t_cur += prog.initial_hold_s;
    }

    for (size_t i = 0; i < prog.num_ramps; ++i) {
        const auto& r = prog.ramps[i];
        if (!std::isfinite(r.ramp_rate_k_per_min) || !std::isfinite(r.target_temp_k)) {
            return GC_ERR_INVALID_NUM;
        }
        // Only non-negative heating rates and non-decreasing temperatures are allowed in P4.3.
        if (r.ramp_rate_k_per_min < 0.0 || r.target_temp_k < temp_cur || r.target_temp_k <= 0.0) {
            return GC_ERR_OUT_OF_RANGE;
        }
        const double delta_t_k = r.target_temp_k - temp_cur;
        if (delta_t_k > 0.0) {
            if (r.ramp_rate_k_per_min == 0.0) {
                return GC_ERR_OUT_OF_RANGE;
            }
            const double rate_k_per_s = r.ramp_rate_k_per_min / 60.0;
            const double dt_seg = delta_t_k / rate_k_per_s;
            if (!std::isfinite(dt_seg) || dt_seg <= 0.0) {
                return GC_ERR_INVALID_NUM;
            }
            segs.push_back(TempSegment{t_cur, t_cur + dt_seg, temp_cur, rate_k_per_s});
            t_cur += dt_seg;
            temp_cur = r.target_temp_k;
        }
    }

    if (prog.final_hold_s > 0.0) {
        segs.push_back(TempSegment{t_cur, t_cur + prog.final_hold_s, temp_cur, 0.0});
        t_cur += prog.final_hold_s;
    }

    if (!std::isfinite(t_cur) || t_cur <= 0.0 || t_cur > GC_TP_MAX_DURATION_S) {
        return GC_ERR_OUT_OF_RANGE;
    }

    total_dur = t_cur;
    return GC_OK;
}

double eval_temp_from_segments(const std::vector<TempSegment>& segs, double fallback_t0, double time_s) noexcept {
    if (segs.empty()) {
        return fallback_t0;
    }
    if (time_s <= segs.front().t_start) {
        return segs.front().temp_start_k;
    }
    for (const auto& s : segs) {
        if (time_s <= s.t_end) {
            return s.temp_start_k + s.slope_k_per_s * (time_s - s.t_start);
        }
    }
    const auto& last = segs.back();
    return last.temp_start_k + last.slope_k_per_s * (last.t_end - last.t_start);
}

double eval_k_prime(const GcTpVanTHoffParams& vth, double temp_k) noexcept {
    if (vth.ref_k_prime == 0.0) {
        return 0.0;
    }
    const double exponent = -(vth.delta_h_j_per_mol / kGasConstantR) * ((1.0 / temp_k) - (1.0 / vth.ref_temp_k));
    return vth.ref_k_prime * std::exp(exponent);
}

// Carrier viscosity power-law: eta(T) = eta_ref * (T / T_ref)^0.7
double eval_viscosity(double eta_ref, double temp_k, double temp_ref_k) noexcept {
    return eta_ref * std::pow(temp_k / temp_ref_k, 0.7);
}

// Migration velocity dz/dt = u_bar(T) / (1 + k'(T)) using P4.1 James-Martin compressibility j.
double migration_rate(const GcTpSimulationInput& in, double temp_k) noexcept {
    const double eta_t = eval_viscosity(in.ref_viscosity_pa_s, temp_k, in.ref_temp_k);
    const double ratio_visc = in.ref_viscosity_pa_s / eta_t;

    double j = 1.0;
    double u0_t = in.ref_outlet_velocity_m_s * ratio_visc;

    if (in.inlet_pressure_pa > in.outlet_pressure_pa) {
        const double P = in.inlet_pressure_pa / in.outlet_pressure_pa;
        const double dp = P - 1.0;
        if (std::fabs(dp) < 1e-12) {
            j = 1.0 - 0.5 * dp;
        } else {
            j = (3.0 * (P * P - 1.0)) / (2.0 * (P * P * P - 1.0));
        }
        const double dc2 = in.inner_diameter_m * in.inner_diameter_m;
        const double pi2_po2 = in.inlet_pressure_pa * in.inlet_pressure_pa -
                               in.outlet_pressure_pa * in.outlet_pressure_pa;
        u0_t = (dc2 * pi2_po2) / (64.0 * eta_t * in.column_length_m * in.outlet_pressure_pa);
    }

    const double u_bar_t = j * u0_t;
    const double k_prime = eval_k_prime(in.vth, temp_k);
    return u_bar_t / (1.0 + k_prime);
}

// Integrates dz/dt with fixed step `dt_step` using RK4 until z reaches `column_length_m`.
// Returns true if elution occurs before `total_dur`, setting `out_tr`.
bool integrate_with_step(
    const GcTpSimulationInput& in,
    const std::vector<TempSegment>& segs,
    double total_dur,
    double dt_step,
    double& out_tr
) noexcept {
    auto rhs = [&](double t) -> double {
        const double T = eval_temp_from_segments(segs, in.program.initial_temp_k, t);
        return migration_rate(in, T);
    };

    double t = 0.0;
    double z = 0.0;
    const double L = in.column_length_m;

    while (t < total_dur && z < L) {
        const double h = (t + dt_step <= total_dur) ? dt_step : (total_dur - t);
        const double k1 = rhs(t);
        const double k2 = rhs(t + 0.5 * h);
        const double k3 = rhs(t + 0.5 * h);
        const double k4 = rhs(t + h);
        const double dz = (h / 6.0) * (k1 + 2.0 * k2 + 2.0 * k3 + k4);

        if (z + dz >= L) {
            const double frac = (dz > 0.0) ? ((L - z) / dz) : 0.0;
            out_tr = t + frac * h;
            return true;
        }
        z += dz;
        t += h;
    }

    return false;
}

} // namespace

extern "C" {

GC_ENGINE_API int gc_tp_total_duration(
    const GcTpProgram* prog,
    double* out_duration_s
) noexcept {
    try {
        if (prog == nullptr || out_duration_s == nullptr) {
            return GC_ERR_NULL_PTR;
        }
        std::vector<TempSegment> segs;
        double dur = 0.0;
        const int rc = build_segments(*prog, segs, dur);
        if (rc != GC_OK) {
            return rc;
        }
        *out_duration_s = dur;
        return GC_OK;
    } catch (...) {
        return GC_ERR_INTERNAL;
    }
}

GC_ENGINE_API int gc_tp_eval_temperature(
    const GcTpProgram* prog,
    double time_s,
    double* out_temp_k
) noexcept {
    try {
        if (prog == nullptr || out_temp_k == nullptr) {
            return GC_ERR_NULL_PTR;
        }
        if (!std::isfinite(time_s)) {
            return GC_ERR_INVALID_NUM;
        }
        std::vector<TempSegment> segs;
        double dur = 0.0;
        const int rc = build_segments(*prog, segs, dur);
        if (rc != GC_OK) {
            return rc;
        }
        *out_temp_k = eval_temp_from_segments(segs, prog->initial_temp_k, time_s);
        return GC_OK;
    } catch (...) {
        return GC_ERR_INTERNAL;
    }
}

GC_ENGINE_API int gc_tp_van_t_hoff(
    const GcTpVanTHoffParams* vth,
    double temp_k,
    double* out_k_prime
) noexcept {
    try {
        if (vth == nullptr || out_k_prime == nullptr) {
            return GC_ERR_NULL_PTR;
        }
        if (vth->has_params == 0) {
            return GC_ERR_OUT_OF_RANGE;
        }
        if (!std::isfinite(vth->ref_temp_k) ||
            !std::isfinite(vth->ref_k_prime) ||
            !std::isfinite(vth->delta_h_j_per_mol) ||
            !std::isfinite(temp_k)) {
            return GC_ERR_INVALID_NUM;
        }
        if (vth->ref_temp_k <= 0.0 || vth->ref_k_prime < 0.0 || temp_k <= 0.0) {
            return GC_ERR_OUT_OF_RANGE;
        }

        const double kp = eval_k_prime(*vth, temp_k);
        if (!std::isfinite(kp) || kp < 0.0) {
            return GC_ERR_INVALID_NUM;
        }
        *out_k_prime = kp;
        return GC_OK;
    } catch (...) {
        return GC_ERR_INTERNAL;
    }
}

GC_ENGINE_API int gc_tp_simulate_peak(
    const GcTpSimulationInput* in,
    GcTpSimulationResult* out
) noexcept {
    try {
        if (in == nullptr || out == nullptr) {
            return GC_ERR_NULL_PTR;
        }
        if (in->vth.has_params == 0) {
            return GC_ERR_OUT_OF_RANGE;
        }
        if (!std::isfinite(in->column_length_m) ||
            !std::isfinite(in->inner_diameter_m) ||
            !std::isfinite(in->inlet_pressure_pa) ||
            !std::isfinite(in->outlet_pressure_pa) ||
            !std::isfinite(in->ref_temp_k) ||
            !std::isfinite(in->ref_viscosity_pa_s) ||
            !std::isfinite(in->ref_outlet_velocity_m_s) ||
            !std::isfinite(in->ref_golay_b_m2_s) ||
            !std::isfinite(in->ref_golay_c_s) ||
            !std::isfinite(in->integration_step_s) ||
            !std::isfinite(in->vth.ref_temp_k) ||
            !std::isfinite(in->vth.ref_k_prime) ||
            !std::isfinite(in->vth.delta_h_j_per_mol)) {
            return GC_ERR_INVALID_NUM;
        }
        if (in->column_length_m <= 0.0 ||
            in->inner_diameter_m <= 0.0 ||
            in->outlet_pressure_pa <= 0.0 ||
            in->inlet_pressure_pa < in->outlet_pressure_pa ||
            in->ref_temp_k <= 0.0 ||
            in->ref_viscosity_pa_s <= 0.0 ||
            in->ref_outlet_velocity_m_s <= 0.0 ||
            in->ref_golay_b_m2_s <= 0.0 ||
            in->ref_golay_c_s <= 0.0 ||
            in->integration_step_s <= 0.0 ||
            in->vth.ref_temp_k <= 0.0 ||
            in->vth.ref_k_prime < 0.0) {
            return GC_ERR_OUT_OF_RANGE;
        }

        std::vector<TempSegment> segs;
        double total_dur = 0.0;
        const int seg_rc = build_segments(in->program, segs, total_dur);
        if (seg_rc != GC_OK) {
            return seg_rc;
        }

        // Step-halving convergence loop until relative difference < 1e-9 (up to 6 refinements).
        double dt = in->integration_step_s;
        double tr = 0.0;
        bool eluted = integrate_with_step(*in, segs, total_dur, dt, tr);
        if (!eluted) {
            return GC_ERR_OUT_OF_RANGE;
        }

        for (int iter = 0; iter < 6; ++iter) {
            const double half_dt = dt * 0.5;
            double tr_half = 0.0;
            if (!integrate_with_step(*in, segs, total_dur, half_dt, tr_half)) {
                break;
            }
            const double rel_diff = std::fabs(tr_half - tr) / std::fabs(tr_half);
            dt = half_dt;
            tr = tr_half;
            if (rel_diff < 1e-9) {
                break;
            }
        }

        const double t_elute = eval_temp_from_segments(segs, in->program.initial_temp_k, tr);
        const double kp_elute = eval_k_prime(in->vth, t_elute);
        const double eta_elute = eval_viscosity(in->ref_viscosity_pa_s, t_elute, in->ref_temp_k);
        const double rate_elute = migration_rate(*in, t_elute);
        const double u_bar_elute = rate_elute * (1.0 + kp_elute);

        double j = 1.0;
        if (in->inlet_pressure_pa > in->outlet_pressure_pa) {
            const double P = in->inlet_pressure_pa / in->outlet_pressure_pa;
            const double dp = P - 1.0;
            j = (std::fabs(dp) < 1e-12) ? (1.0 - 0.5 * dp) : (3.0 * (P * P - 1.0) / (2.0 * (P * P * P - 1.0)));
        }

        // Capillary Golay (A = 0): B(T) = B_ref * (T / T_ref)^1.75, C(T) = C_ref * (eta(T) / eta_ref)
        const double b_t = in->ref_golay_b_m2_s * std::pow(t_elute / in->ref_temp_k, 1.75);
        const double c_t = in->ref_golay_c_s * (eta_elute / in->ref_viscosity_pa_s);
        const double H = (b_t / u_bar_elute) + (c_t * u_bar_elute);
        if (!std::isfinite(H) || H <= 0.0) {
            return GC_ERR_INVALID_NUM;
        }
        const double N = in->column_length_m / H;
        const double sigma = tr / std::sqrt(N);
        if (!std::isfinite(sigma) || sigma <= 0.0) {
            return GC_ERR_INVALID_NUM;
        }

        GcTpSimulationResult res{};
        res.total_program_duration_s = total_dur;
        res.retention_time_s = tr;
        res.elution_temp_k = t_elute;
        res.k_prime_at_elution = kp_elute;
        res.avg_velocity_at_elution_m_s = u_bar_elute;
        res.compressibility_j = j;
        res.plate_height_m = H;
        res.plate_number = N;
        res.sigma_s = sigma;
        res.peak_width_base_s = 4.0 * sigma;
        res.peak_width_half_s = kWhFactor * sigma;
        *out = res;
        return GC_OK;
    } catch (...) {
        return GC_ERR_INTERNAL;
    }
}

}
