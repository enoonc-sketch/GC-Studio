package simulation

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/engineclient"
)

const (
	ModelIDPipeline      = "M0-M1-M2"
	ModelVersionPipeline = "1.0.0"

	StatusPending = "pending"
	StatusRunning = "running"
	StatusDone    = "done"
	StatusFailed  = "failed"

	DetectorTCD = "TCD"
	DetectorFID = "FID"

	TempModeIsothermal = "isothermal"
)

var (
	ErrInvalidInput = errors.New("invalid simulation input")
	ErrNotFound     = errors.New("simulation run not found")
)

// ColumnParams defines isothermal column geometry and Van Deemter parameters (SI units).
type ColumnParams struct {
	ColumnLengthM    float64 `json:"column_length_m"`
	LinearVelocityMS float64 `json:"linear_velocity_m_s"`
	VanDeemterAM     float64 `json:"van_deemter_a_m"`
	VanDeemterBM2S   float64 `json:"van_deemter_b_m2_s"`
	VanDeemterCS     float64 `json:"van_deemter_c_s"`
	FlowMode         int32   `json:"flow_mode"`
}

// CarrierParams defines carrier gas physical properties (SI units).
type CarrierParams struct {
	Name                   string  `json:"name"`
	MolarMassKgMol         float64 `json:"molar_mass_kg_mol"`
	ThermalCondWMK         float64 `json:"thermal_cond_w_m_k"`
	CarrierMassFlowKgS     float64 `json:"carrier_mass_flow_kg_s"`
	TemperatureMode        string  `json:"temperature_mode"`
	ColumnTemperatureK     float64 `json:"column_temperature_k"`
}

// ComponentParams defines a single analyte component (SI units).
// Peak area is specified in mole-fraction*s so that TCD receives mole fraction directly
// and FID receives mass fraction converted via each component's molar_mass_kg_mol.
type ComponentParams struct {
	Name                    string  `json:"name"`
	CapacityFactor          float64 `json:"capacity_factor"`
	PeakAreaMoleFractionS   float64 `json:"peak_area_mole_fraction_s"`
	MolarMassKgMol          float64 `json:"molar_mass_kg_mol"`
	ThermalCondWMK          float64 `json:"thermal_cond_w_m_k"`
	EffectiveCarbonNumber   float64 `json:"effective_carbon_number"`
}

// SamplingParams defines the time grid and seeded white noise (SI units).
type SamplingParams struct {
	StartTimeS        float64 `json:"start_time_s"`
	EndTimeS          float64 `json:"end_time_s"`
	SampleIntervalS   float64 `json:"sample_interval_s"`
	NoiseStddevSignal float64 `json:"noise_stddev_signal"`
	RandomSeed        uint64  `json:"random_seed"`
}

// DetectorParams selects either TCD (concentration-sensitive) or FID (mass-flow-sensitive).
// TCD and FID sensitivity parameters are strictly separate (no shared S_i).
type DetectorParams struct {
	Type                    string  `json:"type"`
	TimeConstantTauS        float64 `json:"time_constant_tau_s"`
	TcdSensitivityPerWMK    float64 `json:"tcd_sensitivity_per_w_m_k,omitempty"`
	BaselineOffsetMolMol    float64 `json:"baseline_offset_mol_mol,omitempty"`
	BaselineDriftMolMolPerS float64 `json:"baseline_drift_mol_mol_per_s,omitempty"`
	SaturationLimitMolMol   float64 `json:"saturation_limit_mol_mol,omitempty"`
	FidCarbonFactorPerECN   float64 `json:"fid_carbon_factor_per_ecn,omitempty"`
	BaselineOffsetKgS       float64 `json:"baseline_offset_kg_s,omitempty"`
	BaselineDriftKgSPerS    float64 `json:"baseline_drift_kg_s_per_s,omitempty"`
	SaturationLimitKgS      float64 `json:"saturation_limit_kg_s,omitempty"`
}

// SimulationInput is the full SI-unit payload for preview and run endpoints.
type SimulationInput struct {
	Column     ColumnParams      `json:"column"`
	Carrier    CarrierParams     `json:"carrier"`
	Components []ComponentParams `json:"components"`
	Sampling   SamplingParams    `json:"sampling"`
	Detector   DetectorParams    `json:"detector"`
}

