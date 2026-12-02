package teaching

import (
	"errors"
	"fmt"
)

const (
	StatusNotStarted = "not_started"
	StatusStarted    = "started"
	StatusCompleted  = "completed"
)

var (
	ErrInvalidInput = errors.New("教学进度参数无效")
	ErrNotFound     = errors.New("教学实验不存在")
)

func invalidFmt(detail, why, validRange string) error {
	return fmt.Errorf("%w: %s：%s；正确范围：%s", ErrInvalidInput, detail, why, validRange)
}

// Lab describes one T1 guided lab entry in fixed order T1.1 -> T1.6.
type Lab struct {
	ID        string `json:"id"`
	Code      string `json:"code"`
	Title     string `json:"title"`
	Goal      string `json:"goal"`
	EngineCap string `json:"engine_capability"`
	DocPath   string `json:"doc_path"`
	EstSteps  int    `json:"estimated_steps"`
}

// RecordProgressRequest is the payload for POST /api/v1/teaching/progress.
type RecordProgressRequest struct {
	LabID  string `json:"lab_id"`
	Status string `json:"status"`
}

// ProgressRecord is one persisted row in teaching_progress.
type ProgressRecord struct {
	ID        string `json:"id"`
	LabID     string `json:"lab_id"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
}

// LabProgressSummary is returned by GET /api/v1/teaching/progress for each lab.
type LabProgressSummary struct {
	LabID     string `json:"lab_id"`
	Status    string `json:"status"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

// DefaultLabs returns the 6 T1 guided labs in fixed order T1.1 -> T1.6.
func DefaultLabs() []Lab {
	return []Lab{
		{
			ID:        "t1-1-dead-time",
			Code:      "T1.1",
			Title:     "死时间与保留",
			Goal:      "改柱长与流速，观察 tM、tR 联动变化并理解为什么 k' 不随流速改变。",
			EngineCap: "M0（tM、k'、tR）",
			DocPath:   "docs/teaching/lab-t1-1-dead-time.md",
			EstSteps:  4,
		},
		{
			ID:        "t1-2-van-deemter",
			Code:      "T1.2",
			Title:     "Van Deemter 曲线",
			Goal:      "扫描线速度绘制等温 H-u 曲线，定位最佳线速度 u_opt 并理解 A/B/C 三项物理过程。",
			EngineCap: "M0（Van Deemter，等温适用）",
			DocPath:   "docs/teaching/lab-t1-2-van-deemter.md",
			EstSteps:  3,
		},
		{
			ID:        "t1-3-resolution",
			Code:      "T1.3",
			Title:     "分离度三要素",
			Goal:      "用 Purnell 方程拆解 N、α、k' 对分离度 Rs 的贡献，识别最有效的优化手段。",
			EngineCap: "M0（Rs）",
			DocPath:   "docs/teaching/lab-t1-3-resolution.md",
			EstSteps:  3,
		},
		{
			ID:        "t1-4-column-selection",
			Code:      "T1.4",
			Title:     "柱选择",
			Goal:      "结合候选柱对比结果解释选柱依据，权衡柱效、选择性、压降与分析时间。",
			EngineCap: "P4.2 compare",
			DocPath:   "docs/teaching/lab-t1-4-column-selection.md",
			EstSteps:  3,
		},
		{
			ID:        "t1-5-detectors",
			Code:      "T1.5",
			Title:     "检测器对照",
			Goal:      "对比 TCD（浓度型）与 FID（质量型）对同一进样的响应差异，识别漂移与饱和。",
			EngineCap: "M2（TCD/FID）",
			DocPath:   "docs/teaching/lab-t1-5-detectors.md",
			EstSteps:  3,
		},
		{
			ID:        "t1-6-pressure-correction",
			Code:      "T1.6",
			Title:     "压力修正",
			Goal:      "理解 James-Martin 修正因子 j 的物理意义与 P=1（Pi=Po）不可压缩边界。",
			EngineCap: "P4.1（JM、压降、Kovats）",
			DocPath:   "docs/teaching/lab-t1-6-pressure-correction.md",
			EstSteps:  3,
		},
	}
}
