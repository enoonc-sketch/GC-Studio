package ml

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"testing"
)

func pbVarint(v uint64) []byte {
	var out []byte
	for {
		b := byte(v & 0x7F)
		v >>= 7
		if v != 0 {
			out = append(out, b|0x80)
		} else {
			out = append(out, b)
			break
		}
	}
	return out
}

func pbTag(fieldNum, wireType uint64) []byte {
	return pbVarint((fieldNum << 3) | wireType)
}

func pbBytes(fieldNum uint64, data []byte) []byte {
	var buf bytes.Buffer
	buf.Write(pbTag(fieldNum, wireBytes))
	buf.Write(pbVarint(uint64(len(data))))
	buf.Write(data)
	return buf.Bytes()
}

func pbVarintField(fieldNum, val uint64) []byte {
	var buf bytes.Buffer
	buf.Write(pbTag(fieldNum, wireVarint))
	buf.Write(pbVarint(val))
	return buf.Bytes()
}

func makeTensorProto(name string, dims []int64, dataType int32, vals []float32) []byte {
	var buf bytes.Buffer
	for _, d := range dims {
		buf.Write(pbVarintField(1, uint64(d)))
	}
	buf.Write(pbVarintField(2, uint64(dataType)))
	buf.Write(pbBytes(8, []byte(name)))
	raw := make([]byte, len(vals)*4)
	for i, v := range vals {
		binary.LittleEndian.PutUint32(raw[i*4:(i+1)*4], math.Float32bits(v))
	}
	buf.Write(pbBytes(9, raw))
	return buf.Bytes()
}

func makeValueInfoProto(name string, dims []int64) []byte {
	var shape bytes.Buffer
	for _, d := range dims {
		dimMsg := pbVarintField(1, uint64(d))
		shape.Write(pbBytes(1, dimMsg))
	}
	tt := pbBytes(2, shape.Bytes())
	tp := pbBytes(1, tt)
	var vi bytes.Buffer
	vi.Write(pbBytes(1, []byte(name)))
	vi.Write(pbBytes(2, tp))
	return vi.Bytes()
}

func makeNodeProto(opType string, inputs, outputs []string) []byte {
	var buf bytes.Buffer
	for _, in := range inputs {
		buf.Write(pbBytes(1, []byte(in)))
	}
	for _, out := range outputs {
		buf.Write(pbBytes(2, []byte(out)))
	}
	buf.Write(pbBytes(4, []byte(opType)))
	return buf.Bytes()
}

func buildTinyTestModel(opset int64, opOverride string, nanWeight bool) []byte {
	// 2 -> 2 (Relu) -> 2 (Softmax)
	// W1 = [[1, -1], [0, 2]], b1 = [0.5, 0.0]
	// W2 = [[1, 0], [0, 1]],  b2 = [0.0, 0.0]
	w1 := []float32{1, -1, 0, 2}
	if nanWeight {
		w1[0] = float32(math.NaN())
	}
	b1 := []float32{0.5, 0.0}
	w2 := []float32{1, 0, 0, 1}
	b2 := []float32{0.0, 0.0}

	var g bytes.Buffer
	op1 := "MatMul"
	if opOverride != "" {
		op1 = opOverride
	}
	g.Write(pbBytes(1, makeNodeProto(op1, []string{"x", "W1"}, []string{"mm1"})))
	g.Write(pbBytes(1, makeNodeProto("Add", []string{"mm1", "b1"}, []string{"a1"})))
	g.Write(pbBytes(1, makeNodeProto("Relu", []string{"a1"}, []string{"r1"})))
	g.Write(pbBytes(1, makeNodeProto("MatMul", []string{"r1", "W2"}, []string{"mm2"})))
	g.Write(pbBytes(1, makeNodeProto("Add", []string{"mm2", "b2"}, []string{"a2"})))
	g.Write(pbBytes(1, makeNodeProto("Softmax", []string{"a2"}, []string{"y"})))

	g.Write(pbBytes(5, makeTensorProto("W1", []int64{2, 2}, TensorTypeFloat, w1)))
	g.Write(pbBytes(5, makeTensorProto("b1", []int64{2}, TensorTypeFloat, b1)))
	g.Write(pbBytes(5, makeTensorProto("W2", []int64{2, 2}, TensorTypeFloat, w2)))
	g.Write(pbBytes(5, makeTensorProto("b2", []int64{2}, TensorTypeFloat, b2)))
	g.Write(pbBytes(11, makeValueInfoProto("x", []int64{1, 2})))
	g.Write(pbBytes(12, makeValueInfoProto("y", []int64{1, 2})))

	var m bytes.Buffer
	// Include an unknown field (field 99, varint=123) to verify unknown-field skipping.
	m.Write(pbVarintField(99, 123))
	m.Write(pbBytes(7, g.Bytes()))
	m.Write(pbBytes(8, pbVarintField(2, uint64(opset))))
	return m.Bytes()
}

