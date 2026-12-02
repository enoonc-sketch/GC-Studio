package chromatogram

import (
	"fmt"
	"math"
	"sort"
)

const madNormalScale = 0.6744897501960817

type candidatePeak struct {
	apexIdx  int
	leftIdx  int
	rightIdx int
}

// estimateNoiseSigma estimates white-noise standard deviation using first-difference MAD:
//
//	d_i = y_{i+1} - y_i
//	sigma_diff = median(|d_i - median(d)|) / 0.6744897501960817
//	sigma_noise = sigma_diff / sqrt(2)
func estimateNoiseSigma(samples []SamplePoint) float64 {
	n := len(samples)
	if n < 3 {
		return 0
	}
	diffs := make([]float64, n-1)
	for i := 0; i < n-1; i++ {
		diffs[i] = samples[i+1].Response - samples[i].Response
	}
	medDiff := medianOfSlice(diffs)
	absDev := make([]float64, len(diffs))
	for i, d := range diffs {
		absDev[i] = math.Abs(d - medDiff)
	}
	mad := medianOfSlice(absDev)
	sigmaDiff := mad / madNormalScale
	return sigmaDiff / math.Sqrt2
}

func medianOfSlice(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	cp := make([]float64, len(vals))
	copy(cp, vals)
	sort.Float64s(cp)
	mid := len(cp) / 2
	if len(cp)%2 == 1 {
		return cp[mid]
	}
	return 0.5 * (cp[mid-1] + cp[mid])
}