// RunRequest triggers a persisted simulation run tied to an existing experiment.
// If Input is nil, the experiment's saved params_snapshot is loaded and used.
// If Input is non-nil, it is used for this run without overwriting prior run records.
type RunRequest struct {
	ExperimentID string           `json:"experiment_id"`
	Input        *SimulationInput `json:"input,omitempty"`
}

// ComponentResult holds per-component M0 and M1 metrics.
type ComponentResult struct {
	Name            string                      `json:"name"`
	M0              engineclient.M0ColumnResult `json:"m0"`
	M1              engineclient.M1PeakMetrics  `json:"m1"`
	DetectorGain    float64                     `json:"detector_gain"`
	IntegratedArea  float64                     `json:"integrated_area"`
}

// ResolutionPair holds Rs between two adjacent components.
type ResolutionPair struct {
	Component1 string  `json:"component_1"`
	Component2 string  `json:"component_2"`
	Resolution float64 `json:"resolution"`
}

// SimulationResult is returned by preview and summarized in persisted runs.
type SimulationResult struct {
	ModelID          string             `json:"model_id"`
	ModelVersion     string             `json:"model_version"`
	EngineVersion    string             `json:"engine_version"`
	DetectorType     string             `json:"detector_type"`
	ResponseUnit     string             `json:"response_unit"`
	TimeS            []float64          `json:"time_s"`
	Response         []float64          `json:"response"`
	Components       []ComponentResult  `json:"components"`
	Resolutions      []ResolutionPair   `json:"resolutions"`
	TotalArea        float64            `json:"total_area"`
	Saturated        bool               `json:"saturated"`
	SaturatedCount   uint64             `json:"saturated_count"`
	ResultChecksum   string             `json:"result_checksum"`
}

