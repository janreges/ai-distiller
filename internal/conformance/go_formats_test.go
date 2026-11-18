package conformance

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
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
// and column of its keyword, so the group is not lost.
func TestGoDeclGroupInStructuredFormats(t *testing.T) {
	jsonlGroups := func(dir, file string) map[string]string {
		out, stderr, code := aidRun(t, dir, nil, file, "--stdout", "--summary-type=off", "--format", "jsonl")
		require.Equal(t, 0, code, stderr)
		groups := map[string]string{}
		for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
			var obj map[string]interface{}
			require.NoError(t, json.Unmarshal([]byte(line), &obj))
			if g, ok := obj["decl_group"].(string); ok {
				groups[obj["name"].(string)] = g
			}
		}
		return groups
	}
	groups := jsonlGroups(conformanceData(t), "go/sample.go")
	require.Contains(t, groups, "ConfFirst")
	assert.Equal(t, groups["ConfFirst"], groups["ConfSecond"])
	assert.NotEqual(t, groups["ConfFirst"], groups["ConfLow"])
	assert.Equal(t, groups["ConfLow"], groups["ConfHigh"])
	assert.NotContains(t, groups, "ConfTable")

	for format, attr := range map[string]string{"json-structured": `"decl_group": `, "xml": `decl_group="`} {
		out, stderr, code := aidRun(t, conformanceData(t), nil, "go/sample.go", "--stdout", "--summary-type=off", "--format", format)
		require.Equal(t, 0, code, stderr)
		assert.Equal(t, 13, strings.Count(out, attr), format)
	}

	// Two groups that start on one line are two groups (gofmt would split
	// the line, so the file is written here)
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "two.go"), []byte("package two\n\nconst (N = 1); const (O = 2)\n"), 0o644))
	assert.Equal(t, map[string]string{"N": "3:1", "O": "3:16"}, jsonlGroups(dir, "two.go"))
	out, stderr, code := aidRun(t, dir, nil, "two.go", "--stdout", "--summary-type=off", "--format", "xml")
	require.Equal(t, 0, code, stderr)
	assert.Contains(t, out, `decl_group="3:1"`)
	assert.Contains(t, out, `decl_group="3:16"`)
}

// The structured formats carry what the text gives the first const left
// after hidden specs when it repeats the expressions of a spec (its type,
// and the hidden spec's value or, when that uses iota, iota_counts_hidden)
// or when its own value uses iota (iota_counts_hidden).
func TestGoRepeatedHiddenSpecInStructuredFormats(t *testing.T) {
	out, stderr, code := aidRun(t, conformanceData(t), nil, "go/sample.go", "--stdout", "--summary-type=off", "--format", "jsonl")
	require.Equal(t, 0, code, stderr)
	got := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		var obj map[string]interface{}
		require.NoError(t, json.Unmarshal([]byte(line), &obj))
		name, _ := obj["name"].(string)
		if obj["type"] == "field" && (strings.HasPrefix(name, "ConfKind") || strings.HasPrefix(name, "ConfStep") ||
			name == "ConfKB" || name == "ConfMB" ||
			name == "ConfLow" || name == "ConfHigh") {
			typ, _ := obj["field_type"].(string)
			value, _ := obj["default"].(string)
			marked, _ := obj["iota_counts_hidden"].(bool)
			got[name] = fmt.Sprintf("%s|%s|%v", typ, value, marked)
		}
	}
	assert.Equal(t, map[string]string{
		"ConfLow":   "ConfLevel||true",
		"ConfHigh":  "||false",
		"ConfKindA": "ConfLevel|iota|false",
		"ConfKindC": "|7|false",
		"ConfKindE": "ConfLevel||true",
		"ConfStepA": "|iota|false",
		"ConfStepC": "||true",
		"ConfStepD": "||false",
		"ConfKB":    "ConfLevel|1 << (10 * iota)|true",
		"ConfMB":    "||false",
	}, got)

	out, stderr, code = aidRun(t, conformanceData(t), nil, "go/sample.go", "--stdout", "--summary-type=off", "--format", "xml")
	require.Equal(t, 0, code, stderr)
	assert.Contains(t, out, `<field name="ConfKindE" visibility="public" modifiers="final" type="ConfLevel" decl_group="`)
	assert.Contains(t, out, `" iota_counts_hidden="true"/>`)
	out, stderr, code = aidRun(t, conformanceData(t), nil, "go/sample.go", "--stdout", "--summary-type=off", "--format", "json-structured")
	require.Equal(t, 0, code, stderr)
	assert.Equal(t, 4, strings.Count(out, `"iota_counts_hidden": true`))
}

