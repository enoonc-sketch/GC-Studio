package instrument

import (
	"math"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/simulation"
)

const maxCoolingDurationS = 3600.0

// ProgramTracker is a pure-computation stateful stepper that advances one discrete
// time step dt per Step() call across both the temperature program and passive cooling.
type ProgramTracker struct {
	oven         OvenConfig
	press        PressureConfig
	tcd          DetectorChannelConfig
	fid          DetectorChannelConfig
	flowCtx      *FlowContext
	prog         simulation.TemperatureProgramInput
	totalDurS    float64
	standbyTempK float64

	dt         float64
	steps      int
	isFlowMode bool
	alphaP     float64
	alphaTcd   float64
	alphaFid   float64

	stepIdx     int
	inCooling   bool
	done        bool
	coolingDurS float64

	tempK    float64
	pressPa  float64
	tcdTempK float64
	fidTempK float64
	integral float64
	prevErr  float64

	maxTempDev      float64
	sumSqTempDev    float64
	maxPressDev     float64
	sumSqPressDev   float64
	lastOutsideTolS float64

	traj []OvenStepPoint
}

// NewProgramTracker initializes a stateful stepper without touching wall clock, DB, or network.
func NewProgramTracker(
	oven OvenConfig,
	press PressureConfig,
	tcd DetectorChannelConfig,
	fid DetectorChannelConfig,
	flowCtx *FlowContext,
	prog simulation.TemperatureProgramInput,
	totalDurS float64,
	standbyTempK float64,
) *ProgramTracker {
	dt := oven.DtS
	if dt <= 0 {
		dt = DefaultOvenDtS
	}
	steps := int(math.Ceil(totalDurS / dt))
	if steps < 1 {
		steps = 1
	}

	alphaTcd := 0.0
	if tcd.Enabled && tcd.LagTauS > 0 {
		alphaTcd = 1.0 - math.Exp(-dt/tcd.LagTauS)
	}
	alphaFid := 0.0
	if fid.Enabled && fid.LagTauS > 0 {
		alphaFid = 1.0 - math.Exp(-dt/fid.LagTauS)
	}

	return &ProgramTracker{
		oven:            oven,
		press:           press,
		tcd:             tcd,
		fid:             fid,
		flowCtx:         flowCtx,
		prog:            prog,
		totalDurS:       totalDurS,
		standbyTempK:    standbyTempK,
		dt:              dt,
		steps:           steps,
		isFlowMode:      press.Mode == PressureModeFlow && flowCtx != nil,
		alphaP:          1.0 - math.Exp(-dt/press.LagTauS),
		alphaTcd:        alphaTcd,
		alphaFid:        alphaFid,
		tempK:           oven.CurrentTempK,
		pressPa:         press.CurrentPa,
		tcdTempK:        tcd.CurrentTempK,
		fidTempK:        fid.CurrentTempK,
		lastOutsideTolS: -1.0,
		traj:            make([]OvenStepPoint, 0, steps+1),
	}
}

