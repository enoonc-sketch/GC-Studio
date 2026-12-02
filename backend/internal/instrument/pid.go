package instrument

import (
	"math"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/simulation"
)

const gasConstantR = 8.314462618

// FlowContext carries column/carrier parameters needed by FLOW mode to solve Pi(t) algebraically.
type FlowContext struct {
	ColumnLengthM   float64
	InnerDiameterM  float64
	OutletPressPa   float64
	MolarMassKgMol  float64
	RefTempK        float64
	RefViscosityPaS float64
}

// OvenStepPoint records one discrete time step of the oven, pressure, and detector temperatures.
type OvenStepPoint struct {
	TimeS       float64
	SetpointK   float64
	ActualTempK float64
	PowerPct    float64
	PressurePa  float64
	TcdTempK    float64
	FidTempK    float64
}

// ComputeFlowInletPressurePa solves Pi(T) = sqrt(Po^2 + 256*F*R*T*eta(T)*L / (pi*dc^4*M)).
func ComputeFlowInletPressurePa(targetMassFlowKgS, tempK float64, fc FlowContext) float64 {
	eta := fc.RefViscosityPaS * math.Pow(tempK/fc.RefTempK, 0.7)
	num := targetMassFlowKgS * 256.0 * gasConstantR * tempK * eta * fc.ColumnLengthM
	den := math.Pi * math.Pow(fc.InnerDiameterM, 4.0) * fc.MolarMassKgMol
	return math.Sqrt(fc.OutletPressPa*fc.OutletPressPa + num/den)
}

// SimulateOvenStepResponse runs the discrete PID + first-order thermal model for a constant setpoint step.
//
// Discrete PID with conditional-integration anti-windup (output clamped to [0, 100]%):
//
//	e_k     = T_set - T_k
//	d_k     = 0 (k == 0), (e_k - e_{k-1}) / dt (k > 0)
//	u_raw   = Kp * e_k + Ki * (I_{k-1} + e_k * dt) + Kd * d_k
//	P_k     = clamp(u_raw, 0, 100)
//	dT/dt   = (P_k * k_heat - k_loss * (T_k - T_ambient)) / C
//	T_{k+1} = T_k + dt * dT/dt
func SimulateOvenStepResponse(cfg OvenConfig, initialTempK, setpointK float64, steps int) []OvenStepPoint {
	if steps < 0 {
		steps = 0
	}
	dt := cfg.DtS
	if dt <= 0 {
		dt = DefaultOvenDtS
	}

	out := make([]OvenStepPoint, 0, steps+1)
	tempK := initialTempK
	integral := 0.0
	prevErr := 0.0

	for k := 0; k <= steps; k++ {
		errK := setpointK - tempK
		deriv := 0.0
		if k > 0 {
			deriv = (errK - prevErr) / dt
		}
		candIntegral := integral + errK*dt
		uRaw := cfg.PidKp*errK + cfg.PidKi*candIntegral + cfg.PidKd*deriv

		var power float64
		if uRaw > 100.0 {
			power = 100.0
			if errK < 0 {
				integral = candIntegral
			}
		} else if uRaw < 0.0 {
			power = 0.0
			if errK > 0 {
				integral = candIntegral
			}
		} else {
			power = uRaw
			integral = candIntegral
		}

		out = append(out, OvenStepPoint{
			TimeS:       float64(k) * dt,
			SetpointK:   setpointK,
			ActualTempK: tempK,
			PowerPct:    power,
		})

		if k < steps {
			dTdt := (power*cfg.KHeat - cfg.KLoss*(tempK-cfg.AmbientTempK)) / cfg.HeatCapacityC
			tempK = tempK + dt*dTdt
			prevErr = errK
		}
	}
	return out
}

// SimulateProgramTracking simulates actual oven temperature and inlet pressure along a temperature program.
func SimulateProgramTracking(
	oven OvenConfig,
	press PressureConfig,
	prog simulation.TemperatureProgramInput,
	totalDurS float64,
	standbyTempK float64,
) (TrackingMetrics, float64, float64) {
	_, metrics, finalTempK, finalPressPa := SimulateProgramTrackingWithTrajectory(
		oven, press, DetectorChannelConfig{}, DetectorChannelConfig{}, nil, prog, totalDurS, standbyTempK,
	)
	return metrics, finalTempK, finalPressPa
}

// SimulateProgramTrackingWithTrajectory runs a single discrete pass over [0, totalDurS]
// by wrapping ProgramTracker until completion.
func SimulateProgramTrackingWithTrajectory(
	oven OvenConfig,
	press PressureConfig,
	tcd DetectorChannelConfig,
	fid DetectorChannelConfig,
	flowCtx *FlowContext,
	prog simulation.TemperatureProgramInput,
	totalDurS float64,
	standbyTempK float64,
) ([]OvenStepPoint, TrackingMetrics, float64, float64) {
	tracker := NewProgramTracker(oven, press, tcd, fid, flowCtx, prog, totalDurS, standbyTempK)
	for !tracker.Step() {
	}
	return tracker.Result()
}
