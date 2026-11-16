package conformance

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The help that aid prints to a stdout that is not a terminal, and the error
// line it prints to a stderr that is not a terminal (here pipes, as for an MCP
// server or a script), have no ANSI colour codes, also without NO_COLOR.
func TestHelpAndErrorsToAPipeHaveNoColourCodes(t *testing.T) {
	// No docs/ here, so --help-extended prints its built-in text, which has
	// the colour codes to leave out.
	dir := t.TempDir()
	helps := [][]string{
		{"--help"},
		{"--help-extended"},
		{"--cheat"},
		{"help", "actions"},
		{"help", "filtering"},
		{"help", "git"},
	}
	for name, env := range map[string][]string{
		"without NO_COLOR": envWithout("NO_COLOR"),
		"with NO_COLOR":    append(envWithout("NO_COLOR"), "NO_COLOR=1"),
	} {
		for _, args := range helps {
			what := name + ": aid " + strings.Join(args, " ")
			out, stderr, code := aidRunEnv(t, dir, env, nil, args...)
			require.Equal(t, 0, code, "%s: %s", what, stderr)
			assert.Contains(t, out, "AI Distiller (aid) v", what)
			assert.NotContains(t, out, "\x1b", what)
			assert.NotContains(t, stderr, "\x1b", what)
		}

		for _, args := range [][]string{{"no-such-path"}, {"help", "no-such-topic"}} {
			what := name + ": aid " + strings.Join(args, " ")
			out, stderr, code := aidRunEnv(t, dir, env, nil, args...)
			assert.NotEqual(t, 0, code, what)
			assert.Empty(t, out, what)
			assert.True(t, strings.HasPrefix(stderr, "Error: "), "%s: stderr starts with the plain error line: %q", what, stderr)
			assert.NotContains(t, stderr, "\x1b", what)
		}
	}
}
