package experiment

import (
	"context"
	"encoding/json"
	"errors"
)

var (
	ErrNotFound     = errors.New("experiment not found")
	ErrInvalidInput = errors.New("invalid experiment input")
)

// Experiment represents a saved chromatography experiment and its parameter snapshot.
type Experiment struct {
	ID             string          `json:"id"`
	Name           string          `json:"name"`
	Description    string          `json:"description"`
	ModelID        string          `json:"model_id"`
	ModelVersion   string          `json:"model_version"`
	ParamsSnapshot json.RawMessage `json:"params_snapshot"`
	CreatedAt      string          `json:"created_at"`
	UpdatedAt      string          `json:"updated_at"`
}

// CreateInput holds parameters required to create a new experiment.
type CreateInput struct {
	Name           string          `json:"name"`
	Description    string          `json:"description"`
	ModelID        string          `json:"model_id"`
	ModelVersion   string          `json:"model_version"`
	ParamsSnapshot json.RawMessage `json:"params_snapshot"`
}

// Repository isolates persistence details from experiment business logic.
type Repository interface {
	Create(ctx context.Context, exp Experiment) error
	GetByID(ctx context.Context, id string) (Experiment, error)
	List(ctx context.Context, limit, offset int) ([]Experiment, error)
}
