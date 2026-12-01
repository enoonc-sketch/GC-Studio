package simulation

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/engineclient"
)

func buildCoupledTestInput(deltaH float64) ProgrammedPreviewInput {
	pi := 151987.5
	po := 101325.0
	etaRef := 2.30e-5
	refTemp := 373.15
	return ProgrammedPreviewInput{
		Column: ColumnParams{
			ColumnLengthM:    30.0,
			InnerDiameterM:   2.5e-4,
			LinearVelocityMS: 0.30,
			VanDeemterAM:     0.0,
			VanDeemterBM2S:   4.5e-5,
			VanDeemterCS:     5.0e-4,
			FlowMode:         engineclient.FlowModeConstantFlow,
		},
		Carrier: CarrierParams{
			Name:               "He",
			MolarMassKgMol:     0.0040026,
			ThermalCondWMK:     0.15,
			CarrierMassFlowKgS: 1.924e-9,
			TemperatureMode:    TempModeIsothermal,
			ColumnTemperatureK: refTemp,
		},
		Components: []ProgrammedComponentInput{
			{
				ComponentParams: ComponentParams{
					Name:                  "TestAlkane",
					CapacityFactor:        1.0,
					PeakAreaMoleFractionS: 0.02,
					MolarMassKgMol:        0.04410,
					ThermalCondWMK:        0.018,
					EffectiveCarbonNumber: 3.0,
				},
				VanTHoff: &VanTHoffInput{
					HasParams:     true,
					RefTempK:      refTemp,
					RefKPrime:     1.0,
					DeltaHJPerMol: deltaH,
				},
			},
		},
		Sampling: SamplingParams{
			StartTimeS:        0.0,
			EndTimeS:          660.0,
			SampleIntervalS:   0.1,
			NoiseStddevSignal: 0.0,
			RandomSeed:        42,
		},
		Detector: DetectorParams{
			Type:                  DetectorTCD,
			TimeConstantTauS:      0.0,
			TcdSensitivityPerWMK:  2.0,
			SaturationLimitMolMol: 1.0,
		},
		InletPressurePa:  &pi,
		OutletPressurePa: &po,
		RefViscosityPaS:  &etaRef,
		TemperatureProg: TemperatureProgramInput{
			InitialTempK: 353.15,
			InitialHoldS: 60.0,
			Ramps: []RampSegmentInput{
				{RampRateKPerMin: 10.0, TargetTempK: 413.15},
			},
			FinalHoldS: 240.0,
		},
	}
}

func buildPIDTrajectoryForTest(
	prog TemperatureProgramInput,
	totalDur float64,
	kp, ki, kd, kHeat, kLoss, capC, tAmb, dt float64,
	pCur, pSet, pTau float64,
) []TrajectoryPoint {
	steps := int(math.Ceil(totalDur / dt))
	tempK := prog.InitialTempK
	pressPa := pCur
	integral := 0.0
	prevErr := 0.0
	alphaP := 1.0 - math.Exp(-dt/pTau)

	traj := make([]TrajectoryPoint, 0, steps+1)
	for k := 0; k <= steps; k++ {
		t := float64(k) * dt
		if t > totalDur {
			t = totalDur
		}
		spK, _ := prog.TemperatureAt(t)
		traj = append(traj, TrajectoryPoint{
			TimeS:      t,
			TempK:      tempK,
			PressurePa: pressPa,
		})
		tempErr := spK - tempK
		pressErr := pSet - pressPa
		deriv := 0.0
		if k > 0 {
			deriv = (tempErr - prevErr) / dt
		}
		candI := integral + tempErr*dt
		uRaw := kp*tempErr + ki*candI + kd*deriv
		var power float64
		if uRaw > 100.0 {
			power = 100.0
			if tempErr < 0 {
				integral = candI
			}
		} else if uRaw < 0.0 {
			power = 0.0
			if tempErr > 0 {
				integral = candI
			}
		} else {
			power = uRaw
			integral = candI
		}
		if k < steps {
			dTdt := (power*kHeat - kLoss*(tempK-tAmb)) / capC
			tempK += dt * dTdt
			pressPa += pressErr * alphaP
			prevErr = tempErr
		}
	}
	return traj
}

