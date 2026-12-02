package ml

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

const (
	MaxModelBytes   = 64 * 1024 // 64 KB
	MaxOpsetVersion = 13
	TensorTypeFloat = 1 // ONNX TensorProto.FLOAT

	wireVarint  = 0
	wireFixed64 = 1
	wireBytes   = 2
	wireFixed32 = 5
)

var (
	ErrInvalidModel = errors.New("ONNX 模型文件无效")
	ErrInference    = errors.New("模型前向推理失败")
)

func invalidModelFmt(detail, why, validRange string) error {
	return fmt.Errorf("%w: %s：%s；正确范围：%s", ErrInvalidModel, detail, why, validRange)
}

func inferFmt(detail, why, validRange string) error {
	return fmt.Errorf("%w: %s：%s；正确范围：%s", ErrInference, detail, why, validRange)
}

type onnxModel struct {
	OpsetVersion int64
	Graph        onnxGraph
}

type onnxGraph struct {
	Nodes        []onnxNode
	Initializers []onnxTensor
	Inputs       []onnxValueInfo
	Outputs      []onnxValueInfo
}

type onnxNode struct {
	OpType  string
	Inputs  []string
	Outputs []string
}

type onnxTensor struct {
	Name     string
	Dims     []int64
	DataType int32
	Data     []float32
}

type onnxValueInfo struct {
	Name string
	Dims []int64
}

type wireReader struct {
	buf []byte
	pos int
}

func (r *wireReader) eof() bool {
	return r.pos >= len(r.buf)
}

func (r *wireReader) readVarint() (uint64, error) {
	var val uint64
	var shift uint
	for {
		if r.pos >= len(r.buf) {
			return 0, invalidModelFmt("protobuf varint 截断", "文件提前结束导致变长整数不完整", "完整的 ONNX 二进制文件")
		}
		b := r.buf[r.pos]
		r.pos++
		val |= uint64(b&0x7F) << shift
		if (b & 0x80) == 0 {
			return val, nil
		}
		shift += 7
		if shift >= 64 {
			return 0, invalidModelFmt("protobuf varint 溢出", "变长整数超过 64 位编码长度", "合法 protobuf varint")
		}
	}
}

func (r *wireReader) readBytes() ([]byte, error) {
	n, err := r.readVarint()
	if err != nil {
		return nil, err
	}
	if n > uint64(len(r.buf)-r.pos) {
		return nil, invalidModelFmt("protobuf length-delimited 字段截断", "声明长度超出剩余字节数", "完整的 ONNX 二进制文件")
	}
	out := r.buf[r.pos : r.pos+int(n)]
	r.pos += int(n)
	return out, nil
}

func (r *wireReader) readFixed32() (uint32, error) {
	if r.pos+4 > len(r.buf) {
		return 0, invalidModelFmt("protobuf fixed32 字段截断", "剩余字节不足 4 字节", "完整的 ONNX 二进制文件")
	}
	v := binary.LittleEndian.Uint32(r.buf[r.pos : r.pos+4])
	r.pos += 4
	return v, nil
}

func (r *wireReader) skipField(wireType uint64) error {
	switch wireType {
	case wireVarint:
		_, err := r.readVarint()
		return err
	case wireFixed64:
		if r.pos+8 > len(r.buf) {
			return invalidModelFmt("protobuf fixed64 字段截断", "剩余字节不足 8 字节", "完整的 ONNX 二进制文件")
		}
		r.pos += 8
		return nil
	case wireBytes:
		_, err := r.readBytes()
		return err
	case wireFixed32:
		_, err := r.readFixed32()
		return err
	default:
		return invalidModelFmt(fmt.Sprintf("不支持的 protobuf wire 类型 %d", wireType), "无法跳过未知字段", "wire 类型 0/1/2/5")
	}
}

