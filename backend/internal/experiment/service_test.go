package experiment

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

type memRepo struct {
	items map[string]Experiment
	order []string
}

func newMemRepo() *memRepo {
	return &memRepo{items: make(map[string]Experiment)}
}

func (m *memRepo) Create(_ context.Context, exp Experiment) error {
	m.items[exp.ID] = exp
	m.order = append([]string{exp.ID}, m.order...)
	return nil
}

func (m *memRepo) GetByID(_ context.Context, id string) (Experiment, error) {
	exp, ok := m.items[id]
	if !ok {
		return Experiment{}, ErrNotFound
	}
	return exp, nil
}

func (m *memRepo) List(_ context.Context, limit, offset int) ([]Experiment, error) {
	if offset >= len(m.order) {
		return []Experiment{}, nil
	}
	end := offset + limit
	if end > len(m.order) {
		end = len(m.order)
	}
	out := make([]Experiment, 0, end-offset)
	for _, id := range m.order[offset:end] {
		out = append(out, m.items[id])
	}
	return out, nil
}

func TestServiceCreateAndGet(t *testing.T) {
	svc := NewService(newMemRepo())
	ctx := context.Background()

	created, err := svc.Create(ctx, CreateInput{
		Name:           "Isothermal C1-C5 Baseline",
		Description:    "30m capillary column",
		ParamsSnapshot: json.RawMessage(`{ "column_length_m": 30.0, "carrier_velocity_m_s": 0.35 }`),
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if created.ID == "" || created.ModelID != "M0" {
		t.Fatalf("unexpected created experiment: %+v", created)
	}

	got, err := svc.GetByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetByID failed: %v", err)
	}
	if got.Name != created.Name {
		t.Fatalf("expected name %q, got %q", created.Name, got.Name)
	}

	list, err := svc.List(ctx, 10, 0)
	if err != nil || len(list) != 1 {
		t.Fatalf("expected 1 experiment, got len=%d err=%v", len(list), err)
	}
}

func TestServiceValidationAndNotFound(t *testing.T) {
	svc := NewService(newMemRepo())
	ctx := context.Background()

	if _, err := svc.Create(ctx, CreateInput{Name: "", ParamsSnapshot: json.RawMessage(`{}`)}); !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), "检索") {
		t.Fatalf("expected ErrInvalidInput with reason for empty name, got %v", err)
	}
	if _, err := svc.Create(ctx, CreateInput{Name: "BadJSON", ParamsSnapshot: json.RawMessage(`[1,2,3]`)}); !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), "JSON 对象") {
		t.Fatalf("expected ErrInvalidInput with reason for non-object JSON, got %v", err)
	}
	if _, err := svc.GetByID(ctx, "exp-missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
