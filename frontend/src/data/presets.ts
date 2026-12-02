import type { SimulationInput } from '../types/gc';

// Carrier mass flow derived via m_dot = rho(T) * u * A at Po = 101325 Pa, He M = 0.0040026 kg/mol,
// R = 8.314462618 J/(mol*K), A = pi*(dc/2)^2. Capillary Golay model has A = 0 (open tubular).
// Sampling interval dt satisfies dt <= sigma/5 with >= 20% margin across all components at A = 0.
export interface PresetScenario {
  id: string;
  name: string;
  summary: string;
  basis_note: string;
  preferred_column_id: string;
  input: SimulationInput;
}

export const PRESET_SCENARIOS: PresetScenario[] = [
  {
    id: 'fast-screen-short-high-flow',
    name: '快筛：短柱高流速',
    summary: '15 m × 0.25 mm 短柱 (col-31) + 45 cm/s 线速度，加快出峰并缩短分析时间。',
    basis_note: '对应种子库 col-31（15 m DB-5）；He 在 393.15 K、101325 Pa 下密度约 0.12403 kg/m³，m_dot ≈ 2.740e-9 kg/s；Golay A = 0；dt = 0.025 s（sigma/5 ≈ 0.04865 s，裕量 ~48.6%）。',
    preferred_column_id: 'col-31',
    input: {
      column: {
        column_length_m: 15.0,
        inner_diameter_m: 0.00025,
        linear_velocity_m_s: 0.45,
        van_deemter_a_m: 0.0,
        van_deemter_b_m2_s: 4.93e-5,
        van_deemter_c_s: 4.5e-4,
        flow_mode: 1,
      },
      carrier: {
        name: 'He',
        molar_mass_kg_mol: 0.0040026,
        thermal_cond_w_m_k: 0.15,
        carrier_mass_flow_kg_s: 2.740e-9,
        temperature_mode: 'isothermal',
        column_temperature_k: 393.15,
      },
      components: [
        {
          name: '正戊烷 (n-Pentane)',
          capacity_factor: 0.6,
          peak_area_mole_fraction_s: 0.02,
          molar_mass_kg_mol: 0.07215,
          thermal_cond_w_m_k: 0.015,
          effective_carbon_number: 5.0,
        },
        {
          name: '正己烷 (n-Hexane)',
          capacity_factor: 1.3,
          peak_area_mole_fraction_s: 0.02,
          molar_mass_kg_mol: 0.08618,
          thermal_cond_w_m_k: 0.014,
          effective_carbon_number: 6.0,
        },
      ],
      sampling: {
        start_time_s: 0.0,
        end_time_s: 120.0,
        sample_interval_s: 0.025,
        noise_stddev_signal: 0.0,
        random_seed: 42,
      },
      detector: {
        type: 'FID',
        time_constant_tau_s: 0.05,
        tcd_sensitivity_per_w_m_k: 2.0,
        baseline_offset_mol_mol: 0.0,
        baseline_drift_mol_mol_per_s: 0.0,
        saturation_limit_mol_mol: 1.0,
        fid_carbon_factor_per_ecn: 1.0,
        baseline_offset_kg_s: 0.0,
        baseline_drift_kg_s_per_s: 0.0,
        saturation_limit_kg_s: 1.0e-5,
      },
    },
  },
  {
    id: 'high-res-long-low-flow',
    name: '高分离：长柱低流速',
    summary: '60 m × 0.25 mm 长柱 (col-32) + 25 cm/s 线速度，提升理论塔板数与分离度 Rs。',
    basis_note: '对应种子库 col-32（60 m DB-5ms）；He 在 363.15 K、101325 Pa 下密度约 0.13427 kg/m³，m_dot ≈ 1.648e-9 kg/s；Golay A = 0；dt = 0.2 s（sigma/5 ≈ 0.3704 s，裕量 ~46%）。',
    preferred_column_id: 'col-32',
    input: {
      column: {
        column_length_m: 60.0,
        inner_diameter_m: 0.00025,
        linear_velocity_m_s: 0.25,
        van_deemter_a_m: 0.0,
        van_deemter_b_m2_s: 4.29e-5,
        van_deemter_c_s: 5.5e-4,
        flow_mode: 1,
      },
      carrier: {
        name: 'He',
        molar_mass_kg_mol: 0.0040026,
        thermal_cond_w_m_k: 0.15,
        carrier_mass_flow_kg_s: 1.648e-9,
        temperature_mode: 'isothermal',
        column_temperature_k: 363.15,
      },
      components: [
        {
          name: '乙苯 (Ethylbenzene)',
          capacity_factor: 2.4,
          peak_area_mole_fraction_s: 0.015,
          molar_mass_kg_mol: 0.10617,
          thermal_cond_w_m_k: 0.010,
          effective_carbon_number: 8.0,
        },
        {
          name: '邻二甲苯 (o-Xylene)',
          capacity_factor: 2.75,
          peak_area_mole_fraction_s: 0.015,
          molar_mass_kg_mol: 0.10617,
          thermal_cond_w_m_k: 0.010,
          effective_carbon_number: 8.0,
        },
      ],
      sampling: {
        start_time_s: 0.0,
        end_time_s: 1200.0,
        sample_interval_s: 0.2,
        noise_stddev_signal: 0.0,
        random_seed: 42,
      },
      detector: {
        type: 'FID',
        time_constant_tau_s: 0.1,
        tcd_sensitivity_per_w_m_k: 2.0,
        baseline_offset_mol_mol: 0.0,
        baseline_drift_mol_mol_per_s: 0.0,
        saturation_limit_mol_mol: 1.0,
        fid_carbon_factor_per_ecn: 1.0,
        baseline_offset_kg_s: 0.0,
        baseline_drift_kg_s_per_s: 0.0,
        saturation_limit_kg_s: 1.0e-5,
      },
    },
  },
  {
    id: 'tcd-vs-fid-contrast',
    name: 'TCD vs FID 对照',
    summary: '30 m × 0.25 mm 常规柱 (col-04) + 30 cm/s 线速度，便于在浓度型 TCD 与质量型 FID 间对照。',
    basis_note: '对应种子库 col-04（30 m DB-5）；He 在 373.15 K、101325 Pa 下密度约 0.13067 kg/m³，m_dot ≈ 1.924e-9 kg/s；Golay A = 0；dt = 0.075 s（sigma/5 ≈ 0.09487 s，裕量 ~20.9%）。',
    preferred_column_id: 'col-04',
    input: {
      column: {
        column_length_m: 30.0,
        inner_diameter_m: 0.00025,
        linear_velocity_m_s: 0.3,
        van_deemter_a_m: 0.0,
        van_deemter_b_m2_s: 4.5e-5,
        van_deemter_c_s: 5.0e-4,
        flow_mode: 1,
      },
      carrier: {
        name: 'He',
        molar_mass_kg_mol: 0.0040026,
        thermal_cond_w_m_k: 0.15,
        carrier_mass_flow_kg_s: 1.924e-9,
        temperature_mode: 'isothermal',
        column_temperature_k: 373.15,
      },
      components: [
        {
          name: '甲烷 (Methane)',
          capacity_factor: 0.5,
          peak_area_mole_fraction_s: 0.02,
          molar_mass_kg_mol: 0.01604,
          thermal_cond_w_m_k: 0.034,
          effective_carbon_number: 1.0,
        },
        {
          name: '丙烷 (Propane)',
          capacity_factor: 1.5,
          peak_area_mole_fraction_s: 0.02,
          molar_mass_kg_mol: 0.0441,
          thermal_cond_w_m_k: 0.018,
          effective_carbon_number: 3.0,
        },
      ],
      sampling: {
        start_time_s: 0.0,
        end_time_s: 400.0,
        sample_interval_s: 0.075,
        noise_stddev_signal: 0.0,
        random_seed: 42,
      },
      detector: {
        type: 'TCD',
        time_constant_tau_s: 0.2,
        tcd_sensitivity_per_w_m_k: 2.0,
        baseline_offset_mol_mol: 0.0,
        baseline_drift_mol_mol_per_s: 0.0,
        saturation_limit_mol_mol: 1.0,
        fid_carbon_factor_per_ecn: 1.0,
        baseline_offset_kg_s: 0.0,
        baseline_drift_kg_s_per_s: 0.0,
        saturation_limit_kg_s: 1.0e-5,
      },
    },
  },
];
