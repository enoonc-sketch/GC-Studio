package teaching

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

// Service manages the T1 guided lab catalog and local learning progress.
type Service struct {
	repo   Repository
	labs   []Lab
	labSet map[string]struct{}
}

func NewService(repo Repository) *Service {
	labs := DefaultLabs()
	set := make(map[string]struct{}, len(labs))
	for _, l := range labs {
		set[l.ID] = struct{}{}
	}
	return &Service{
		repo:   repo,
		labs:   labs,
		labSet: set,
	}
}

func (s *Service) ListLabs() []Lab {
	out := make([]Lab, len(s.labs))
	copy(out, s.labs)
	return out
}

func (s *Service) RecordProgress(ctx context.Context, req RecordProgressRequest) (ProgressRecord, error) {
	labID := strings.TrimSpace(req.LabID)
	if _, ok := s.labSet[labID]; !ok {
		return ProgressRecord{}, fmt.Errorf("%w: 未知教学实验编号 %q：仅支持 T1.1–T1.6 引导实验；正确范围：t1-1-dead-time 到 t1-6-pressure-correction", ErrNotFound, labID)
	}
	status := strings.TrimSpace(req.Status)
	if status != StatusStarted && status != StatusCompleted {
		return ProgressRecord{}, invalidFmt(
			fmt.Sprintf("非法进度状态 status=%q", status),
			"学习进度仅记录开始或完成状态",
			"started 或 completed",
		)
	}
	rec := ProgressRecord{
		ID:        generateProgressID(),
		LabID:     labID,
		Status:    status,
		CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
	if s.repo != nil {
		if err := s.repo.RecordProgress(ctx, rec); err != nil {
			return ProgressRecord{}, err
		}
	}
	return rec, nil
}

func (s *Service) ListProgress(ctx context.Context) ([]LabProgressSummary, error) {
	latest := make(map[string]ProgressRecord)
	if s.repo != nil {
		var err error
		latest, err = s.repo.ListLatestProgress(ctx)
		if err != nil {
			return nil, err
		}
	}
	out := make([]LabProgressSummary, 0, len(s.labs))
	for _, l := range s.labs {
		if rec, ok := latest[l.ID]; ok {
			out = append(out, LabProgressSummary{
				LabID:     l.ID,
				Status:    rec.Status,
				UpdatedAt: rec.CreatedAt,
			})
		} else {
			out = append(out, LabProgressSummary{
				LabID:  l.ID,
				Status: StatusNotStarted,
			})
		}
	}
	return out, nil
}

func generateProgressID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("tp-%d", time.Now().UTC().UnixNano())
	}
	return "tp-" + hex.EncodeToString(b[:])
}
