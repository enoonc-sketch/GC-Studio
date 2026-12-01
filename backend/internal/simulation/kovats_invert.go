package simulation

import (
	"context"
	"fmt"
	"math"
	"strings"
)

const (
	KovatsModeIsothermal = "isothermal"
	KovatsModeProgrammed = "programmed"
)

// AlkaneLadderPoint represents a single n-alkane retention measurement obtained
// on the exact same column and under the exact same operating conditions.
// For mode == "isothermal", AdjustedTrS (tR') is required; for mode == "programmed", TrS (tR) is required.
type AlkaneLadderPoint struct {
	CarbonNumber int32    `json:"carbon_number"`
	AdjustedTrS  *float64 `json:"adjusted_tr_s,omitempty"`
	TrS          *float64 `json:"tr_s,omitempty"`
}

// KovatsInvertInput is the payload for POST /api/v1/simulation/kovats-invert.
type KovatsInvertInput struct {
	Mode         string              `json:"mode"`
	TargetIndex  float64             `json:"target_index"`
	AlkaneLadder []AlkaneLadderPoint `json:"alkane_ladder"`
	DeadTimeS    *float64            `json:"dead_time_s,omitempty"`
	ColumnID     string              `json:"column_id,omitempty"`
}

// KovatsInvertResult returns the inverted retention time and bracketing alkane metadata (SI units).
type KovatsInvertResult struct {
	Mode                   string  `json:"mode"`
	ColumnID               string  `json:"column_id,omitempty"`
	TargetIndex            float64 `json:"target_index"`
	LowerCarbonN           int32   `json:"lower_carbon_n"`
	UpperCarbonN1          int32   `json:"upper_carbon_n1"`
	InterpolationFraction  float64 `json:"interpolation_fraction"`
	DeadTimeS              float64 `json:"dead_time_s,omitempty"`
	AdjustedRetentionTimeS float64 `json:"adjusted_retention_time_s,omitempty"`
	RetentionTimeS         float64 `json:"retention_time_s"`
	StationaryPhaseNote    string  `json:"stationary_phase_note"`
}

