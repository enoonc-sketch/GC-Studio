package ml

import (
	"fmt"
	"math"
)

// Tensor holds a 1D or 2D float32 tensor for deterministic CPU inference.
type Tensor struct {
	Dims []int
	Data []float32
}

// Model is a loaded, validated ONNX subset graph ready for deterministic forward passes.
type Model struct {
	opsetVersion int64
	inputName    string
	inputDims    []int
	outputName   string
	outputDims   []int
	nodes        []onnxNode
	weights      map[string]Tensor
}

// LoadONNX parses and validates an ONNX binary model against the 4-op subset (MatMul, Add, Relu, Softmax).
// Gemm and all other operators are rejected explicitly.
func LoadONNX(data []byte, wantInDim, wantOutDim int) (*Model, error) {
	parsed, err := parseModelProto(data)
	if err != nil {
		return nil, err
	}
	if len(parsed.Graph.Inputs) != 1 || len(parsed.Graph.Outputs) != 1 {
		return nil, invalidModelFmt("模型输入或输出数量不为 1", "本推理引擎仅支持单输入单输出线性前向图", "1 个输入张量与 1 个输出张量")
	}

	inInfo := parsed.Graph.Inputs[0]
	outInfo := parsed.Graph.Outputs[0]
	if len(inInfo.Dims) != 2 || inInfo.Dims[0] != 1 || int(inInfo.Dims[1]) != wantInDim {
		return nil, invalidModelFmt(
			fmt.Sprintf("模型输入形状 %v 不符合预期", inInfo.Dims),
			"特征维度与诊断输入不匹配",
			fmt.Sprintf("[1, %d]", wantInDim),
		)
	}
	if len(outInfo.Dims) != 2 || outInfo.Dims[0] != 1 || int(outInfo.Dims[1]) != wantOutDim {
		return nil, invalidModelFmt(
			fmt.Sprintf("模型输出形状 %v 不符合预期", outInfo.Dims),
			"分类维度与故障类别数不匹配",
			fmt.Sprintf("[1, %d]", wantOutDim),
		)
	}
	if len(parsed.Graph.Nodes) == 0 {
		return nil, invalidModelFmt("模型计算图不含任何算子节点", "空图无法执行前向推理", "至少包含 1 个受支持算子节点")
	}

	for _, n := range parsed.Graph.Nodes {
		switch n.OpType {
		case "MatMul", "Add", "Relu", "Softmax":
		default:
			return nil, invalidModelFmt(
				fmt.Sprintf("不支持的 ONNX 算子 %q", n.OpType),
				"本推理引擎仅支持 MatMul、Add、Relu、Softmax 四个算子（Gemm 与其他算子直接拒绝）",
				"MatMul / Add / Relu / Softmax",
			)
		}
	}

	weights := make(map[string]Tensor, len(parsed.Graph.Initializers))
	for _, init := range parsed.Graph.Initializers {
		dims := make([]int, len(init.Dims))
		for i, d := range init.Dims {
			dims[i] = int(d)
		}
		cp := make([]float32, len(init.Data))
		copy(cp, init.Data)
		weights[init.Name] = Tensor{Dims: dims, Data: cp}
	}

	m := &Model{
		opsetVersion: parsed.OpsetVersion,
		inputName:    inInfo.Name,
		inputDims:    []int{1, wantInDim},
		outputName:   outInfo.Name,
		outputDims:   []int{1, wantOutDim},
		nodes:        parsed.Graph.Nodes,
		weights:      weights,
	}

	// Dry-run validation with zero vector to verify shapes, weights, and probability sum == 1.
	zeros := make([]float32, wantInDim)
	if _, err := m.Predict(zeros); err != nil {
		return nil, err
	}
	return m, nil
}

