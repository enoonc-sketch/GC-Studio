import type { SimulationInput } from '../types/gc';

export function createDefaultSimulationInput(): SimulationInput {
  return {
    column: {
      column_length_m: 30.0,
      linear_velocity_m_s: 0.3,
      van_deemter_a_m: 1.0e-4,
      van_deemter_b_m2_s: 4.5e-5,
      van_deemter_c_s: 5.0e-4,
      flow_mode: 1,
    },
    carrier: {
      name: 'He',
      molar_mass_kg_mol: 0.0040026,
      thermal_cond_w_m_k: 0.15,
      carrier_mass_flow_kg_s: 2.0e-5,
      temperature_mode: 'isothermal',
      column_temperature_k: 373.15,
    },
    components: [
      {
        name: 'Methane (C1)',
        capacity_factor: 0.5,
        peak_area_mole_fraction_s: 0.02,
        molar_mass_kg_mol: 0.01604,
        thermal_cond_w_m_k: 0.034,
        effective_carbon_number: 1.0,
      },
      {
        name: 'Propane (C3)',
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
      sample_interval_s: 0.1,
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
      saturation_limit_kg_s: 1.0e-2,
    },
  };
}

function isFinitePos(v: number): boolean {
  return Number.isFinite(v) && v > 0;
}

function isFiniteNonNeg(v: number): boolean {
  return Number.isFinite(v) && v >= 0;
}

export function validateSimulationInput(input: SimulationInput): string[] {
  const errs: string[] = [];

  if (!isFinitePos(input.column.column_length_m)) errs.push('柱长 column_length_m 必须为有限正数 (> 0)');
  if (!isFinitePos(input.column.linear_velocity_m_s)) errs.push('线速度 linear_velocity_m_s 必须为有限正数 (> 0)');
  if (!isFiniteNonNeg(input.column.van_deemter_a_m)) errs.push('Van Deemter A 必须 >= 0');
  if (!isFinitePos(input.column.van_deemter_b_m2_s)) errs.push('Van Deemter B 必须 > 0');
  if (!isFinitePos(input.column.van_deemter_c_s)) errs.push('Van Deemter C 必须 > 0');

  if (!isFinitePos(input.carrier.molar_mass_kg_mol)) errs.push('载气摩尔质量 molar_mass_kg_mol 必须 > 0');
  if (!isFinitePos(input.carrier.column_temperature_k)) errs.push('柱温 column_temperature_k 必须 > 0');

  if (!Number.isFinite(input.sampling.start_time_s) || !Number.isFinite(input.sampling.end_time_s)) {
    errs.push('采样起止时间必须为有限数值');
  } else if (input.sampling.end_time_s <= input.sampling.start_time_s) {
    errs.push('采样结束时间 end_time_s 必须大于 start_time_s');
  }
  if (!isFinitePos(input.sampling.sample_interval_s)) errs.push('采样间隔 sample_interval_s 必须 > 0');
  if (!isFiniteNonNeg(input.sampling.noise_stddev_signal)) errs.push('噪声标准差 noise_stddev_signal 必须 >= 0');
  if (!Number.isInteger(input.sampling.random_seed) || input.sampling.random_seed < 0) {
    errs.push('随机种子 random_seed 必须为非负整数');
  }

  if (!isFiniteNonNeg(input.detector.time_constant_tau_s)) errs.push('检测器时间常数 time_constant_tau_s 必须 >= 0');

  if (input.detector.type === 'TCD') {
    if (!isFinitePos(input.carrier.thermal_cond_w_m_k)) errs.push('TCD 模式下载气热导率 thermal_cond_w_m_k 必须 > 0');
    if (!isFinitePos(input.detector.tcd_sensitivity_per_w_m_k)) errs.push('TCD 灵敏度 tcd_sensitivity_per_w_m_k 必须 > 0');
    if (!isFinitePos(input.detector.saturation_limit_mol_mol)) errs.push('TCD 饱和上限 saturation_limit_mol_mol 必须 > 0');
  } else {
    if (!isFinitePos(input.carrier.carrier_mass_flow_kg_s)) errs.push('FID 模式下载气质量流 carrier_mass_flow_kg_s 必须 > 0');
    if (!isFinitePos(input.detector.fid_carbon_factor_per_ecn)) errs.push('FID 碳响应系数 fid_carbon_factor_per_ecn 必须 > 0');
    if (!isFinitePos(input.detector.saturation_limit_kg_s)) errs.push('FID 饱和上限 saturation_limit_kg_s 必须 > 0');
  }

  if (input.components.length === 0) {
    errs.push('至少需要配置 1 个组分');
  }

  input.components.forEach((c, idx) => {
    const tag = `组分 #${idx + 1}`;
    if (!c.name.trim()) errs.push(`${tag} 名称不能为空`);
    if (!isFiniteNonNeg(c.capacity_factor)) errs.push(`${tag} 容量因子 k' 必须 >= 0`);
    if (!isFiniteNonNeg(c.peak_area_mole_fraction_s)) errs.push(`${tag} 峰面积 peak_area_mole_fraction_s 必须 >= 0`);
    if (!isFinitePos(c.molar_mass_kg_mol)) errs.push(`${tag} 摩尔质量 molar_mass_kg_mol 必须 > 0`);
    if (input.detector.type === 'TCD' && !isFinitePos(c.thermal_cond_w_m_k)) {
      errs.push(`${tag} 热导率 thermal_cond_w_m_k 必须 > 0`);
    }
    if (input.detector.type === 'FID' && !isFinitePos(c.effective_carbon_number)) {
      errs.push(`${tag} 有效碳数 effective_carbon_number 必须 > 0`);
    }
  });

  return errs;
}

export function cloneInput(input: SimulationInput): SimulationInput {
  return JSON.parse(JSON.stringify(input)) as SimulationInput;
}
