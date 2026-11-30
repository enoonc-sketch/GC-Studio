#include "gc_engine/m1.h"

#include <cmath>
#include <iostream>
#include <limits>
#include <vector>

namespace {

constexpr double kSqrtTwoPi = 2.506628274631000502415765284811;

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

    // 1. Single Gaussian peak specified by area A_i = 100.0 signal*s, tR = 50.0 s, sigma = 1.5 s
    GcM1Config cfg{};
    cfg.start_time_s = 0.0;
    cfg.end_time_s = 100.0;
    cfg.sample_interval_s = 0.1; // dt = 0.1 <= sigma/5 = 0.3 (60 points across wb=6.0s)
    cfg.baseline_signal = 0.0;
    cfg.noise_stddev_signal = 0.0;
    cfg.random_seed = 42;

    size_t n_pts = 0;
    if (gc_m1_required_points(&cfg, &n_pts) != GC_OK || n_pts != 1001) {
        std::cerr << "FAIL: gc_m1_required_points expected 1001, got " << n_pts << "\n";
        return 1;
    }

    GcM1PeakInput p1{};
    p1.retention_time_s = 50.0;
    p1.sigma_s = 1.5;
    p1.peak_area_signal_s = 100.0;
    p1.peak_height_signal = 0.0;
    p1.spec_mode = GC_PEAK_SPEC_AREA;
    p1.reserved = 0;

    std::vector<double> time_s(n_pts, 0.0);
    std::vector<double> signal(n_pts, 0.0);
    GcM1PeakMetrics m1{};

    if (gc_m1_generate_chromatogram(&cfg, &p1, 1, time_s.data(), signal.data(), n_pts, &m1) != GC_OK) {
        std::cerr << "FAIL: single-peak gc_m1_generate_chromatogram failed\n";
        return 1;
    }

    const double expected_h1 = 100.0 / (1.5 * kSqrtTwoPi);
    ok &= check_rel("single_tR", m1.retention_time_s, 50.0, 1e-12);
    ok &= check_rel("single_sigma", m1.sigma_s, 1.5, 1e-12);
    ok &= check_rel("single_wb", m1.peak_width_base_s, 6.0, 1e-12);
    ok &= check_rel("single_wh", m1.peak_width_half_s, 2.355 * 1.5, 1e-12);
    ok &= check_rel("single_area", m1.peak_area_signal_s, 100.0, 1e-12);
    ok &= check_rel("single_height", m1.peak_height_signal, expected_h1, 1e-12);

    // Check peak apex position (< 1 sample interval) and apex value
    size_t max_idx = 0;
    for (size_t i = 1; i < n_pts; ++i) {
        if (signal[i] > signal[max_idx]) {
            max_idx = i;
        }
    }
    if (std::fabs(time_s[max_idx] - p1.retention_time_s) >= cfg.sample_interval_s) {
        std::cerr << "FAIL: peak position error >= 1 sample interval\n";
        ok = false;
    }
    ok &= check_rel("single_apex_signal", signal[max_idx], expected_h1, 1e-9);

    // Trapezoidal numerical integration vs analytical area (< 0.5% tolerance)
    double num_area_1 = 0.0;
    if (gc_m1_integrate_trapezoid(time_s.data(), signal.data(), n_pts, &num_area_1) != GC_OK) {
        std::cerr << "FAIL: gc_m1_integrate_trapezoid failed\n";
        return 1;
    }
    ok &= check_rel("single_trapezoid_area", num_area_1, 100.0, 5e-3);

    // 2. Overlapping two-peak superposition (one specified by area, one specified by height)
    GcM1PeakInput two_peaks[2]{};
    two_peaks[0] = p1; // tR = 50.0, sigma = 1.5, A1 = 100.0
    two_peaks[1].retention_time_s = 53.0; // overlaps with peak 1 (|dtR| = 3.0 < wb1 = 6.0)
    two_peaks[1].sigma_s = 1.2;
    two_peaks[1].peak_area_signal_s = 0.0;
    two_peaks[1].peak_height_signal = 20.0;
    two_peaks[1].spec_mode = GC_PEAK_SPEC_HEIGHT;
    two_peaks[1].reserved = 0;

    std::vector<double> sig_overlap(n_pts, 0.0);
    GcM1PeakMetrics metrics2[2]{};
    if (gc_m1_generate_chromatogram(&cfg, two_peaks, 2, time_s.data(), sig_overlap.data(), n_pts, metrics2) != GC_OK) {
        std::cerr << "FAIL: overlapping two-peak generation failed\n";
        return 1;
    }

    const double expected_area_2 = 20.0 * 1.2 * kSqrtTwoPi;
    ok &= check_rel("peak2_area_from_height", metrics2[1].peak_area_signal_s, expected_area_2, 1e-12);