// Validate enforces SI domain bounds, finiteness, and V1.0 isothermal-only rules.
func (in SimulationInput) Validate() error {
	if err := checkFinite("column_length_m", in.Column.ColumnLengthM, true); err != nil {
		return err
	}
	if err := checkFinite("linear_velocity_m_s", in.Column.LinearVelocityMS, true); err != nil {
		return err
	}
	if err := checkFiniteNonNeg("van_deemter_a_m", in.Column.VanDeemterAM); err != nil {
		return err
	}
	if err := checkFinite("van_deemter_b_m2_s", in.Column.VanDeemterBM2S, true); err != nil {
		return err
	}
	if err := checkFinite("van_deemter_c_s", in.Column.VanDeemterCS, true); err != nil {
		return err
	}
	if in.Column.FlowMode != engineclient.FlowModeConstantFlow &&
		in.Column.FlowMode != engineclient.FlowModeConstantPressure {
		return fmt.Errorf("%w: flow_mode must be 1 (constant_flow) or 2 (constant_pressure)", ErrInvalidInput)
	}

	tempMode := strings.ToLower(strings.TrimSpace(in.Carrier.TemperatureMode))
	if tempMode == "" {
		tempMode = TempModeIsothermal
	}
	if tempMode != TempModeIsothermal {
		return fmt.Errorf("%w: only isothermal temperature_mode is supported in V1.0", ErrInvalidInput)
	}
	if err := checkFinite("column_temperature_k", in.Carrier.ColumnTemperatureK, true); err != nil {
		return err
	}
	if err := checkFinite("carrier.molar_mass_kg_mol", in.Carrier.MolarMassKgMol, true); err != nil {
		return err
	}

	if len(in.Components) == 0 {
		return fmt.Errorf("%w: at least one component is required", ErrInvalidInput)
	}

	if err := checkFiniteAny("sampling.start_time_s", in.Sampling.StartTimeS); err != nil {
		return err
	}
	if err := checkFiniteAny("sampling.end_time_s", in.Sampling.EndTimeS); err != nil {
		return err
	}
	if in.Sampling.EndTimeS <= in.Sampling.StartTimeS {
		return fmt.Errorf("%w: sampling.end_time_s must be > start_time_s", ErrInvalidInput)
	}
	if err := checkFinite("sampling.sample_interval_s", in.Sampling.SampleIntervalS, true); err != nil {
		return err
	}
	if err := checkFiniteNonNeg("sampling.noise_stddev_signal", in.Sampling.NoiseStddevSignal); err != nil {
		return err
	}

	detType := strings.ToUpper(strings.TrimSpace(in.Detector.Type))
	if detType != DetectorTCD && detType != DetectorFID {
		return fmt.Errorf("%w: detector.type must be TCD or FID", ErrInvalidInput)
	}
	if err := checkFiniteNonNeg("detector.time_constant_tau_s", in.Detector.TimeConstantTauS); err != nil {
		return err
	}

	if detType == DetectorTCD {
		if err := checkFinite("carrier.thermal_cond_w_m_k", in.Carrier.ThermalCondWMK, true); err != nil {
			return err
		}
		if err := checkFinite("detector.tcd_sensitivity_per_w_m_k", in.Detector.TcdSensitivityPerWMK, true); err != nil {
			return err
		}
		if err := checkFinite("detector.saturation_limit_mol_mol", in.Detector.SaturationLimitMolMol, true); err != nil {
			return err
		}
		if err := checkFiniteAny("detector.baseline_offset_mol_mol", in.Detector.BaselineOffsetMolMol); err != nil {
			return err
		}
		if err := checkFiniteAny("detector.baseline_drift_mol_mol_per_s", in.Detector.BaselineDriftMolMolPerS); err != nil {
			return err
		}
	} else {
		if err := checkFinite("carrier.carrier_mass_flow_kg_s", in.Carrier.CarrierMassFlowKgS, true); err != nil {
			return err
		}
		if err := checkFinite("detector.fid_carbon_factor_per_ecn", in.Detector.FidCarbonFactorPerECN, true); err != nil {
			return err
		}
		if err := checkFinite("detector.saturation_limit_kg_s", in.Detector.SaturationLimitKgS, true); err != nil {
			return err
		}
		if err := checkFiniteAny("detector.baseline_offset_kg_s", in.Detector.BaselineOffsetKgS); err != nil {
			return err
		}
		if err := checkFiniteAny("detector.baseline_drift_kg_s_per_s", in.Detector.BaselineDriftKgSPerS); err != nil {
			return err
		}
	}

	for i, comp := range in.Components {
		if strings.TrimSpace(comp.Name) == "" {
			return fmt.Errorf("%w: components[%d].name is required", ErrInvalidInput, i)
		}
		if err := checkFiniteNonNeg(fmt.Sprintf("components[%d].capacity_factor", i), comp.CapacityFactor); err != nil {
			return err
		}
		if err := checkFiniteNonNeg(fmt.Sprintf("components[%d].peak_area_mole_fraction_s", i), comp.PeakAreaMoleFractionS); err != nil {
			return err
		}
		if err := checkFinite(fmt.Sprintf("components[%d].molar_mass_kg_mol", i), comp.MolarMassKgMol, true); err != nil {
			return err
		}
		if detType == DetectorTCD {
			if err := checkFinite(fmt.Sprintf("components[%d].thermal_cond_w_m_k", i), comp.ThermalCondWMK, true); err != nil {
				return err
			}
		} else {
			if err := checkFinite(fmt.Sprintf("components[%d].effective_carbon_number", i), comp.EffectiveCarbonNumber, true); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkFinite(name string, v float64, strictlyPositive bool) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return fmt.Errorf("%w: %s must be finite", ErrInvalidInput, name)
	}
	if strictlyPositive && v <= 0 {
		return fmt.Errorf("%w: %s must be > 0", ErrInvalidInput, name)
	}
	return nil
}

func checkFiniteNonNeg(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return fmt.Errorf("%w: %s must be finite", ErrInvalidInput, name)
	}
	if v < 0 {
		return fmt.Errorf("%w: %s must be >= 0", ErrInvalidInput, name)
	}
	return nil
}

func checkFiniteAny(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return fmt.Errorf("%w: %s must be finite", ErrInvalidInput, name)
	}
	return nil
}
