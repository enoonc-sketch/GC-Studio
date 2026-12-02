#include "gc_engine/m4.h"

#include <cmath>
#include <cstdint>

namespace {

constexpr double kPi = 3.1415926535897932384626433832795;
constexpr double kTwoPi = 2.0 * kPi;
constexpr double kSqrtTwo = 1.4142135623730950488016887242097;
constexpr double kSqrtTwoPi = 2.506628274631000502415765284811;
constexpr size_t kMaxPoints = 10000000;

uint64_t splitmix64_next(uint64_t& state) noexcept {
    uint64_t z = (state += 0x9e3779b97f4a7c15ULL);
    z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9ULL;
    z = (z ^ (z >> 27)) * 0x94d049bb133111ebULL;
    return z ^ (z >> 31);
}

double next_uniform_open01(uint64_t& state) noexcept {
    const uint64_t bits = splitmix64_next(state) >> 11;
    return (static_cast<double>(bits) + 0.5) * (1.0 / 9007199254740992.0);
}

// Numerically stable erfcx(z) = exp(z^2) * erfc(z) to prevent overflow in EMG evaluation.
double stable_erfcx(double z) noexcept {
    if (z < 0.0) {
        return std::exp(z * z) * std::erfc(z);
    }
    if (z < 26.0) {
        return std::exp(z * z) * std::erfc(z);
    }
    // Asymptotic expansion for large positive z: erfcx(z) ~ 1 / (sqrt(pi) * z) * (1 - 1/(2z^2) + 3/(4z^4))
    const double inv_z = 1.0 / z;
    const double inv_z2 = inv_z * inv_z;
    const double series = 1.0 - 0.5 * inv_z2 + 0.75 * inv_z2 * inv_z2;
    return (inv_z / std::sqrt(kPi)) * series;
}

double eval_emg_point(double t, const GcM4EmgPeakInput& p) noexcept {
    if (p.peak_area_signal_s == 0.0) {
        return 0.0;
    }
    const double dt = t - p.retention_time_s;
    const double u = dt / p.sigma_s;

    // Exact Gaussian degeneration when tau -> 0
    if (p.tau_s <= 1e-12 * p.sigma_s) {
        const double h = p.peak_area_signal_s / (p.sigma_s * kSqrtTwoPi);
        return h * std::exp(-0.5 * u * u);
    }

    const double z = ((p.sigma_s / p.tau_s) - u) / kSqrtTwo;
    const double gauss_env = std::exp(-0.5 * u * u);
    const double val = (p.peak_area_signal_s / (2.0 * p.tau_s)) * gauss_env * stable_erfcx(z);
    return std::isfinite(val) && val > 0.0 ? val : 0.0;
}

int analyze_single_peak(const GcM4EmgPeakInput& p, GcM4PeakAnalysis& out) noexcept {
    if (!std::isfinite(p.retention_time_s) ||
        !std::isfinite(p.sigma_s) ||
        !std::isfinite(p.tau_s) ||
        !std::isfinite(p.peak_area_signal_s)) {
        return GC_ERR_INVALID_NUM;
    }
    if (p.retention_time_s < 0.0 || p.sigma_s <= 0.0 || p.tau_s < 0.0 || p.peak_area_signal_s < 0.0) {
        return GC_ERR_OUT_OF_RANGE;
    }

    const double var_mu2 = p.sigma_s * p.sigma_s + p.tau_s * p.tau_s;
    const double sigma_eff = std::sqrt(var_mu2);
    const double ratio = p.tau_s / sigma_eff;
    const double skew = 2.0 * ratio * ratio * ratio;

    // Locate peak apex on [tR, tR + min(tau, 3*sigma)] via golden-section search.
    double t_apex = p.retention_time_s;
    double y_apex = eval_emg_point(t_apex, p);

    if (p.tau_s > 1e-12 * p.sigma_s && p.peak_area_signal_s > 0.0) {
        double a = p.retention_time_s;
        double b = p.retention_time_s + (p.tau_s < 4.0 * p.sigma_s ? p.tau_s : 4.0 * p.sigma_s);
        const double inv_phi = 0.6180339887498948482;
        double c = b - inv_phi * (b - a);
        double d = a + inv_phi * (b - a);
        double fc = eval_emg_point(c, p);
        double fd = eval_emg_point(d, p);
        for (int iter = 0; iter < 80; ++iter) {
            if (fc > fd) {
                b = d;
                d = c;
                fd = fc;
                c = b - inv_phi * (b - a);
                fc = eval_emg_point(c, p);
            } else {
                a = c;
                c = d;
                fc = fd;
                d = a + inv_phi * (b - a);
                fd = eval_emg_point(d, p);
            }
        }
        t_apex = 0.5 * (a + b);
        y_apex = eval_emg_point(t_apex, p);
    }

    double as_10 = 1.0;
    double tf_10 = 1.0;

    if (p.peak_area_signal_s > 0.0 && y_apex > 0.0) {
        const double target_10 = 0.10 * y_apex;

        // Left crossing at 10% height
        double lo_l = p.retention_time_s - 10.0 * sigma_eff;
        double hi_l = t_apex;
        for (int iter = 0; iter < 80; ++iter) {
            const double mid = 0.5 * (lo_l + hi_l);
            if (eval_emg_point(mid, p) < target_10) {
                lo_l = mid;
            } else {
                hi_l = mid;
            }
        }
        const double t_left = 0.5 * (lo_l + hi_l);

        // Right crossing at 10% height
        double lo_r = t_apex;
        double hi_r = t_apex + 15.0 * (p.sigma_s + p.tau_s);
        for (int iter = 0; iter < 80; ++iter) {
            const double mid = 0.5 * (lo_r + hi_r);
            if (eval_emg_point(mid, p) > target_10) {
                lo_r = mid;
            } else {
                hi_r = mid;
            }
        }
        const double t_right = 0.5 * (lo_r + hi_r);

        const double a10 = t_apex - t_left;
        const double b10 = t_right - t_apex;
        if (a10 > 0.0 && b10 > 0.0) {
            as_10 = b10 / a10;
            tf_10 = (a10 + b10) / (2.0 * a10);
        }
    }

    out.area_m0_signal_s = p.peak_area_signal_s;
    out.mean_time_m1_s = p.retention_time_s + p.tau_s;
    out.variance_mu2_s2 = var_mu2;
    out.effective_sigma_s = sigma_eff;
    out.skewness = skew;
    out.apex_time_s = t_apex;
    out.apex_height_signal = y_apex;
    out.asymmetry_factor_as = as_10;
    out.tailing_factor_tf = tf_10;
    return GC_OK;
}

} // namespace