// Predict executes a deterministic forward pass for a single feature vector (length == inputDims[1]).
func (m *Model) Predict(features []float32) ([]float64, error) {
	if len(features) != m.inputDims[1] {
		return nil, inferFmt(
			fmt.Sprintf("输入特征长度 %d 与模型要求 %d 不符", len(features), m.inputDims[1]),
			"无法构造输入矩阵",
			fmt.Sprintf("长度为 %d 的 float32 切片", m.inputDims[1]),
		)
	}
	for i, v := range features {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return nil, inferFmt(fmt.Sprintf("输入特征第 %d 维为 NaN/Inf", i), "非有限输入会导致推理异常", "全部为有限浮点数")
		}
	}

	env := make(map[string]Tensor, len(m.weights)+len(m.nodes)+1)
	for k, v := range m.weights {
		env[k] = v
	}
	inCopy := make([]float32, len(features))
	copy(inCopy, features)
	env[m.inputName] = Tensor{Dims: []int{1, len(features)}, Data: inCopy}

	for _, n := range m.nodes {
		switch n.OpType {
		case "MatMul":
			if len(n.Inputs) != 2 || len(n.Outputs) != 1 {
				return nil, inferFmt("MatMul 节点输入输出数非法", "MatMul 需要 2 输入 1 输出", "2 输入、1 输出")
			}
			a, okA := env[n.Inputs[0]]
			b, okB := env[n.Inputs[1]]
			if !okA || !okB {
				return nil, inferFmt(fmt.Sprintf("MatMul 缺失输入张量（%s / %s）", n.Inputs[0], n.Inputs[1]), "图中引用了未定义张量", "已定义的输入或权重名")
			}
			out, err := opMatMul(a, b)
			if err != nil {
				return nil, err
			}
			env[n.Outputs[0]] = out

		case "Add":
			if len(n.Inputs) != 2 || len(n.Outputs) != 1 {
				return nil, inferFmt("Add 节点输入输出数非法", "Add 需要 2 输入 1 输出", "2 输入、1 输出")
			}
			a, okA := env[n.Inputs[0]]
			b, okB := env[n.Inputs[1]]
			if !okA || !okB {
				return nil, inferFmt(fmt.Sprintf("Add 缺失输入张量（%s / %s）", n.Inputs[0], n.Inputs[1]), "图中引用了未定义张量", "已定义的输入或权重名")
			}
			out, err := opAdd(a, b)
			if err != nil {
				return nil, err
			}
			env[n.Outputs[0]] = out

		case "Relu":
			if len(n.Inputs) != 1 || len(n.Outputs) != 1 {
				return nil, inferFmt("Relu 节点输入输出数非法", "Relu 需要 1 输入 1 输出", "1 输入、1 输出")
			}
			a, okA := env[n.Inputs[0]]
			if !okA {
				return nil, inferFmt(fmt.Sprintf("Relu 缺失输入张量 %s", n.Inputs[0]), "图中引用了未定义张量", "已定义的张量名")
			}
			env[n.Outputs[0]] = opRelu(a)

		case "Softmax":
			if len(n.Inputs) != 1 || len(n.Outputs) != 1 {
				return nil, inferFmt("Softmax 节点输入输出数非法", "Softmax 需要 1 输入 1 输出", "1 输入、1 输出")
			}
			a, okA := env[n.Inputs[0]]
			if !okA {
				return nil, inferFmt(fmt.Sprintf("Softmax 缺失输入张量 %s", n.Inputs[0]), "图中引用了未定义张量", "已定义的张量名")
			}
			out, err := opSoftmax(a)
			if err != nil {
				return nil, err
			}
			env[n.Outputs[0]] = out
		}
	}

	finalT, ok := env[m.outputName]
	if !ok {
		return nil, inferFmt(fmt.Sprintf("计算图未产生声明的输出张量 %s", m.outputName), "图拓扑与输出名不匹配", m.outputName)
	}
	if len(finalT.Data) != m.outputDims[1] {
		return nil, inferFmt(fmt.Sprintf("输出长度 %d 与声明 %d 不符", len(finalT.Data), m.outputDims[1]), "末层维度不匹配", fmt.Sprintf("%d", m.outputDims[1]))
	}

	probs := make([]float64, len(finalT.Data))
	sum := 0.0
	for i, v := range finalT.Data {
		fv := float64(v)
		if math.IsNaN(fv) || math.IsInf(fv, 0) || fv < 0.0 || fv > 1.0 {
			return nil, inferFmt(fmt.Sprintf("输出概率第 %d 项 %.6g 越界", i, fv), "Softmax 输出须全部位于 [0, 1]", "[0, 1]")
		}
		probs[i] = fv
		sum += fv
	}
	if math.Abs(sum-1.0) > 1e-6 {
		return nil, inferFmt(fmt.Sprintf("输出概率之和 %.9f 偏离 1.0 超过 1e-6", sum), "概率分布未归一化", "总和在 1.0 ± 1e-6 范围内")
	}
	return probs, nil
}