// The structured formats give each name of a spec with several names the
// whole spec: its names, a hidden one as _, and its values.
func TestGoSpecInStructuredFormats(t *testing.T) {
	run := func(format string, flags ...string) string {
		args := append([]string{"go/sample.go", "--stdout", "--summary-type=off", "--format", format}, flags...)
		out, stderr, code := aidRun(t, conformanceData(t), nil, args...)
		require.Equal(t, 0, code, stderr)
		return out
	}
	assert.Contains(t, run("jsonl"), `"name":"ConfHead","path":[],"spec":{"names":["ConfHead","_"],"values":["confSplit()"]}`)
	assert.Contains(t, run("xml"), "<field name=\"ConfHead\" visibility=\"public\">\n        <spec>\n"+
		"          <name>ConfHead</name>\n          <name>_</name>\n          <value><![CDATA[confSplit()]]></value>\n")
	assert.Contains(t, run("xml", "--internal=1"), "<field name=\"ConfHead\" visibility=\"public\">\n        <spec>\n"+
		"          <name>ConfHead</name>\n          <name>confTail</name>\n")

	// In xml a value that holds a comma reads back as one value
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "m4.go"), []byte("package m\n\nvar A, B = f(1, 2), g(3)\n"), 0o644))
	out, stderr, code := aidRun(t, dir, nil, "m4.go", "--stdout", "--summary-type=off", "--format", "xml")
	require.Equal(t, 0, code, stderr)
	var fields struct {
		Fields []struct {
			Name   string   `xml:"name,attr"`
			Values []string `xml:"spec>value"`
		} `xml:"file>nodes>field"`
	}
	require.NoError(t, xml.Unmarshal([]byte(out), &fields))
	require.Len(t, fields.Fields, 2)
	for _, field := range fields.Fields {
		assert.Equal(t, []string{"f(1, 2)", "g(3)"}, field.Values, field.Name)
	}

	specs := func(flags ...string) map[string]string {
		var doc struct {
			Structure struct {
				Variables []struct {
					Name string `json:"name"`
					Spec *struct {
						Names  []string `json:"names"`
						Values []string `json:"values"`
					} `json:"spec"`
				} `json:"variables"`
			} `json:"structure"`
		}
		require.NoError(t, json.Unmarshal([]byte(run("json-structured", flags...)), &doc))
		got := map[string]string{}
		for _, v := range doc.Structure.Variables {
			if v.Spec != nil {
				got[v.Name] = strings.Join(v.Spec.Names, ", ") + " = " + strings.Join(v.Spec.Values, ", ")
			}
		}
		return got
	}
	assert.Equal(t, map[string]string{
		"ConfHead": "ConfHead, _ = confSplit()",
		"ConfX":    "ConfX, ConfY = 1, 2",
		"ConfY":    "ConfX, ConfY = 1, 2",
		"ConfHi":   "_, ConfHi = 1, 9",
		"ConfWide": "ConfWide = ",
		"ConfKey":  `ConfKey = "conf-public"`,
	}, specs())
	shown := specs("--internal=1")
	assert.Equal(t, "ConfHead, confTail = confSplit()", shown["confTail"])
	assert.Equal(t, "confLo, ConfHi = 1, 9", shown["confLo"])
	assert.Equal(t, "ConfWide, confTall = ", shown["confTall"])
	assert.Equal(t, `ConfKey, confSecret = "conf-public", "CONF_SECRET_VALUE"`, shown["confSecret"])

	// No format shows a hidden name of a var, or its own value
	for _, format := range []string{"jsonl", "json-structured", "xml"} {
		out := run(format)
		assert.NotContains(t, out, "CONF_SECRET_VALUE", format)
		assert.NotContains(t, out, "confSecret", format)
		assert.NotContains(t, out, "confTall", format)
	}
}

// A comment after a spec written on the line of "const (" ends that spec's
// line: it goes with the spec when the spec is hidden, as no comment of the
// group (gofmt would move the spec to a line of its own, so the file is
// written here).
func TestGoKeywordLineSpecComment(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "nine.go"),
		[]byte("package nine\n\n// Group nine.\nconst ( q = 1 // CONF_NINE_NOTE\n\tR = 2\n)\n"), 0o644))
	out, stderr, code := aidRun(t, dir, nil, "nine.go", "--stdout", "--summary-type=off", "--comments=1")
	require.Equal(t, 0, code, stderr)
	assert.Contains(t, out, "\n// Group nine.\nconst (\n\tR = 2\n)\n")
	assert.NotContains(t, out, "CONF_NINE_NOTE")
	out, stderr, code = aidRun(t, dir, nil, "nine.go", "--stdout", "--summary-type=off", "--comments=1", "--internal=1")
	require.Equal(t, 0, code, stderr)
	assert.Contains(t, out, "\n// Group nine.\nconst (\n\tq = 1 // CONF_NINE_NOTE\n\tR = 2\n)\n")
}

// The text's import filter takes no word of a comment for a use of an
// import: neither of the text's own note nor of a source comment printed
// with --comments=1, as in go/doc/testdata/b.go, where package a stayed;
// a use after a "//" inside a string still counts.
func TestGoImportUsedOnlyInComment(t *testing.T) {
	dir := t.TempDir()
	src := "package b\n\nimport (\n\t\"a\"\n\t\"strings\"\n)\n\ntype notExported int\n\n" +
		"const (\n\tC1 notExported = iota\n\tc2\n\tC3 // a strings note\n)\n\n" +
		"var Home = \"http://x\" + strings.Repeat(\"/\", 2)\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "b.go"), []byte(src), 0o644))
	for _, flags := range [][]string{nil, {"--comments=1"}} {
		out, stderr, code := aidRun(t, dir, nil, append([]string{"b.go", "--stdout", "--summary-type=off"}, flags...)...)
		require.Equal(t, 0, code, stderr)
		assert.Contains(t, out, "import (\n\t\"strings\"\n)\n", flags)
		assert.NotContains(t, out, "\"a\"", flags)
	}
	out, stderr, code := aidRun(t, dir, nil, "b.go", "--stdout", "--summary-type=off", "--comments=1")
	require.Equal(t, 0, code, stderr)
	assert.Contains(t, out, "\tC3 notExported /* iota counts hidden specs */ // a strings note\n")
}
