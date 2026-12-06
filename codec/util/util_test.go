package util

import (
	"testing"
)

func TestParseValue(t *testing.T) {
	DisableAutoConvert = false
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

	DisableAutoConvert = true
	defer func() { DisableAutoConvert = false }()
	if v := ParseValue("123"); v != "123" {
		t.Errorf("expected string '123' when disabled, got %v", v)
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