// Reference Case 1: Ideal degeneration (T_actual == T_setpoint, Pi(t) == Pi constant).
// Coupled tR and peak summary must match ProgrammedPreview within 1e-9 relative tolerance.
func TestCoupledDegenerationMatchesProgrammedPreview(t *testing.T) {
	ctx := context.Background()
	svc := NewService(&mockEngine{}, nil, nil)
	in := buildCoupledTestInput(-25000.0)

	uncoupled, err := svc.ProgrammedPreview(ctx, in, nil)
	if err != nil {
		t.Fatalf("ProgrammedPreview failed: %v", err)
	}

	// Build exact setpoint trajectory with dt = 1.0 s (independent of RK4 step size).
	traj := make([]TrajectoryPoint, 0, 661)
	for k := 0; k <= 660; k++ {
		ts := float64(k)
		tk, _ := in.TemperatureProg.TemperatureAt(ts)
		traj = append(traj, TrajectoryPoint{TimeS: ts, TempK: tk, PressurePa: 151987.5})
	}

	coupled, err := svc.ProgrammedPreviewWithTrajectory(ctx, in, traj, nil)
	if err != nil {
		t.Fatalf("ProgrammedPreviewWithTrajectory failed: %v", err)
	}

	relTR := math.Abs(coupled.Components[0].RetentionTimeS-uncoupled.Components[0].RetentionTimeS) / uncoupled.Components[0].RetentionTimeS
	if relTR >= 1e-9 {
		t.Fatalf("degeneration tR rel diff %e >= 1e-9 (coupled=%v uncoupled=%v)", relTR, coupled.Components[0].RetentionTimeS, uncoupled.Components[0].RetentionTimeS)
	}
	relSig := math.Abs(coupled.Components[0].SigmaS-uncoupled.Components[0].SigmaS) / uncoupled.Components[0].SigmaS
	if relSig >= 1e-9 {
		t.Fatalf("degeneration sigma rel diff %e >= 1e-9", relSig)
	}
}

// Reference Case 2: Thermal lag (slow oven) & Pressure lag (large LagTauS).
// Independent Python RK4 reference values (L=30m, dc=2.5e-4m, Po=101325 Pa, eta_ref=2.30e-5 @ 373.15 K,
// T_ref=373.15 K, k'_ref=1.0, dH=-25000 J/mol, prog: 353.15K hold 60s -> 10 K/min to 413.15K -> hold 240s):
//
//	Uncoupled ideal tR = 412.495254578835 s
//	Thermal lag (C=2000, k_heat=8, k_loss=4, Kp=0.5, Ki=0.005, Kd=0.1, dt=1s, Pi=151987.5 const): tR = 514.470309767564 s
//	Pressure lag (tight oven C=200, k_heat=20, k_loss=4, Kp=2, Ki=0.05, Kd=0.5, P0=120000->151987.5, tau=120s): tR = 466.511759246011 s
func TestCoupledThermalAndPressureLagAgainstPythonReference(t *testing.T) {
	ctx := context.Background()
	svc := NewService(&mockEngine{}, nil, nil)
	in := buildCoupledTestInput(-25000.0)

	uncoupled, err := svc.ProgrammedPreview(ctx, in, nil)
	if err != nil {
		t.Fatalf("uncoupled ProgrammedPreview failed: %v", err)
	}

	// Thermal lag
	thermalTraj := buildPIDTrajectoryForTest(
		in.TemperatureProg, 660.0,
		0.5, 0.005, 0.1, 8.0, 4.0, 2000.0, 298.15, 1.0,
		151987.5, 151987.5, 2.0,
	)
	thRes, err := svc.ProgrammedPreviewWithTrajectory(ctx, in, thermalTraj, nil)
	if err != nil {
		t.Fatalf("thermal lag coupled preview failed: %v", err)
	}
	const wantThermalTR = 514.470309767564
	if thRes.Components[0].RetentionTimeS <= uncoupled.Components[0].RetentionTimeS {
		t.Fatalf("expected thermal lag tR (%v) > uncoupled tR (%v)", thRes.Components[0].RetentionTimeS, uncoupled.Components[0].RetentionTimeS)
	}
	if rel := math.Abs(thRes.Components[0].RetentionTimeS-wantThermalTR) / wantThermalTR; rel >= 1e-4 {
		t.Fatalf("thermal lag tR rel err %e >= 1e-4 (got=%v want=%v)", rel, thRes.Components[0].RetentionTimeS, wantThermalTR)
	}

	// Pressure lag
	pressTraj := buildPIDTrajectoryForTest(
		in.TemperatureProg, 660.0,
		2.0, 0.05, 0.5, 20.0, 4.0, 200.0, 298.15, 1.0,
		120000.0, 151987.5, 120.0,
	)
	prRes, err := svc.ProgrammedPreviewWithTrajectory(ctx, in, pressTraj, nil)
	if err != nil {
		t.Fatalf("pressure lag coupled preview failed: %v", err)
	}
	const wantPressTR = 466.511759246011
	if prRes.Components[0].RetentionTimeS <= uncoupled.Components[0].RetentionTimeS {
		t.Fatalf("expected pressure lag tR (%v) > uncoupled tR (%v)", prRes.Components[0].RetentionTimeS, uncoupled.Components[0].RetentionTimeS)
	}
	if rel := math.Abs(prRes.Components[0].RetentionTimeS-wantPressTR) / wantPressTR; rel >= 1e-4 {
		t.Fatalf("pressure lag tR rel err %e >= 1e-4 (got=%v want=%v)", rel, prRes.Components[0].RetentionTimeS, wantPressTR)
	}
}

