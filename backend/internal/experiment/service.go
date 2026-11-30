package experiment

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Service implements experiment management use cases.
type Service struct {
	repo Repository
}

// NewService constructs an experiment Service backed by repo.
func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

// Create validates input, normalizes the JSON snapshot, and persists a new Experiment.
func (s *Service) Create(ctx context.Context, in CreateInput) (Experiment, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return Experiment{}, fmt.Errorf("%w: name is required", ErrInvalidInput)
	}
	if len(name) > 200 {
		return Experiment{}, fmt.Errorf("%w: name exceeds 200 characters", ErrInvalidInput)
	}

	trimmed := bytes.TrimSpace(in.ParamsSnapshot)
	if len(trimmed) == 0 {
		return Experiment{}, fmt.Errorf("%w: params_snapshot is required", ErrInvalidInput)
	}
	if !json.Valid(trimmed) || trimmed[0] != '{' {
		return Experiment{}, fmt.Errorf("%w: params_snapshot must be a valid JSON object", ErrInvalidInput)
	}

	var compacted bytes.Buffer
	if err := json.Compact(&compacted, trimmed); err != nil {
		return Experiment{}, fmt.Errorf("%w: invalid params_snapshot JSON", ErrInvalidInput)
	}

	modelID := strings.TrimSpace(in.ModelID)
	if modelID == "" {
		modelID = "M0"
	}
	modelVersion := strings.TrimSpace(in.ModelVersion)
	if modelVersion == "" {
		modelVersion = "1.0.0"
	}

	now := time.Now().UTC().Format(time.RFC3339)
	exp := Experiment{
		ID:             generateID(),
		Name:           name,
		Description:    strings.TrimSpace(in.Description),
		ModelID:        modelID,
		ModelVersion:   modelVersion,
		ParamsSnapshot: json.RawMessage(compacted.Bytes()),
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	if err := s.repo.Create(ctx, exp); err != nil {
		return Experiment{}, err
	}
	return exp, nil
}

// GetByID retrieves a single experiment by ID.
func (s *Service) GetByID(ctx context.Context, id string) (Experiment, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return Experiment{}, fmt.Errorf("%w: id is required", ErrInvalidInput)
	}
	return s.repo.GetByID(ctx, id)
}

// List returns experiments with bounded pagination.
func (s *Service) List(ctx context.Context, limit, offset int) ([]Experiment, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	if offset < 0 {
		offset = 0
	}
	return s.repo.List(ctx, limit, offset)
}

func generateID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("exp-%d", time.Now().UTC().UnixNano())
	}
	return "exp-" + hex.EncodeToString(b[:])
}
