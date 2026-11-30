import type { SimulationInput } from '../types/gc';

// Capillary Golay default parameters (open tubular column: Van Deemter A = 0;
// carrier_mass_flow_kg_s derived from He density at 373.15 K, 101325 Pa, u = 0.30 m/s, dc = 0.25 mm;
// sample_interval_s = 0.075 s satisfies dt <= sigma/5 with ~20.9% margin at A = 0).
export function createDefaultSimulationInput(): SimulationInput {
  return {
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

  if (!isFinitePos(input.column.column_length_m)) {
    errs.push('柱长必须是正数：柱长是物理长度，零或负值没有意义，且死时间 tM=L/u 无法计算；正确范围：> 0 m（常见 10–100 m）');
  }
  if (!isFinitePos(input.column.inner_diameter_m)) {
    errs.push('柱内径必须是正数：毛细管内径决定截面积与流速换算（F=u·π·(dc/2)²），零或负值会导致除零；正确范围：> 0 m（常见 0.10–0.53 mm）');
  }
  if (!isFinitePos(input.column.linear_velocity_m_s)) {
    errs.push('载气线速度必须是正数：载气需正向流过色谱柱，零或负值会导致死时间 tM=L/u 和 Van Deemter 项 B/u 无法计算；正确范围：> 0 m/s（常见 5–120 cm/s）');
  }
  if (!isFiniteNonNeg(input.column.van_deemter_a_m)) {
    errs.push('Van Deemter 涡流扩散项 A 不能为负：涡流扩散只会增加谱带展宽，负值没有物理意义；正确范围：>= 0 m（毛细管 Golay 模型通常为 0 m）');
  }
  if (!isFinitePos(input.column.van_deemter_b_m2_s)) {
    errs.push('Van Deemter 纵向扩散项 B 必须是正数：气体分子纵向扩散系数恒为正，零或负值会导致最优线速度 u_opt=√(B/C) 无效；正确范围：> 0 m²/s');
  }
  if (!isFinitePos(input.column.van_deemter_c_s)) {
    errs.push('Van Deemter 传质阻力项 C 必须是正数：传质阻力恒为正，零或负值会导致最优线速度 u_opt=√(B/C) 除零；正确范围：> 0 s');
  }
  if (input.column.flow_mode !== 1 && input.column.flow_mode !== 2) {
    errs.push('流控模式无效：V1.0 仅区分恒流与恒压两种载气控制方式；正确范围：1（恒流）或 2（恒压）');
  }

  if (!isFinitePos(input.carrier.molar_mass_kg_mol)) {
    errs.push('载气摩尔质量必须是正数：零或负摩尔质量无法进行摩尔分数与质量分数换算；正确范围：> 0 kg/mol');
  }
  if (!isFinitePos(input.carrier.column_temperature_k)) {
    errs.push('柱温必须高于绝对零度（0 K）：开尔文零度是绝对零度，零或负热力学温度不存在；正确范围：> 0 K（常见 -40～320 °C）');
  }
  if (input.carrier.temperature_mode !== 'isothermal') {
    errs.push('温度模式不支持：V1.0 仅支持等温模式，程序升温下 Van Deemter A/B/C 会变化，当前模型不适用；正确范围：仅支持 isothermal');
  }

  if (!Number.isFinite(input.sampling.start_time_s) || !Number.isFinite(input.sampling.end_time_s)) {
    errs.push('采样起止时间必须为有效数字：NaN 或 Inf 无法生成时间轴；正确范围：有限实数且结束时间大于开始时间');
  } else if (input.sampling.end_time_s <= input.sampling.start_time_s) {
    errs.push('采样结束时间必须大于开始时间：否则时间跨度为零或倒流，没有采样点可生成曲线；正确范围：end_time_s > start_time_s');
  }
  if (!isFinitePos(input.sampling.sample_interval_s)) {
    errs.push('采样间隔必须是正数：零或负步长会导致采样点数除零或时间轴倒流；正确范围：> 0 s 且不超过最窄峰 σ/5');
  }
  if (!isFiniteNonNeg(input.sampling.noise_stddev_signal)) {
    errs.push('白噪声标准差不能为负：标准差衡量噪声幅值，负值没有统计意义；正确范围：>= 0');
  }
  if (!Number.isInteger(input.sampling.random_seed) || input.sampling.random_seed < 0) {
    errs.push('随机种子必须为非负整数：确定性伪随机数需要非负整数种子以保证结果可复现；正确范围：>= 0 的整数');
  }

  if (input.detector.type !== 'TCD' && input.detector.type !== 'FID') {
    errs.push('检测器类型无效：V1.0 只实现了浓度型 TCD 与质量型 FID 两种检测器；正确范围：TCD 或 FID');
  }
  if (!isFiniteNonNeg(input.detector.time_constant_tau_s)) {
    errs.push('检测器时间常数不能为负：负时间常数会导致一阶滞后响应 1-exp(-t/tau) 发散失稳；正确范围：>= 0 s');
  }

  if (input.detector.type === 'TCD') {
    if (!isFinitePos(input.carrier.thermal_cond_w_m_k)) {
      errs.push('载气热导率必须是正数：TCD 依赖载气与组分热导率差产生响应，零或负值无物理意义；正确范围：> 0 W/(m·K)');
    }
    if (!isFinitePos(input.detector.tcd_sensitivity_per_w_m_k)) {
      errs.push('TCD 灵敏度必须是正数：零或负灵敏度会导致信号消失或极性反转；正确范围：> 0 (m·K)/W');
    }
    if (!Number.isFinite(input.detector.baseline_offset_mol_mol)) {
      errs.push('TCD 基线偏置 baseline_offset_mol_mol 必须为有限数值：NaN 或 Inf 会污染整条色谱基线；正确范围：有限实数（单位：mol/mol）');
    }
    if (!Number.isFinite(input.detector.baseline_drift_mol_mol_per_s)) {
      errs.push('TCD 基线漂移 baseline_drift_mol_mol_per_s 必须为有限数值：NaN 或 Inf 会导致基线计算溢出；正确范围：有限实数（单位：mol/(mol·s)）');
    }
    if (!isFinitePos(input.detector.saturation_limit_mol_mol)) {
      errs.push('TCD 饱和上限必须是正数：零或负上限会导致正常信号被错误钳制；正确范围：> 0 mol/mol');
    }
  } else if (input.detector.type === 'FID') {
    if (!isFinitePos(input.carrier.carrier_mass_flow_kg_s)) {
      errs.push('载气质量流必须是正数：FID 是质量流量型检测器，零或负质量流无法计算碳质量流响应；正确范围：> 0 kg/s');
    }
    if (!isFinitePos(input.detector.fid_carbon_factor_per_ecn)) {
      errs.push('FID 碳响应系数必须是正数：零或负系数无法反映有效碳数响应；正确范围：> 0');
    }
    if (!Number.isFinite(input.detector.baseline_offset_kg_s)) {
      errs.push('FID 基线偏置 baseline_offset_kg_s 必须为有限数值：NaN 或 Inf 会污染整条色谱基线；正确范围：有限实数（单位：kg/s）');
    }
    if (!Number.isFinite(input.detector.baseline_drift_kg_s_per_s)) {
      errs.push('FID 基线漂移 baseline_drift_kg_s_per_s 必须为有限数值：NaN 或 Inf 会导致基线计算溢出；正确范围：有限实数（单位：kg/s²）');
    }
    if (!isFinitePos(input.detector.saturation_limit_kg_s)) {
      errs.push('FID 饱和上限必须是正数：零或负上限会导致正常信号被错误钳制；正确范围：> 0 kg/s');
    }
  }

  if (input.components.length === 0) {
    errs.push('至少需要选择 1 个分析组分：没有组分无法生成色谱峰；正确范围：从组分库点选或添加至少 1 个组分');
  }

  input.components.forEach((c, idx) => {
    const tag = `组分 #${idx + 1} (${c.name || '未命名'})`;
    if (!c.name.trim()) {
      errs.push(`${tag} 名称不能为空：组分名称用于区分出峰与计算相邻峰分离度 Rs；正确范围：非空名称`);
    }
    if (!isFiniteNonNeg(c.capacity_factor)) {
      errs.push(`${tag} 容量因子 k' 不能为负：k' 是组分在固定相与流动相的分配比，负值不存在，tR=tM(1+k') 会算出比死时间还短的保留时间；正确范围：>= 0`);
    }
    if (!isFiniteNonNeg(c.peak_area_mole_fraction_s)) {
      errs.push(`${tag} 峰面积不能为负：峰面积代表进样量，负面积没有物理意义；正确范围：>= 0`);
    }
    if (!isFinitePos(c.molar_mass_kg_mol)) {
      errs.push(`${tag} 摩尔质量必须是正数：零或负摩尔质量不存在，且无法做摩尔/质量分数换算；正确范围：> 0 kg/mol`);
    }
    if (input.detector.type === 'TCD' && !isFinitePos(c.thermal_cond_w_m_k)) {
      errs.push(`${tag} 热导率必须是正数：TCD 依赖载气与组分热导率差计算灵敏度；正确范围：> 0 W/(m·K)`);
    }
    if (input.detector.type === 'FID' && !isFinitePos(c.effective_carbon_number)) {
      errs.push(`${tag} 有效碳数 ECN 必须是正数：FID 响应正比于有效碳数，零或负值无法产生有效信号；正确范围：> 0`);
    }
  });

  return errs;
}

export function cloneInput(input: SimulationInput): SimulationInput {
  return JSON.parse(JSON.stringify(input)) as SimulationInput;
}
