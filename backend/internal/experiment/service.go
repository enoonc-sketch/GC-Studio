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
		return Experiment{}, fmt.Errorf("%w: 实验名称 name 不能为空：实验名称用于区分和检索已保存的色谱实验记录；正确范围：1 到 200 个字符的非空字符串", ErrInvalidInput)
	}
	if len(name) > 200 {
		return Experiment{}, fmt.Errorf("%w: 实验名称 name 长度超过 200 字符：过长名称会影响列表展示与存储规整性；正确范围：1 到 200 个字符", ErrInvalidInput)
	}

	trimmed := bytes.TrimSpace(in.ParamsSnapshot)
	if len(trimmed) == 0 {
		return Experiment{}, fmt.Errorf("%w: 实验参数快照 params_snapshot 不能为空：保存实验必须记录完整参数以便后续重开复算；正确范围：合法的 JSON 对象", ErrInvalidInput)
	}
	if !json.Valid(trimmed) || trimmed[0] != '{' {
		return Experiment{}, fmt.Errorf("%w: 实验参数快照 params_snapshot 必须为合法的 JSON 对象：非对象结构无法承载色谱柱、载气、组分与检测器配置；正确范围：以 { 开头的有效 JSON 对象", ErrInvalidInput)
	}

	var compacted bytes.Buffer
	if err := json.Compact(&compacted, trimmed); err != nil {
		return Experiment{}, fmt.Errorf("%w: 实验参数快照 params_snapshot JSON 格式无效：无法序列化保存以便复算；正确范围：合法的 JSON 对象", ErrInvalidInput)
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
		return Experiment{}, fmt.Errorf("%w: 实验编号 id 不能为空：需要指定实验 ID 才能定位对应实验记录；正确范围：非空实验 ID", ErrInvalidInput)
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
