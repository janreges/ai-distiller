package conformance

import (
	"encoding/json"
	"strings"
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

// The structured formats name the const ( ... ) group of a const by the line
// of its keyword, so the group is not lost.
func TestGoDeclGroupInStructuredFormats(t *testing.T) {
	out, stderr, code := aidRun(t, conformanceData(t), nil, "go/sample.go", "--stdout", "--summary-type=off", "--format", "jsonl")
	require.Equal(t, 0, code, stderr)
	groups := map[string]float64{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		var obj map[string]interface{}
		require.NoError(t, json.Unmarshal([]byte(line), &obj))
		if g, ok := obj["decl_group"].(float64); ok {
			groups[obj["name"].(string)] = g
		}
	}
	require.Contains(t, groups, "ConfFirst")
	assert.Equal(t, groups["ConfFirst"], groups["ConfSecond"])
	assert.NotEqual(t, groups["ConfFirst"], groups["ConfLow"])
	assert.Equal(t, groups["ConfLow"], groups["ConfHigh"])
	assert.NotContains(t, groups, "ConfTable")

	for format, attr := range map[string]string{"json-structured": `"decl_group": `, "xml": `decl_group="`} {
		out, stderr, code := aidRun(t, conformanceData(t), nil, "go/sample.go", "--stdout", "--summary-type=off", "--format", format)
		require.Equal(t, 0, code, stderr)
		assert.Equal(t, 5, strings.Count(out, attr), format)
	}
}
