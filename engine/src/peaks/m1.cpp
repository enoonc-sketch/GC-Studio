#include "gc_engine/m1.h"

#include <cmath>
#include <cstdint>

namespace {

constexpr double kPi = 3.1415926535897932384626433832795;
constexpr double kTwoPi = 2.0 * kPi;
constexpr double kSqrtTwoPi = 2.506628274631000502415765284811;
constexpr double kWhFactor = 2.355;
constexpr size_t kMaxPoints = 10000000;

// Deterministic SplitMix64 PRNG so noise is bit-reproducible across platforms/compilers.
uint64_t splitmix64_next(uint64_t& state) noexcept {
    uint64_t z = (state += 0x9e3779b97f4a7c15ULL);
    z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9ULL;
    z = (z ^ (z >> 27)) * 0x94d049bb133111ebULL;
    return z ^ (z >> 31);
}

// Uniform double strictly in (0, 1], guaranteeing finite std::log(u).
double next_uniform_open01(uint64_t& state) noexcept {
    const uint64_t bits = splitmix64_next(state) >> 11;
    return (static_cast<double>(bits) + 0.5) * (1.0 / 9007199254740992.0);
}

int validate_config_and_points(const GcM1Config& cfg, size_t& out_points) noexcept {
    if (!std::isfinite(cfg.start_time_s) ||
        !std::isfinite(cfg.end_time_s) ||
        !std::isfinite(cfg.sample_interval_s) ||
        !std::isfinite(cfg.baseline_signal) ||
        !std::isfinite(cfg.noise_stddev_signal)) {
        return GC_ERR_INVALID_NUM;
    }

    if (cfg.sample_interval_s <= 0.0 ||
        cfg.end_time_s <= cfg.start_time_s ||
        cfg.noise_stddev_signal < 0.0) {
        return GC_ERR_OUT_OF_RANGE;
    }

    const double span = cfg.end_time_s - cfg.start_time_s;
    const double steps_f = std::floor((span / cfg.sample_interval_s) + 1e-9);
    if (!std::isfinite(steps_f) || steps_f < 1.0) {
        return GC_ERR_OUT_OF_RANGE;
    }
    if (steps_f + 1.0 > static_cast<double>(kMaxPoints)) {
        return GC_ERR_OUT_OF_RANGE;
    }

    out_points = static_cast<size_t>(steps_f) + 1;
    return GC_OK;
}

int resolve_peak(const GcM1PeakInput& in, double dt, GcM1PeakMetrics& out) noexcept {
    if (!std::isfinite(in.retention_time_s) ||
        !std::isfinite(in.sigma_s) ||
        !std::isfinite(in.peak_area_signal_s) ||
        !std::isfinite(in.peak_height_signal)) {
        return GC_ERR_INVALID_NUM;
    }

    if (in.retention_time_s < 0.0 || in.sigma_s <= 0.0) {
        return GC_ERR_OUT_OF_RANGE;
    }

    // Sampling interval check: require dt <= sigma / 5 (at least 20 samples per wb = 4*sigma).
    const double max_dt = (in.sigma_s / 5.0) * (1.0 + 1e-12);
    if (dt > max_dt) {
        return GC_ERR_SAMPLE_INTERVAL_TOO_COARSE;
    }

    double area = 0.0;
    double height = 0.0;
    if (in.spec_mode == GC_PEAK_SPEC_AREA) {
        if (in.peak_area_signal_s < 0.0) {
            return GC_ERR_OUT_OF_RANGE;
        }
        area = in.peak_area_signal_s;
        height = area / (in.sigma_s * kSqrtTwoPi);
    } else if (in.spec_mode == GC_PEAK_SPEC_HEIGHT) {
        if (in.peak_height_signal < 0.0) {
            return GC_ERR_OUT_OF_RANGE;
        }
        height = in.peak_height_signal;
        area = height * in.sigma_s * kSqrtTwoPi;
    } else {
        return GC_ERR_OUT_OF_RANGE;
    }

    if (!std::isfinite(area) || !std::isfinite(height)) {
        return GC_ERR_INVALID_NUM;
    }

    out.retention_time_s = in.retention_time_s;
    out.sigma_s = in.sigma_s;
    out.peak_width_base_s = 4.0 * in.sigma_s;
    out.peak_width_half_s = kWhFactor * in.sigma_s;
    out.peak_area_signal_s = area;
    out.peak_height_signal = height;
    return GC_OK;
}

} // namespace

