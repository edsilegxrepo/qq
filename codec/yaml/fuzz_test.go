package yaml

import (
	"bytes"
	"encoding/json"
	"math"
	"math/big"
	"os"
	"reflect"
	"testing"

	"github.com/JFryy/qq/codec/keyorder"
	"github.com/itchyny/gojq"
)

// FuzzUnmarshal checks that any YAML input either fails cleanly or decodes
// identically under default and keyorder modes into gojq-compatible values
// that round-trip through Marshal and Unmarshal.
//
//	go test ./codec/yaml -run='^$' -fuzz=FuzzUnmarshal -fuzztime=60s
func FuzzUnmarshal(f *testing.F) {
	fixture, err := os.ReadFile("../../tests/test.yaml")
	if err != nil {
		f.Fatal(err)
	}
	f.Add(fixture)
	for _, seed := range []string{
		"",
		"a: 1",
		"- 1\n- [2, {b: c}]",
		"---\na: 1\n---\nb: 2\n",
		"base: &b {x: 1}\nmerged: {<<: *b, y: 2}\nalias: *b\n",
		"1: int key\ntrue: bool key\n~: null key\n",
		"date: 2024-01-02\ntime: 2024-01-02T03:04:05Z\n",
		"big: 12345678901234567890\nfloat: 1.5e300\nhex: 0x1F\nnan: .nan\ninf: .inf\n",
		"0: 080\n: .inf",
		"text: |\n  line one\n  line two\n",
		"tabbed: |\n  \t0\n  line\n",
		"- a: 1\n",
		"bin: !!binary aGVsbG8=\n",
	} {
		f.Add([]byte(seed))
	}

	query, err := gojq.Parse(`.`)
	if err != nil {
		f.Fatal(err)
	}
	toJSONQuery, err := gojq.Parse(`tojson`)
	if err != nil {
		f.Fatal(err)
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		keyorder.Disable()
		var vDefault any
		errDefault := (Codec{}).Unmarshal(data, &vDefault)
		if errDefault == nil {
			runQueryCheck(t, query, vDefault)
			runQueryCheck(t, toJSONQuery, vDefault)
			checkRoundTrip(t, vDefault)
		}

		keyorder.Enable()
		defer keyorder.Disable()
		var vOrdered any
		errOrdered := (Codec{}).Unmarshal(data, &vOrdered)
		keyorder.StopRecording()

		if (errDefault == nil) != (errOrdered == nil) {
			t.Fatalf("default vs keyorder error mismatch: default=%v, keyorder=%v", errDefault, errOrdered)
		}
		if errOrdered != nil {
			return
		}

		// Verify gojq accepts keyorder-decoded values and both match, then
		// verify keyorder Marshal -> Unmarshal while vOrdered's order is active.
		runQueryCheck(t, query, vOrdered)
		runQueryCheck(t, toJSONQuery, vOrdered)

		if !equalValues(vDefault, vOrdered) {
			t.Fatalf("default and keyorder decoded values differ:\ndefault:  %#v\nkeyorder: %#v", vDefault, vOrdered)
		}
		checkRoundTrip(t, vOrdered)
	})
}

func runQueryCheck(t *testing.T, query *gojq.Query, v any) {
	t.Helper()
	res, ok := query.Run(v).Next()
	if !ok {
		t.Fatal("gojq query produced no result")
	}
	if err, isErr := res.(error); isErr {
		t.Fatalf("gojq query returned error: %v", err)
	}
}

func checkRoundTrip(t *testing.T, v any) {
	t.Helper()
	encoded, err := (Codec{}).Marshal(v)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}
	var back any
	if err := (Codec{}).Unmarshal(encoded, &back); err != nil {
		t.Fatalf("round-trip Unmarshal failed: %v\nencoded:\n%s", err, encoded)
	}
	wantJSON, err := json.Marshal(sanitizeForJSON(v))
	if err != nil {
		t.Fatalf("json.Marshal(want) failed: %v", err)
	}
	gotJSON, err := json.Marshal(sanitizeForJSON(back))
	if err != nil {
		t.Fatalf("json.Marshal(got) failed: %v", err)
	}
	if !bytes.Equal(wantJSON, gotJSON) {
		t.Fatalf("round-trip JSON mismatch:\nwant: %s\ngot:  %s\nyaml:\n%s", wantJSON, gotJSON, encoded)
	}
}

type specialFloat struct {
	SpecialFloat string `json:"__yaml_special_float__"`
}

// sanitizeForJSON replaces NaN and ±Inf floats with non-colliding structs so
// YAML values containing special floats can still be compared as JSON.
func sanitizeForJSON(v any) any {
	switch val := v.(type) {
	case float64:
		switch {
		case math.IsNaN(val):
			return specialFloat{"nan"}
		case math.IsInf(val, 1):
			return specialFloat{"pinf"}
		case math.IsInf(val, -1):
			return specialFloat{"ninf"}
		}
		return val
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = sanitizeForJSON(item)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			out[k] = sanitizeForJSON(item)
		}
		return out
	default:
		return val
	}
}

func equalValues(a, b any) bool {
	switch va := a.(type) {
	case float64:
		vb, ok := b.(float64)
		if !ok {
			return false
		}
		if math.IsNaN(va) && math.IsNaN(vb) {
			return true
		}
		return va == vb
	case []any:
		vb, ok := b.([]any)
		if !ok || len(va) != len(vb) {
			return false
		}
		for i := range va {
			if !equalValues(va[i], vb[i]) {
				return false
			}
		}
		return true
	case map[string]any:
		vb, ok := b.(map[string]any)
		if !ok || len(va) != len(vb) {
			return false
		}
		for k, item := range va {
			other, exists := vb[k]
			if !exists || !equalValues(item, other) {
				return false
			}
		}
		return true
	case *big.Int:
		vb, ok := b.(*big.Int)
		if !ok {
			return false
		}
		return va.Cmp(vb) == 0
	default:
		return reflect.DeepEqual(a, b)
	}
}