func TestCoupledTrajectoryBoundaries(t *testing.T) {
	ctx := context.Background()
	svc := NewService(&mockEngine{}, nil, nil)
	in := buildCoupledTestInput(-25000.0)

	// 1. Empty trajectory rejected
	if _, err := svc.ProgrammedPreviewWithTrajectory(ctx, in, nil, nil); !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), "至少需要 2 个采样点") {
		t.Fatalf("expected empty trajectory rejection, got %v", err)
	}

	// 2. Does not cover [0, 660] rejected
	shortTraj := []TrajectoryPoint{
		{TimeS: 0, TempK: 353.15, PressurePa: 151987.5},
		{TimeS: 300, TempK: 393.15, PressurePa: 151987.5},
	}
	if _, err := svc.ProgrammedPreviewWithTrajectory(ctx, in, shortTraj, nil); !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), "未覆盖程序总时长") {
		t.Fatalf("expected short trajectory rejection, got %v", err)
	}

	// 3. Non-monotonic time rejected
	nonMono := []TrajectoryPoint{
		{TimeS: 0, TempK: 353.15, PressurePa: 151987.5},
		{TimeS: 100, TempK: 360.0, PressurePa: 151987.5},
		{TimeS: 100, TempK: 365.0, PressurePa: 151987.5},
		{TimeS: 660, TempK: 413.15, PressurePa: 151987.5},
	}
	if _, err := svc.ProgrammedPreviewWithTrajectory(ctx, in, nonMono, nil); !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), "未严格单调递增") {
		t.Fatalf("expected non-monotonic trajectory rejection, got %v", err)
	}

	// 4. NaN rejected
	nanTraj := []TrajectoryPoint{
		{TimeS: 0, TempK: math.NaN(), PressurePa: 151987.5},
		{TimeS: 660, TempK: 413.15, PressurePa: 151987.5},
	}
	if _, err := svc.ProgrammedPreviewWithTrajectory(ctx, in, nanTraj, nil); !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), "NaN/Inf") {
		t.Fatalf("expected NaN trajectory rejection, got %v", err)
	}

	// 5. Coarse trajectory dt (dt = 10 s, different from integration step) succeeds via interpolation
	coarseTraj := make([]TrajectoryPoint, 0, 67)
	for k := 0; k <= 66; k++ {
		ts := float64(k * 10)
		tk, _ := in.TemperatureProg.TemperatureAt(ts)
		coarseTraj = append(coarseTraj, TrajectoryPoint{TimeS: ts, TempK: tk, PressurePa: 151987.5})
	}
	if _, err := svc.ProgrammedPreviewWithTrajectory(ctx, in, coarseTraj, nil); err != nil {
		t.Fatalf("expected coarse trajectory dt to succeed via interpolation, got %v", err)
	}
}
