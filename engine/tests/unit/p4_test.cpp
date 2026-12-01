#include "gc_engine/p4.h"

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
    bool ok = true;

    // Reference Case 1: Capillary column L=30m, dc=0.25mm, eta=2.30e-5 Pa*s, Pi=202650 Pa, Po=101325 Pa
    //   P = 2.0, j = 9/14 = 0.6428571428571429
    //   u0 = 0.43021824048913043 m/s, u_bar = 0.27656886888586957 m/s
    //   tM = 108.4720782959125 s, k' = 2.5 -> tR' = 271.18019573978125 s, tR = 379.6522740356937 s
    {
        GcP4PressureDropInput pd_inv{};
        pd_inv.column_length_m = 30.0;
        pd_inv.inner_diameter_m = 2.5e-4;
        pd_inv.viscosity_pa_s = 2.30e-5;
        pd_inv.inlet_pressure_pa = 202650.0;
        pd_inv.outlet_pressure_pa = 101325.0;
        pd_inv.mode = GC_P4_PRESSURE_INVERSE;

        GcP4PressureDropResult pd_res{};
        if (gc_p4_pressure_drop(&pd_inv, &pd_res) != GC_OK) {
            std::cerr << "FAIL: gc_p4_pressure_drop inverse failed\n";
            return 1;
        }
        ok &= check_rel("inv_dp", pd_res.pressure_drop_pa, 101325.0, 1e-12);
        ok &= check_rel("inv_j", pd_res.compressibility_j, 9.0 / 14.0, 1e-12);
        ok &= check_rel("inv_u0", pd_res.outlet_velocity_m_s, 0.43021824048913043, 1e-12);
        ok &= check_rel("inv_u_bar", pd_res.avg_velocity_m_s, 0.27656886888586957, 1e-12);

        // Forward incompressible pressure drop for u_bar = 0.30 m/s -> Delta_p = 105984.0 Pa
        GcP4PressureDropInput pd_fwd{};
        pd_fwd.column_length_m = 30.0;
        pd_fwd.inner_diameter_m = 2.5e-4;
        pd_fwd.viscosity_pa_s = 2.30e-5;
        pd_fwd.avg_velocity_m_s = 0.30;
        pd_fwd.outlet_pressure_pa = 101325.0;
        pd_fwd.mode = GC_P4_PRESSURE_FORWARD;

        GcP4PressureDropResult fwd_res{};
        if (gc_p4_pressure_drop(&pd_fwd, &fwd_res) != GC_OK) {
            std::cerr << "FAIL: gc_p4_pressure_drop forward failed\n";
            return 1;
        }
        ok &= check_rel("fwd_dp", fwd_res.pressure_drop_pa, 105984.0, 1e-12);

        // James-Martin + Corrected retention time using u0 from inverse model
        GcP4RetentionInput ret_in{};
        ret_in.column_length_m = 30.0;
        ret_in.inlet_pressure_pa = 202650.0;
        ret_in.outlet_pressure_pa = 101325.0;
        ret_in.outlet_velocity_m_s = pd_res.outlet_velocity_m_s;
        ret_in.capacity_factor = 2.5;

        GcP4RetentionResult ret_res{};
        if (gc_p4_retention_corrected(&ret_in, &ret_res) != GC_OK) {
            std::cerr << "FAIL: gc_p4_retention_corrected failed\n";
            return 1;
        }
        ok &= check_rel("ret_tM", ret_res.corrected_dead_time_s, 108.4720782959125, 1e-12);
        ok &= check_rel("ret_tR_prime", ret_res.adjusted_retention_s, 271.18019573978125, 1e-12);
        ok &= check_rel("ret_tR", ret_res.retention_time_s, 379.6522740356937, 1e-12);
    }

    // Reference Case 2: Isothermal Kovats forward & inverse round-trip + LRI inverse
    {
        // Forward: n=10, tR'(10)=100.0 s, tR'(11)=200.0 s, tR'(x)=100*sqrt(2) -> I = 1050.0
        const double orig_tr_prime = 100.0 * std::sqrt(2.0);
        GcP4KovatsInput k_in{10, 0, 100.0, 200.0, orig_tr_prime};
        double idx = 0.0;
        if (gc_p4_kovats_index(&k_in, &idx) != GC_OK) {
            std::cerr << "FAIL: gc_p4_kovats_index failed\n";
            return 1;
        }
        ok &= check_rel("kovats_I", idx, 1050.0, 1e-12);

        // Inverse: I=1050.0, tR'(10)=100.0, tR'(11)=200.0, tM=60.0 -> tR'=141.4213562373095, tR=201.4213562373095
        GcP4KovatsInvertInput inv_in{10, 0, idx, 100.0, 200.0, 60.0};
        GcP4KovatsInvertResult inv_out{};
        if (gc_p4_kovats_invert(&inv_in, &inv_out) != GC_OK) {
            std::cerr << "FAIL: gc_p4_kovats_invert failed\n";
            return 1;
        }
        ok &= check_rel("kovats_inv_f", inv_out.interpolation_fraction, 0.5, 1e-12);
        ok &= check_rel("kovats_inv_roundtrip_tR_prime", inv_out.adjusted_tr_target_s, orig_tr_prime, 1e-12);
        ok &= check_rel("kovats_inv_total_tR", inv_out.retention_time_s, 60.0 + orig_tr_prime, 1e-12);

        // Exact integer I = 1000.0 -> f = 0, tR'(x) = 100.0
        GcP4KovatsInvertInput inv_exact{10, 0, 1000.0, 100.0, 200.0, 60.0};
        GcP4KovatsInvertResult inv_exact_out{};
        if (gc_p4_kovats_invert(&inv_exact, &inv_exact_out) != GC_OK) {
            std::cerr << "FAIL: gc_p4_kovats_invert f=0 failed\n";
            return 1;
        }
        ok &= check_rel("kovats_inv_f0_tR_prime", inv_exact_out.adjusted_tr_target_s, 100.0, 1e-12);

        // Upper bracket I = 1100.0 -> f = 1, tR'(x) = 200.0
        GcP4KovatsInvertInput inv_upper{10, 0, 1100.0, 100.0, 200.0, 60.0};
        GcP4KovatsInvertResult inv_upper_out{};
        if (gc_p4_kovats_invert(&inv_upper, &inv_upper_out) != GC_OK) {
            std::cerr << "FAIL: gc_p4_kovats_invert f=1 failed\n";
            return 1;
        }
        ok &= check_rel("kovats_inv_f1_tR_prime", inv_upper_out.adjusted_tr_target_s, 200.0, 1e-12);

        // Programmed LRI inverse: n=10, tR(10)=300.0 s, tR(11)=360.0 s, I^T=1025.0 -> f=0.25 -> tR=315.0 s
        GcP4LriInvertInput lri_in{10, 0, 1025.0, 300.0, 360.0};
        double lri_tr = 0.0;
        if (gc_p4_lri_invert(&lri_in, &lri_tr) != GC_OK) {
            std::cerr << "FAIL: gc_p4_lri_invert failed\n";
            return 1;
        }
        ok &= check_rel("lri_inv_tR", lri_tr, 315.0, 1e-12);
    }

    // P = 1 (Pi == Po) boundary verification: j = 1, tM = L / u0, inverse Delta_p = 0
    {
        GcP4JamesMartinInput eq_jm{30.0, 101325.0, 101325.0, 0.30};
        GcP4JamesMartinResult eq_out{};
        if (gc_p4_james_martin(&eq_jm, &eq_out) != GC_OK) {
            std::cerr << "FAIL: Pi == Po should succeed in gc_p4_james_martin\n";
            ok = false;
        } else {
            ok &= check_rel("p1_P", eq_out.pressure_ratio, 1.0, 1e-12);
            ok &= check_rel("p1_j", eq_out.compressibility_j, 1.0, 1e-12);
            ok &= check_rel("p1_u_bar", eq_out.avg_velocity_m_s, 0.30, 1e-12);
            ok &= check_rel("p1_tM", eq_out.corrected_dead_time_s, 100.0, 1e-12);
        }

        GcP4RetentionInput eq_ret{30.0, 101325.0, 101325.0, 0.30, 2.0};
        GcP4RetentionResult eq_ret_out{};
        if (gc_p4_retention_corrected(&eq_ret, &eq_ret_out) != GC_OK) {
            std::cerr << "FAIL: Pi == Po should succeed in gc_p4_retention_corrected\n";
            ok = false;
        } else {
            ok &= check_rel("p1_ret_j", eq_ret_out.compressibility_j, 1.0, 1e-12);
            ok &= check_rel("p1_ret_tM", eq_ret_out.corrected_dead_time_s, 100.0, 1e-12);
            ok &= check_rel("p1_ret_tR", eq_ret_out.retention_time_s, 300.0, 1e-12);
        }

        GcP4PressureDropInput eq_pd{};
        eq_pd.column_length_m = 30.0;
        eq_pd.inner_diameter_m = 2.5e-4;
        eq_pd.viscosity_pa_s = 2.30e-5;
        eq_pd.inlet_pressure_pa = 101325.0;
        eq_pd.outlet_pressure_pa = 101325.0;
        eq_pd.mode = GC_P4_PRESSURE_INVERSE;

        GcP4PressureDropResult eq_pd_out{};
        if (gc_p4_pressure_drop(&eq_pd, &eq_pd_out) != GC_OK) {
            std::cerr << "FAIL: Pi == Po should succeed in gc_p4_pressure_drop inverse\n";
            ok = false;
        } else {
            ok &= check_rel("p1_pd_dp", eq_pd_out.pressure_drop_pa, 0.0, 1e-12);
            ok &= check_rel("p1_pd_j", eq_pd_out.compressibility_j, 1.0, 1e-12);
            ok &= check_rel("p1_pd_u_bar", eq_pd_out.avg_velocity_m_s, 0.0, 1e-12);
        }
    }

    // Invalid input rejection tests (including P4.1 guards and P4.5 Kovats/LRI inversion bounds)
    {
        GcP4JamesMartinInput bad_jm{30.0, 90000.0, 101325.0, 0.3}; // Pi < Po rejected
        GcP4JamesMartinResult jm_out{};
        if (gc_p4_james_martin(&bad_jm, &jm_out) != GC_ERR_OUT_OF_RANGE) {
            std::cerr << "FAIL: Pi < Po not rejected\n";
            ok = false;
        }
        bad_jm.inlet_pressure_pa = std::numeric_limits<double>::quiet_NaN();
        if (gc_p4_james_martin(&bad_jm, &jm_out) != GC_ERR_INVALID_NUM) {
            std::cerr << "FAIL: NaN Pi not rejected\n";
            ok = false;
        }

        // Kovats forward out-of-bracket rejection
        GcP4KovatsInput bad_k{10, 0, 100.0, 200.0, 250.0};
        double idx = 0.0;
        if (gc_p4_kovats_index(&bad_k, &idx) != GC_ERR_OUT_OF_RANGE) {
            std::cerr << "FAIL: Kovats target above bracket not rejected\n";
            ok = false;
        }
        bad_k.adjusted_tr_target_s = 50.0;
        if (gc_p4_kovats_index(&bad_k, &idx) != GC_ERR_OUT_OF_RANGE) {
            std::cerr << "FAIL: Kovats target below bracket not rejected\n";
            ok = false;
        }
        bad_k.adjusted_tr_n_s = 0.0;
        if (gc_p4_kovats_index(&bad_k, &idx) != GC_ERR_OUT_OF_RANGE) {
            std::cerr << "FAIL: Kovats tR'(n) <= 0 not rejected\n";
            ok = false;
        }

        GcP4KovatsInvertInput bad_inv{10, 0, 99.0, 100.0, 200.0, 60.0}; // I < 100
        GcP4KovatsInvertResult inv_out{};
        if (gc_p4_kovats_invert(&bad_inv, &inv_out) != GC_ERR_OUT_OF_RANGE) {
            std::cerr << "FAIL: Kovats invert I < 100 not rejected\n";
            ok = false;
        }
        bad_inv.kovats_index = std::numeric_limits<double>::quiet_NaN();
        if (gc_p4_kovats_invert(&bad_inv, &inv_out) != GC_ERR_INVALID_NUM) {
            std::cerr << "FAIL: Kovats invert NaN not rejected\n";
            ok = false;
        }

        GcP4LriInvertInput bad_lri{10, 0, 1150.0, 300.0, 360.0}; // outside [1000, 1100]
        double lri_tr = 0.0;
        if (gc_p4_lri_invert(&bad_lri, &lri_tr) != GC_ERR_OUT_OF_RANGE) {
            std::cerr << "FAIL: LRI invert outside bracket not rejected\n";
            ok = false;
        }
    }

    if (!ok) {
        return 1;
    }
    std::cout << "PASS: gc_engine_p4_test (including P4.1 guards + P4.5 Kovats & LRI inversion)\n";
    return 0;
}
