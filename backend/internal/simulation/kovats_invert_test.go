package simulation

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
)

func TestKovatsInvertIsothermalAndRoundTrip(t *testing.T) {
	ctx := context.Background()
	svc := NewService(&mockEngine{}, nil, nil)

	// Hand-calculated isothermal reference case:
	// Ladder: C10 -> tR'=100.0 s, C11 -> tR'=200.0 s, C12 -> tR'=400.0 s; tM = 60.0 s
	// Target I = 1050.0 -> n=10, f=0.5 -> tR'(x) = 100 * sqrt(2) = 141.4213562373095 s, tR(x) = 201.4213562373095 s
	ladder := []AlkaneLadderPoint{
		{CarbonNumber: 10, AdjustedTrS: f64p(100.0)},
		{CarbonNumber: 11, AdjustedTrS: f64p(200.0)},
		{CarbonNumber: 12, AdjustedTrS: f64p(400.0)},
	}

	res, err := svc.KovatsInvert(ctx, KovatsInvertInput{
		Mode:         KovatsModeIsothermal,
		TargetIndex:  1050.0,
		AlkaneLadder: ladder,
		DeadTimeS:    f64p(60.0),
		ColumnID:     "col-04",
	})
	if err != nil {
		t.Fatalf("KovatsInvert isothermal failed: %v", err)
	}

	wantTrPrime := 100.0 * math.Sqrt(2.0)
	if math.Abs(res.AdjustedRetentionTimeS-wantTrPrime) > 1e-12 {
		t.Fatalf("adjusted_tr_target_s mismatch: got=%v want=%v", res.AdjustedRetentionTimeS, wantTrPrime)
	}
	if math.Abs(res.RetentionTimeS-(60.0+wantTrPrime)) > 1e-12 {
		t.Fatalf("retention_time_s mismatch: got=%v want=%v", res.RetentionTimeS, 60.0+wantTrPrime)
	}

	// Forward -> Inverse round-trip consistency check:
	// Forward Kovats formula: I = 100 * [10 + ln(tR'/100)/ln(200/100)]
	origTrPrime := 168.5
	forwardI := 100.0 * (10.0 + math.Log(origTrPrime/100.0)/math.Log(200.0/100.0))
	rtRes, err := svc.KovatsInvert(ctx, KovatsInvertInput{
		Mode:         KovatsModeIsothermal,
		TargetIndex:  forwardI,
		AlkaneLadder: ladder,
		DeadTimeS:    f64p(60.0),
	})
	if err != nil {
		t.Fatalf("round-trip KovatsInvert failed: %v", err)
	}
	if math.Abs(rtRes.AdjustedRetentionTimeS-origTrPrime) > 1e-12 {
		t.Fatalf("round-trip tR' mismatch: got=%v want=%v", rtRes.AdjustedRetentionTimeS, origTrPrime)
	}

	// Exact integer index on alkane (f = 0) and upper bracket (f = 1)
	f0Res, err := svc.KovatsInvert(ctx, KovatsInvertInput{
		Mode:         KovatsModeIsothermal,
		TargetIndex:  1000.0,
		AlkaneLadder: ladder,
		DeadTimeS:    f64p(60.0),
	})
	if err != nil || math.Abs(f0Res.InterpolationFraction-0.0) > 1e-12 || math.Abs(f0Res.AdjustedRetentionTimeS-100.0) > 1e-12 {
		t.Fatalf("f=0 exact alkane mismatch: %+v err=%v", f0Res, err)
	}

	f1Res, err := svc.KovatsInvert(ctx, KovatsInvertInput{
		Mode:         KovatsModeIsothermal,
		TargetIndex:  1200.0,
		AlkaneLadder: ladder,
		DeadTimeS:    f64p(60.0),
	})
	if err != nil || math.Abs(f1Res.InterpolationFraction-1.0) > 1e-12 || math.Abs(f1Res.AdjustedRetentionTimeS-400.0) > 1e-12 {
		t.Fatalf("f=1 upper bracket mismatch: %+v err=%v", f1Res, err)
	}
}

func TestKovatsInvertProgrammedLriAndBoundaries(t *testing.T) {
	ctx := context.Background()
	svc := NewService(&mockEngine{}, nil, nil)

	// Hand-calculated programmed LRI reference case:
	// Ladder: C10 -> tR=300.0 s, C11 -> tR=360.0 s
	// Target I^T = 1025.0 -> n=10, f=0.25 -> tR(x) = 300 + 0.25 * (360 - 300) = 315.0 s
	lriLadder := []AlkaneLadderPoint{
		{CarbonNumber: 10, TrS: f64p(300.0)},
		{CarbonNumber: 11, TrS: f64p(360.0)},
	}
	res, err := svc.KovatsInvert(ctx, KovatsInvertInput{
		Mode:         KovatsModeProgrammed,
		TargetIndex:  1025.0,
		AlkaneLadder: lriLadder,
	})
	if err != nil {
		t.Fatalf("KovatsInvert programmed LRI failed: %v", err)
	}
	if math.Abs(res.RetentionTimeS-315.0) > 1e-12 {
		t.Fatalf("LRI retention_time_s mismatch: got=%v want=315.0", res.RetentionTimeS)
	}

	// Boundary rejections
	assertErr := func(name string, in KovatsInvertInput, kw string) {
		t.Helper()
		_, err := svc.KovatsInvert(ctx, in)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("[%s] expected ErrInvalidInput, got %v", name, err)
		}
		if !strings.Contains(err.Error(), kw) {
			t.Fatalf("[%s] expected keyword %q in %q", name, kw, err.Error())
		}
	}

	assertErr("index_lt_100", KovatsInvertInput{
		Mode: KovatsModeProgrammed, TargetIndex: 95.0, AlkaneLadder: lriLadder,
	}, "小于 100")

	assertErr("missing_ladder", KovatsInvertInput{
		Mode: KovatsModeProgrammed, TargetIndex: 1025.0, AlkaneLadder: nil,
	}, "缺标尺、不可算")

	assertErr("out_of_ladder_range", KovatsInvertInput{
		Mode: KovatsModeProgrammed, TargetIndex: 1150.0, AlkaneLadder: lriLadder,
	}, "超出标尺范围、不可算")

	assertErr("non_monotonic_time", KovatsInvertInput{
		Mode:        KovatsModeProgrammed,
		TargetIndex: 1025.0,
		AlkaneLadder: []AlkaneLadderPoint{
			{CarbonNumber: 10, TrS: f64p(360.0)},
			{CarbonNumber: 11, TrS: f64p(300.0)},
		},
	}, "未严格递增")

	assertErr("nan_index", KovatsInvertInput{
		Mode: KovatsModeProgrammed, TargetIndex: math.NaN(), AlkaneLadder: lriLadder,
	}, "有限数值")
}
