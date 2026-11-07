package jsonx

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

// Number accepts the provider habit of sending the same numeric field as a
// JSON number in one response and a string in another.
type Number struct {
	Value float64
	OK    bool
}

func (n *Number) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "null" {
		*n = Number{}
		return nil
	}

	if strings.HasPrefix(trimmed, `"`) {
		var text string
		if err := json.Unmarshal(data, &text); err != nil {
			*n = Number{}
			return nil
		}
		*n = parseNumber(text)
		return nil
	}

	var value float64
	if err := json.Unmarshal(data, &value); err != nil {
		*n = Number{}
		return nil
	}
	*n = Number{Value: value, OK: finite(value)}
	return nil
}

func (n Number) Positive() (float64, bool) {
	if n.OK && n.Value > 0 {
		return n.Value, true
	}
	return 0, false
}

func (n Number) Year() (int, bool) {
	if !n.OK || n.Value < 1880 || n.Value > 2200 {
		return 0, false
	}
	return int(n.Value), true
}

func parseNumber(text string) Number {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return Number{}
	}
	value, err := strconv.ParseFloat(trimmed, 64)
	if err != nil || !finite(value) {
		return Number{}
	}
	return Number{Value: value, OK: true}
}

// Format renders a number the way JSON.stringify does, so catalog keys built
// from ids stay identical to the TypeScript service.
func Format(value float64) string {
	if value == float64(int64(value)) {
		return strconv.FormatInt(int64(value), 10)
	}
	return strconv.FormatFloat(value, 'f', -1, 64)
}

func Ptr[T any](value T) *T {
	return &value
}

func Max(a, b *float64) *float64 {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	if *a >= *b {
		return a
	}
	return b
}

func MinString(a, b *string) *string {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	if *a <= *b {
		return a
	}
	return b
}

func MaxString(a, b *string) *string {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	if *a >= *b {
		return a
	}
	return b
}

func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}
