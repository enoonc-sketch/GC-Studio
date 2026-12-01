#include "gc_engine/tp.h"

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

    // 1. Zero-ramp program degenerates to isothermal: tM = 100 s, k' = 0.5 -> tR = 150 s
    {
        GcTpSimulationInput in{};
        in.column_length_m = 30.0;
        in.inner_diameter_m = 2.5e-4;
        in.inlet_pressure_pa = 101325.0;
        in.outlet_pressure_pa = 101325.0;
        in.ref_temp_k = 373.15;
        in.ref_viscosity_pa_s = 2.30e-5;
        in.ref_outlet_velocity_m_s = 0.30;
        in.ref_golay_b_m2_s = 4.5e-5;
        in.ref_golay_c_s = 5.0e-4;
        in.integration_step_s = 0.05;
        in.vth = GcTpVanTHoffParams{373.15, 0.5, 0.0, 1, 0};

        in.program.initial_temp_k = 373.15;
        in.program.initial_hold_s = 100.0;
        in.program.num_ramps = 1;
        in.program.ramps[0] = GcTpRampSegment{0.0, 373.15};
        in.program.final_hold_s = 300.0;

        GcTpSimulationResult res{};
        if (gc_tp_simulate_peak(&in, &res) != GC_OK) {
            std::cerr << "FAIL: isothermal zero-ramp case failed\n";
            return 1;
        }
        ok &= check_rel("iso_tR", res.retention_time_s, 150.0, 1e-9);
        ok &= check_rel("iso_j", res.compressibility_j, 1.0, 1e-12);
    }

    // 2. Single linear ramp reference case:
    //    T0 = 353.15 K, hold1 = 60 s, ramp = 10 K/min to 413.15 K (360 s), hold2 = 240 s (total 660 s)
    //    Pi = 151987.5 Pa, Po = 101325 Pa, eta_ref = 2.30e-5 Pa*s @ 373.15 K, k'_ref = 1.0 @ 373.15 K, dH = 25000 J/mol
    //    Independent Python RK4 reference: tR = 462.931253536265 s
    {
        GcTpSimulationInput in{};
        in.column_length_m = 30.0;
        in.inner_diameter_m = 2.5e-4;
        in.inlet_pressure_pa = 151987.5;
        in.outlet_pressure_pa = 101325.0;
        in.ref_temp_k = 373.15;
        in.ref_viscosity_pa_s = 2.30e-5;
        in.ref_outlet_velocity_m_s = 0.30;
        in.ref_golay_b_m2_s = 4.5e-5;
        in.ref_golay_c_s = 5.0e-4;
        in.integration_step_s = 0.01;
        in.vth = GcTpVanTHoffParams{373.15, 1.0, 25000.0, 1, 0};

        in.program.initial_temp_k = 353.15;
        in.program.initial_hold_s = 60.0;
        in.program.num_ramps = 1;
        in.program.ramps[0] = GcTpRampSegment{10.0, 413.15};
        in.program.final_hold_s = 240.0;

        double dur = 0.0;
        if (gc_tp_total_duration(&in.program, &dur) != GC_OK) {
            std::cerr << "FAIL: gc_tp_total_duration failed\n";
            return 1;
        }
        ok &= check_rel("prog_dur", dur, 660.0, 1e-12);

        GcTpSimulationResult res{};
        if (gc_tp_simulate_peak(&in, &res) != GC_OK) {
            std::cerr << "FAIL: linear ramp simulate_peak failed\n";
            return 1;
        }
        ok &= check_rel("ramp_tR_vs_python", res.retention_time_s, 462.931253536265, 1e-3);
        if (res.sigma_s <= 0.0 || res.plate_number <= 0.0) {
            std::cerr << "FAIL: invalid sigma or N\n";
            ok = false;
        }
    }

    // 3. Boundary & invalid input rejections
    {
        GcTpProgram bad_prog{};
        bad_prog.initial_temp_k = 373.15;
        bad_prog.initial_hold_s = 10.0;
        bad_prog.num_ramps = 1;
        bad_prog.ramps[0] = GcTpRampSegment{-5.0, 400.0}; // negative ramp rate
        double dur = 0.0;
        if (gc_tp_total_duration(&bad_prog, &dur) != GC_ERR_OUT_OF_RANGE) {
            std::cerr << "FAIL: negative ramp rate not rejected\n";
            ok = false;
        }

        bad_prog.ramps[0] = GcTpRampSegment{5.0, 350.0}; // target < initial temp
        if (gc_tp_total_duration(&bad_prog, &dur) != GC_ERR_OUT_OF_RANGE) {
            std::cerr << "FAIL: target temp < current temp not rejected\n";
            ok = false;
        }

        // Missing van 't Hoff parameters
        GcTpVanTHoffParams missing_vth{373.15, 1.0, 20000.0, 0, 0};
        double kp = 0.0;
        if (gc_tp_van_t_hoff(&missing_vth, 383.15, &kp) != GC_ERR_OUT_OF_RANGE) {
            std::cerr << "FAIL: missing van 't Hoff params not rejected\n";
            ok = false;
        }
    }

    if (!ok) {
        return 1;
    }
    std::cout << "PASS: gc_engine_tp_test\n";
    return 0;
}