func opMatMul(a, b Tensor) (Tensor, error) {
	if len(a.Dims) != 2 || len(b.Dims) != 2 {
		return Tensor{}, inferFmt("MatMul 仅支持二维矩阵", "输入维度非 2D", "[M, K] × [K, N]")
	}
	m, k1 := a.Dims[0], a.Dims[1]
	k2, n := b.Dims[0], b.Dims[1]
	if k1 != k2 {
		return Tensor{}, inferFmt(fmt.Sprintf("MatMul 内部维度不匹配（%d vs %d）", k1, k2), "矩阵乘法要求左矩阵列数等于右矩阵行数", "k1 == k2")
	}
	out := make([]float32, m*n)
	for i := 0; i < m; i++ {
		for j := 0; j < n; j++ {
			var acc float32
			for k := 0; k < k1; k++ {
				acc += a.Data[i*k1+k] * b.Data[k*n+j]
			}
			out[i*n+j] = acc
		}
	}
	return Tensor{Dims: []int{m, n}, Data: out}, nil
}

func opAdd(a, b Tensor) (Tensor, error) {
	if len(a.Dims) == 2 && len(b.Dims) == 1 && a.Dims[1] == b.Dims[0] {
		m, n := a.Dims[0], a.Dims[1]
		out := make([]float32, m*n)
		for i := 0; i < m; i++ {
			for j := 0; j < n; j++ {
				out[i*n+j] = a.Data[i*n+j] + b.Data[j]
			}
		}
		return Tensor{Dims: []int{m, n}, Data: out}, nil
	}
	if len(a.Dims) == len(b.Dims) && len(a.Data) == len(b.Data) {
		for i := range a.Dims {
			if a.Dims[i] != b.Dims[i] {
				return Tensor{}, inferFmt("Add 张量形状不匹配", "无法逐元素相加或按行广播", "相同形状或 [M, N] + [N]")
			}
		}
		out := make([]float32, len(a.Data))
		for i := range a.Data {
			out[i] = a.Data[i] + b.Data[i]
		}
		dims := make([]int, len(a.Dims))
		copy(dims, a.Dims)
		return Tensor{Dims: dims, Data: out}, nil
	}
	return Tensor{}, inferFmt("Add 张量形状不兼容", "仅支持同形状或 [M, N] + [N] 行广播", "[M, N] + [N]")
}

func opRelu(a Tensor) Tensor {
	out := make([]float32, len(a.Data))
	for i, v := range a.Data {
		if v > 0 {
			out[i] = v
		}
	}
	dims := make([]int, len(a.Dims))
	copy(dims, a.Dims)
	return Tensor{Dims: dims, Data: out}
}

func opSoftmax(a Tensor) (Tensor, error) {
	if len(a.Dims) != 2 {
		return Tensor{}, inferFmt("Softmax 仅支持二维张量（axis=-1）", "输入维度非 2D", "[M, N]")
	}
	m, n := a.Dims[0], a.Dims[1]
	out := make([]float32, m*n)
	for i := 0; i < m; i++ {
		row := a.Data[i*n : (i+1)*n]
		maxVal := float64(row[0])
		for j := 1; j < n; j++ {
			if float64(row[j]) > maxVal {
				maxVal = float64(row[j])
			}
		}
		exps := make([]float64, n)
		sum := 0.0
		for j := 0; j < n; j++ {
			e := math.Exp(float64(row[j]) - maxVal)
			exps[j] = e
			sum += e
		}
		for j := 0; j < n; j++ {
			out[i*n+j] = float32(exps[j] / sum)
		}
	}
	return Tensor{Dims: []int{m, n}, Data: out}, nil
}
