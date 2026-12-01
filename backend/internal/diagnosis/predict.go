package diagnosis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/ml"
)

const (
	ModelInputDim         = 10
	ModelOutputDim        = 11
	MinHoldoutAccuracy    = 0.90
	AgreementAgree        = "agree"
	AgreementDisagree     = "disagree"
	AgreementNoRuleResult = "no_rule_finding"
)

var (
	ErrModelUnavailable = errors.New("本地 AI 诊断模型不可用")

	// ModelClasses matches the 11 output classes of tools/train_diagnosis_mlp.py in exact order.
	ModelClasses = []string{
		FaultBaselineDrift,
		FaultBaselineNoiseHigh,
		FaultPeakTailing,
		FaultPeakFronting,
		FaultPeakSplit,
		FaultRetentionShift,
		FaultResolutionLow,
		FaultGhostPeak,
		FaultOvenUnstable,
		FaultPressureUnstable,
		FaultNone,
	}
)

// ClassProbability holds one class probability in PredictOutput.
type ClassProbability struct {
	FaultCode   string  `json:"fault_code"`
	Probability float64 `json:"probability"`
}

// AgreementInfo compares the model's top class against the P8.1 rule engine's top finding.
type AgreementInfo struct {
	Status       string `json:"status"`
	RuleTopFault string `json:"rule_top_fault"`
	Note         string `json:"note"`
}

// PredictOutput is returned by POST /api/v1/diagnosis/predict.
type PredictOutput struct {
	Probabilities   []ClassProbability `json:"probabilities"`
	TopClass        string             `json:"top_class"`
	TopProbability  float64            `json:"top_probability"`
	MissingFeatures []string           `json:"missing_features"`
	Agreement       AgreementInfo      `json:"agreement"`
}

func loadEmbeddedModel() (*ml.Model, error) {
	var card ModelCard
	if err := json.Unmarshal(embeddedModelCardJSON, &card); err != nil {
		return nil, fmt.Errorf("%w: 解析 model_card.json 失败：%v；正确做法：重新运行 tools/train_diagnosis_mlp.py", ErrModelUnavailable, err)
	}
	if card.HoldoutAccuracy < MinHoldoutAccuracy {
		return nil, fmt.Errorf("%w: 模型留出集准确率 %.4f 低于 %.2f 门槛：模型质量不达标拒绝加载；正确做法：检查训练数据并重新训练", ErrModelUnavailable, card.HoldoutAccuracy, MinHoldoutAccuracy)
	}
	m, err := ml.LoadONNX(embeddedModelONNX, ModelInputDim, ModelOutputDim)
	if err != nil {
		return nil, fmt.Errorf("%w: 加载内嵌 model.onnx 失败（%v）；正确做法：确保模型文件通过校验清单", ErrModelUnavailable, err)
	}
	return m, nil
}

func clipFeature(v float64) float32 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0
	}
	if v > 2.0 {
		return 2.0
	}
	return float32(v)
}

