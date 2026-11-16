package conformance

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// envWithout returns the test's environment without the variables names.
func envWithout(names ...string) []string {
	var env []string
	for _, kv := range os.Environ() {
		drop := false
		for _, name := range names {
			if strings.HasPrefix(kv, name+"=") {
				drop = true
			}
		}
		if !drop {
			env = append(env, kv)
		}
	}
	return env
}

// The summary that aid writes to a stderr that is not a terminal (here a
// pipe, as for an MCP server) has no ANSI colour codes, also without
// NO_COLOR; the default summary keeps its bar as plain blocks.
func TestSummaryToAPipeHasNoColourCodes(t *testing.T) {
	for name, env := range map[string][]string{
		"without NO_COLOR": envWithout("NO_COLOR"),
		"with NO_COLOR":    append(envWithout("NO_COLOR"), "NO_COLOR=1"),
	} {
		out, stderr, code := aidRunEnv(t, conformanceData(t), env, nil, "rust/sample.rs", "--stdout")
		require.Equal(t, 0, code, stderr)
		assert.Contains(t, out, "<file path=", name)
		assert.Contains(t, stderr, "Distilled 1 file [", name)
		assert.NotContains(t, stderr, "\x1b", name)
		assert.Equal(t, 1, strings.Count(strings.TrimRight(stderr, "\n"), "\n")+1, "%s: one summary line: %q", name, stderr)
	}
}
