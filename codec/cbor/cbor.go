package cbor

import (
	"math/big"
	"reflect"

	"github.com/JFryy/qq/codec/util"
	"github.com/fxamacker/cbor/v2"
)

var decMode cbor.DecMode

func init() {
	var err error
	decMode, err = cbor.DecOptions{
		// Decode CBOR maps to map[string]any instead of map[interface{}]any
		// so downstream JSON marshaling works correctly.
		DefaultMapType: reflect.TypeOf(map[string]any{}),
	}.DecMode()
	if err != nil {
		panic(err)
	}
}

type Codec struct{}

func (c *Codec) Unmarshal(data []byte, v any) error {
	if err := decMode.Unmarshal(data, v); err != nil {
		return err
	}
	if ptr, ok := v.(*any); ok {
		*ptr = util.NormalizeNumbers(normalizeCBORBigInts(*ptr))
	}
	return nil
}

// normalizeCBORBigInts converts value-typed big.Int returned by fxamacker/cbor
// for CBOR bignum tags into *big.Int before util.NormalizeNumbers runs.
func normalizeCBORBigInts(value any) any {
	switch v := value.(type) {
	case big.Int:
		n := v
		return &n
	case map[string]any:
		for k, item := range v {
			v[k] = normalizeCBORBigInts(item)
		}
	case []any:
		for i, item := range v {
			v[i] = normalizeCBORBigInts(item)
		}
	}
	return value
}

func (c *Codec) Marshal(v any) ([]byte, error) {
	return cbor.Marshal(v)
}