// KovatsInvert inverts a target isothermal Kovats index or programmed-temperature LRI
// into retention time using a caller-supplied experimental n-alkane ladder (pure computation, no DB writes).
// Note: The HTTP service executes this pure-Go homologous implementation directly without calling the C++ DLL,
// matching gc_p4_kovats_invert and gc_p4_lri_invert bit-for-bit on reference cases.
func (s *Service) KovatsInvert(_ context.Context, in KovatsInvertInput) (KovatsInvertResult, error) {
	mode := strings.ToLower(strings.TrimSpace(in.Mode))
	if mode != KovatsModeIsothermal && mode != KovatsModeProgrammed {
		return KovatsInvertResult{}, fmt.Errorf("%w: 反推模式 mode 无效：仅支持等温 Kovats（isothermal）与程序升温 LRI（programmed）；正确范围：isothermal 或 programmed", ErrInvalidInput)
	}

	if math.IsNaN(in.TargetIndex) || math.IsInf(in.TargetIndex, 0) {
		return KovatsInvertResult{}, fmt.Errorf("%w: 目标保留指数 target_index 必须为有限数值：NaN 或 Inf 无法定位正构烷烃区间；正确范围：>= 100 的有限实数", ErrInvalidInput)
	}
	if in.TargetIndex < 100.0 {
		return KovatsInvertResult{}, fmt.Errorf("%w: 目标保留指数 target_index (%.4f) 小于 100：正构烷烃标尺最小碳数为 C1（甲烷，定义指数 100），小于 100 物理上不存在；正确范围：>= 100", ErrInvalidInput, in.TargetIndex)
	}

	var deadTimeS float64
	if mode == KovatsModeIsothermal {
		if in.DeadTimeS == nil {
			return KovatsInvertResult{}, fmt.Errorf("%w: 等温模式必须提供死时间 dead_time_s：等温 Kovats 反推先求出调整保留时间 tR'(x)，必须加上死时间 tM 才能得到总保留时间 tR(x)=tM+tR'(x)；正确范围：>= 0 s", ErrInvalidInput)
		}
		if math.IsNaN(*in.DeadTimeS) || math.IsInf(*in.DeadTimeS, 0) || *in.DeadTimeS < 0 {
			return KovatsInvertResult{}, fmt.Errorf("%w: 死时间 dead_time_s 不能为负且须为有限数值：零或负死时间在物理上无意义；正确范围：>= 0 s", ErrInvalidInput)
		}
		deadTimeS = *in.DeadTimeS
	}

	// Require at least 2 measured n-alkane points; never fabricate or extrapolate.
	if len(in.AlkaneLadder) < 2 {
		return KovatsInvertResult{}, fmt.Errorf("%w: 缺少实测正构烷烃标尺 alkane_ladder（标记：缺标尺、不可算）：Kovats 反推必须基于同一根柱、同一条件下实测的至少 2 个相邻正构烷烃保留时间，系统不编造也不推算标尺；正确范围：至少 2 个碳数递增的实测正构烷烃点", ErrInvalidInput)
	}

	times := make([]float64, len(in.AlkaneLadder))
	for i, pt := range in.AlkaneLadder {
		if pt.CarbonNumber < 1 {
			return KovatsInvertResult{}, fmt.Errorf("%w: 标尺第 %d 项碳数 carbon_number (%d) 无效：正构烷烃碳数最小为 1（甲烷）；正确范围：>= 1 的整数", ErrInvalidInput, i+1, pt.CarbonNumber)
		}
		if i > 0 && pt.CarbonNumber <= in.AlkaneLadder[i-1].CarbonNumber {
			return KovatsInvertResult{}, fmt.Errorf("%w: 正构烷烃标尺碳数未严格递增：第 %d 项 C%d 不大于前一项 C%d；正确范围：碳数须严格单调递增", ErrInvalidInput, i+1, pt.CarbonNumber, in.AlkaneLadder[i-1].CarbonNumber)
		}

		var tVal float64
		if mode == KovatsModeIsothermal {
			if pt.AdjustedTrS == nil {
				return KovatsInvertResult{}, fmt.Errorf("%w: 等温模式下标尺第 %d 项 (C%d) 缺少 adjusted_tr_s（标记：缺标尺、不可算）：等温 Kovats 对数插值必须使用扣除死时间后的调整保留时间 tR'；正确范围：提供 > 0 s 的 adjusted_tr_s", ErrInvalidInput, i+1, pt.CarbonNumber)
			}
			tVal = *pt.AdjustedTrS
		} else {
			if pt.TrS == nil {
				return KovatsInvertResult{}, fmt.Errorf("%w: 程序升温模式下标尺第 %d 项 (C%d) 缺少 tr_s（标记：缺标尺、不可算）：van den Dool-Kratz LRI 线性插值使用未扣除死时间的保留时间 tR；正确范围：提供 > 0 s 的 tr_s", ErrInvalidInput, i+1, pt.CarbonNumber)
			}
			tVal = *pt.TrS
		}

		if math.IsNaN(tVal) || math.IsInf(tVal, 0) || tVal <= 0 {
			return KovatsInvertResult{}, fmt.Errorf("%w: 标尺第 %d 项 (C%d) 保留时间必须为有限正数：零或负保留时间无法执行对数/线性插值；正确范围：> 0 s", ErrInvalidInput, i+1, pt.CarbonNumber)
		}
		if i > 0 && tVal <= times[i-1] {
			return KovatsInvertResult{}, fmt.Errorf("%w: 正构烷烃标尺保留时间未严格递增：第 %d 项 (C%d, %.4f s) 不大于前一项 (C%d, %.4f s)，不符合同系物洗脱规律；正确范围：随碳数增加保留时间严格递增", ErrInvalidInput, i+1, pt.CarbonNumber, tVal, in.AlkaneLadder[i-1].CarbonNumber, times[i-1])
		}
		times[i] = tVal
	}

	minIdx := 100.0 * float64(in.AlkaneLadder[0].CarbonNumber)
	maxIdx := 100.0 * float64(in.AlkaneLadder[len(in.AlkaneLadder)-1].CarbonNumber)
	if in.TargetIndex < minIdx-1e-12 || in.TargetIndex > maxIdx+1e-12 {
		return KovatsInvertResult{}, fmt.Errorf("%w: 目标指数 %.2f 超出标尺范围、不可算（实测标尺覆盖 C%d..C%d，即 %.0f..%.0f）：为避免外推失真，严禁在实测烷烃标尺之外外推；正确范围：%.0f <= target_index <= %.0f", ErrInvalidInput, in.TargetIndex, in.AlkaneLadder[0].CarbonNumber, in.AlkaneLadder[len(in.AlkaneLadder)-1].CarbonNumber, minIdx, maxIdx, minIdx, maxIdx)
	}

	// Find bracketing adjacent n-alkane pair (n, n+1) covering TargetIndex.
	bracketIdx := -1
	for i := 0; i+1 < len(in.AlkaneLadder); i++ {
		cN := in.AlkaneLadder[i].CarbonNumber
		cN1 := in.AlkaneLadder[i+1].CarbonNumber
		low := 100.0 * float64(cN)
		high := 100.0 * float64(cN1)
		if in.TargetIndex >= low-1e-12 && in.TargetIndex <= high+1e-12 {
			if cN1 != cN+1 {
				return KovatsInvertResult{}, fmt.Errorf("%w: 标尺在 C%d 与 C%d 之间不连续（超出标尺范围、不可算）：Kovats/LRI 标准定义要求相邻碳数 (n, n+1) 括号插值；正确范围：提供覆盖目标指数的相邻碳数正构烷烃", ErrInvalidInput, cN, cN1)
			}
			bracketIdx = i
			break
		}
	}
	if bracketIdx < 0 {
		return KovatsInvertResult{}, fmt.Errorf("%w: 未找到覆盖目标指数 %.2f 的相邻正构烷烃括号（超出标尺范围、不可算）；正确范围：提供相邻碳数 C_n 与 C_{n+1} 实测点", ErrInvalidInput, in.TargetIndex)
	}

	cN := in.AlkaneLadder[bracketIdx].CarbonNumber
	cN1 := in.AlkaneLadder[bracketIdx+1].CarbonNumber
	tN := times[bracketIdx]
	tN1 := times[bracketIdx+1]

	f := (in.TargetIndex - 100.0*float64(cN)) / 100.0
	if f <= 0 {
		f = 0
	} else if f >= 1 {
		f = 1
	}

	const phaseNote = "反推结果仅对标尺所测的同一根色谱柱与同一操作条件有效（Kovats/LRI 指数具有固定相相关性）。"

	if mode == KovatsModeIsothermal {
		trPrimeX := tN
		if f == 0 {
			trPrimeX = tN
		} else if f == 1 {
			trPrimeX = tN1
		} else {
			lnN := math.Log(tN)
			lnN1 := math.Log(tN1)
			trPrimeX = math.Exp(lnN + f*(lnN1-lnN))
		}
		return KovatsInvertResult{
			Mode:                   KovatsModeIsothermal,
			ColumnID:               strings.TrimSpace(in.ColumnID),
			TargetIndex:            in.TargetIndex,
			LowerCarbonN:           cN,
			UpperCarbonN1:          cN1,
			InterpolationFraction:  f,
			DeadTimeS:              deadTimeS,
			AdjustedRetentionTimeS: trPrimeX,
			RetentionTimeS:         deadTimeS + trPrimeX,
			StationaryPhaseNote:    phaseNote,
		}, nil
	}

	trX := tN + f*(tN1-tN)
	return KovatsInvertResult{
		Mode:                  KovatsModeProgrammed,
		ColumnID:              strings.TrimSpace(in.ColumnID),
		TargetIndex:           in.TargetIndex,
		LowerCarbonN:          cN,
		UpperCarbonN1:         cN1,
		InterpolationFraction: f,
		RetentionTimeS:        trX,
		StationaryPhaseNote:   phaseNote,
	}, nil
}