func parseModelProto(data []byte) (onnxModel, error) {
	if len(data) == 0 {
		return onnxModel{}, invalidModelFmt("模型文件为空", "无法解析任何 ONNX 结构", "1 字节到 64 KB 的有效 .onnx 文件")
	}
	if len(data) > MaxModelBytes {
		return onnxModel{}, invalidModelFmt(fmt.Sprintf("模型文件大小 %d 字节超过上限", len(data)), "小型 MLP 模型不应超过 64 KB", "<= 65536 字节")
	}

	var m onnxModel
	r := &wireReader{buf: data}
	hasGraph := false
	for !r.eof() {
		tag, err := r.readVarint()
		if err != nil {
			return onnxModel{}, err
		}
		fieldNum := tag >> 3
		wireType := tag & 0x07

		switch {
		case fieldNum == 7 && wireType == wireBytes:
			gb, err := r.readBytes()
			if err != nil {
				return onnxModel{}, err
			}
			g, err := parseGraphProto(gb)
			if err != nil {
				return onnxModel{}, err
			}
			m.Graph = g
			hasGraph = true
		case fieldNum == 8 && wireType == wireBytes:
			ob, err := r.readBytes()
			if err != nil {
				return onnxModel{}, err
			}
			ver, err := parseOpsetImportProto(ob)
			if err != nil {
				return onnxModel{}, err
			}
			if ver > m.OpsetVersion {
				m.OpsetVersion = ver
			}
		default:
			if err := r.skipField(wireType); err != nil {
				return onnxModel{}, err
			}
		}
	}

	if !hasGraph {
		return onnxModel{}, invalidModelFmt("模型缺少 GraphProto（字段 7）", "ONNX 模型必须包含计算图定义", "包含 graph 的标准 ONNX 文件")
	}
	if m.OpsetVersion <= 0 || m.OpsetVersion > MaxOpsetVersion {
		return onnxModel{}, invalidModelFmt(
			fmt.Sprintf("ONNX opset 版本 %d 不受支持", m.OpsetVersion),
			"本最小推理引擎仅校验并支持 opset 1 到 13",
			"1 <= opset_version <= 13",
		)
	}
	return m, nil
}

func parseOpsetImportProto(data []byte) (int64, error) {
	var ver int64
	r := &wireReader{buf: data}
	for !r.eof() {
		tag, err := r.readVarint()
		if err != nil {
			return 0, err
		}
		fieldNum := tag >> 3
		wireType := tag & 0x07
		if fieldNum == 2 && wireType == wireVarint {
			v, err := r.readVarint()
			if err != nil {
				return 0, err
			}
			ver = int64(v)
		} else {
			if err := r.skipField(wireType); err != nil {
				return 0, err
			}
		}
	}
	return ver, nil
}

func parseGraphProto(data []byte) (onnxGraph, error) {
	var g onnxGraph
	r := &wireReader{buf: data}
	for !r.eof() {
		tag, err := r.readVarint()
		if err != nil {
			return onnxGraph{}, err
		}
		fieldNum := tag >> 3
		wireType := tag & 0x07
		switch {
		case fieldNum == 1 && wireType == wireBytes:
			nb, err := r.readBytes()
			if err != nil {
				return onnxGraph{}, err
			}
			n, err := parseNodeProto(nb)
			if err != nil {
				return onnxGraph{}, err
			}
			g.Nodes = append(g.Nodes, n)
		case fieldNum == 5 && wireType == wireBytes:
			tb, err := r.readBytes()
			if err != nil {
				return onnxGraph{}, err
			}
			t, err := parseTensorProto(tb)
			if err != nil {
				return onnxGraph{}, err
			}
			g.Initializers = append(g.Initializers, t)
		case fieldNum == 11 && wireType == wireBytes:
			vb, err := r.readBytes()
			if err != nil {
				return onnxGraph{}, err
			}
			vi, err := parseValueInfoProto(vb)
			if err != nil {
				return onnxGraph{}, err
			}
			g.Inputs = append(g.Inputs, vi)
		case fieldNum == 12 && wireType == wireBytes:
			vb, err := r.readBytes()
			if err != nil {
				return onnxGraph{}, err
			}
			vi, err := parseValueInfoProto(vb)
			if err != nil {
				return onnxGraph{}, err
			}
			g.Outputs = append(g.Outputs, vi)
		default:
			if err := r.skipField(wireType); err != nil {
				return onnxGraph{}, err
			}
		}
	}
	return g, nil
}