// Reference Case 1: Hand-calculated forward pass + 100x determinism.
// Input x = [1.0, -2.0]:
//
//	mm1 = [1*1 + (-2)*0, 1*(-1) + (-2)*2] = [1.0, -5.0]
//	a1  = [1.5, -5.0] -> r1 = Relu(a1) = [1.5, 0.0]
//	a2  = [1.5, 0.0]
//	y   = Softmax([1.5, 0.0]) = [e^1.5/(e^1.5+1), 1/(e^1.5+1)] = [0.8175744761936437, 0.18242552380635635]
func TestTinyModelForwardHandCalculatedAndDeterministic(t *testing.T) {
	raw := buildTinyTestModel(13, "", false)
	model, err := LoadONNX(raw, 2, 2)
	if err != nil {
		t.Fatalf("LoadONNX failed: %v", err)
	}

	x := []float32{1.0, -2.0}
	p0, err := model.Predict(x)
	if err != nil {
		t.Fatalf("Predict failed: %v", err)
	}

	want0 := math.Exp(1.5) / (math.Exp(1.5) + 1.0)
	want1 := 1.0 / (math.Exp(1.5) + 1.0)
	if math.Abs(p0[0]-want0) > 1e-6 || math.Abs(p0[1]-want1) > 1e-6 {
		t.Fatalf("forward mismatch: got=%v want=[%v %v]", p0, want0, want1)
	}

	// 100x byte-for-byte determinism check
	for i := 0; i < 100; i++ {
		pi, err := model.Predict(x)
		if err != nil {
			t.Fatalf("Predict #%d failed: %v", i, err)
		}
		if math.Float64bits(pi[0]) != math.Float64bits(p0[0]) || math.Float64bits(pi[1]) != math.Float64bits(p0[1]) {
			t.Fatalf("non-deterministic output at run %d", i)
		}
	}
}

// Reference Case 2: Validation rejections (oversized, opset > 13, unsupported op, NaN weight, truncated, non-FLOAT).
func TestONNXValidationRejections(t *testing.T) {
	// 1. Oversized > 64 KB
	if _, err := LoadONNX(make([]byte, MaxModelBytes+1), 2, 2); !errors.Is(err, ErrInvalidModel) {
		t.Fatalf("expected ErrInvalidModel for >64KB, got %v", err)
	}
	// 2. Opset > 13
	if _, err := LoadONNX(buildTinyTestModel(14, "", false), 2, 2); !errors.Is(err, ErrInvalidModel) {
		t.Fatalf("expected ErrInvalidModel for opset 14, got %v", err)
	}
	// 3. Unsupported op (Gemm)
	if _, err := LoadONNX(buildTinyTestModel(13, "Gemm", false), 2, 2); !errors.Is(err, ErrInvalidModel) {
		t.Fatalf("expected ErrInvalidModel for Gemm op, got %v", err)
	}
	// 4. NaN weight
	if _, err := LoadONNX(buildTinyTestModel(13, "", true), 2, 2); !errors.Is(err, ErrInvalidModel) {
		t.Fatalf("expected ErrInvalidModel for NaN weight, got %v", err)
	}
	// 5. Truncated wire bytes
	raw := buildTinyTestModel(13, "", false)
	if _, err := LoadONNX(raw[:len(raw)/2], 2, 2); !errors.Is(err, ErrInvalidModel) {
		t.Fatalf("expected ErrInvalidModel for truncated model, got %v", err)
	}
	// 6. Non-FLOAT tensor
	badTensor := makeTensorProto("bad", []int64{1}, 11, []float32{1.0}) // data_type=11 (DOUBLE)
	if _, err := parseTensorProto(badTensor); !errors.Is(err, ErrInvalidModel) {
		t.Fatalf("expected ErrInvalidModel for non-FLOAT tensor, got %v", err)
	}
	// 7. Input / Output shape mismatch
	if _, err := LoadONNX(raw, 3, 2); !errors.Is(err, ErrInvalidModel) {
		t.Fatalf("expected ErrInvalidModel for input shape mismatch, got %v", err)
	}
	if _, err := LoadONNX(raw, 2, 3); !errors.Is(err, ErrInvalidModel) {
		t.Fatalf("expected ErrInvalidModel for output shape mismatch, got %v", err)
	}
	// 8. Output probability sum != 1 (model ending in Add without Softmax)
	var gNoSM bytes.Buffer
	gNoSM.Write(pbBytes(1, makeNodeProto("MatMul", []string{"x", "W1"}, []string{"mm1"})))
	gNoSM.Write(pbBytes(1, makeNodeProto("Add", []string{"mm1", "b1"}, []string{"y"})))
	gNoSM.Write(pbBytes(5, makeTensorProto("W1", []int64{2, 2}, TensorTypeFloat, []float32{1, 0, 0, 1})))
	gNoSM.Write(pbBytes(5, makeTensorProto("b1", []int64{2}, TensorTypeFloat, []float32{0.2, 0.2})))
	gNoSM.Write(pbBytes(11, makeValueInfoProto("x", []int64{1, 2})))
	gNoSM.Write(pbBytes(12, makeValueInfoProto("y", []int64{1, 2})))
	var mNoSM bytes.Buffer
	mNoSM.Write(pbBytes(7, gNoSM.Bytes()))
	mNoSM.Write(pbBytes(8, pbVarintField(2, 13)))
	if _, err := LoadONNX(mNoSM.Bytes(), 2, 2); !errors.Is(err, ErrInference) {
		t.Fatalf("expected ErrInference for output sum != 1, got %v", err)
	}
}
