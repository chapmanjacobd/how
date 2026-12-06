package model

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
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
// "0" or "embedding.weight". The tensor is decoded in chunks so the whole
// file does not have to sit in memory alongside the float32 matrix.
func LoadEmbeddingMatrix(path string) (rows, dim int, values []float32, err error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, nil, err
	}
	defer func() {
		if closeErr := f.Close(); closeErr != nil && err == nil {
			err = closeErr
		}
	}()

	fileInfo, err := f.Stat()
	if err != nil {
		return 0, 0, nil, err
	}
	size := fileInfo.Size()
	if size < 8 {
		return 0, 0, nil, fmt.Errorf("%s: file is too short for safetensors", path)
	}

	var prefix [8]byte
	if _, err := io.ReadFull(f, prefix[:]); err != nil {
		return 0, 0, nil, fmt.Errorf("%s: read safetensors header length: %w", path, err)
	}
	headerLen := binary.LittleEndian.Uint64(prefix[:])
	if headerLen == 0 || headerLen > uint64(size-8) {
		return 0, 0, nil, fmt.Errorf("%s: invalid safetensors header length %d", path, headerLen)
	}
	header := make([]byte, int(headerLen))
	if _, err := io.ReadFull(f, header); err != nil {
		return 0, 0, nil, fmt.Errorf("%s: read safetensors header: %w", path, err)
	}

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
	payloadOffset := int64(8) + int64(headerLen)
	payloadSize := size - payloadOffset
	if start < 0 || end < start || int64(end) > payloadSize {
		return 0, 0, nil, fmt.Errorf("%s: tensor offsets [%d,%d) are outside the data section", path, start, end)
	}

	section := io.NewSectionReader(f, payloadOffset+int64(start), int64(end-start))
	values, err = decodeTensor(section, info.Dtype, end-start)
	if err != nil {
		return 0, 0, nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(values) != rows*dim {
		return 0, 0, nil, fmt.Errorf("%s: tensor has %d values, want %d", path, len(values), rows*dim)
	}
	return rows, dim, values, nil
}

func decodeTensor(r io.Reader, dtype string, length int) ([]float32, error) {
	switch dtype {
	case "F32":
		return decodeChunks(r, dtype, length, 4, func(b []byte) float32 {
			return math.Float32frombits(binary.LittleEndian.Uint32(b))
		})
	case "F64":
		return decodeChunks(r, dtype, length, 8, func(b []byte) float32 {
			return float32(math.Float64frombits(binary.LittleEndian.Uint64(b)))
		})
	case "F16":
		return decodeChunks(r, dtype, length, 2, func(b []byte) float32 {
			return float16ToFloat32(binary.LittleEndian.Uint16(b))
		})
	case "BF16":
		return decodeChunks(r, dtype, length, 2, func(b []byte) float32 {
			return math.Float32frombits(uint32(binary.LittleEndian.Uint16(b)) << 16)
		})
	case "I8":
		return decodeChunks(r, dtype, length, 1, func(b []byte) float32 {
			return float32(int8(b[0]))
		})
	default:
		return nil, fmt.Errorf("unsupported safetensors dtype %q", dtype)
	}
}

func decodeChunks(r io.Reader, dtype string, length, elemSize int, convert func([]byte) float32) ([]float32, error) {
	if length%elemSize != 0 {
		return nil, fmt.Errorf("%s tensor length %d is not a multiple of %d", dtype, length, elemSize)
	}
	out := make([]float32, length/elemSize)
	const chunkBytes = 64 << 10
	buf := make([]byte, chunkBytes-chunkBytes%elemSize)
	for offset := 0; offset < len(out); {
		count := min(len(out)-offset, len(buf)/elemSize)
		chunk := buf[:count*elemSize]
		if _, err := io.ReadFull(r, chunk); err != nil {
			return nil, err
		}
		for i := 0; i < count; i++ {
			out[offset+i] = convert(chunk[i*elemSize:])
		}
		offset += count
	}
	return out, nil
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
