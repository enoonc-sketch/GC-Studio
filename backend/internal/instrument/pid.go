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

// SimulateProgramTrackingWithTrajectory runs a single discrete pass over [0, totalDurS],
// advancing oven PID, inlet pressure (PRESSURE lag or FLOW closed-form), and enabled detector thermal lags.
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
	dt := oven.DtS
	if dt <= 0 {
		dt = DefaultOvenDtS
	}
	steps := int(math.Ceil(totalDurS / dt))
	if steps < 1 {
		steps = 1
	}

	isFlowMode := press.Mode == PressureModeFlow && flowCtx != nil
	tempK := oven.CurrentTempK
	pressPa := press.CurrentPa
	tcdTempK := tcd.CurrentTempK
	fidTempK := fid.CurrentTempK

	integral := 0.0
	prevErr := 0.0

	var maxTempDev float64
	var sumSqTempDev float64
	var maxPressDev float64
	var sumSqPressDev float64

	lastOutsideTolS := -1.0
	alphaP := 1.0 - math.Exp(-dt/press.LagTauS)
	alphaTcd := 0.0
	if tcd.Enabled && tcd.LagTauS > 0 {
		alphaTcd = 1.0 - math.Exp(-dt/tcd.LagTauS)
	}
	alphaFid := 0.0
	if fid.Enabled && fid.LagTauS > 0 {
		alphaFid = 1.0 - math.Exp(-dt/fid.LagTauS)
	}

	traj := make([]OvenStepPoint, 0, steps+1)

	for k := 0; k <= steps; k++ {
		t := float64(k) * dt
		if t > totalDurS {
			t = totalDurS
		}
		spK, err := prog.TemperatureAt(t)
		if err != nil {
			spK = prog.InitialTempK
		}

		tempErr := spK - tempK
		absTempDev := math.Abs(tempErr)
		if absTempDev > maxTempDev {
			maxTempDev = absTempDev
		}
		sumSqTempDev += tempErr * tempErr
		if absTempDev > oven.TempToleranceK {
			lastOutsideTolS = t
		}

		var pressErr float64
		if isFlowMode {
			pressPa = ComputeFlowInletPressurePa(press.TargetMassFlowKgS, tempK, *flowCtx)
			idealPi := ComputeFlowInletPressurePa(press.TargetMassFlowKgS, spK, *flowCtx)
			pressErr = idealPi - pressPa
		} else {
			pressErr = press.SetpointPa - pressPa
		}
		absPressDev := math.Abs(pressErr)
		if absPressDev > maxPressDev {
			maxPressDev = absPressDev
		}
		sumSqPressDev += pressErr * pressErr

		deriv := 0.0
		if k > 0 {
			deriv = (tempErr - prevErr) / dt
		}
		candIntegral := integral + tempErr*dt
		uRaw := oven.PidKp*tempErr + oven.PidKi*candIntegral + oven.PidKd*deriv
		var power float64
		if uRaw > 100.0 {
			power = 100.0
			if tempErr < 0 {
				integral = candIntegral
			}
		} else if uRaw < 0.0 {
			power = 0.0
			if tempErr > 0 {
				integral = candIntegral
			}
		} else {
			power = uRaw
			integral = candIntegral
		}

		traj = append(traj, OvenStepPoint{
			TimeS:       t,
			SetpointK:   spK,
			ActualTempK: tempK,
			PowerPct:    power,
			PressurePa:  pressPa,
			TcdTempK:    tcdTempK,
			FidTempK:    fidTempK,
		})

		if k < steps {
			dTdt := (power*oven.KHeat - oven.KLoss*(tempK-oven.AmbientTempK)) / oven.HeatCapacityC
			tempK = tempK + dt*dTdt
			if !isFlowMode {
				pressPa = pressPa + pressErr*alphaP
			}
			if tcd.Enabled {
				tcdTempK = tcdTempK + (tcd.SetpointTempK-tcdTempK)*alphaTcd
			}
			if fid.Enabled {
				fidTempK = fidTempK + (fid.SetpointTempK-fidTempK)*alphaFid
			}
			prevErr = tempErr
		}
	}

	nPts := float64(steps + 1)
	settlingTimeS := 0.0
	if lastOutsideTolS >= 0 {
		settlingTimeS = lastOutsideTolS + dt
		if settlingTimeS > totalDurS {
			settlingTimeS = totalDurS
		}
	}

	// Passive COOLING (heater P = 0); detector temperatures do not participate in oven cooling.
	coolingDurS := 0.0
	const maxCoolS = 3600.0
	for tempK > standbyTempK+oven.TempToleranceK && coolingDurS < maxCoolS {
		dTdt := (-oven.KLoss * (tempK - oven.AmbientTempK)) / oven.HeatCapacityC
		if dTdt >= 0 {
			break
		}
		tempK = tempK + dt*dTdt
		if tempK < standbyTempK {
			tempK = standbyTempK
		}
		coolingDurS += dt
	}

	return traj, TrackingMetrics{
		MaxTempDeviationK:       maxTempDev,
		RmseTempDeviationK:      math.Sqrt(sumSqTempDev / nPts),
		SettlingTimeS:           settlingTimeS,
		MaxPressureDeviationPa:  maxPressDev,
		RmsePressureDeviationPa: math.Sqrt(sumSqPressDev / nPts),
		CoolingDurationS:        coolingDurS,
	}, tempK, pressPa
}
