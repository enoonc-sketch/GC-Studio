#include "gc_engine/array.h"
#include "gc_engine/version.h"

#include <chrono>
#include <cmath>
#include <cstring>
#include <iostream>
#include <limits>
#include <vector>

int main() {
    // 1. Verify gc_version_copy
    char ver_buf[64] = {0};
    if (gc_version_copy(ver_buf, sizeof(ver_buf)) != GC_OK) {
        std::cerr << "FAIL: gc_version_copy returned non-zero\n";
        return 1;
    }
    if (std::strcmp(ver_buf, gc_version()) != 0) {
        std::cerr << "FAIL: gc_version_copy mismatch: " << ver_buf << "\n";
        return 1;
    }

    // 2. Verify error codes for null pointer, zero length, NaN, Inf
    double sample_in[2] = {1.0, 2.0};
    double sample_out[2] = {0.0, 0.0};
    if (gc_process_array(nullptr, 2, sample_out) != GC_ERR_NULL_PTR) {
        std::cerr << "FAIL: expected GC_ERR_NULL_PTR for null in\n";
        return 1;
    }
    if (gc_process_array(sample_in, 2, nullptr) != GC_ERR_NULL_PTR) {
        std::cerr << "FAIL: expected GC_ERR_NULL_PTR for null out\n";
        return 1;
    }
    if (gc_process_array(sample_in, 0, sample_out) != GC_ERR_ZERO_LENGTH) {
        std::cerr << "FAIL: expected GC_ERR_ZERO_LENGTH for n=0\n";
        return 1;
    }

    sample_in[1] = std::numeric_limits<double>::quiet_NaN();
    if (gc_process_array(sample_in, 2, sample_out) != GC_ERR_INVALID_NUM) {
        std::cerr << "FAIL: expected GC_ERR_INVALID_NUM for NaN\n";
        return 1;
    }
    sample_in[1] = std::numeric_limits<double>::infinity();
    if (gc_process_array(sample_in, 2, sample_out) != GC_ERR_INVALID_NUM) {
        std::cerr << "FAIL: expected GC_ERR_INVALID_NUM for Inf\n";
        return 1;
    }

    // 3. 100,000-point round-trip verification + timing
    constexpr size_t N = 100000;
    std::vector<double> in(N);
    std::vector<double> out(N, 0.0);
    for (size_t i = 0; i < N; ++i) {
        in[i] = static_cast<double>(i) * 0.001 - 50.0;
    }

    const auto t0 = std::chrono::steady_clock::now();
    const int rc = gc_process_array(in.data(), N, out.data());
    const auto t1 = std::chrono::steady_clock::now();

    if (rc != GC_OK) {
        std::cerr << "FAIL: gc_process_array(100000) returned " << rc << "\n";
        return 1;
    }

    for (size_t i = 0; i < N; ++i) {
        const double expected = in[i] * 1.5 + 0.25;
        if (std::fabs(out[i] - expected) > 1e-12) {
            std::cerr << "FAIL: mismatch at index " << i
                      << " got=" << out[i] << " expected=" << expected << "\n";
            return 1;
        }
    }

    const double elapsed_ms = std::chrono::duration<double, std::milli>(t1 - t0).count();
    std::cout << "PASS: gc_engine_spike_test version=" << ver_buf
              << " n=" << N
              << " elapsed_ms=" << elapsed_ms
              << " buffer_bytes=" << (N * sizeof(double) * 2) << "\n";
    return 0;
}
