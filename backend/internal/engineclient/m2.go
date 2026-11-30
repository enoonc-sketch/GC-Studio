package engineclient

import "math"

// M2TcdConfig mirrors C struct GcM2TcdConfig (concentration-sensitive, SI units).
type M2TcdConfig struct {
	CarrierThermalCondWMK   float64 `json:"carrier_thermal_cond_w_m_k"`
	ComponentThermalCondWMK float64 `json:"component_thermal_cond_w_m_k"`
	TcdSensitivityPerWMK    float64 `json:"tcd_sensitivity_per_w_m_k"`
	TimeConstantTauS        float64 `json:"time_constant_tau_s"`
	BaselineOffsetMolMol    float64 `json:"baseline_offset_mol_mol"`
	BaselineDriftMolMolPerS float64 `json:"baseline_drift_mol_mol_per_s"`
	SaturationLimitMolMol   float64 `json:"saturation_limit_mol_mol"`
}

// M2FidConfig mirrors C struct GcM2FidConfig (mass-flow-sensitive, SI units).
type M2FidConfig struct {
	CarrierMassFlowKgS    float64 `json:"carrier_mass_flow_kg_s"`
	EffectiveCarbonNumber float64 `json:"effective_carbon_number"`
	FidCarbonFactorPerECN float64 `json:"fid_carbon_factor_per_ecn"`
	TimeConstantTauS      float64 `json:"time_constant_tau_s"`
	BaselineOffsetKgS     float64 `json:"baseline_offset_kg_s"`
	BaselineDriftKgSPerS  float64 `json:"baseline_drift_kg_s_per_s"`
	SaturationLimitKgS    float64 `json:"saturation_limit_kg_s"`
}

// M2DetectorStats mirrors C struct GcM2DetectorStats.
type M2DetectorStats struct {
	SaturatedCount uint64  `json:"saturated_count"`
	Saturated      int32   `json:"saturated"`
	Reserved       int32   `json:"-"`
	PeakOutputMax  float64 `json:"peak_output_max"`
	EffectiveGain  float64 `json:"effective_gain"`
}

// Validate checks finiteness and physical domain constraints for M2TcdConfig.
func (cfg M2TcdConfig) Validate() error {
	vals := []float64{
		cfg.CarrierThermalCondWMK,
		cfg.ComponentThermalCondWMK,
		cfg.TcdSensitivityPerWMK,
		cfg.TimeConstantTauS,
		cfg.BaselineOffsetMolMol,
		cfg.BaselineDriftMolMolPerS,
		cfg.SaturationLimitMolMol,
	}
	for _, v := range vals {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return newError(ErrCodeInvalidInput, "all TCD config parameters must be finite numbers", nil)
		}
	}
	if cfg.CarrierThermalCondWMK <= 0 ||
		cfg.ComponentThermalCondWMK <= 0 ||
		cfg.TcdSensitivityPerWMK <= 0 ||
		cfg.TimeConstantTauS < 0 ||
		cfg.SaturationLimitMolMol <= 0 {
		return newError(ErrCodeOutOfRange, "TCD config parameters violate physical domain bounds", nil)
	}
	return nil
}

// Validate checks finiteness and physical domain constraints for M2FidConfig.
func (cfg M2FidConfig) Validate() error {
	vals := []float64{
		cfg.CarrierMassFlowKgS,
		cfg.EffectiveCarbonNumber,
		cfg.FidCarbonFactorPerECN,
		cfg.TimeConstantTauS,
		cfg.BaselineOffsetKgS,
		cfg.BaselineDriftKgSPerS,
		cfg.SaturationLimitKgS,
	}
	for _, v := range vals {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return newError(ErrCodeInvalidInput, "all FID config parameters must be finite numbers", nil)
		}
	}
	if cfg.CarrierMassFlowKgS <= 0 ||
		cfg.EffectiveCarbonNumber <= 0 ||
		cfg.FidCarbonFactorPerECN <= 0 ||
		cfg.TimeConstantTauS < 0 ||
		cfg.SaturationLimitKgS <= 0 {
		return newError(ErrCodeOutOfRange, "FID config parameters violate physical domain bounds", nil)
	}
	return nil
}

// ApplyM2TCD applies the concentration-sensitive TCD model into Go-allocated outResponse.
func (c *Client) ApplyM2TCD(cfg M2TcdConfig, timeS, moleFractionMolMol, outResponseMolMol []float64) (M2DetectorStats, error) {
	if err := cfg.Validate(); err != nil {
		return M2DetectorStats{}, err
	}
	if len(timeS) < 2 || len(moleFractionMolMol) != len(timeS) || len(outResponseMolMol) != len(timeS) {
		return M2DetectorStats{}, newError(ErrCodeOutOfRange, "time_s, input, and output slices must have matching length >= 2", nil)
	}

	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.loaded {
		if c.lastErr != nil {
			return M2DetectorStats{}, c.lastErr
		}
		return M2DetectorStats{}, newError(ErrCodeNotLoaded, "engine is not loaded", nil)
	}

	stats, err := c.loader.ApplyM2TCD(cfg, timeS, moleFractionMolMol, outResponseMolMol)
	if err != nil {
		return M2DetectorStats{}, asEngineError(err, ErrCodeCallFailed)
	}
	return stats, nil
}

// ApplyM2FID applies the mass-flow-sensitive FID model into Go-allocated outResponse.
func (c *Client) ApplyM2FID(cfg M2FidConfig, timeS, massFractionKgKg, outResponseKgS []float64) (M2DetectorStats, error) {
	if err := cfg.Validate(); err != nil {
		return M2DetectorStats{}, err
	}
	if len(timeS) < 2 || len(massFractionKgKg) != len(timeS) || len(outResponseKgS) != len(timeS) {
		return M2DetectorStats{}, newError(ErrCodeOutOfRange, "time_s, input, and output slices must have matching length >= 2", nil)
	}

	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.loaded {
		if c.lastErr != nil {
			return M2DetectorStats{}, c.lastErr
		}
		return M2DetectorStats{}, newError(ErrCodeNotLoaded, "engine is not loaded", nil)
	}

	stats, err := c.loader.ApplyM2FID(cfg, timeS, massFractionKgKg, outResponseKgS)
	if err != nil {
		return M2DetectorStats{}, asEngineError(err, ErrCodeCallFailed)
	}
	return stats, nil
}
