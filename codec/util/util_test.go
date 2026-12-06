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
		"slice": []any{uint(10), uint64(100)},
	}
	normalized := NormalizeNumbers(input)
	m, ok := normalized.(map[string]any)
	if !ok {
		t.Fatalf("expected map[string]any")
	}
	if m["int"] != 42 {
		t.Errorf("expected normalized int 42, got %v", m["int"])
	}
}
