package diagnosis

import (
	"context"
	"errors"
	"math"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/chromatogram"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/instrument"
)

func TestExtractFeaturesNormalizationAndMissingControls(t *testing.T) {
	// All 10 features at exact fault threshold -> normalized == 1.0, missing == empty
	in := DiagnosisInput{
		NoiseSigma:       5.0,
		FullScale:        100.0,
		BaselineDriftAbs: fptr(50.0), // 10 * sigma
		Peaks: []chromatogram.PeakRecord{
			{PeakIndex: 1, TRs: 105.0, AsymmetryFactorAs: 2.0},
			{PeakIndex: 2, TRs: 200.0, AsymmetryFactorAs: 0.5},
		},
		SplitGapS:        fptr(0.5),
		SplitAvgWhS:      fptr(2.0), // gapRatio = 0.25 < 0.5 -> gapFactor = 1.5
		SplitValleyRatio: fptr(0.30),
		Simulation:       []SimulatedPeakRef{{Component: "C1", TrS: 100.0}},
		ResolutionRs:     fptr(0.8),
		HasBlank:         true,
		BlankNoiseSigma:  1.0,
		BlankPeaks:       []chromatogram.PeakRecord{{PeakHeight: 15.0}},
		RunMetrics:       &instrument.TrackingMetrics{MaxTempDeviationK: 5.0, MaxPressureDeviationPa: 5000.0},
	}

	feats, missing := ExtractFeatures(in)
	if len(missing) != 0 {
		t.Fatalf("expected 0 missing features, got %v", missing)
	}
	for _, idx := range []int{0, 1, 2, 3, 5, 6, 7, 8, 9} {
		if math.Abs(float64(feats[idx])-1.0) > 1e-6 {
			t.Fatalf("feature[%d] at fault threshold expected 1.0, got %v", idx, feats[idx])
		}
	}
	if feats[4] <= 1.0 {
		t.Fatalf("expected split_score > 1.0, got %v", feats[4])
	}

	// Missing optional controls -> zeroed and listed in missing_features
	featsMiss, missList := ExtractFeatures(DiagnosisInput{})
	if len(missList) != 4 || featsMiss[5] != 0 || featsMiss[7] != 0 || featsMiss[8] != 0 || featsMiss[9] != 0 {
		t.Fatalf("expected 4 missing features zeroed, got list=%v feats=%v", missList, featsMiss)
	}
}

func TestPredictWithoutModelReturnsUnavailable(t *testing.T) {
	svc := NewServiceWithoutModel(nil, nil, nil)
	if _, err := svc.Predict(context.Background(), AnalyzeRequest{ChromatogramID: "chr-1"}); !errors.Is(err, ErrModelUnavailable) {
		t.Fatalf("expected ErrModelUnavailable, got %v", err)
	}
}

func TestLoadEmbeddedModelRejectsLowHoldoutAccuracy(t *testing.T) {
	orig := embeddedModelCardJSON
	defer func() { embeddedModelCardJSON = orig }()

	embeddedModelCardJSON = []byte(`{"holdout_accuracy":0.85,"seed":42}`)
	if _, err := loadEmbeddedModel(); !errors.Is(err, ErrModelUnavailable) {
		t.Fatalf("expected ErrModelUnavailable when holdout_accuracy < 0.90, got %v", err)
	}
}

func TestTrainerSeedDeterminismViaPython(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not available in PATH")
	}
	testScript := filepath.Join("..", "..", "..", "tools", "test_train_diagnosis_mlp.py")
	out, err := exec.Command("python3", testScript).CombinedOutput()
	if err != nil {
		t.Fatalf("trainer unittest failed: %v\n%s", err, string(out))
	}
}