// ExtractFeatures extracts the 10 normalized MLP input features (clipped to [0, 2])
// and lists any features zeroed due to missing optional controls.
func ExtractFeatures(in DiagnosisInput) ([]float32, []string) {
	feats := make([]float32, ModelInputDim)
	missing := make([]string, 0)

	// 1. drift_sigma = baseline_drift / (10 * sigma)
	if in.NoiseSigma > 0 {
		var drift float64
		if in.BaselineDriftAbs != nil {
			drift = math.Abs(*in.BaselineDriftAbs)
		} else if len(in.Samples) >= 4 {
			n := len(in.Samples)
			win := n / 20
			if win < 1 {
				win = 1
			}
			var s0, s1 float64
			for i := 0; i < win; i++ {
				s0 += in.Samples[i].Response
				s1 += in.Samples[n-1-i].Response
			}
			drift = math.Abs((s1 / float64(win)) - (s0 / float64(win)))
		}
		feats[0] = clipFeature(drift / (ThreshBaselineDriftSigmaFault * in.NoiseSigma))
	}

	// 2. noise_pct = (sigma / full_scale) / 0.05
	if in.NoiseSigma > 0 {
		fs := in.FullScale
		if fs <= 0 && len(in.Samples) > 0 {
			minY, maxY := in.Samples[0].Response, in.Samples[0].Response
			for _, pt := range in.Samples[1:] {
				if pt.Response < minY {
					minY = pt.Response
				}
				if pt.Response > maxY {
					maxY = pt.Response
				}
			}
			fs = maxY - minY
		}
		if fs > 0 {
			feats[1] = clipFeature((in.NoiseSigma / fs) / ThreshNoiseFullScaleFault)
		}
	}

	// 3. tailing_as = max(As) / 2.0
	maxAs := 0.0
	for _, pk := range in.Peaks {
		if pk.AsymmetryFactorAs > maxAs {
			maxAs = pk.AsymmetryFactorAs
		}
	}
	feats[2] = clipFeature(maxAs / ThreshTailingAsFault)

	// 4. fronting_as = (0.7 - min(As)) / 0.2 (0 when min(As) >= 0.7)
	minAs := math.Inf(1)
	for _, pk := range in.Peaks {
		if pk.AsymmetryFactorAs > 0 && pk.AsymmetryFactorAs < minAs {
			minAs = pk.AsymmetryFactorAs
		}
	}
	if !math.IsInf(minAs, 1) && minAs < ThreshFrontingAsWarn {
		feats[3] = clipFeature((ThreshFrontingAsWarn - minAs) / (ThreshFrontingAsWarn - ThreshFrontingAsFault))
	}

	// 5. split_score = (valley_ratio / 0.30) * max(0, (0.5 - gap/avg_wh) / 0.5 + 1.0) when gap < 0.5*avg_wh
	if in.SplitGapS != nil && in.SplitAvgWhS != nil && in.SplitValleyRatio != nil && *in.SplitAvgWhS > 0 {
		gapRatio := *in.SplitGapS / *in.SplitAvgWhS
		if gapRatio < ThreshSplitGapWhRatio {
			gapFactor := 1.0 + (ThreshSplitGapWhRatio-gapRatio)/ThreshSplitGapWhRatio
			feats[4] = clipFeature((*in.SplitValleyRatio / ThreshSplitValleyRatio) * gapFactor)
		}
	} else {
		for i := 0; i+1 < len(in.Peaks); i++ {
			p1, p2 := in.Peaks[i], in.Peaks[i+1]
			avgWh := 0.5 * (p1.PeakWidthHalfS + p2.PeakWidthHalfS)
			if avgWh <= 0 {
				continue
			}
			gapRatio := math.Abs(p2.TRs-p1.TRs) / avgWh
			if gapRatio < ThreshSplitGapWhRatio && (p1.Overlapped || p2.Overlapped) {
				feats[4] = clipFeature(1.0 + (ThreshSplitGapWhRatio-gapRatio)/ThreshSplitGapWhRatio)
				break
			}
		}
	}

	// 6. shift_pct = max(|dtR%|) / 5% (0 if no simulation reference)
	if len(in.Simulation) == 0 {
		missing = append(missing, "shift_pct")
	} else {
		maxPct := 0.0
		for _, sp := range in.Simulation {
			if sp.TrS <= 0 {
				continue
			}
			nearest := math.Inf(1)
			for _, mp := range in.Peaks {
				if d := math.Abs(mp.TRs - sp.TrS); d < nearest {
					nearest = d
				}
			}
			if !math.IsInf(nearest, 1) {
				if pct := (nearest / sp.TrS) * 100.0; pct > maxPct {
					maxPct = pct
				}
			}
		}
		feats[5] = clipFeature(maxPct / ThreshRetentionShiftPctFault)
	}

	// 7. resolution_rs = (1.0 - min(Rs)) / 0.2 (0 when min(Rs) >= 1.0)
	minRs := math.Inf(1)
	if in.ResolutionRs != nil {
		minRs = *in.ResolutionRs
	} else {
		for i := 0; i+1 < len(in.Peaks); i++ {
			p1, p2 := in.Peaks[i], in.Peaks[i+1]
			if denom := p1.PeakWidthHalfS + p2.PeakWidthHalfS; denom > 0 {
				if rs := 1.18 * math.Abs(p2.TRs-p1.TRs) / denom; rs < minRs {
					minRs = rs
				}
			}
		}
	}
	if !math.IsInf(minRs, 1) && minRs < ThreshResolutionWarn {
		feats[6] = clipFeature((ThreshResolutionWarn - minRs) / (ThreshResolutionWarn - ThreshResolutionFault))
	}

	// 8. ghost_sigma = max_blank_peak / (15 * blank_sigma) (0 if no blank)
	if !in.HasBlank {
		missing = append(missing, "ghost_sigma")
	} else if in.BlankNoiseSigma > 0 {
		maxRatio := 0.0
		for _, pk := range in.BlankPeaks {
			if r := pk.PeakHeight / in.BlankNoiseSigma; r > maxRatio {
				maxRatio = r
			}
		}
		feats[7] = clipFeature(maxRatio / ThreshGhostPeakSigmaFault)
	}

	// 9. oven_dev = max_temp_dev / 5 K; 10. pressure_dev = max_press_dev / 5000 Pa
	if in.RunMetrics == nil {
		missing = append(missing, "oven_dev", "pressure_dev")
	} else {
		feats[8] = clipFeature(in.RunMetrics.MaxTempDeviationK / ThreshOvenMaxDevFaultK)
		feats[9] = clipFeature(in.RunMetrics.MaxPressureDeviationPa / ThreshPressMaxDevFaultPa)
	}

	return feats, missing
}

