#include "gc_engine/m0.h"

#include <cmath>

namespace {

constexpr double kSqrtTwoPi = 2.506628274631000502415765284811;
constexpr double kWhFactor = 2.355;

bool is_finite_all(const GcM0ColumnInput& in) noexcept {
    return std::isfinite(in.column_length_m) &&
           std::isfinite(in.linear_velocity_m_s) &&
           std::isfinite(in.van_deemter_a_m) &&
           std::isfinite(in.van_deemter_b_m2_s) &&
           std::isfinite(in.van_deemter_c_s) &&
           std::isfinite(in.capacity_factor) &&
           std::isfinite(in.peak_area_signal_s) &&
           std::isfinite(in.sample_interval_s);
}

bool is_finite_result(const GcM0ColumnResult& out) noexcept {
    return std::isfinite(out.plate_height_m) &&
           std::isfinite(out.plate_number) &&
           std::isfinite(out.optimal_velocity_m_s) &&
           std::isfinite(out.min_plate_height_m) &&
           std::isfinite(out.dead_time_s) &&
           std::isfinite(out.retention_time_s) &&
           std::isfinite(out.sigma_s) &&
           std::isfinite(out.peak_width_base_s) &&
           std::isfinite(out.peak_width_half_s) &&
           std::isfinite(out.peak_height_signal);
}

} // namespace

extern "C" {

GC_ENGINE_API int gc_m0_compute_column(
    const GcM0ColumnInput* in,
    GcM0ColumnResult* out
) noexcept {
    try {
        if (in == nullptr || out == nullptr) {
            return GC_ERR_NULL_PTR;
        }
        if (!is_finite_all(*in)) {
            return GC_ERR_INVALID_NUM;
        }

        // Strict physical domain validation (SI units).
        if (in->column_length_m <= 0.0 ||
            in->linear_velocity_m_s <= 0.0 ||
            in->van_deemter_a_m < 0.0 ||
            in->van_deemter_b_m2_s <= 0.0 ||
            in->van_deemter_c_s <= 0.0 ||
            in->capacity_factor < 0.0 ||
            in->peak_area_signal_s < 0.0 ||
            in->sample_interval_s <= 0.0) {
            return GC_ERR_OUT_OF_RANGE;
        }

        if (in->flow_mode != GC_FLOW_MODE_CONSTANT_FLOW &&
            in->flow_mode != GC_FLOW_MODE_CONSTANT_PRESSURE) {
            return GC_ERR_OUT_OF_RANGE;
        }

        const double L = in->column_length_m;
        const double u = in->linear_velocity_m_s;
        const double A = in->van_deemter_a_m;
        const double B = in->van_deemter_b_m2_s;
        const double C = in->van_deemter_c_s;
        const double k_prime = in->capacity_factor;
        const double A_i = in->peak_area_signal_s;

        // Isothermal Van Deemter equation: H = A + B/u + C*u
        const double H = A + (B / u) + (C * u);
        if (!std::isfinite(H) || H <= 0.0) {
            return GC_ERR_INVALID_NUM;
        }

        // Theoretical plate number: N = L / H
        const double N = L / H;
        if (!std::isfinite(N) || N <= 0.0) {
            return GC_ERR_INVALID_NUM;
        }

        // Optimal linear velocity and minimum plate height
        const double u_opt = std::sqrt(B / C);
        const double H_min = A + 2.0 * std::sqrt(B * C);

        // Simplified isothermal dead time tM = L / u
        // (James-Martin compressibility factor j correction is deferred to P4)
        const double tM = L / u;

        // Descriptive retention time: tR = tM * (1 + k')
        const double tR = tM * (1.0 + k_prime);

        // Gaussian peak width relations:
        //   N = 16 * (tR / wb)^2  =>  wb = 4 * tR / sqrt(N)  =>  sigma = tR / sqrt(N)
        //   wb = 4 * sigma,  wh = 2.355 * sigma
        const double sigma = tR / std::sqrt(N);
        if (!std::isfinite(sigma) || sigma <= 0.0) {
            return GC_ERR_INVALID_NUM;
        }
        const double wb = 4.0 * sigma;
        const double wh = kWhFactor * sigma;

        // Gaussian apex height from peak area A_i:
        //   c_i(t) = A_i / (sigma * sqrt(2*pi)) * exp(-(t - tR)^2 / (2*sigma^2))
        const double peak_height = A_i / (sigma * kSqrtTwoPi);

        GcM0ColumnResult res{};
        res.plate_height_m = H;
        res.plate_number = N;
        res.optimal_velocity_m_s = u_opt;
        res.min_plate_height_m = H_min;
        res.dead_time_s = tM;
        res.retention_time_s = tR;
        res.sigma_s = sigma;
        res.peak_width_base_s = wb;
        res.peak_width_half_s = wh;
        res.peak_height_signal = peak_height;

        if (!is_finite_result(res)) {
            return GC_ERR_INVALID_NUM;
        }

        *out = res;
        return GC_OK;
    } catch (...) {
        return GC_ERR_INTERNAL;
    }
}

GC_ENGINE_API int gc_m0_compute_resolution(
    const GcM0ResolutionInput* in,
    double* out_resolution
) noexcept {
    try {
        if (in == nullptr || out_resolution == nullptr) {
            return GC_ERR_NULL_PTR;
        }
        if (!std::isfinite(in->retention_time_1_s) ||
            !std::isfinite(in->peak_width_base_1_s) ||
            !std::isfinite(in->retention_time_2_s) ||
            !std::isfinite(in->peak_width_base_2_s)) {
            return GC_ERR_INVALID_NUM;
        }
        if (in->retention_time_1_s <= 0.0 ||
            in->peak_width_base_1_s <= 0.0 ||
            in->retention_time_2_s <= 0.0 ||
            in->peak_width_base_2_s <= 0.0) {
            return GC_ERR_OUT_OF_RANGE;
        }

        const double denom = in->peak_width_base_1_s + in->peak_width_base_2_s;
        if (!std::isfinite(denom) || denom <= 0.0) {
            return GC_ERR_INVALID_NUM;
        }

        const double rs = 2.0 * std::fabs(in->retention_time_2_s - in->retention_time_1_s) / denom;
        if (!std::isfinite(rs)) {
            return GC_ERR_INVALID_NUM;
        }

        *out_resolution = rs;
        return GC_OK;
    } catch (...) {
        return GC_ERR_INTERNAL;
    }
}

}
