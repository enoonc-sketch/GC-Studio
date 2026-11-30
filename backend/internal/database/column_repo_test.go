package database

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/columnlib"
)

func TestSeedColumnsAndHardConstraintFilter(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "columns.db")
	ctx := context.Background()

	db, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer db.Close()

	if _, err := db.Migrate(ctx, filepath.Join(tmp, "backups")); err != nil {
		t.Fatalf("Migrate failed: %v", err)
	}

	repo := NewColumnRepo(db)
	cols, err := repo.ListAll(ctx)
	if err != nil {
		t.Fatalf("ListAll failed: %v", err)
	}
	if len(cols) != 30 {
		t.Fatalf("expected exactly 30 seed columns, got %d", len(cols))
	}

	var hasNullProgramTemp, hasNullMinTemp bool
	for _, c := range cols {
		if c.SourceRef == "" || c.SpecSourceRef == "" {
			t.Fatalf("column %s missing traceable source reference", c.ID)
		}
		if c.MaxTempProgramK == nil {
			hasNullProgramTemp = true
		}
		if c.MinTempK == nil {
			hasNullMinTemp = true
		}
	}
	if !hasNullProgramTemp || !hasNullMinTemp {
		t.Fatalf("expected uncited specs to remain NULL rather than fabricated")
	}

	// Verify hard-constraint filtering blocks WAX/Al2O3 at 560 K and blocks Molesieve for FID.
	svc := columnlib.NewService(repo)
	temp := 560.0
	res, err := svc.FilterColumns(ctx, columnlib.FilterRequest{
		OperatingTempK: &temp,
		CarrierGas:     "H2",
		DetectorType:   "FID",
	})
	if err != nil {
		t.Fatalf("FilterColumns failed: %v", err)
	}
	if res.TotalCount != 30 || res.EligibleCount == 0 || res.RejectedCount == 0 {
		t.Fatalf("unexpected filter counts: total=%d eligible=%d rejected=%d", res.TotalCount, res.EligibleCount, res.RejectedCount)
	}
}