func parseNodeProto(data []byte) (onnxNode, error) {
	var n onnxNode
	r := &wireReader{buf: data}
	for !r.eof() {
		tag, err := r.readVarint()
		if err != nil {
			return onnxNode{}, err
		}
		fieldNum := tag >> 3
		wireType := tag & 0x07
		switch {
		case fieldNum == 1 && wireType == wireBytes:
			b, err := r.readBytes()
			if err != nil {
				return onnxNode{}, err
			}
			n.Inputs = append(n.Inputs, string(b))
		case fieldNum == 2 && wireType == wireBytes:
			b, err := r.readBytes()
			if err != nil {
				return onnxNode{}, err
			}
			n.Outputs = append(n.Outputs, string(b))
		case fieldNum == 4 && wireType == wireBytes:
			b, err := r.readBytes()
			if err != nil {
				return onnxNode{}, err
			}
			n.OpType = string(b)
		default:
			if err := r.skipField(wireType); err != nil {
				return onnxNode{}, err
			}
		}
	}
	return n, nil
}

func parseTensorProto(data []byte) (onnxTensor, error) {
	var t onnxTensor
	r := &wireReader{buf: data}
	for !r.eof() {
		tag, err := r.readVarint()
		if err != nil {
			return onnxTensor{}, err
		}
		fieldNum := tag >> 3
		wireType := tag & 0x07
		switch {
		case fieldNum == 1 && wireType == wireVarint:
			v, err := r.readVarint()
			if err != nil {
				return onnxTensor{}, err
			}
			t.Dims = append(t.Dims, int64(v))
		case fieldNum == 1 && wireType == wireBytes:
			pb, err := r.readBytes()
			if err != nil {
				return onnxTensor{}, err
			}
			pr := &wireReader{buf: pb}
			for !pr.eof() {
				v, err := pr.readVarint()
				if err != nil {
					return onnxTensor{}, err
				}
				t.Dims = append(t.Dims, int64(v))
			}
		case fieldNum == 2 && wireType == wireVarint:
			v, err := r.readVarint()
			if err != nil {
				return onnxTensor{}, err
			}
			t.DataType = int32(v)
		case fieldNum == 4 && wireType == wireFixed32:
			bits, err := r.readFixed32()
			if err != nil {
				return onnxTensor{}, err
			}
			t.Data = append(t.Data, math.Float32frombits(bits))
		case fieldNum == 4 && wireType == wireBytes:
			pb, err := r.readBytes()
			if err != nil {
				return onnxTensor{}, err
			}
			if len(pb)%4 != 0 {
				return onnxTensor{}, invalidModelFmt("TensorProto float_data 长度非 4 的倍数", "float32 数据截断", "4 字节对齐的 float32 序列")
			}
			for i := 0; i < len(pb); i += 4 {
				t.Data = append(t.Data, math.Float32frombits(binary.LittleEndian.Uint32(pb[i:i+4])))
			}
		case fieldNum == 8 && wireType == wireBytes:
			b, err := r.readBytes()
			if err != nil {
				return onnxTensor{}, err
			}
			t.Name = string(b)
		case fieldNum == 9 && wireType == wireBytes:
			rb, err := r.readBytes()
			if err != nil {
				return onnxTensor{}, err
			}
			if len(rb)%4 != 0 {
				return onnxTensor{}, invalidModelFmt("TensorProto raw_data 长度非 4 的倍数", "小端 float32 字节流截断", "4 字节对齐的 raw_data")
			}
			t.Data = make([]float32, 0, len(rb)/4)
			for i := 0; i < len(rb); i += 4 {
				t.Data = append(t.Data, math.Float32frombits(binary.LittleEndian.Uint32(rb[i:i+4])))
			}
		default:
			if err := r.skipField(wireType); err != nil {
				return onnxTensor{}, err
			}
		}
	}

	if t.DataType != TensorTypeFloat {
		return onnxTensor{}, invalidModelFmt(
			fmt.Sprintf("张量 %s 数据类型 %d 非 FLOAT", t.Name, t.DataType),
			"本推理引擎仅支持单精度浮点（data_type=1）权重",
			"data_type = 1 (FLOAT)",
		)
	}
	expected := int64(1)
	for _, d := range t.Dims {
		if d <= 0 {
			return onnxTensor{}, invalidModelFmt(fmt.Sprintf("张量 %s 维度 %d 非正", t.Name, d), "权重维度必须为正整数", "> 0")
		}
		expected *= d
	}
	if int64(len(t.Data)) != expected {
		return onnxTensor{}, invalidModelFmt(
			fmt.Sprintf("张量 %s 元素数量 %d 与维度乘积 %d 不符", t.Name, len(t.Data), expected),
			"权重数据不完整或维度声明错误",
			fmt.Sprintf("%d 个 float32 元素", expected),
		)
	}
	for i, v := range t.Data {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return onnxTensor{}, invalidModelFmt(
				fmt.Sprintf("张量 %s 第 %d 个权重为 NaN/Inf", t.Name, i),
				"非有限权重会导致推理输出发散",
				"全部权重为有限 float32",
			)
		}
	}
	return t, nil
}