// Step advances one discrete dt. Returns true once both program and passive cooling have finished.
func (pt *ProgramTracker) Step() bool {
	if pt.done {
		return true
	}

	if !pt.inCooling {
		k := pt.stepIdx
		t := float64(k) * pt.dt
		if t > pt.totalDurS {
			t = pt.totalDurS
		}
		spK, err := pt.prog.TemperatureAt(t)
		if err != nil {
			spK = pt.prog.InitialTempK
		}

		tempErr := spK - pt.tempK
		absTempDev := math.Abs(tempErr)
		if absTempDev > pt.maxTempDev {
			pt.maxTempDev = absTempDev
		}
		pt.sumSqTempDev += tempErr * tempErr
		if absTempDev > pt.oven.TempToleranceK {
			pt.lastOutsideTolS = t
		}

		var pressErr float64
		if pt.isFlowMode {
			pt.pressPa = ComputeFlowInletPressurePa(pt.press.TargetMassFlowKgS, pt.tempK, *pt.flowCtx)
			idealPi := ComputeFlowInletPressurePa(pt.press.TargetMassFlowKgS, spK, *pt.flowCtx)
			pressErr = idealPi - pt.pressPa
		} else {
			pressErr = pt.press.SetpointPa - pt.pressPa
		}
		absPressDev := math.Abs(pressErr)
		if absPressDev > pt.maxPressDev {
			pt.maxPressDev = absPressDev
		}
		pt.sumSqPressDev += pressErr * pressErr

		deriv := 0.0
		if k > 0 {
			deriv = (tempErr - pt.prevErr) / pt.dt
		}
		candIntegral := pt.integral + tempErr*pt.dt
		uRaw := pt.oven.PidKp*tempErr + pt.oven.PidKi*candIntegral + pt.oven.PidKd*deriv
		var power float64
		if uRaw > 100.0 {
			power = 100.0
			if tempErr < 0 {
				pt.integral = candIntegral
			}
		} else if uRaw < 0.0 {
			power = 0.0
			if tempErr > 0 {
				pt.integral = candIntegral
			}
		} else {
			power = uRaw
			pt.integral = candIntegral
		}

		pt.traj = append(pt.traj, OvenStepPoint{
			TimeS:       t,
			SetpointK:   spK,
			ActualTempK: pt.tempK,
			PowerPct:    power,
			PressurePa:  pt.pressPa,
			TcdTempK:    pt.tcdTempK,
			FidTempK:    pt.fidTempK,
		})

		if k < pt.steps {
			dTdt := (power*pt.oven.KHeat - pt.oven.KLoss*(pt.tempK-pt.oven.AmbientTempK)) / pt.oven.HeatCapacityC
			pt.tempK = pt.tempK + pt.dt*dTdt
			if !pt.isFlowMode {
				pt.pressPa = pt.pressPa + pressErr*pt.alphaP
			}
			if pt.tcd.Enabled {
				pt.tcdTempK = pt.tcdTempK + (pt.tcd.SetpointTempK-pt.tcdTempK)*pt.alphaTcd
			}
			if pt.fid.Enabled {
				pt.fidTempK = pt.fidTempK + (pt.fid.SetpointTempK-pt.fidTempK)*pt.alphaFid
			}
			pt.prevErr = tempErr
			pt.stepIdx++
			return false
		}

		// Program segment completed; transition to passive cooling check.
		pt.inCooling = true
		if pt.tempK <= pt.standbyTempK+pt.oven.TempToleranceK {
			pt.done = true
			return true
		}
		return false
	}

	// Passive COOLING (heater P = 0); detector temperatures do not participate in oven cooling.
	if pt.tempK > pt.standbyTempK+pt.oven.TempToleranceK && pt.coolingDurS < maxCoolingDurationS {
		dTdt := (-pt.oven.KLoss * (pt.tempK - pt.oven.AmbientTempK)) / pt.oven.HeatCapacityC
		if dTdt >= 0 {
			pt.done = true
			return true
		}
		pt.tempK = pt.tempK + pt.dt*dTdt
		if pt.tempK < pt.standbyTempK {
			pt.tempK = pt.standbyTempK
		}
		pt.coolingDurS += pt.dt
	}

	if pt.tempK <= pt.standbyTempK+pt.oven.TempToleranceK || pt.coolingDurS >= maxCoolingDurationS {
		pt.done = true
		return true
	}
	return false
}

// CurrentState returns the latest simulated time (excluding injectTimeS), oven temp, pressure, and detector temps.
func (pt *ProgramTracker) CurrentState() (simProgTimeS, tempK, pressPa, tcdK, fidK float64) {
	if !pt.inCooling {
		if len(pt.traj) > 0 {
			simProgTimeS = pt.traj[len(pt.traj)-1].TimeS
		}
	} else {
		simProgTimeS = pt.totalDurS + pt.coolingDurS
	}
	return simProgTimeS, pt.tempK, pt.pressPa, pt.tcdTempK, pt.fidTempK
}

// Result returns the accumulated trajectory, deviation metrics, and final oven temp & pressure.
func (pt *ProgramTracker) Result() ([]OvenStepPoint, TrackingMetrics, float64, float64) {
	nPts := float64(pt.steps + 1)
	settlingTimeS := 0.0
	if pt.lastOutsideTolS >= 0 {
		settlingTimeS = pt.lastOutsideTolS + pt.dt
		if settlingTimeS > pt.totalDurS {
			settlingTimeS = pt.totalDurS
		}
	}
	return pt.traj, TrackingMetrics{
		MaxTempDeviationK:       pt.maxTempDev,
		RmseTempDeviationK:      math.Sqrt(pt.sumSqTempDev / nPts),
		SettlingTimeS:           settlingTimeS,
		MaxPressureDeviationPa:  pt.maxPressDev,
		RmsePressureDeviationPa: math.Sqrt(pt.sumSqPressDev / nPts),
		CoolingDurationS:        pt.coolingDurS,
	}, pt.tempK, pt.pressPa
}
