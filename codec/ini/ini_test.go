package ini

import (
	"reflect"
	"strings"
	"testing"
)

func TestIniUnmarshal(t *testing.T) {
	input := `
# Comment
[database]
server = 192.0.2.62
port = 5432
enabled = true

[owner]
name = John Doe
organization = Acme Widgets
`
	var result map[string]any
	codec := &Codec{}
	err := codec.Unmarshal([]byte(input), &result)
	if err != nil {
		t.Fatalf("unexpected error unmarshaling INI: %v", err)
	}

	db, ok := result["database"].(map[string]any)
	if !ok {
		t.Fatalf("expected database section, got: %v", result["database"])
	}
	if db["server"] != "192.0.2.62" {
		t.Errorf("expected server 192.0.2.62, got: %v", db["server"])
	}
	if db["port"] != 5432 {
		t.Errorf("expected port 5432, got: %v", db["port"])
	}
	if db["enabled"] != true {
		t.Errorf("expected enabled true, got: %v", db["enabled"])
	}
}

func TestIniMarshal(t *testing.T) {
	data := map[string]any{
		"database": map[string]any{
			"port":    5432,
			"enabled": true,
			"server":  "127.0.0.1",
		},
		"scalar": "standalone_value",
	}
	codec := &Codec{}
	out, err := codec.Marshal(data)
	if err != nil {
		t.Fatalf("unexpected error marshaling INI: %v", err)
	}

	s := string(out)
	if !strings.Contains(s, "[database]") {
		t.Errorf("expected [database] section in output, got: %s", s)
	}
	if !strings.Contains(s, "5432") {
		t.Errorf("expected 5432 in output, got: %s", s)
	}
}

func TestIniErrors(t *testing.T) {
	codec := &Codec{}
	if err := codec.Unmarshal([]byte("[invalid"), &map[string]any{}); err == nil {
		t.Errorf("expected error unmarshaling invalid ini, got nil")
	}
	if _, err := codec.Marshal("not a map"); err == nil {
		t.Errorf("expected error marshaling non-map, got nil")
	}
}

func TestCodecUnmarshal(t *testing.T) {
	codec := &Codec{}
	tests := []struct {
		name  string
		input string
		want  map[string]any
	}{
		{
			name: "sections and typed values",
			input: "[server]\nname = api\nport = 8080\nratio = 1.5\nenabled = true\n" +
				"[client]\nretries = -2\nenabled = false\n",
			want: map[string]any{
				"server": map[string]any{"name": "api", "port": 8080, "ratio": 1.5, "enabled": true},
				"client": map[string]any{"retries": -2, "enabled": false},
			},
		},
		{
			name:  "empty input",
			input: "",
			want:  map[string]any{},
		},
		{
			name:  "empty section",
			input: "[empty]\n",
			want:  map[string]any{"empty": map[string]any{}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got map[string]any
			if err := codec.Unmarshal([]byte(tt.input), &got); err != nil {
				t.Fatalf("Unmarshal() error = %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Unmarshal() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestCodecUnmarshalMalformed(t *testing.T) {
	codec := &Codec{}
	for _, input := range []string{"[broken", "[section]\n= value\n"} {
		t.Run(input, func(t *testing.T) {
			var got map[string]any
			if err := codec.Unmarshal([]byte(input), &got); err == nil {
				t.Errorf("Unmarshal(%q) expected an error", input)
			}
		})
	}
}

func TestCodecMarshalRoundTrip(t *testing.T) {
	codec := &Codec{}
	tests := []struct {
		name  string
		input map[string]any
	}{
		{
			name: "multiple sections and types",
			input: map[string]any{
				"server": map[string]any{"name": "api", "port": 8080, "enabled": true, "ratio": 1.5},
				"client": map[string]any{"retries": -2, "enabled": false},
			},
		},
		{
			name:  "empty section",
			input: map[string]any{"empty": map[string]any{}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			encoded, err := codec.Marshal(tt.input)
			if err != nil {
				t.Fatalf("Marshal() error = %v", err)
			}
			var got map[string]any
			if err := codec.Unmarshal(encoded, &got); err != nil {
				t.Fatalf("Unmarshal() error = %v", err)
			}
			if !reflect.DeepEqual(got, tt.input) {
				t.Errorf("round trip = %#v, want %#v (encoded %q)", got, tt.input, encoded)
			}
		})
	}
}

func TestCodecMarshalSortedKeys(t *testing.T) {
	encoded, err := (&Codec{}).Marshal(map[string]any{
		"zeta":  map[string]any{"z": "last", "a": "first"},
		"alpha": map[string]any{"key": "value"},
	})
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	output := string(encoded)
	for _, pair := range [][2]string{{"[alpha]", "[zeta]"}, {"a = first", "z = last"}} {
		first, second := strings.Index(output, pair[0]), strings.Index(output, pair[1])
		if first < 0 || second < 0 || first >= second {
			t.Errorf("Marshal() output %q does not put %q before %q", output, pair[0], pair[1])
		}
	}
}

func TestCodecMarshalRejectsEmptyAndNullValues(t *testing.T) {
	codec := &Codec{}
	for _, tt := range []struct {
		name  string
		input map[string]any
		want  string
	}{
		{"default null", map[string]any{"a": nil}, `ini: cannot represent null at key "a"`},
		{"default array", map[string]any{"a": []any{}}, `ini: cannot represent empty array at key "a"`},
		{"section null", map[string]any{"s": map[string]any{"a": nil}}, `ini: cannot represent null at key "s.a"`},
		{"section array", map[string]any{"s": map[string]any{"a": []any{}}}, `ini: cannot represent empty array at key "s.a"`},
		{"section object value", map[string]any{"s": map[string]any{"a": map[string]any{}}}, `ini: cannot represent empty object at key "s.a"`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := codec.Marshal(tt.input); err == nil || err.Error() != tt.want {
				t.Errorf("Marshal() error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestCodecMarshalRejectsNonMap(t *testing.T) {
	codec := &Codec{}
	for _, input := range []any{nil, "text", 42, []any{"item"}} {
		if _, err := codec.Marshal(input); err == nil {
			t.Errorf("Marshal(%#v) expected an error", input)
		}
	}
}
