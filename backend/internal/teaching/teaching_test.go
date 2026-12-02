package teaching

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"path/filepath"
	"testing"

	"github.com/enoonc-sketch/GC-Studio/backend/migrations"
	_ "modernc.org/sqlite"
)

func TestLabsCatalogOrderAndProgressPersistenceAcrossRestart(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "teaching.db")
	openDB := func() *sql.DB {
		db, err := sql.Open("sqlite", "file:"+dbPath+"?_pragma=foreign_keys(1)")
		if err != nil {
			t.Fatalf("open sqlite failed: %v", err)
		}
		db.SetMaxOpenConns(1)
		return db
	}

	db1 := openDB()
	sqlBytes, err := migrations.FS.ReadFile("0010_teaching_progress.sql")
	if err != nil {
		t.Fatalf("read 0010_teaching_progress.sql failed: %v", err)
	}
	if _, err := db1.Exec(string(sqlBytes)); err != nil {
		t.Fatalf("exec 0010_teaching_progress.sql failed: %v", err)
	}

	svc1 := NewService(NewSQLiteRepository(db1))
	labs := svc1.ListLabs()
	if len(labs) != 6 || labs[0].ID != "t1-1-dead-time" || labs[5].ID != "t1-6-pressure-correction" {
		t.Fatalf("unexpected labs catalog: %+v", labs)
	}

	// Unknown lab -> ErrNotFound; invalid status -> ErrInvalidInput
	if _, err := svc1.RecordProgress(ctx, RecordProgressRequest{LabID: "t1-99", Status: StatusStarted}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for unknown lab, got %v", err)
	}
	if _, err := svc1.RecordProgress(ctx, RecordProgressRequest{LabID: "t1-1-dead-time", Status: "passed"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for invalid status, got %v", err)
	}

	// Record started then completed on T1.1
	if _, err := svc1.RecordProgress(ctx, RecordProgressRequest{LabID: "t1-1-dead-time", Status: StatusStarted}); err != nil {
		t.Fatalf("RecordProgress started failed: %v", err)
	}
	if _, err := svc1.RecordProgress(ctx, RecordProgressRequest{LabID: "t1-1-dead-time", Status: StatusCompleted}); err != nil {
		t.Fatalf("RecordProgress completed failed: %v", err)
	}
	_ = db1.Close()

	// Reopen same SQLite DB to verify persistence across service restart
	db2 := openDB()
	defer db2.Close()
	svc2 := NewService(NewSQLiteRepository(db2))
	prog, err := svc2.ListProgress(ctx)
	if err != nil || len(prog) != 6 {
		t.Fatalf("ListProgress after restart failed: len=%d err=%v", len(prog), err)
	}
	if prog[0].Status != StatusCompleted || prog[0].UpdatedAt == "" {
		t.Fatalf("expected T1.1 completed after restart, got %+v", prog[0])
	}
	if prog[1].Status != StatusNotStarted {
		t.Fatalf("expected T1.2 not_started, got %+v", prog[1])
	}
}

// Verify T1 reference answer formulas within V1.1 tolerances (tR < 0.1%, Rs < 1%).
func TestTeachingReferenceAnswerFormulas(t *testing.T) {
	// T1.1: L=30 m, u=0.30 m/s -> tM=100 s, k'=2 -> tR=300 s; u=0.60 m/s -> tR=150 s
	tM1 := 30.0 / 0.30
	tR1 := tM1 * (1.0 + 2.0)
	tR2 := (30.0 / 0.60) * (1.0 + 2.0)
	if math.Abs(tR1-300.0)/300.0 > 1e-3 || math.Abs(tR2-150.0)/150.0 > 1e-3 {
		t.Fatalf("T1.1 reference mismatch: tR1=%v tR2=%v", tR1, tR2)
	}

	// T1.2: Van Deemter u_opt = sqrt(B/C) = 31.62 cm/s, H_min = 0.3530 mm
	uOpt := math.Sqrt(4.0e-5 / 4.0e-4)
	hMin := 1.0e-4 + 4.0e-5/uOpt + 4.0e-4*uOpt
	if math.Abs(uOpt*100.0-31.6227766)/31.6227766 > 1e-3 || math.Abs(hMin*1000.0-0.3529822)/0.3529822 > 1e-3 {
		t.Fatalf("T1.2 reference mismatch: uOpt=%v hMin=%v", uOpt, hMin)
	}

	// T1.3: Purnell Rs = (sqrt(N)/4) * ((alpha-1)/alpha) * (k'/(1+k'))
	purnell := func(n, alpha, k float64) float64 {
		return (math.Sqrt(n) / 4.0) * ((alpha - 1.0) / alpha) * (k / (1.0 + k))
	}
	rsBase := purnell(10000, 1.10, 2.0)
	rsAlpha := purnell(10000, 1.20, 2.0)
	if math.Abs(rsBase-1.51515)/1.51515 > 1e-2 || math.Abs(rsAlpha-2.77778)/2.77778 > 1e-2 {
		t.Fatalf("T1.3 reference mismatch: base=%v alpha=%v", rsBase, rsAlpha)
	}

	// T1.6: James-Martin j(P=2.0) = 1.5*(4-1)/(8-1) = 9/14 = 0.642857
	j2 := 1.5 * (4.0 - 1.0) / (8.0 - 1.0)
	if math.Abs(j2-0.642857)/0.642857 > 1e-3 {
		t.Fatalf("T1.6 reference mismatch: j(2)=%v", j2)
	}
}