extern "C" {

GC_ENGINE_API int gc_m4_analyze_peak(
    const GcM4EmgPeakInput* peak,
    GcM4PeakAnalysis* out_analysis
) noexcept {
    try {
        if (peak == nullptr || out_analysis == nullptr) {
            return GC_ERR_NULL_PTR;
        }
        return analyze_single_peak(*peak, *out_analysis);
    } catch (...) {
        return GC_ERR_INTERNAL;
    }
}

GC_ENGINE_API int gc_m4_generate_chromatogram(
    const GcM1Config* cfg,
    const GcM4EmgPeakInput* peaks,
    size_t num_peaks,
    double* out_time_s,
    double* out_signal,
    size_t num_points,
    GcM4PeakAnalysis* out_analyses
) noexcept {
    try {
        if (cfg == nullptr || peaks == nullptr || out_time_s == nullptr || out_signal == nullptr) {
            return GC_ERR_NULL_PTR;
        }
        if (num_peaks == 0 || num_points == 0) {
            return GC_ERR_ZERO_LENGTH;
        }
        if (!std::isfinite(cfg->start_time_s) ||
            !std::isfinite(cfg->end_time_s) ||
            !std::isfinite(cfg->sample_interval_s) ||
            !std::isfinite(cfg->baseline_signal) ||
            !std::isfinite(cfg->noise_stddev_signal)) {
            return GC_ERR_INVALID_NUM;
        }
        if (cfg->sample_interval_s <= 0.0 ||
            cfg->end_time_s <= cfg->start_time_s ||
            cfg->noise_stddev_signal < 0.0) {
            return GC_ERR_OUT_OF_RANGE;
        }

        const double span = cfg->end_time_s - cfg->start_time_s;
        const double steps_f = std::floor((span / cfg->sample_interval_s) + 1e-9);
        if (!std::isfinite(steps_f) || steps_f < 1.0 || steps_f + 1.0 > static_cast<double>(kMaxPoints)) {
            return GC_ERR_OUT_OF_RANGE;
        }
        const size_t required = static_cast<size_t>(steps_f) + 1;
        if (num_points != required) {
            return GC_ERR_OUT_OF_RANGE;
        }

        // Validate all peaks and enforce dt <= sigma_eff / 5.0
        for (size_t p = 0; p < num_peaks; ++p) {
            GcM4PeakAnalysis a{};
            const int rc = analyze_single_peak(peaks[p], a);
            if (rc != GC_OK) {
                return rc;
            }
            const double max_dt = (a.effective_sigma_s / 5.0) * (1.0 + 1e-12);
            if (cfg->sample_interval_s > max_dt) {
                return GC_ERR_SAMPLE_INTERVAL_TOO_COARSE;
            }
            if (out_analyses != nullptr) {
                out_analyses[p] = a;
            }
        }

        for (size_t i = 0; i < num_points; ++i) {
            out_time_s[i] = cfg->start_time_s + static_cast<double>(i) * cfg->sample_interval_s;
            out_signal[i] = cfg->baseline_signal;
        }

        for (size_t p = 0; p < num_peaks; ++p) {
            for (size_t i = 0; i < num_points; ++i) {
                out_signal[i] += eval_emg_point(out_time_s[i], peaks[p]);
            }
        }

        if (cfg->noise_stddev_signal > 0.0) {
            uint64_t rng_state = cfg->random_seed;
            size_t i = 0;
            while (i < num_points) {
                const double u1 = next_uniform_open01(rng_state);
                const double u2 = next_uniform_open01(rng_state);
                const double r = std::sqrt(-2.0 * std::log(u1));
                const double theta = kTwoPi * u2;
                out_signal[i] += cfg->noise_stddev_signal * (r * std::cos(theta));
                ++i;
                if (i < num_points) {
                    out_signal[i] += cfg->noise_stddev_signal * (r * std::sin(theta));
                    ++i;
                }
            }
        }

        return GC_OK;
    } catch (...) {
        return GC_ERR_INTERNAL;
    }
}

}
