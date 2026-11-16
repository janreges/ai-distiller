package conformance

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The structured formats carry a Go struct field's tag as written.
func TestGoStructTagInStructuredFormats(t *testing.T) {
	want := map[string]string{
		"jsonl":           `"tag":"` + "`json:\\\"conf_json,omitempty\\\"`" + `"`,
		"json-structured": `"tag": "` + "`json:\\\"conf_json,omitempty\\\"`" + `"`,
		"xml":             "tag=\"`json:&#34;conf_json,omitempty&#34;`\"",
	}
	for format, tag := range want {
		out, stderr, code := aidRun(t, conformanceData(t), nil, "go/sample.go", "--stdout", "--summary-type=off", "--format", format)
		require.Equal(t, 0, code, stderr)
		assert.Contains(t, out, tag, format)
	}
}
