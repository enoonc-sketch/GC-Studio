#include "gc_engine/m0.h"

#include <cmath>
#include <iostream>
#include <limits>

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
    // Analytical reference case (all SI units):
    //   L = 30.0 m, u = 0.30 m/s
    //   A = 1.0e-4 m, B = 4.5e-5 m^2/s, C = 5.0e-4 s
    //   k' = 2.5, A_i = 100.0 signal*s, dt = 0.05 s
    //
    // Hand-calculated values:
    //   H     = 1e-4 + 4.5e-5/0.30 + 5e-4*0.30 = 1e-4 + 1.5e-4 + 1.5e-4 = 4.0e-4 m
    //   N     = 30.0 / 4.0e-4 = 75000
    //   u_opt = sqrt(4.5e-5 / 5.0e-4) = sqrt(0.09) = 0.30 m/s
    //   H_min = 1e-4 + 2 * sqrt(4.5e-5 * 5.0e-4) = 1e-4 + 2 * 1.5e-4 = 4.0e-4 m
    //   tM    = 30.0 / 0.30 = 100.0 s
    //   tR    = 100.0 * (1 + 2.5) = 350.0 s
    //   sigma = 350.0 / sqrt(75000) = 1.2780193008453876 s
    //   wb    = 4 * sigma = 5.1120772033815505 s
    //   wh    = 2.355 * sigma = 3.0097354534908878 s
    //   h_i   = 100.0 / (sigma * sqrt(2*pi)) = 31.21566944548797344 signal
    GcM0ColumnInput in{};
    in.column_length_m = 30.0;
    in.linear_velocity_m_s = 0.30;
    in.van_deemter_a_m = 1.0e-4;
    in.van_deemter_b_m2_s = 4.5e-5;
    in.van_deemter_c_s = 5.0e-4;
    in.capacity_factor = 2.5;
    in.peak_area_signal_s = 100.0;
    in.sample_interval_s = 0.05;
    in.flow_mode = GC_FLOW_MODE_CONSTANT_FLOW;
    in.reserved = 0;

    GcM0ColumnResult res{};
    if (gc_m0_compute_column(&in, &res) != GC_OK) {
        std::cerr << "FAIL: gc_m0_compute_column returned non-zero for valid input\n";
        return 1;
    }

    const double expected_sigma = 350.0 / std::sqrt(75000.0);
    const double expected_wb = 4.0 * expected_sigma;
    const double expected_wh = 2.355 * expected_sigma;
    const double expected_h = 100.0 / (expected_sigma * std::sqrt(2.0 * 3.14159265358979323846));

    bool ok = true;
    ok &= check_rel("H", res.plate_height_m, 4.0e-4, 1e-9);
    ok &= check_rel("N", res.plate_number, 75000.0, 1e-3);        // plan tolerance <0.1%
    ok &= check_rel("u_opt", res.optimal_velocity_m_s, 0.30, 1e-9);
    ok &= check_rel("H_min", res.min_plate_height_m, 4.0e-4, 1e-9);
    ok &= check_rel("tM", res.dead_time_s, 100.0, 1e-9);
    ok &= check_rel("tR", res.retention_time_s, 350.0, 1e-3);     // plan tolerance <0.1%
    ok &= check_rel("sigma", res.sigma_s, expected_sigma, 1e-9);
    ok &= check_rel("wb", res.peak_width_base_s, expected_wb, 1e-9);
    ok &= check_rel("wh", res.peak_width_half_s, expected_wh, 1e-9);
    ok &= check_rel("h_i", res.peak_height_signal, expected_h, 5e-3); // plan tolerance <0.5%

    // Verify N = 16 * (tR / wb)^2 identity
    const double n_from_wb = 16.0 * std::pow(res.retention_time_s / res.peak_width_base_s, 2.0);
    ok &= check_rel("N_identity", n_from_wb, res.plate_number, 1e-9);

    // Reproducibility check (relative error <= 1e-9)
    GcM0ColumnResult res2{};
    if (gc_m0_compute_column(&in, &res2) != GC_OK) {
        std::cerr << "FAIL: second call failed\n";
        return 1;
    }
    ok &= check_rel("repro_tR", res2.retention_time_s, res.retention_time_s, 1e-9);
    ok &= check_rel("repro_N", res2.plate_number, res.plate_number, 1e-9);

    // Resolution Rs analytical test:
    //   tR1 = 350.0 s, wb1 = 5.0 s; tR2 = 362.0 s, wb2 = 7.0 s
    //   Rs  = 2 * (362 - 350) / (5 + 7) = 24 / 12 = 2.0
    GcM0ResolutionInput rs_in{350.0, 5.0, 362.0, 7.0};
    double rs_out = 0.0;
    if (gc_m0_compute_resolution(&rs_in, &rs_out) != GC_OK) {
        std::cerr << "FAIL: gc_m0_compute_resolution returned non-zero\n";
        return 1;
    }
    ok &= check_rel("Rs", rs_out, 2.0, 1e-2); // plan tolerance <1%

    // Boundary & invalid input rejection tests
    auto expect_err = [&](GcM0ColumnInput bad, int expected_rc, const char* label) {
        GcM0ColumnResult tmp{};
        const int rc = gc_m0_compute_column(&bad, &tmp);
        if (rc != expected_rc) {
            std::cerr << "FAIL [" << label << "]: expected rc=" << expected_rc << " got=" << rc << "\n";
            ok = false;
        }
    };

    GcM0ColumnInput bad = in; bad.linear_velocity_m_s = 0.0; expect_err(bad, GC_ERR_OUT_OF_RANGE, "u=0");
    bad = in; bad.linear_velocity_m_s = -0.1; expect_err(bad, GC_ERR_OUT_OF_RANGE, "u<0");
    bad = in; bad.van_deemter_b_m2_s = 0.0; expect_err(bad, GC_ERR_OUT_OF_RANGE, "B=0");
    bad = in; bad.van_deemter_c_s = -1e-4; expect_err(bad, GC_ERR_OUT_OF_RANGE, "C<0");
    bad = in; bad.capacity_factor = -0.5; expect_err(bad, GC_ERR_OUT_OF_RANGE, "k'<0");
    bad = in; bad.sample_interval_s = 0.0; expect_err(bad, GC_ERR_OUT_OF_RANGE, "dt=0");
    bad = in; bad.flow_mode = 99; expect_err(bad, GC_ERR_OUT_OF_RANGE, "invalid_flow_mode");
    bad = in; bad.column_length_m = std::numeric_limits<double>::quiet_NaN(); expect_err(bad, GC_ERR_INVALID_NUM, "NaN_L");
    bad = in; bad.linear_velocity_m_s = std::numeric_limits<double>::infinity(); expect_err(bad, GC_ERR_INVALID_NUM, "Inf_u");

    if (gc_m0_compute_column(nullptr, &res) != GC_ERR_NULL_PTR) {
        std::cerr << "FAIL: null input not rejected\n";
        ok = false;
    }

    if (!ok) {
        return 1;
    }
    std::cout << "PASS: gc_engine_m0_test H=" << res.plate_height_m
              << " N=" << res.plate_number
              << " tR=" << res.retention_time_s
              << " Rs=" << rs_out << "\n";
    return 0;
}
