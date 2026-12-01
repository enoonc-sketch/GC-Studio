#!/usr/bin/env python3
"""
P8.2 Local Diagnosis MLP Trainer (pure Python + numpy, zero external ONNX dependency).

Synthesizes training data from P8.1 rule thresholds with fixed seed=42, trains a
10 -> 16 (ReLU) -> 11 (Softmax) MLP, and writes:
  - backend/internal/diagnosis/model.onnx
  - backend/internal/diagnosis/model_card.json

Labeling rule (deterministic):
  Each sample x in [0, 2]^10 represents the 10 normalized P8.1 features (fault threshold = 1.0).
  The label is the highest-severity triggered rule (fault=3 > warning=2 > info=1); ties within
  the same severity go to the rule with the largest normalized feature value; if no rule
  triggers, the label is NO_FAULT (class 10).
"""

import datetime
import json
import math
import os
import struct
import numpy as np

SEED = 42
INPUT_DIM = 10
HIDDEN_DIM = 16
NUM_CLASSES = 11
LEARNING_RATE = 0.15
EPOCHS = 400
BATCH_SIZE = 64
OPSET_VERSION = 13

FAULT_CLASSES = [
    "BASELINE_DRIFT",
    "BASELINE_NOISE_HIGH",
    "PEAK_TAILING",
    "PEAK_FRONTING",
    "PEAK_SPLIT",
    "RETENTION_SHIFT",
    "RESOLUTION_LOW",
    "GHOST_PEAK",
    "OVEN_UNSTABLE",
    "PRESSURE_UNSTABLE",
    "NO_FAULT",
]

WARN_THRESH = np.array([0.5, 0.4, 0.75, 0.05, 1.0, 0.4, 0.05, 0.4, 0.4, 0.4], dtype=np.float32)
WARN_SEV = np.array([1, 2, 2, 2, 3, 2, 2, 2, 2, 2], dtype=np.int32)


def label_sample(x: np.ndarray) -> int:
    best_sev = 0
    best_val = -1.0
    best_cls = 10  # NO_FAULT
    for i in range(10):
        v = float(x[i])
        sev = 0
        if v > 1.0:
            sev = 3
        elif v > float(WARN_THRESH[i]):
            sev = int(WARN_SEV[i])
        if sev > best_sev or (sev > 0 and sev == best_sev and v > best_val):
            best_sev = sev
            best_val = v
            best_cls = i
    return best_cls


def generate_dataset(n_per_class: int = 220, seed: int = SEED):
    rng = np.random.default_rng(seed)
    xs, ys = [], []
    for c in range(10):
        for _ in range(n_per_class):
            x = rng.uniform(0.0, 0.35, size=10).astype(np.float32)
            x[3] = 0.0
            x[6] = 0.0
            if rng.random() < 0.7:
                x[c] = np.clip(rng.normal(1.35, 0.25), 1.02, 2.0)
            else:
                low = float(WARN_THRESH[c]) + 0.05
                x[c] = np.clip(rng.uniform(low, 1.05), low, 2.0)
            xs.append(x)
            ys.append(label_sample(x))
    for _ in range(n_per_class):
        x = rng.uniform(0.0, 0.35, size=10).astype(np.float32)
        x[3] = 0.0
        x[6] = 0.0
        xs.append(x)
        ys.append(label_sample(x))
    X = np.stack(xs, axis=0)
    y = np.array(ys, dtype=np.int64)
    perm = rng.permutation(len(X))
    return X[perm], y[perm]


def softmax(z: np.ndarray) -> np.ndarray:
    z = z - np.max(z, axis=1, keepdims=True)
    e = np.exp(z)
    return e / np.sum(e, axis=1, keepdims=True)


def train_mlp(X: np.ndarray, y: np.ndarray, epochs: int = EPOCHS, lr: float = LEARNING_RATE, batch_size: int = BATCH_SIZE, seed: int = SEED):
    rng = np.random.default_rng(seed + 1)
    n_train = int(len(X) * 0.8)
    X_tr, y_tr = X[:n_train], y[:n_train]
    X_va, y_va = X[n_train:], y[n_train:]

    W1 = (rng.standard_normal((INPUT_DIM, HIDDEN_DIM)) * math.sqrt(2.0 / INPUT_DIM)).astype(np.float32)
    b1 = np.zeros((HIDDEN_DIM,), dtype=np.float32)
    W2 = (rng.standard_normal((HIDDEN_DIM, NUM_CLASSES)) * math.sqrt(2.0 / HIDDEN_DIM)).astype(np.float32)
    b2 = np.zeros((NUM_CLASSES,), dtype=np.float32)

    for _ in range(epochs):
        idx = rng.permutation(n_train)
        for start in range(0, n_train, batch_size):
            b_idx = idx[start : start + batch_size]
            xb = X_tr[b_idx]
            yb = y_tr[b_idx]
            m = len(xb)

            z1 = xb @ W1 + b1
            h1 = np.maximum(0.0, z1)
            z2 = h1 @ W2 + b2
            probs = softmax(z2)

            dz2 = probs.copy()
            dz2[np.arange(m), yb] -= 1.0
            dz2 /= float(m)

            dW2 = h1.T @ dz2
            db2 = np.sum(dz2, axis=0)
            dh1 = dz2 @ W2.T
            dz1 = dh1 * (z1 > 0).astype(np.float32)
            dW1 = xb.T @ dz1
            db1 = np.sum(dz1, axis=0)

            W1 -= lr * dW1
            b1 -= lr * db1
            W2 -= lr * dW2
            b2 -= lr * db2

    va_probs = softmax(np.maximum(0.0, X_va @ W1 + b1) @ W2 + b2)
    va_acc = float(np.mean(np.argmax(va_probs, axis=1) == y_va))
    return W1, b1, W2, b2, va_acc, n_train, len(X_va)


