package util

import (
	"math/big"
	"reflect"
	"testing"
)

func TestParseValue(t *testing.T) {
	SetDisableAutoConvert(false)
	if v := ParseValue("123"); v != 123 {
		t.Errorf("expected 123, got %v", v)
	}
	if v := ParseValue("true"); v != true {
		t.Errorf("expected true, got %v", v)
	}
	if v := ParseValue("12.34"); v != 12.34 {
		t.Errorf("expected 12.34, got %v", v)
	}
	if v := ParseValue("2026-10-12"); v == "2026-10-12" {
		t.Errorf("expected parsed date, got %v", v)
	}

	SetDisableAutoConvert(true)
	defer SetDisableAutoConvert(false)
	for _, input := range []string{"123", "true", "F", "12.34", " 007 "} {
		if v := ParseValue(input); v != input {
			t.Errorf("ParseValue(%q) with SetDisableAutoConvert(true) = %#v, want %q", input, v, input)
		}
	}
}

func TestNormalizeNumbers(t *testing.T) {
	input := map[string]any{
		"int":   int64(42),
		"float": float64(3.14),
		"bytes": []byte{0x30},
		"empty": []byte{},
		"slice": []any{uint(10), uint64(100), []byte("hi")},
	}
	normalized := NormalizeNumbers(input)
	m, ok := normalized.(map[string]any)
	if !ok {
		t.Fatalf("expected map[string]any")
	}
	if m["int"] != 42 {
		t.Errorf("expected normalized int 42, got %v", m["int"])
	}
	if m["bytes"] != "MA==" {
		t.Errorf("expected base64 'MA==', got %#v", m["bytes"])
	}
	if m["empty"] != "" {
		t.Errorf("expected empty string for empty bytes, got %#v", m["empty"])
	}
	sl := m["slice"].([]any)
	if sl[2] != "aGk=" {
		t.Errorf("expected base64 'aGk=', got %#v", sl[2])
	}
}

func TestReplaceBigIntsCopiesChangedContainers(t *testing.T) {
	n, _ := new(big.Int).SetString("123456789012345678901234567890", 10)
	untouched := map[string]any{"k": 1}
	input := map[string]any{"list": []any{1, n}, "other": untouched}
	got, err := ReplaceBigInts(input, func(n *big.Int) (any, error) {
		return n.String(), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"list": []any{1, "123456789012345678901234567890"}, "other": untouched}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
	if input["list"].([]any)[1] != n {
		t.Fatal("input was modified")
	}
	if reflect.ValueOf(got.(map[string]any)["other"]).Pointer() != reflect.ValueOf(untouched).Pointer() {
		t.Fatal("unchanged container was copied")
	}
}

func TestNormalizeNumbersIntegersBeyondInt(t *testing.T) {
	got := NormalizeNumbers([]any{uint64(1 << 63), int64(-1)})
	items := got.([]any)
	if n, ok := items[0].(*big.Int); !ok || n.String() != "9223372036854775808" {
		t.Errorf("got %#v, want *big.Int 9223372036854775808", items[0])
	}
	if items[1] != -1 {
		t.Errorf("got %#v, want -1 as int", items[1])
	}
}
