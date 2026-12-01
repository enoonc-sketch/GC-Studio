package instrument

import (
	"math"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/simulation"
)

// OvenStepPoint records one discrete time step of the oven & pressure simulation.
type OvenStepPoint struct {
	TimeS       float64
	SetpointK   float64
	ActualTempK float64
	PowerPct    float64
	PressurePa  float64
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

// SimulateProgramTracking simulates actual oven temperature (discrete PID + 1st-order thermal model)
// and actual inlet pressure (1st-order lag) along a temperature program, returning deviation metrics.
func SimulateProgramTracking(
	oven OvenConfig,
	press PressureConfig,
	prog simulation.TemperatureProgramInput,
	totalDurS float64,
	standbyTempK float64,
) (TrackingMetrics, float64, float64) {
	_, metrics, finalTempK, finalPressPa := SimulateProgramTrackingWithTrajectory(oven, press, prog, totalDurS, standbyTempK)
	return metrics, finalTempK, finalPressPa
}

// SimulateProgramTrackingWithTrajectory runs a single discrete pass over [0, totalDurS]
// and returns both the sampled trajectory (length = steps + 1) and deviation metrics.
func SimulateProgramTrackingWithTrajectory(
	oven OvenConfig,
	press PressureConfig,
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

	tempK := oven.CurrentTempK
	pressPa := press.CurrentPa
	integral := 0.0
	prevErr := 0.0

	var maxTempDev float64
	var sumSqTempDev float64
	var maxPressDev float64
	var sumSqPressDev float64

	lastOutsideTolS := -1.0
	alphaP := 1.0 - math.Exp(-dt/press.LagTauS)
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

		pressErr := press.SetpointPa - pressPa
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
		})

		if k < steps {
			dTdt := (power*oven.KHeat - oven.KLoss*(tempK-oven.AmbientTempK)) / oven.HeatCapacityC
			tempK = tempK + dt*dTdt
			pressPa = pressPa + pressErr*alphaP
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

	// Simulate passive COOLING (heater P = 0) until tempK <= standbyTempK + tolerance (bounded at 3600 s).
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