# --- Minimal ONNX Protobuf Wire Encoder ---

def _varint(v: int) -> bytes:
    out = bytearray()
    while True:
        b = v & 0x7F
        v >>= 7
        if v:
            out.append(b | 0x80)
        else:
            out.append(b)
            break
    return bytes(out)


def _tag(field_num: int, wire_type: int) -> bytes:
    return _varint((field_num << 3) | wire_type)


def _bytes_field(field_num: int, data: bytes) -> bytes:
    return _tag(field_num, 2) + _varint(len(data)) + data


def _varint_field(field_num: int, val: int) -> bytes:
    return _tag(field_num, 0) + _varint(val)


def _tensor_proto(name: str, arr: np.ndarray) -> bytes:
    arr_f32 = np.ascontiguousarray(arr, dtype="<f4")
    buf = bytearray()
    for d in arr_f32.shape:
        buf += _varint_field(1, int(d))
    buf += _varint_field(2, 1)  # FLOAT
    buf += _bytes_field(8, name.encode("utf-8"))
    buf += _bytes_field(9, arr_f32.tobytes())
    return bytes(buf)


def _value_info_proto(name: str, dims) -> bytes:
    shape = bytearray()
    for d in dims:
        shape += _bytes_field(1, _varint_field(1, int(d)))
    tt = _varint_field(1, 1) + _bytes_field(2, bytes(shape))
    tp = _bytes_field(1, tt)
    return _bytes_field(1, name.encode("utf-8")) + _bytes_field(2, tp)


def _node_proto(op_type: str, inputs, outputs) -> bytes:
    buf = bytearray()
    for x in inputs:
        buf += _bytes_field(1, x.encode("utf-8"))
    for y in outputs:
        buf += _bytes_field(2, y.encode("utf-8"))
    buf += _bytes_field(4, op_type.encode("utf-8"))
    return bytes(buf)


def export_onnx(W1: np.ndarray, b1: np.ndarray, W2: np.ndarray, b2: np.ndarray) -> bytes:
    g = bytearray()
    g += _bytes_field(1, _node_proto("MatMul", ["input", "W1"], ["mm1"]))
    g += _bytes_field(1, _node_proto("Add", ["mm1", "b1"], ["add1"]))
    g += _bytes_field(1, _node_proto("Relu", ["add1"], ["relu1"]))
    g += _bytes_field(1, _node_proto("MatMul", ["relu1", "W2"], ["mm2"]))
    g += _bytes_field(1, _node_proto("Add", ["mm2", "b2"], ["logits"]))
    g += _bytes_field(1, _node_proto("Softmax", ["logits"], ["output"]))

    g += _bytes_field(5, _tensor_proto("W1", W1))
    g += _bytes_field(5, _tensor_proto("b1", b1))
    g += _bytes_field(5, _tensor_proto("W2", W2))
    g += _bytes_field(5, _tensor_proto("b2", b2))

    g += _bytes_field(11, _value_info_proto("input", [1, INPUT_DIM]))
    g += _bytes_field(12, _value_info_proto("output", [1, NUM_CLASSES]))

    opset = _bytes_field(1, b"") + _varint_field(2, OPSET_VERSION)
    model = bytearray()
    model += _varint_field(1, 7)  # ir_version = 7
    model += _bytes_field(7, bytes(g))
    model += _bytes_field(8, opset)
    return bytes(model)


def main():
    X, y = generate_dataset()
    W1, b1, W2, b2, va_acc, n_tr, n_va = train_mlp(X, y)
    onnx_bytes = export_onnx(W1, b1, W2, b2)

    repo_root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    out_dir = os.path.join(repo_root, "backend", "internal", "diagnosis")
    os.makedirs(out_dir, exist_ok=True)

    onnx_path = os.path.join(out_dir, "model.onnx")
    with open(onnx_path, "wb") as f:
        f.write(onnx_bytes)

    card = {
        "model_type": "MLP_10_16_11",
        "input_dim": INPUT_DIM,
        "hidden_dim": HIDDEN_DIM,
        "output_dim": NUM_CLASSES,
        "classes": FAULT_CLASSES,
        "train_size": n_tr,
        "holdout_size": n_va,
        "holdout_accuracy": round(va_acc, 6),
        "seed": SEED,
        "generated_at": datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"),
    }
    card_path = os.path.join(out_dir, "model_card.json")
    with open(card_path, "w", encoding="utf-8") as f:
        json.dump(card, f, indent=2, ensure_ascii=False)
        f.write("\n")

    print(f"Wrote {onnx_path} ({len(onnx_bytes)} bytes), holdout_accuracy={va_acc:.4f}")


if __name__ == "__main__":
    main()