func detectPeaksAndMetrics(chromID, analyzedAt string, samples []SamplePoint) (float64, []PeakRecord, error) {
	n := len(samples)
	if n < 2 {
		return 0, nil, invalidFmt(
			"采样点数少于 2 个",
			"无法计算采样步长与峰形指标",
			"至少 2 个采样点",
		)
	}
	for i := 1; i < n; i++ {
		if math.IsNaN(samples[i].TS) || math.IsInf(samples[i].TS, 0) ||
			math.IsNaN(samples[i].Response) || math.IsInf(samples[i].Response, 0) ||
			samples[i].TS <= samples[i-1].TS {
			return 0, nil, invalidFmt(
				"采样数据存在非有限值或时间未严格递增",
				"非单调时间或 NaN/Inf 会破坏峰检出与梯形积分",
				"时间严格递增且所有采样值为有限浮点数",
			)
		}
	}

	noiseSigma := estimateNoiseSigma(samples)
	threshold := NoiseMultiplier * noiseSigma
	if threshold <= 0 {
		// Fallback tiny positive epsilon for noiseless synthetic test traces.
		threshold = 1e-12
	}

	// 1. Local maxima detection (including plateau midpoints) using raw apex response >= threshold.
	var peaks []candidatePeak
	for i := 1; i < n-1; i++ {
		yCur := samples[i].Response
		if yCur < threshold {
			continue
		}
		if yCur >= samples[i-1].Response && yCur > samples[i+1].Response {
			peaks = append(peaks, candidatePeak{apexIdx: i})
		} else if yCur > samples[i-1].Response && yCur == samples[i+1].Response {
			j := i + 1
			for j < n-1 && samples[j].Response == yCur {
				j++
			}
			if yCur > samples[j].Response {
				center := (i + j - 1) / 2
				peaks = append(peaks, candidatePeak{apexIdx: center})
			}
			i = j - 1
		}
	}

	if len(peaks) == 0 {
		return noiseSigma, []PeakRecord{}, nil
	}

	// 2. Bounded valley search between adjacent apices (and chromatogram ends for outer edges) + prominence check.
	var validPeaks []candidatePeak
	for pIdx, pk := range peaks {
		apex := pk.apexIdx
		yApex := samples[apex].Response

		searchLeftBound := 0
		if pIdx > 0 {
			searchLeftBound = peaks[pIdx-1].apexIdx
		}
		searchRightBound := n - 1
		if pIdx+1 < len(peaks) {
			searchRightBound = peaks[pIdx+1].apexIdx
		}

		minLeft := yApex
		leftIdx := searchLeftBound
		for i := apex - 1; i >= searchLeftBound; i-- {
			y := samples[i].Response
			if y <= minLeft {
				minLeft = y
				leftIdx = i
			}
		}

		minRight := yApex
		rightIdx := searchRightBound
		for i := apex + 1; i <= searchRightBound; i++ {
			y := samples[i].Response
			if y <= minRight {
				minRight = y
				rightIdx = i
			}
		}

		refValley := math.Max(minLeft, minRight)
		prominence := yApex - refValley
		if prominence >= threshold {
			pk.leftIdx = leftIdx
			pk.rightIdx = rightIdx
			validPeaks = append(validPeaks, pk)
		}
	}

	if len(validPeaks) == 0 {
		return noiseSigma, []PeakRecord{}, nil
	}

	// 3. Detect overlapping adjacent peaks (valley between two peaks does not return near baseline)
	//    and apply perpendicular drop at the inter-peak valley.
	overlappedFlags := make([]bool, len(validPeaks))
	for i := 0; i+1 < len(validPeaks); i++ {
		leftApex := validPeaks[i].apexIdx
		rightApex := validPeaks[i+1].apexIdx
		valleyIdx := leftApex
		valleyVal := samples[leftApex].Response
		for k := leftApex + 1; k <= rightApex; k++ {
			if samples[k].Response < valleyVal {
				valleyVal = samples[k].Response
				valleyIdx = k
			}
		}
		baseRef := 0.5 * (samples[validPeaks[i].leftIdx].Response + samples[validPeaks[i+1].rightIdx].Response)
		peakRef := math.Min(samples[leftApex].Response, samples[rightApex].Response)
		if valleyVal > baseRef+0.15*(peakRef-baseRef) {
			overlappedFlags[i] = true
			overlappedFlags[i+1] = true
			if validPeaks[i].rightIdx > valleyIdx {
				validPeaks[i].rightIdx = valleyIdx
			}
			if validPeaks[i+1].leftIdx < valleyIdx {
				validPeaks[i+1].leftIdx = valleyIdx
			}
		}
	}

	// 4. Integrate each peak above linear baseline (valley-to-valley), compute wh and As.
	records := make([]PeakRecord, len(validPeaks))
	for idx, pk := range validPeaks {
		startIdx := pk.leftIdx
		endIdx := pk.rightIdx
		if endIdx <= startIdx {
			endIdx = startIdx + 1
			if endIdx >= n {
				startIdx = n - 2
				endIdx = n - 1
			}
		}

		tStart := samples[startIdx].TS
		tEnd := samples[endIdx].TS
		yStart := samples[startIdx].Response
		yEnd := samples[endIdx].Response
		spanT := tEnd - tStart
		if spanT <= 0 {
			spanT = 1.0
		}

		baselineAt := func(t float64) float64 {
			frac := (t - tStart) / spanT
			if frac < 0 {
				frac = 0
			} else if frac > 1 {
				frac = 1
			}
			return yStart + frac*(yEnd-yStart)
		}

		tApex := samples[pk.apexIdx].TS
		yApex := samples[pk.apexIdx].Response
		baseAtApex := baselineAt(tApex)
		netHeight := yApex - baseAtApex
		if netHeight < 0 {
			netHeight = 0
		}

		var area float64
		for k := startIdx; k < endIdx; k++ {
			t0 := samples[k].TS
			t1 := samples[k+1].TS
			net0 := samples[k].Response - baselineAt(t0)
			net1 := samples[k+1].Response - baselineAt(t1)
			if net0 < 0 {
				net0 = 0
			}
			if net1 < 0 {
				net1 = 0
			}
			area += 0.5 * (net0 + net1) * (t1 - t0)
		}

		wh := computeWidthAtFraction(samples, startIdx, pk.apexIdx, endIdx, baselineAt, netHeight, 0.5)
		as10 := computeAsymmetryAtFraction(samples, startIdx, pk.apexIdx, endIdx, baselineAt, netHeight, 0.1)

		records[idx] = PeakRecord{
			ID:                fmt.Sprintf("%s-pk-%02d", chromID, idx+1),
			ChromatogramID:    chromID,
			PeakIndex:         idx + 1,
			TRs:               tApex,
			StartTimeS:        tStart,
			EndTimeS:          tEnd,
			PeakHeight:        netHeight,
			PeakArea:          area,
			PeakWidthHalfS:    wh,
			AsymmetryFactorAs: as10,
			Overlapped:        overlappedFlags[idx],
			NoiseSigma:        noiseSigma,
			AnalyzedAt:        analyzedAt,
		}
	}

	return noiseSigma, records, nil
}

