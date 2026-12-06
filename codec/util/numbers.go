package util

import (
	"encoding/base64"
	"fmt"
	"math"
	"math/big"
)

// NormalizeNumbers converts sized Go integer, float, and byte-slice types from
// binary decoders into int, *big.Int, float64, and base64 string, which gojq accepts.
func NormalizeNumbers(value any) any {
	switch v := value.(type) {
	case int8:
		return int(v)
	case int16:
		return int(v)
	case int32:
		return int(v)
	case int64:
		if v >= math.MinInt && v <= math.MaxInt {
			return int(v)
		}
		return big.NewInt(v)
	case uint:
		return normalizeUint(uint64(v))
	case uint8:
		return int(v)
	case uint16:
		return int(v)
	case uint32:
		return normalizeUint(uint64(v))
	case uint64:
		return normalizeUint(v)
	case float32:
		return float64(v)
	case *big.Int:
		return NormalizeBigInt(v)
	case []byte:
		return base64.StdEncoding.EncodeToString(v)
	case map[string]any:
		for key, item := range v {
			v[key] = NormalizeNumbers(item)
		}
	case []any:
		for i, item := range v {
			v[i] = NormalizeNumbers(item)
		}
	}
	return value
}

func normalizeUint(v uint64) any {
	if v <= math.MaxInt {
		return int(v)
	}
	return new(big.Int).SetUint64(v)
}

// NormalizeBigInt returns n as an int when it fits, and n itself otherwise.
func NormalizeBigInt(n *big.Int) any {
	if n == nil {
		return nil
	}
	if n.IsInt64() {
		if i := n.Int64(); i >= math.MinInt && i <= math.MaxInt {
			return int(i)
		}
	}
	return n
}

// ParseInteger parses s as a plain base-10 integer literal (optional sign
// followed by ASCII digits) without invoking float parsing.
func ParseInteger(s string) (*big.Int, bool) {
	if s == "" {
		return nil, false
	}
	digits := s
	if digits[0] == '-' || digits[0] == '+' {
		digits = digits[1:]
		if digits == "" {
			return nil, false
		}
	}
	for i := 0; i < len(digits); i++ {
		if digits[i] < '0' || digits[i] > '9' {
			return nil, false
		}
	}
	return new(big.Int).SetString(s, 10)
}

// ReplaceBigInts returns v with each *big.Int replaced by replace(n). Containers
// are copied only when something inside them is replaced, so v is not modified.
func ReplaceBigInts(v any, replace func(*big.Int) (any, error)) (any, error) {
	out, _, err := replaceBigInts(v, replace)
	return out, err
}

func replaceBigInts(v any, replace func(*big.Int) (any, error)) (any, bool, error) {
	switch val := v.(type) {
	case *big.Int:
		if val == nil {
			return v, false, nil
		}
		replaced, err := replace(val)
		return replaced, true, err
	case map[string]any:
		var out map[string]any
		for key, item := range val {
			replaced, changed, err := replaceBigInts(item, replace)
			if err != nil {
				return nil, false, err
			}
			if changed && out == nil {
				out = make(map[string]any, len(val))
				for k, existing := range val {
					out[k] = existing
				}
			}
			if changed {
				out[key] = replaced
			}
		}
		if out != nil {
			return out, true, nil
		}
	case []any:
		var out []any
		for i, item := range val {
			replaced, changed, err := replaceBigInts(item, replace)
			if err != nil {
				return nil, false, err
			}
			if changed && out == nil {
				out = make([]any, len(val))
				copy(out, val)
			}
			if changed {
				out[i] = replaced
			}
		}
		if out != nil {
			return out, true, nil
		}
	}
	return v, false, nil
}

// FixedSizeInt returns n as an int64 or uint64 for formats whose integers are
// at most 64 bits, or an error naming the format when n does not fit.
func FixedSizeInt(n *big.Int, format string) (any, error) {
	if n == nil {
		return nil, fmt.Errorf("nil integer for %s", format)
	}
	if n.IsInt64() {
		return n.Int64(), nil
	}
	if n.IsUint64() {
		return n.Uint64(), nil
	}
	return nil, fmt.Errorf("integer %s is out of range for %s", n, format)
}
