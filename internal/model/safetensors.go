package model

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
)

type tensorInfo struct {
	Dtype       string `json:"dtype"`
	Shape       []int  `json:"shape"`
	DataOffsets []int  `json:"data_offsets"`
}

// LoadEmbeddingMatrix reads the first embedding matrix from a safetensors
// file. Model2Vec exports store it under "embeddings"; a few converters use
// "0" or "embedding.weight".
func LoadEmbeddingMatrix(path string) (rows, dim int, values []float32, err error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, 0, nil, err
	}
	if len(data) < 8 {
		return 0, 0, nil, fmt.Errorf("%s: file is too short for safetensors", path)
	}

	headerLen := binary.LittleEndian.Uint64(data[:8])
	if headerLen > uint64(len(data)-8) {
		return 0, 0, nil, fmt.Errorf("%s: invalid safetensors header length %d", path, headerLen)
	}
	header := data[8 : 8+headerLen]
	payload := data[8+headerLen:]

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(header, &raw); err != nil {
		return 0, 0, nil, fmt.Errorf("%s: parse safetensors header: %w", path, err)
	}

	var info tensorInfo
	for _, name := range []string{"embeddings", "0", "embedding.weight"} {
		if msg, ok := raw[name]; ok {
			if err := json.Unmarshal(msg, &info); err != nil {
				return 0, 0, nil, fmt.Errorf("%s: parse tensor %q: %w", path, name, err)
			}
			break
		}
	}
	if len(info.Shape) != 2 || len(info.DataOffsets) != 2 {
		return 0, 0, nil, fmt.Errorf("%s: no 2-D embedding tensor found", path)
	}
	rows, dim = info.Shape[0], info.Shape[1]
	start, end := info.DataOffsets[0], info.DataOffsets[1]
	if start < 0 || end < start || end > len(payload) {
		return 0, 0, nil, fmt.Errorf("%s: tensor offsets [%d,%d) are outside the data section", path, start, end)
	}

	values, err = decodeTensor(info.Dtype, payload[start:end])
	if err != nil {
		return 0, 0, nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(values) != rows*dim {
		return 0, 0, nil, fmt.Errorf("%s: tensor has %d values, want %d", path, len(values), rows*dim)
	}
	return rows, dim, values, nil
}

func decodeTensor(dtype string, data []byte) ([]float32, error) {
	switch dtype {
	case "F32":
		if len(data)%4 != 0 {
			return nil, fmt.Errorf("F32 tensor length %d is not a multiple of 4", len(data))
		}
		out := make([]float32, len(data)/4)
		for i := range out {
			out[i] = math.Float32frombits(binary.LittleEndian.Uint32(data[i*4:]))
		}
		return out, nil
	case "F64":
		if len(data)%8 != 0 {
			return nil, fmt.Errorf("F64 tensor length %d is not a multiple of 8", len(data))
		}
		out := make([]float32, len(data)/8)
		for i := range out {
			out[i] = float32(math.Float64frombits(binary.LittleEndian.Uint64(data[i*8:])))
		}
		return out, nil
	case "F16":
		if len(data)%2 != 0 {
			return nil, fmt.Errorf("F16 tensor length %d is not a multiple of 2", len(data))
		}
		out := make([]float32, len(data)/2)
		for i := range out {
			out[i] = float16ToFloat32(binary.LittleEndian.Uint16(data[i*2:]))
		}
		return out, nil
	case "BF16":
		if len(data)%2 != 0 {
			return nil, fmt.Errorf("BF16 tensor length %d is not a multiple of 2", len(data))
		}
		out := make([]float32, len(data)/2)
		for i := range out {
			out[i] = math.Float32frombits(uint32(binary.LittleEndian.Uint16(data[i*2:])) << 16)
		}
		return out, nil
	case "I8":
		out := make([]float32, len(data))
		for i, v := range data {
			out[i] = float32(int8(v))
		}
		return out, nil
	default:
		return nil, fmt.Errorf("unsupported safetensors dtype %q", dtype)
	}
}

func float16ToFloat32(h uint16) float32 {
	sign := uint32(h>>15) << 31
	exp := uint32(h>>10) & 0x1F
	mant := uint32(h) & 0x3FF

	switch exp {
	case 0:
		if mant == 0 {
			return math.Float32frombits(sign)
		}
		// Subnormal half: normalize the mantissa.
		exp = 127 - 15 + 1
		for mant&0x400 == 0 {
			mant <<= 1
			exp--
		}
		mant &= 0x3FF
		return math.Float32frombits(sign | exp<<23 | mant<<13)
	case 0x1F:
		if mant == 0 {
			return math.Float32frombits(sign | 0x7F800000)
		}
		return math.Float32frombits(sign | 0x7F800000 | mant<<13)
	default:
		exp = exp - 15 + 127
		return math.Float32frombits(sign | exp<<23 | mant<<13)
	}
}
