package chromatogram

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"math"
	"strconv"
	"strings"
)

type parsedCSV struct {
	Points   []SamplePoint
	TimeMinS float64
	TimeMaxS float64
}

func detectDelimiterAndHeader(lines []string) (rune, int, error) {
	delimiters := []rune{',', ';', '\t'}
	for idx, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		for _, delim := range delimiters {
			r := csv.NewReader(strings.NewReader(trimmed))
			r.Comma = delim
			r.TrimLeadingSpace = true
			cols, err := r.Read()
			if err == nil && len(cols) == 2 {
				c0 := strings.ToLower(strings.TrimSpace(cols[0]))
				c1 := strings.ToLower(strings.TrimSpace(cols[1]))
				validCol0 := c0 == "time_s" || c0 == "time"
				validCol1 := c1 == "response" || c1 == "signal"
				if !validCol0 || !validCol1 {
					return 0, 0, invalidFmt(
						fmtColsHeaderError(cols[0], cols[1]),
						"规范两列 CSV 必须包含时间列与响应列，其他列名无法映射至采样时间与检测器响应",
						"第一列为 time_s 或 time，第二列为 response 或 signal（大小写不敏感）",
					)
				}
				return delim, idx, nil
			}
		}
		return 0, 0, invalidFmt(
			"CSV 表头列数或分隔符不符合两列规范",
			"当前仅支持以逗号 (,)、分号 (;) 或制表符 (\\t) 分隔的恰好两列谱图数据",
			"首条非空非注释行须为两列有效表头（如 time_s,response）",
		)
	}
	return 0, 0, invalidFmt(
		"CSV 文件为空或仅包含空行与注释行",
		"缺少表头与采样数据点，无法构建色谱时间序列",
		"文件大小 <= 10 MB 且至少包含表头与 2 个有效采样点",
	)
}

func fmtColsHeaderError(c0, c1 string) string {
	return "表头列名无效（当前为 [" + strings.TrimSpace(c0) + ", " + strings.TrimSpace(c1) + "]）"
}

func parseChromatogramCSV(data []byte) (parsedCSV, error) {
	if int64(len(data)) > MaxCSVFileBytes {
		return parsedCSV{}, invalidFmt(
			"CSV 文件大小超出上限（10 MB）",
			"超大文件会消耗过多内存与数据库写入时间，影响本地工作台响应",
			"文件大小 <= 10 MB（10485760 字节）",
		)
	}
	if len(data) == 0 {
		return parsedCSV{}, invalidFmt(
			"CSV 文件内容为空",
			"零字节文件没有任何采样点，无法导入色谱数据",
			"非空两列 CSV 文件，至少包含表头与 2 个有效采样点",
		)
	}

	// Strip UTF-8 BOM if present (common in Excel-exported CSV files).
	cleaned := bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	// Normalize CRLF/CR to LF before scanning lines.
	normalized := bytes.ReplaceAll(cleaned, []byte("\r\n"), []byte("\n"))
	normalized = bytes.ReplaceAll(normalized, []byte("\r"), []byte("\n"))

	var lines []string
	sc := bufio.NewScanner(bytes.NewReader(normalized))
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	if err := sc.Err(); err != nil {
		if err == bufio.ErrTooLong {
			return parsedCSV{}, invalidFmt(
				"CSV 单行长度超出缓冲区上限",
				"超长单行可能包含损坏文本或异常数据",
				"单行长度 <= 4 MB 的标准两列 CSV 行",
			)
		}
		return parsedCSV{}, invalidFmt(
			"读取 CSV 行失败",
			"文件内容存在编码或结构损坏，无法解析",
			"合法 UTF-8 两列 CSV 文本",
		)
	}

	delim, headerIdx, err := detectDelimiterAndHeader(lines)
	if err != nil {
		return parsedCSV{}, err
	}

	points := make([]SamplePoint, 0, len(lines)-headerIdx-1)
	seq := 0
	for lineNo := headerIdx + 1; lineNo < len(lines); lineNo++ {
		raw := strings.TrimSpace(lines[lineNo])
		if raw == "" || strings.HasPrefix(raw, "#") {
			continue
		}

		reader := csv.NewReader(strings.NewReader(raw))
		reader.Comma = delim
		reader.TrimLeadingSpace = true
		cols, err := reader.Read()
		if err != nil || len(cols) != 2 {
			return parsedCSV{}, invalidFmt(
				"第 "+(strconv.Itoa(lineNo+1))+" 行不是恰好两列",
				"每条采样记录必须同时具备时间与响应两项数值，缺列或多列均会导致解析错位",
				"每行恰好两列有限数值（如 0.5,12.3）",
			)
		}

		tStr := strings.TrimSpace(cols[0])
		yStr := strings.TrimSpace(cols[1])
		if tStr == "" || yStr == "" {
			return parsedCSV{}, invalidFmt(
				"第 "+(strconv.Itoa(lineNo+1))+" 行存在空数值",
				"时间或响应为空会导致采样点缺失，无法建立连续时间序列",
				"两列均须填入有限数字（拒绝空值、NaN、Inf）",
			)
		}

		tVal, errT := strconv.ParseFloat(tStr, 64)
		yVal, errY := strconv.ParseFloat(yStr, 64)
		if errT != nil || errY != nil || math.IsNaN(tVal) || math.IsInf(tVal, 0) || math.IsNaN(yVal) || math.IsInf(yVal, 0) {
			return parsedCSV{}, invalidFmt(
				"第 "+(strconv.Itoa(lineNo+1))+" 行包含非数字或 NaN/Inf",
				"非有限数值会导致后续峰检出与梯形积分产生无效结果",
				"两列均须为有限十进制浮点数",
			)
		}

		if seq > 0 && tVal <= points[seq-1].TS {
			return parsedCSV{}, invalidFmt(
				"第 "+(strconv.Itoa(lineNo+1))+" 行时间未严格递增",
				"色谱采样时间随顺序推进须严格递增，重复或倒退时间会导致积分区间错乱与峰序异常",
				"后续采样点 t_s 须严格大于前一点 t_s",
			)
		}

		points = append(points, SamplePoint{
			Seq:      seq,
			TS:       tVal,
			Response: yVal,
		})
		seq++
	}

	if len(points) < 2 {
		return parsedCSV{}, invalidFmt(
			"有效采样点数不足 2 个",
			"单个或零个采样点无法构成时间区间，无法进行任何梯形积分与峰检出",
			"至少 2 个时间严格递增的采样点",
		)
	}

	return parsedCSV{
		Points:   points,
		TimeMinS: points[0].TS,
		TimeMaxS: points[len(points)-1].TS,
	}, nil
}
