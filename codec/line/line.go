package line

import (
	"fmt"
	"reflect"
	"strings"

	qqjson "github.com/JFryy/qq/codec/json"
	"github.com/JFryy/qq/codec/util"
)

type Codec struct{}

func (c *Codec) Unmarshal(input []byte, v any) error {
	lines := strings.Split(strings.TrimSpace(string(input)), "\n")
	var parsedLines []any

	for _, line := range lines {
		trimmedLine := strings.TrimSpace(line)
		parsedValue := util.ParseValue(trimmedLine)
		parsedLines = append(parsedLines, parsedValue)
	}

	jsonData, err := qqjson.MarshalCompact(parsedLines)
	if err != nil {
		return fmt.Errorf("error marshaling to JSON: %v", err)
	}

	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return fmt.Errorf("provided value must be a non-nil pointer")
	}

	if err := qqjson.Unmarshal(jsonData, rv.Interface()); err != nil {
		return fmt.Errorf("error unmarshaling JSON: %v", err)
	}

	return nil
}
