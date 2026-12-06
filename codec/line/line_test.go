package line

import (
	"reflect"
	"strings"
	"testing"
)

func TestLineCodec(t *testing.T) {
	codec := &Codec{}

	input := "line1\n123\ntrue\nline4\n"
	var result []any
	err := codec.Unmarshal([]byte(input), &result)
	if err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}

	if len(result) != 4 {
		t.Fatalf("expected 4 lines, got %d", len(result))
	}
	if result[0] != "line1" {
		t.Errorf("expected line1, got %v", result[0])
	}
	if result[1] != float64(123) {
		t.Errorf("expected 123, got %v", result[1])
	}
	if result[2] != true {
		t.Errorf("expected true, got %v", result[2])
	}

	// Error when v is not a pointer
	var notPtr []any
	if err := codec.Unmarshal([]byte(input), notPtr); err == nil {
		t.Errorf("expected error when destination is not a pointer, got nil")
	}
}

func TestCodecUnmarshalValues(t *testing.T) {
	codec := &Codec{}
	tests := []struct {
		name  string
		input string
		want  []any
	}{
		{
			name:  "plain lines",
			input: "alpha\nbeta\n",
			want:  []any{"alpha", "beta"},
		},
		{
			name:  "whitespace around lines",
			input: "  alpha  \n\t beta \t",
			want:  []any{"alpha", "beta"},
		},
		{
			name:  "numbers and booleans",
			input: "42\n-7\n3.5\ntrue\nfalse",
			want:  []any{float64(42), float64(-7), 3.5, true, false},
		},
		{
			name:  "text that resembles structured values",
			input: "null\n[1,2]\n{\"a\":1}",
			want:  []any{"null", "[1,2]", "{\"a\":1}"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []any
			if err := codec.Unmarshal([]byte(tt.input), &got); err != nil {
				t.Fatalf("Unmarshal failed: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Unmarshal = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestCodecUnmarshalTypedSlice(t *testing.T) {
	codec := &Codec{}
	var got []int
	if err := codec.Unmarshal([]byte("1\n2\n3"), &got); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if want := []int{1, 2, 3}; !reflect.DeepEqual(got, want) {
		t.Errorf("Unmarshal = %v, want %v", got, want)
	}
}

func TestCodecUnmarshalInvalidDestination(t *testing.T) {
	codec := &Codec{}
	tests := []struct {
		name string
		dest any
		want string
	}{
		{name: "nil destination", want: "non-nil pointer"},
		{name: "non-pointer", dest: []string{}, want: "non-nil pointer"},
		{name: "nil pointer", dest: (*[]string)(nil), want: "non-nil pointer"},
		{name: "incompatible element", dest: new([]int), want: "unmarshaling JSON"},
		{name: "incompatible container", dest: new(map[string]any), want: "unmarshaling JSON"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := codec.Unmarshal([]byte("hello"), tt.dest)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Unmarshal error = %v, want error containing %q", err, tt.want)
			}
		})
	}
}