func parseValueInfoProto(data []byte) (onnxValueInfo, error) {
	var vi onnxValueInfo
	r := &wireReader{buf: data}
	for !r.eof() {
		tag, err := r.readVarint()
		if err != nil {
			return onnxValueInfo{}, err
		}
		fieldNum := tag >> 3
		wireType := tag & 0x07
		switch {
		case fieldNum == 1 && wireType == wireBytes:
			b, err := r.readBytes()
			if err != nil {
				return onnxValueInfo{}, err
			}
			vi.Name = string(b)
		case fieldNum == 2 && wireType == wireBytes:
			tb, err := r.readBytes()
			if err != nil {
				return onnxValueInfo{}, err
			}
			dims, err := parseTypeProtoDims(tb)
			if err != nil {
				return onnxValueInfo{}, err
			}
			vi.Dims = dims
		default:
			if err := r.skipField(wireType); err != nil {
				return onnxValueInfo{}, err
			}
		}
	}
	return vi, nil
}

func parseTypeProtoDims(data []byte) ([]int64, error) {
	r := &wireReader{buf: data}
	for !r.eof() {
		tag, err := r.readVarint()
		if err != nil {
			return nil, err
		}
		fieldNum := tag >> 3
		wireType := tag & 0x07
		if fieldNum == 1 && wireType == wireBytes { // tensor_type
			ttb, err := r.readBytes()
			if err != nil {
				return nil, err
			}
			tr := &wireReader{buf: ttb}
			for !tr.eof() {
				ttag, err := tr.readVarint()
				if err != nil {
					return nil, err
				}
				if (ttag>>3) == 2 && (ttag&0x07) == wireBytes { // shape
					sb, err := tr.readBytes()
					if err != nil {
						return nil, err
					}
					return parseTensorShapeProto(sb)
				}
				if err := tr.skipField(ttag & 0x07); err != nil {
					return nil, err
				}
			}
		} else {
			if err := r.skipField(wireType); err != nil {
				return nil, err
			}
		}
	}
	return nil, nil
}

func parseTensorShapeProto(data []byte) ([]int64, error) {
	var dims []int64
	r := &wireReader{buf: data}
	for !r.eof() {
		tag, err := r.readVarint()
		if err != nil {
			return nil, err
		}
		if (tag>>3) == 1 && (tag&0x07) == wireBytes { // dim
			db, err := r.readBytes()
			if err != nil {
				return nil, err
			}
			dr := &wireReader{buf: db}
			for !dr.eof() {
				dtag, err := dr.readVarint()
				if err != nil {
					return nil, err
				}
				if (dtag>>3) == 1 && (dtag&0x07) == wireVarint {
					v, err := dr.readVarint()
					if err != nil {
						return nil, err
					}
					dims = append(dims, int64(v))
				} else {
					if err := dr.skipField(dtag & 0x07); err != nil {
						return nil, err
					}
				}
			}
		} else {
			if err := r.skipField(tag & 0x07); err != nil {
				return nil, err
			}
		}
	}
	return dims, nil
}
