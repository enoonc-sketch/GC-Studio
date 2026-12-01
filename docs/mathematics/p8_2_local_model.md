# P8.2 本地 AI 模型推理（ONNX 子集 + 小型 MLP）设计说明

> 适用范围：纯 Go ONNX 子集推理引擎（`backend/internal/ml/`）与 10→16→11 小型 MLP 故障分类模型。不引入 cgo 或 C ONNX Runtime。

## 1. 网络结构与受支持算子

- **网络拓扑**：`Input [1, 10] -> MatMul(W1[10,16]) -> Add(b1[16]) -> Relu -> MatMul(W2[16,11]) -> Add(b2[11]) -> Softmax(axis=-1) -> Output [1, 11]`，共 363 个 float32 权重，ONNX 文件 `< 64 KB`（opset 13）。
- **受支持算子（仅 4 个）**：`MatMul`、`Add`（支持按行广播）、`Relu`、`Softmax`。**`Gemm` 及所有其他算子直接拒绝**。
- **确定性**：固定顺序单线程遍历，无 map 迭代，同输入逐字节一致。

## 2. 10 个归一化特征（裁剪到 `[0, 2]`）

1. `drift_sigma` = 基线漂移量 / $10\sigma$
2. `noise_pct` = 噪声 $\sigma$ 占满量程比例 / $0.05$
3. `tailing_as` = $\max(A_s) / 2.0$
4. `fronting_as` = $(0.7 - \min(A_s)) / 0.2$（$\min(A_s) \ge 0.7$ 时为 `0`）
5. `split_score` = $(\text{valley\_ratio} / 0.30) \times (1 + (0.5 - \text{gap}/\bar{w}_h)/0.5)$（无相邻分裂峰时为 `0`）
6. `shift_pct` = $\max(|\Delta t_R\%|) / 5\%$（无仿真对照时置 `0` 并列入 `missing_features`）
7. `resolution_rs` = $(1.0 - \min(R_s)) / 0.2$（$\min(R_s) \ge 1.0$ 时为 `0`）
8. `ghost_sigma` = 空白峰高 / $15\sigma$（无空白对照时置 `0` 并列入 `missing_features`）
9. `oven_dev` = 炉温最大偏差 / $5\text{ K}$（无 P6 运行记录时置 `0` 并列入 `missing_features`）
10. `pressure_dev` = 压力最大偏差 / $5000\text{ Pa}$（无 P6 运行记录时置 `0` 并列入 `missing_features`）

## 3. 训练数据合成与标签规则

- 训练器 `tools/train_diagnosis_mlp.py`（纯 Python + numpy，固定种子 `42`）在 10 条规则触发区与边界附近合成样本（每类 220 条 + `NO_FAULT` 220 条，80/20 划分训练/留出集）。
- **标签规则**：按 P8.1 规则判定最高严重度（`fault=3 > warning=2 > info=1`）；同档位取归一化特征最大者；无规则触发标 `NO_FAULT`。真实留出集准确率由本地执行训练器后如实写入 `model_card.json`（加载门槛 $\ge 90\%$）。

## 4. 诚实分界

- **模型是规则的平滑插值，不是独立证据**：训练数据全部由 P8.1 规则阈值合成，模型未见过任何真实仪器故障数据；输出只能作为规则结论的另一种表述，不能当作独立于规则的新证据。
- **规则是裁决，模型是参照**：`predict` 不修改 `analyze` 的任何结论，不一致时以规则结论为准，不声称可定位具体硬件故障点。
- 不引入云端 LLM、不联网、不引入 C ONNX Runtime、不改引擎与前端。