func computeWidthAtFraction(
	samples []SamplePoint,
	startIdx, apexIdx, endIdx int,
	baselineAt func(float64) float64,
	netHeight float64,
	frac float64,
) float64 {
	if netHeight <= 0 {
		return 0
	}
	targetNet := frac * netHeight

	tLeft := samples[apexIdx].TS
	for k := apexIdx; k > startIdx; k-- {
		t0 := samples[k-1].TS
		t1 := samples[k].TS
		y0 := samples[k-1].Response - baselineAt(t0)
		y1 := samples[k].Response - baselineAt(t1)
		if (y0 <= targetNet && y1 >= targetNet) || (y0 >= targetNet && y1 <= targetNet) {
			if math.Abs(y1-y0) < 1e-18 {
				tLeft = 0.5 * (t0 + t1)
			} else {
				tLeft = t0 + ((targetNet-y0)/(y1-y0))*(t1-t0)
			}
			break
		}
	}

	tRight := samples[apexIdx].TS
	for k := apexIdx; k < endIdx; k++ {
		t0 := samples[k].TS
		t1 := samples[k+1].TS
		y0 := samples[k].Response - baselineAt(t0)
		y1 := samples[k+1].Response - baselineAt(t1)
		if (y0 >= targetNet && y1 <= targetNet) || (y0 <= targetNet && y1 >= targetNet) {
			if math.Abs(y1-y0) < 1e-18 {
				tRight = 0.5 * (t0 + t1)
			} else {
				tRight = t0 + ((targetNet-y0)/(y1-y0))*(t1-t0)
			}
			break
		}
	}

	w := tRight - tLeft
	if w < 0 {
		return 0
	}
	return w
}

func computeAsymmetryAtFraction(
	samples []SamplePoint,
	startIdx, apexIdx, endIdx int,
	baselineAt func(float64) float64,
	netHeight float64,
	frac float64,
) float64 {
	if netHeight <= 0 {
		return 1.0
	}
	targetNet := frac * netHeight
	tApex := samples[apexIdx].TS

	tLeft := samples[startIdx].TS
	for k := apexIdx; k > startIdx; k-- {
		t0 := samples[k-1].TS
		t1 := samples[k].TS
		y0 := samples[k-1].Response - baselineAt(t0)
		y1 := samples[k].Response - baselineAt(t1)
		if (y0 <= targetNet && y1 >= targetNet) || (y0 >= targetNet && y1 <= targetNet) {
			if math.Abs(y1-y0) < 1e-18 {
				tLeft = 0.5 * (t0 + t1)
			} else {
				tLeft = t0 + ((targetNet-y0)/(y1-y0))*(t1-t0)
			}
			break
		}
	}

	tRight := samples[endIdx].TS
	for k := apexIdx; k < endIdx; k++ {
		t0 := samples[k].TS
		t1 := samples[k+1].TS
		y0 := samples[k].Response - baselineAt(t0)
		y1 := samples[k+1].Response - baselineAt(t1)
		if (y0 >= targetNet && y1 <= targetNet) || (y0 <= targetNet && y1 >= targetNet) {
			if math.Abs(y1-y0) < 1e-18 {
				tRight = 0.5 * (t0 + t1)
			} else {
				tRight = t0 + ((targetNet-y0)/(y1-y0))*(t1-t0)
			}
			break
		}
	}

	aHalf := tApex - tLeft
	bHalf := tRight - tApex
	if aHalf <= 0 || bHalf <= 0 {
		return 1.0
	}
	return bHalf / aHalf
}
