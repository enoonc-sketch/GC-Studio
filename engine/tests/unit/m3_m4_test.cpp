#include "gc_engine/m0.h"
#include "gc_engine/m1.h"
#include "gc_engine/m3.h"
#include "gc_engine/m4.h"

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

    // 1. Reference Case 1: Capillary Golay (WCOT, inner-diameter 96 form) at u = 0.15, 0.30, 0.50 m/s
    //    + u_opt / H_min + M0 degeneration
    {
        GcM3PlateInput in{};
        in.column_geometry = GC_M3_COLUMN_CAPILLARY_WCOT;
        in.has_ds = 1;
        in.column_length_m = 30.0;
        in.inner_diameter_m = 2.5e-4;
        in.film_thickness_m = 2.5e-7;
        in.particle_diameter_m = 0.0;
        in.packing_lambda = 1.0;
        in.tortuosity_gamma_m = 1.0;
        in.mobile_diffusivity_m2_s = 3.5e-5;
        in.stationary_diffusivity_m2_s = 1.0e-10;
        in.capacity_factor = 2.0;
        in.linear_velocity_m_s = 0.30;

        GcM3PlateResult res{};
        if (gc_m3_compute_plate_height(&in, &res) != GC_OK) {
            std::cerr << "FAIL: gc_m3_compute_plate_height failed\n";
            return 1;
        }

        // Analytical values (Golay inner diameter dc form, denominator 96):
        //   B     = 7.0e-5 m^2/s
        //   Cm    = 1.1780753968253971e-4 s
        //   Cs    = 9.259259259259259e-5 s
        //   C     = 2.104001322751323e-4 s
        //   u_opt = 0.5768010147434185 m/s
        //   H_min = 2.4271801959689158e-4 m
        ok &= check_rel("golay_Cm", res.mobile_cm_s, 1.1780753968253971e-4, 1e-12);
        ok &= check_rel("golay_Cs", res.stationary_cs_s, 9.259259259259259e-5, 1e-12);
        ok &= check_rel("golay_u_opt", res.optimal_velocity_m_s, 0.5768010147434185, 1e-12);
        ok &= check_rel("golay_H_min", res.min_plate_height_m, 2.4271801959689158e-4, 1e-12);
        ok &= check_rel("golay_H_0.30", res.plate_height_m, 2.9645337301587303e-4, 1e-12);

        const double vels[3] = {0.15, 0.30, 0.50};
        const double want_h[3] = {
            4.982266865079365e-4,
            2.9645337301587303e-4,
            2.452000661375661e-4
        };
        double got_h[3] = {0.0, 0.0, 0.0};
        if (gc_m3_compute_curve(&in, vels, 3, got_h) != GC_OK) {
            std::cerr << "FAIL: gc_m3_compute_curve failed\n";
            return 1;
        }
        for (int i = 0; i < 3; ++i) {
            ok &= check_rel("golay_curve", got_h[i], want_h[i], 1e-12);
        }

        // Degeneration check: feed fitted (A, B, C) from M3 into M0 -> identical H(u)
        GcM0ColumnInput m0_in{};
        m0_in.column_length_m = in.column_length_m;
        m0_in.linear_velocity_m_s = in.linear_velocity_m_s;
        m0_in.van_deemter_a_m = res.eddy_a_m;
        m0_in.van_deemter_b_m2_s = res.longitudinal_b_m2_s;
        m0_in.van_deemter_c_s = res.total_c_s;
        m0_in.capacity_factor = in.capacity_factor;
        m0_in.peak_area_signal_s = 1.0;
        m0_in.sample_interval_s = 0.05;
        m0_in.flow_mode = GC_FLOW_MODE_CONSTANT_FLOW;

        GcM0ColumnResult m0_res{};
        if (gc_m0_compute_column(&m0_in, &m0_res) != GC_OK) {
            std::cerr << "FAIL: M0 degeneration check failed\n";
            return 1;
        }
        ok &= check_rel("m3_to_m0_H", m0_res.plate_height_m, res.plate_height_m, 1e-12);
    }

    // 2. Fuller-Schettler-Giddings Dm estimation check (He + C3H8 at 373.15 K, 101325 Pa)
    {
        GcM3FullerInput fin{373.15, 101325.0, 0.0040026, 0.044097, 2.88, 65.34};
        double dm = 0.0;
        if (gc_m3_estimate_dm_fuller(&fin, &dm) != GC_OK) {
            std::cerr << "FAIL: gc_m3_estimate_dm_fuller failed\n";
            return 1;
        }
        ok &= check_rel("fuller_Dm", dm, 5.567002584558e-5, 1e-9);
    }

    // 3. Reference Case 2: M4 EMG area conservation, tau -> 0 Gaussian degeneration, and As/Tf/moments
    {
        GcM4EmgPeakInput emg_p{100.0, 1.0, 1.0, 100.0};
        GcM4PeakAnalysis anal{};
        if (gc_m4_analyze_peak(&emg_p, &anal) != GC_OK) {
            std::cerr << "FAIL: gc_m4_analyze_peak failed\n";
            return 1;
        }
        ok &= check_rel("emg_m0", anal.area_m0_signal_s, 100.0, 1e-12);
        ok &= check_rel("emg_m1", anal.mean_time_m1_s, 101.0, 1e-12);
        ok &= check_rel("emg_mu2", anal.variance_mu2_s2, 2.0, 1e-12);
        ok &= check_rel("emg_skew", anal.skewness, 0.7071067811865475, 1e-9);
        ok &= check_rel("emg_As", anal.asymmetry_factor_as, 1.36218007, 1e-6);
        ok &= check_rel("emg_Tf", anal.tailing_factor_tf, 1.18109003, 1e-6);

        // Numerical area conservation check over [70, 150] s
        GcM1Config cfg{70.0, 150.0, 0.02, 0.0, 0.0, 42};
        size_t n_pts = 0;
        if (gc_m1_required_points(&cfg, &n_pts) != GC_OK) {
            std::cerr << "FAIL: gc_m1_required_points failed\n";
            return 1;
        }
        std::vector<double> t(n_pts), y_emg(n_pts);
        if (gc_m4_generate_chromatogram(&cfg, &emg_p, 1, t.data(), y_emg.data(), n_pts, nullptr) != GC_OK) {
            std::cerr << "FAIL: gc_m4_generate_chromatogram failed\n";
            return 1;
        }
        double trap_area = 0.0;
        if (gc_m1_integrate_trapezoid(t.data(), y_emg.data(), n_pts, &trap_area) != GC_OK) {
            std::cerr << "FAIL: gc_m1_integrate_trapezoid failed\n";
            return 1;
        }
        ok &= check_rel("emg_trap_area", trap_area, 100.0, 5e-3);

        // tau = 0 degeneration to M1 Gaussian
        GcM4EmgPeakInput emg_zero_tau{100.0, 1.0, 0.0, 100.0};
        GcM1PeakInput m1_p{100.0, 1.0, 100.0, 0.0, GC_PEAK_SPEC_AREA, 0};
        std::vector<double> y_emg0(n_pts), y_m1(n_pts);
        if (gc_m4_generate_chromatogram(&cfg, &emg_zero_tau, 1, t.data(), y_emg0.data(), n_pts, nullptr) != GC_OK ||
            gc_m1_generate_chromatogram(&cfg, &m1_p, 1, t.data(), y_m1.data(), n_pts, nullptr) != GC_OK) {
            std::cerr << "FAIL: tau=0 degeneration run failed\n";
            return 1;
        }
        for (size_t i = 0; i < n_pts; ++i) {
            if (std::fabs(y_emg0[i] - y_m1[i]) > 1e-12) {
                std::cerr << "FAIL: tau=0 EMG differs from M1 Gaussian at index " << i << "\n";
                ok = false;
                break;
            }
        }
    }

    // 4. Boundary & missing Ds rejections
    {
        GcM3PlateInput bad_ds{};
        bad_ds.column_geometry = GC_M3_COLUMN_CAPILLARY_WCOT;
        bad_ds.has_ds = 0; // missing Ds
        bad_ds.column_length_m = 30.0;
        bad_ds.inner_diameter_m = 2.5e-4;
        bad_ds.film_thickness_m = 2.5e-7;
        bad_ds.mobile_diffusivity_m2_s = 3.5e-5;
        bad_ds.stationary_diffusivity_m2_s = 0.0;
        bad_ds.capacity_factor = 2.0;
        bad_ds.linear_velocity_m_s = 0.30;

        GcM3PlateResult out{};
        if (gc_m3_compute_plate_height(&bad_ds, &out) != GC_ERR_MISSING_DS) {
            std::cerr << "FAIL: missing Ds should return GC_ERR_MISSING_DS (-7)\n";
            ok = false;
        }

        GcM4EmgPeakInput bad_tau{100.0, 1.0, -0.1, 100.0};
        GcM4PeakAnalysis a{};
        if (gc_m4_analyze_peak(&bad_tau, &a) != GC_ERR_OUT_OF_RANGE) {
            std::cerr << "FAIL: negative tau not rejected\n";
            ok = false;
        }
    }

    if (!ok) {
        return 1;
    }
    std::cout << "PASS: gc_engine_m3_m4_test\n";
    return 0;
}
