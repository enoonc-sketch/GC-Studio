export type DetectorType = 'TCD' | 'FID';
export type ModelScope = 'M0-M1-M2';

export interface ApiError {
  code: string;
  message: string;
}

export interface ApiResponse<T> {
  request_id: string;
  ok: boolean;
  data?: T;
  error?: ApiError;
}

export interface EngineStatus {
  loaded: boolean;
  library_path: string;
  version?: string;
  last_error?: string;
  last_error_code?: string;
  probe_checked: boolean;
  probe_passed: boolean;
}

export interface ColumnParams {
  column_length_m: number;
  linear_velocity_m_s: number;
  van_deemter_a_m: number;
  van_deemter_b_m2_s: number;
  van_deemter_c_s: number;
  flow_mode: 1 | 2;
}

export interface CarrierParams {
  name: string;
  molar_mass_kg_mol: number;
  thermal_cond_w_m_k: number;
  carrier_mass_flow_kg_s: number;
  temperature_mode: 'isothermal';
  column_temperature_k: number;
}

export interface ComponentParams {
  name: string;
  capacity_factor: number;
  peak_area_mole_fraction_s: number;
  molar_mass_kg_mol: number;
  thermal_cond_w_m_k: number;
  effective_carbon_number: number;
}

export interface SamplingParams {
  start_time_s: number;
  end_time_s: number;
  sample_interval_s: number;
  noise_stddev_signal: number;
  random_seed: number;
}

export interface DetectorParams {
  type: DetectorType;
  time_constant_tau_s: number;
  tcd_sensitivity_per_w_m_k: number;
  baseline_offset_mol_mol: number;
  baseline_drift_mol_mol_per_s: number;
  saturation_limit_mol_mol: number;
  fid_carbon_factor_per_ecn: number;
  baseline_offset_kg_s: number;
  baseline_drift_kg_s_per_s: number;
  saturation_limit_kg_s: number;
}

export interface SimulationInput {
  column: ColumnParams;
  carrier: CarrierParams;
  components: ComponentParams[];
  sampling: SamplingParams;
  detector: DetectorParams;
}

export interface M0ColumnResult {
  plate_height_m: number;
  plate_number: number;
  optimal_velocity_m_s: number;
  min_plate_height_m: number;
  dead_time_s: number;
  retention_time_s: number;
  sigma_s: number;
  peak_width_base_s: number;
  peak_width_half_s: number;
  peak_height_signal: number;
}

export interface M1PeakMetrics {
  retention_time_s: number;
  sigma_s: number;
  peak_width_base_s: number;
  peak_width_half_s: number;
  peak_area_signal_s: number;
  peak_height_signal: number;
}

export interface ComponentResult {
  name: string;
  m0: M0ColumnResult;
  m1: M1PeakMetrics;
  detector_gain: number;
  integrated_area: number;
}

export interface ResolutionPair {
  component_1: string;
  component_2: string;
  resolution: number;
}

export interface SimulationResult {
  model_id: string;
  model_version: string;
  engine_version: string;
  detector_type: DetectorType;
  response_unit: string;
  time_s: number[];
  response: number[];
  components: ComponentResult[];
  resolutions: ResolutionPair[];
  total_area: number;
  saturated: boolean;
  saturated_count: number;
  result_checksum: string;
}

export interface Experiment {
  id: string;
  name: string;
  description: string;
  model_id: string;
  model_version: string;
  params_snapshot: SimulationInput;
  created_at: string;
  updated_at: string;
}

export interface SimulationRunRecord {
  id: string;
  experiment_id: string;
  status: 'pending' | 'running' | 'done' | 'failed';
  model_id: string;
  model_version: string;
  engine_version: string;
  seed: number;
  input_snapshot: string;
  result_summary?: string;
  result_checksum?: string;
  error_code?: string;
  error_message?: string;
  created_at: string;
  completed_at?: string;
}

export interface RunEntry {
  label: string;
  persisted: boolean;
  run?: SimulationRunRecord;
  result: SimulationResult;
  input: SimulationInput;
  timestamp: string;
}