extern "C" {

GC_ENGINE_API int gc_m1_required_points(
    const GcM1Config* cfg,
    size_t* out_num_points
) noexcept {
    try {
        if (cfg == nullptr || out_num_points == nullptr) {
            return GC_ERR_NULL_PTR;
        }
        size_t n = 0;
        const int rc = validate_config_and_points(*cfg, n);
        if (rc != GC_OK) {
            return rc;
        }
        *out_num_points = n;
        return GC_OK;
    } catch (...) {
        return GC_ERR_INTERNAL;
    }
}

GC_ENGINE_API int gc_m1_generate_chromatogram(
    const GcM1Config* cfg,
    const GcM1PeakInput* peaks,
    size_t num_peaks,
    double* out_time_s,
    double* out_signal,
    size_t num_points,
    GcM1PeakMetrics* out_metrics
) noexcept {
    try {
        if (cfg == nullptr || peaks == nullptr || out_time_s == nullptr || out_signal == nullptr) {
            return GC_ERR_NULL_PTR;
        }
        if (num_peaks == 0 || num_points == 0) {
            return GC_ERR_ZERO_LENGTH;
        }

        size_t required = 0;
        const int cfg_rc = validate_config_and_points(*cfg, required);
        if (cfg_rc != GC_OK) {
            return cfg_rc;
        }
        if (num_points != required) {
            return GC_ERR_OUT_OF_RANGE;
        }

        // First pass: validate all peaks before writing to output buffers.
        for (size_t p = 0; p < num_peaks; ++p) {
            GcM1PeakMetrics m{};
            const int prc = resolve_peak(peaks[p], cfg->sample_interval_s, m);
            if (prc != GC_OK) {
                return prc;
            }
            if (out_metrics != nullptr) {
                out_metrics[p] = m;
            }
        }

        // Initialize time axis and baseline.
        for (size_t i = 0; i < num_points; ++i) {
            out_time_s[i] = cfg->start_time_s + static_cast<double>(i) * cfg->sample_interval_s;
            out_signal[i] = cfg->baseline_signal;
        }

        // Superpose Gaussian peaks linearly: y(t) = sum_p h_p * exp(-(t - tR_p)^2 / (2 * sigma_p^2)).
        for (size_t p = 0; p < num_peaks; ++p) {
            GcM1PeakMetrics m{};
            (void)resolve_peak(peaks[p], cfg->sample_interval_s, m);

            const double tR = m.retention_time_s;
            const double h = m.peak_height_signal;
            const double inv_two_sigma_sq = 1.0 / (2.0 * m.sigma_s * m.sigma_s);

            for (size_t i = 0; i < num_points; ++i) {
                const double dt = out_time_s[i] - tR;
                const double exponent = -(dt * dt) * inv_two_sigma_sq;
                out_signal[i] += h * std::exp(exponent);
            }
        }

        // Add deterministic Gaussian white noise if noise_stddev_signal > 0.
        if (cfg->noise_stddev_signal > 0.0) {
            uint64_t rng_state = cfg->random_seed;
            size_t i = 0;
            while (i < num_points) {
                const double u1 = next_uniform_open01(rng_state);
                const double u2 = next_uniform_open01(rng_state);
                const double r = std::sqrt(-2.0 * std::log(u1));
                const double theta = kTwoPi * u2;
                const double z0 = r * std::cos(theta);
                const double z1 = r * std::sin(theta);

                out_signal[i] += cfg->noise_stddev_signal * z0;
                ++i;
                if (i < num_points) {
                    out_signal[i] += cfg->noise_stddev_signal * z1;
                    ++i;
                }
            }
        }

        for (size_t i = 0; i < num_points; ++i) {
            if (!std::isfinite(out_time_s[i]) || !std::isfinite(out_signal[i])) {
                return GC_ERR_INVALID_NUM;
            }
        }

        return GC_OK;
    } catch (...) {
        return GC_ERR_INTERNAL;
    }
}

GC_ENGINE_API int gc_m1_integrate_trapezoid(
    const double* time_s,
    const double* signal,
    size_t num_points,
    double* out_area_signal_s
) noexcept {
    try {
        if (time_s == nullptr || signal == nullptr || out_area_signal_s == nullptr) {
            return GC_ERR_NULL_PTR;
        }
        if (num_points < 2) {
            return GC_ERR_OUT_OF_RANGE;
        }

        double area = 0.0;
        for (size_t i = 0; i < num_points; ++i) {
            if (!std::isfinite(time_s[i]) || !std::isfinite(signal[i])) {
                return GC_ERR_INVALID_NUM;
            }
            if (i > 0) {
                const double dt = time_s[i] - time_s[i - 1];
                if (dt <= 0.0) {
                    return GC_ERR_OUT_OF_RANGE;
                }
                area += 0.5 * (signal[i - 1] + signal[i]) * dt;
            }
        }
        if (!std::isfinite(area)) {
            return GC_ERR_INVALID_NUM;
        }

        *out_area_signal_s = area;
        return GC_OK;
    } catch (...) {
        return GC_ERR_INTERNAL;
    }
}

}
