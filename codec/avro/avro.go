package avro

import (
	"bytes"
	"fmt"
	"math/big"
	"sort"
	"strings"

	qqjson "github.com/JFryy/qq/codec/json"
	"github.com/JFryy/qq/codec/util"
	"github.com/iskorotkov/avro/v2/ocf"
)

type Codec struct{}

func (c *Codec) Unmarshal(data []byte, v any) error {
	dec, err := ocf.NewDecoder(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("error creating avro decoder: %v", err)
	}

	var records []map[string]any
	for dec.HasNext() {
		var record map[string]any
		if err := dec.Decode(&record); err != nil {
			return fmt.Errorf("error decoding avro record: %v", err)
		}
		records = append(records, record)
	}
	if err := dec.Error(); err != nil {
		return fmt.Errorf("avro decode error: %v", err)
	}

	// JSON roundtrip normalises numeric types (same approach as parquet codec)
	jsonData, err := qqjson.MarshalCompact(records)
	if err != nil {
		return fmt.Errorf("error marshaling to JSON: %v", err)
	}
	return qqjson.Unmarshal(jsonData, v)
}

func (c *Codec) Marshal(v any) ([]byte, error) {
	// Avro integer fields are at most 64-bit signed (long).
	v, err := util.ReplaceBigInts(v, func(n *big.Int) (any, error) {
		if !n.IsInt64() {
			return nil, fmt.Errorf("integer %s is out of range for Avro (long)", n)
		}
		return n.Int64(), nil
	})
	if err != nil {
		return nil, err
	}
	// Normalize to []map[string]any while keeping integer types exact.
	jsonData, err := qqjson.MarshalCompact(v)
	if err != nil {
		return nil, err
	}

	var normalized any
	if err := qqjson.Unmarshal(jsonData, &normalized); err != nil {
		return nil, err
	}

	var records []map[string]any
	switch data := normalized.(type) {
	case map[string]any:
		records = []map[string]any{data}
	case []any:
		records = make([]map[string]any, 0, len(data))
		for _, item := range data {
			rec, ok := item.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("avro output requires an array of objects or a single object")
			}
			records = append(records, rec)
		}
	default:
		return nil, fmt.Errorf("avro output requires an array of objects or a single object")
	}

	if len(records) == 0 {
		return nil, fmt.Errorf("no data to write")
	}

	schemaStr, err := inferSchema(records[0])
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	enc, err := ocf.NewEncoder(schemaStr, &buf)
	if err != nil {
		return nil, fmt.Errorf("error creating avro encoder: %v", err)
	}

	for _, record := range records {
		if err := enc.Encode(stringifyComplex(record)); err != nil {
			return nil, fmt.Errorf("error encoding avro record: %v", err)
		}
	}
	if err := enc.Flush(); err != nil {
		return nil, fmt.Errorf("error flushing avro encoder: %v", err)
	}

	return buf.Bytes(), nil
}

// stringifyComplex returns a copy of the record with any complex (non-scalar)
// values JSON-serialised as strings, matching the schema produced by inferSchema.
func stringifyComplex(record map[string]any) map[string]any {
	out := make(map[string]any, len(record))
	for k, v := range record {
		switch val := v.(type) {
		case nil, bool, float64, int64, string:
			out[k] = val
		case int:
			out[k] = int64(val)
		default:
			b, err := qqjson.MarshalCompact(val)
			if err != nil {
				out[k] = fmt.Sprintf("%v", val)
			} else {
				out[k] = string(b)
			}
		}
	}
	return out
}

// inferAvroFieldType returns an Avro type string for a Go value.
// Complex types (objects, arrays) are stringified.
func inferAvroFieldType(v any) string {
	switch v.(type) {
	case bool:
		return `"boolean"`
	case float64:
		return `"double"`
	case int, int64:
		return `"long"`
	case string:
		return `"string"`
	default:
		return `"string"`
	}
}

// inferSchema builds an Avro record schema from the first record's keys/types.
// All fields are nullable (["null", <type>]) with a default of null.
func inferSchema(sample map[string]any) (string, error) {
	var fieldNames []string
	for k := range sample {
		fieldNames = append(fieldNames, k)
	}
	sort.Strings(fieldNames)

	var fields []string
	for _, k := range fieldNames {
		avroType := inferAvroFieldType(sample[k])
		fields = append(fields, fmt.Sprintf(`{"name":%q,"type":["null",%s],"default":null}`, k, avroType))
	}

	return fmt.Sprintf(`{"type":"record","name":"Root","fields":[%s]}`, strings.Join(fields, ",")), nil
}