// Predict runs local MLP inference on the same DiagnosisInput as Analyze and compares against rule findings.
func (s *Service) Predict(ctx context.Context, req AnalyzeRequest) (PredictOutput, error) {
	if s.model == nil {
		return PredictOutput{}, fmt.Errorf("%w: 本地 ONNX 模型未加载或校验未通过：无法执行模型推理（规则诊断 /analyze 仍可正常使用）；正确做法：运行 tools/train_diagnosis_mlp.py 生成有效模型并重启", ErrModelUnavailable)
	}

	in, err := s.loadAnalyzeInput(ctx, req)
	if err != nil {
		return PredictOutput{}, err
	}

	feats, missing := ExtractFeatures(in)
	probs, err := s.model.Predict(feats)
	if err != nil {
		return PredictOutput{}, err
	}

	classProbs := make([]ClassProbability, len(ModelClasses))
	for i, code := range ModelClasses {
		classProbs[i] = ClassProbability{FaultCode: code, Probability: probs[i]}
	}
	sort.Slice(classProbs, func(i, j int) bool {
		if classProbs[i].Probability != classProbs[j].Probability {
			return classProbs[i].Probability > classProbs[j].Probability
		}
		return classProbs[i].FaultCode < classProbs[j].FaultCode
	})

	topClass := classProbs[0].FaultCode
	topProb := classProbs[0].Probability

	// Compare with P8.1 rule engine top conclusion (rule engine remains the authority).
	ruleOut := Evaluate(in)
	ruleTop := FaultNone
	if len(ruleOut.Findings) > 0 {
		ruleTop = ruleOut.Findings[0].FaultCode
	}

	agStatus := AgreementDisagree
	note := "模型输出为合成数据训练的规则平滑插值，仅供参照，不一致时以规则引擎结论为准。"
	if ruleTop == FaultNone {
		if topClass == FaultNone {
			agStatus = AgreementAgree
		} else {
			agStatus = AgreementNoRuleResult
		}
	} else if topClass == ruleTop {
		agStatus = AgreementAgree
	}
	if len(missing) > 0 {
		note += "模型未见缺失对照（" + fmt.Sprintf("%v", missing) + "），相关类别概率不可信。"
	}

	return PredictOutput{
		Probabilities:   classProbs,
		TopClass:        topClass,
		TopProbability:  topProb,
		MissingFeatures: missing,
		Agreement: AgreementInfo{
			Status:       agStatus,
			RuleTopFault: ruleTop,
			Note:         note,
		},
	}, nil
}
