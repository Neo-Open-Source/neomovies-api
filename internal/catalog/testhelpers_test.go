package catalog

import (
	"encoding/json"
	"testing"

	"openruntimes/handler/internal/platform/jsonx"
)

func text(value string) *string {
	return &value
}

func number(t *testing.T, raw string) jsonx.Number {
	t.Helper()

	var value jsonx.Number
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		t.Fatalf("bad number fixture %q: %v", raw, err)
	}
	return value
}
