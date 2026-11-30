#include "gc_engine/m1.h"
#include "gc_engine/m2.h"

#include <cmath>
#include <iostream>
#include <limits>
#include <vector>

namespace {

bool check_rel(const char* name, double got, double expected, double rel_tol) {
    const double denom = std::fabs(expected) > 0.0 ? std::fabs(expected) : 1.0;
    const double rel_err = std::fabs(got - expected) / denom;
    if (rel_err > rel_tol) {
        std::cerr << "FAIL [" << name << "]: got=" << got
                  << " expected=" << expected
                  << " rel_err=" << rel_err
                  << " tol=" << rel_tol << "\n";
        return false;
    }
    return true;
}

} // namespace

int main() {
    bool ok = true;

    // 1. First-order lag step response verification: y(t) = gain * (1 - exp(-t / tau))
    {
        constexpr size_t N = 201;
        std::vector<double> t(N), step_in(N, 1.0), tcd_out(N, 0.0);
        for (size_t i = 0; i < N; ++i) {
            t[i] = static_cast<double>(i) * 0.05; // 0 .. 10.0 s
        }
        step_in[0] = 0.0; // step occurs at t > 0

        GcM2TcdConfig tcd_cfg{};
        tcd_cfg.carrier_thermal_cond_w_m_k = 0.15;   // He ~0.15 W/(m*K)
        tcd_cfg.component_thermal_cond_w_m_k = 0.03; // analyte ~0.03 W/(m*K) -> delta_lambda = 0.12
        tcd_cfg.tcd_sensitivity_per_w_m_k = 1.0 / 0.12; // effective_gain = 1.0
        tcd_cfg.time_constant_tau_s = 1.5;
        tcd_cfg.baseline_offset_mol_mol = 0.0;
        tcd_cfg.baseline_drift_mol_mol_per_s = 0.0;
        tcd_cfg.saturation_limit_mol_mol = 10.0;

        GcM2DetectorStats stats{};
        if (gc_m2_apply_tcd(&tcd_cfg, t.data(), step_in.data(), N, tcd_out.data(), &stats) != GC_OK) {
            std::cerr << "FAIL: TCD step response call failed\n";
            return 1;
        }
        if (stats.saturated != 0 || stats.saturated_count != 0) {
            std::cerr << "FAIL: step response should not saturate\n";
            ok = false;
        }
        for (size_t i = 1; i < N; ++i) {
            const double expected = 1.0 - std::exp(-t[i] / tcd_cfg.time_constant_tau_s);
            ok &= check_rel("step_lag", tcd_out[i], expected, 1e-12);
        }
    }

    // 2. Linear baseline drift + saturation clamping & explicit flag
    {
        constexpr size_t N = 101;
        std::vector<double> t(N), zero_in(N, 0.0), fid_out(N, 0.0);
        for (size_t i = 0; i < N; ++i) {
            t[i] = static_cast<double>(i) * 0.1; // 0 .. 10.0 s
        }

        GcM2FidConfig fid_cfg{};
        fid_cfg.carrier_mass_flow_kg_s = 1.0e-5;
        fid_cfg.effective_carbon_number = 3.0;
        fid_cfg.fid_carbon_factor_per_ecn = 1.0;
        fid_cfg.time_constant_tau_s = 0.0;
        fid_cfg.baseline_offset_kg_s = 1.0e-6;
        fid_cfg.baseline_drift_kg_s_per_s = 1.0e-6; // reaches 1.1e-5 at t=10s
        fid_cfg.saturation_limit_kg_s = 5.0e-6;     // clamps for t > 4.0 s

        GcM2DetectorStats stats{};
        if (gc_m2_apply_fid(&fid_cfg, t.data(), zero_in.data(), N, fid_out.data(), &stats) != GC_OK) {
            std::cerr << "FAIL: FID drift+saturation call failed\n";
            return 1;
        }
        if (stats.saturated != 1 || stats.saturated_count == 0) {
            std::cerr << "FAIL: expected saturation flag=1 and count>0\n";
            ok = false;
        }
        // Unclamped point at t = 2.0 s (index 20): 1e-6 + 1e-6 * 2.0 = 3e-6
        ok &= check_rel("fid_drift_unclamped", fid_out[20], 3.0e-6, 1e-12);
        // Clamped point at t = 10.0 s (index 100): clamped to 5e-6
        ok &= check_rel("fid_sat_clamped", fid_out[100], 5.0e-6, 1e-12);
    }

    // 3. M1 Gaussian peak -> TCD (concentration) & FID (mass-flow) area conservation
    // Note: TCD output has concentration-equivalent unit [mol/mol], area [mol/mol*s].
    //       FID output has carbon mass-flow unit [kg/s], area [kg].
    //       Their integrated areas are verified independently against their own physical scaling,
    //       NOT forced to be numerically equal.
    {
        GcM1Config m1_cfg{};
        m1_cfg.start_time_s = 0.0;
        m1_cfg.end_time_s = 100.0;
        m1_cfg.sample_interval_s = 0.1;
        m1_cfg.baseline_signal = 0.0;
        m1_cfg.noise_stddev_signal = 0.0;
        m1_cfg.random_seed = 7;

        size_t n_pts = 0;
        if (gc_m1_required_points(&m1_cfg, &n_pts) != GC_OK) {
            std::cerr << "FAIL: gc_m1_required_points failed\n";
            return 1;
        }

        GcM1PeakInput peak{};
        peak.retention_time_s = 50.0;
        peak.sigma_s = 1.5;
        peak.peak_area_signal_s = 0.05; // A_i = 0.05 (fraction * s)
        peak.peak_height_signal = 0.0;
        peak.spec_mode = GC_PEAK_SPEC_AREA;
        peak.reserved = 0;

        std::vector<double> time_s(n_pts), peak_frac(n_pts);
        if (gc_m1_generate_chromatogram(&m1_cfg, &peak, 1, time_s.data(), peak_frac.data(), n_pts, nullptr) != GC_OK) {
            std::cerr << "FAIL: M1 generation failed\n";
            return 1;
        }

        // TCD path: k_tcd = 2.0 * (0.15 - 0.025) = 0.25 -> expected area = 0.25 * 0.05 = 0.0125 mol/mol*s
        GcM2TcdConfig tcd_cfg{};
        tcd_cfg.carrier_thermal_cond_w_m_k = 0.15;
        tcd_cfg.component_thermal_cond_w_m_k = 0.025;
        tcd_cfg.tcd_sensitivity_per_w_m_k = 2.0;
        tcd_cfg.time_constant_tau_s = 0.5;
        tcd_cfg.baseline_offset_mol_mol = 0.0;
        tcd_cfg.baseline_drift_mol_mol_per_s = 0.0;
        tcd_cfg.saturation_limit_mol_mol = 1.0;

        std::vector<double> tcd_resp(n_pts);
        GcM2DetectorStats tcd_stats{};
        if (gc_m2_apply_tcd(&tcd_cfg, time_s.data(), peak_frac.data(), n_pts, tcd_resp.data(), &tcd_stats) != GC_OK) {
            std::cerr << "FAIL: TCD M1->M2 call failed\n";
            return 1;
        }

        double tcd_area = 0.0;
        if (gc_m1_integrate_trapezoid(time_s.data(), tcd_resp.data(), n_pts, &tcd_area) != GC_OK) {
            std::cerr << "FAIL: TCD trapezoid integration failed\n";
            return 1;
        }
        const double expected_tcd_area = tcd_stats.effective_gain * peak.peak_area_signal_s;
        ok &= check_rel("tcd_area_conservation", tcd_area, expected_tcd_area, 5e-3);

        // FID path: k_fid = 1.0 * 3.0 * 2.0e-5 = 6.0e-5 kg/s -> expected area = 6.0e-5 * 0.05 = 3.0e-6 kg
        GcM2FidConfig fid_cfg{};
        fid_cfg.carrier_mass_flow_kg_s = 2.0e-5;
        fid_cfg.effective_carbon_number = 3.0;
        fid_cfg.fid_carbon_factor_per_ecn = 1.0;
        fid_cfg.time_constant_tau_s = 0.2;
        fid_cfg.baseline_offset_kg_s = 0.0;
        fid_cfg.baseline_drift_kg_s_per_s = 0.0;
        fid_cfg.saturation_limit_kg_s = 1.0e-2;

        std::vector<double> fid_resp(n_pts);
        GcM2DetectorStats fid_stats{};
        if (gc_m2_apply_fid(&fid_cfg, time_s.data(), peak_frac.data(), n_pts, fid_resp.data(), &fid_stats) != GC_OK) {
            std::cerr << "FAIL: FID M1->M2 call failed\n";
            return 1;
        }

        double fid_area = 0.0;
        if (gc_m1_integrate_trapezoid(time_s.data(), fid_resp.data(), n_pts, &fid_area) != GC_OK) {
            std::cerr << "FAIL: FID trapezoid integration failed\n";
            return 1;
        }
        const double expected_fid_area = fid_stats.effective_gain * peak.peak_area_signal_s;
        ok &= check_rel("fid_area_conservation", fid_area, expected_fid_area, 5e-3);
    }

    // 4. Boundary & NaN/Inf rejection
    {
        double t[2] = {0.0, 1.0};
        double x[2] = {0.0, 0.1};
        double y[2] = {0.0, 0.0};

        GcM2TcdConfig bad_tcd{0.15, 0.03, 1.0, -0.1, 0.0, 0.0, 1.0};
        if (gc_m2_apply_tcd(&bad_tcd, t, x, 2, y, nullptr) != GC_ERR_OUT_OF_RANGE) {
            std::cerr << "FAIL: negative tau_s not rejected in TCD\n";
            ok = false;
        }

        GcM2FidConfig bad_fid{0.0, 3.0, 1.0, 0.1, 0.0, 0.0, 1.0};
        if (gc_m2_apply_fid(&bad_fid, t, x, 2, y, nullptr) != GC_ERR_OUT_OF_RANGE) {
            std::cerr << "FAIL: zero carrier_mass_flow_kg_s not rejected in FID\n";
            ok = false;
        }

        double nan_x[2] = {0.0, std::numeric_limits<double>::quiet_NaN()};
        GcM2FidConfig good_fid{1e-5, 3.0, 1.0, 0.1, 0.0, 0.0, 1.0};
        if (gc_m2_apply_fid(&good_fid, t, nan_x, 2, y, nullptr) != GC_ERR_INVALID_NUM) {
            std::cerr << "FAIL: NaN input not rejected in FID\n";
            ok = false;
        }
    }

    if (!ok) {
        return 1;
    }
    std::cout << "PASS: gc_engine_m2_test (TCD concentration + FID mass-flow + lag + drift + saturation)\n";
    return 0;
}