    // Verify exact linear superposition at midpoint t = 51.5 s (index 515)
    const double t_mid = time_s[515];
    const double y1_mid = expected_h1 * std::exp(-std::pow(t_mid - 50.0, 2.0) / (2.0 * 1.5 * 1.5));
    const double y2_mid = 20.0 * std::exp(-std::pow(t_mid - 53.0, 2.0) / (2.0 * 1.2 * 1.2));
    ok &= check_rel("overlap_midpoint_sum", sig_overlap[515], y1_mid + y2_mid, 1e-12);

    // Total trapezoidal area of overlapping peaks equals A1 + A2 (< 0.5%)
    double total_area = 0.0;
    if (gc_m1_integrate_trapezoid(time_s.data(), sig_overlap.data(), n_pts, &total_area) != GC_OK) {
        std::cerr << "FAIL: overlapping trapezoid integration failed\n";
        return 1;
    }
    ok &= check_rel("overlap_total_area", total_area, 100.0 + expected_area_2, 5e-3);

    // 3. Baseline + seeded white noise reproducibility (<= 1e-9 relative error)
    GcM1Config noisy_cfg = cfg;
    noisy_cfg.baseline_signal = 2.5;
    noisy_cfg.noise_stddev_signal = 0.05;
    noisy_cfg.random_seed = 123456789ULL;

    std::vector<double> noisy_a(n_pts, 0.0);
    std::vector<double> noisy_b(n_pts, 0.0);
    std::vector<double> noisy_c(n_pts, 0.0);
    if (gc_m1_generate_chromatogram(&noisy_cfg, two_peaks, 2, time_s.data(), noisy_a.data(), n_pts, nullptr) != GC_OK ||
        gc_m1_generate_chromatogram(&noisy_cfg, two_peaks, 2, time_s.data(), noisy_b.data(), n_pts, nullptr) != GC_OK) {
        std::cerr << "FAIL: noisy chromatogram generation failed\n";
        return 1;
    }
    for (size_t i = 0; i < n_pts; ++i) {
        ok &= check_rel("noisy_repro", noisy_a[i], noisy_b[i], 1e-9);
    }

    noisy_cfg.random_seed = 987654321ULL;
    if (gc_m1_generate_chromatogram(&noisy_cfg, two_peaks, 2, time_s.data(), noisy_c.data(), n_pts, nullptr) != GC_OK) {
        std::cerr << "FAIL: different seed generation failed\n";
        return 1;
    }
    bool any_diff = false;
    for (size_t i = 0; i < n_pts; ++i) {
        if (std::fabs(noisy_a[i] - noisy_c[i]) > 1e-12) {
            any_diff = true;
            break;
        }
    }
    if (!any_diff) {
        std::cerr << "FAIL: different seeds produced identical noise\n";
        ok = false;
    }

    // 4. Coarse sampling interval rejection (dt > sigma/5 must fail explicitly)
    GcM1Config coarse_cfg = cfg;
    coarse_cfg.sample_interval_s = 0.35; // > 1.5 / 5.0 = 0.30
    size_t coarse_n = 0;
    if (gc_m1_required_points(&coarse_cfg, &coarse_n) != GC_OK) {
        std::cerr << "FAIL: required_points for coarse_cfg failed\n";
        return 1;
    }
    std::vector<double> coarse_t(coarse_n, 0.0);
    std::vector<double> coarse_s(coarse_n, 0.0);
    const int coarse_rc = gc_m1_generate_chromatogram(&coarse_cfg, &p1, 1, coarse_t.data(), coarse_s.data(), coarse_n, nullptr);
    if (coarse_rc != GC_ERR_SAMPLE_INTERVAL_TOO_COARSE) {
        std::cerr << "FAIL: expected GC_ERR_SAMPLE_INTERVAL_TOO_COARSE (-6), got " << coarse_rc << "\n";
        ok = false;
    }

    // 5. Boundary checks: NaN, zero sigma, invalid interval
    GcM1PeakInput bad_peak = p1;
    bad_peak.sigma_s = 0.0;
    if (gc_m1_generate_chromatogram(&cfg, &bad_peak, 1, time_s.data(), signal.data(), n_pts, nullptr) != GC_ERR_OUT_OF_RANGE) {
        std::cerr << "FAIL: sigma=0 not rejected\n";
        ok = false;
    }
    bad_peak = p1;
    bad_peak.peak_area_signal_s = std::numeric_limits<double>::quiet_NaN();
    if (gc_m1_generate_chromatogram(&cfg, &bad_peak, 1, time_s.data(), signal.data(), n_pts, nullptr) != GC_ERR_INVALID_NUM) {
        std::cerr << "FAIL: NaN peak area not rejected\n";
        ok = false;
    }

    if (!ok) {
        return 1;
    }
    std::cout << "PASS: gc_engine_m1_test single_area=" << num_area_1
              << " overlap_area=" << total_area
              << " points=" << n_pts << "\n";
    return 0;
}
