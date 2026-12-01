package diagnosis

import (
	_ "embed"
)

//go:embed model.onnx
var embeddedModelONNX []byte

//go:embed model_card.json
var embeddedModelCardJSON []byte

// ModelCard holds metadata generated alongside model.onnx by tools/train_diagnosis_mlp.py.
type ModelCard struct {
	ModelType       string   `json:"model_type"`
	InputDim        int      `json:"input_dim"`
	HiddenDim       int      `json:"hidden_dim"`
	OutputDim       int      `json:"output_dim"`
	Classes         []string `json:"classes"`
	TrainSize       int      `json:"train_size"`
	HoldoutSize     int      `json:"holdout_size"`
	HoldoutAccuracy float64  `json:"holdout_accuracy"`
	Seed            int      `json:"seed"`
	GeneratedAt     string   `json:"generated_at"`
}
