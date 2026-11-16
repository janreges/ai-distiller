package conformance

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The one-line "Note:" lines on stderr: printed whatever --summary-type
// says, and only when there is something to say.

// An --expand pattern that matched no symbol the output shows gets one note
// naming it, together with every other such pattern; a pattern that matched
// gets none. Run on every language's conformance fixture, through a path and
// through stdin.
func TestExpandNoteNamesOnlyUnmatchedPatterns(t *testing.T) {
	data := conformanceData(t)
	const note = `Note: --expand patterns "NoSuchConfSymbol", "No*Either" matched no symbol the output shows` + "\n"
	for _, fx := range fixtures {
		expand := ""
		for _, c := range fx.Checks {
			if c.Cap == "expand-by-name" {
				expand = c.Flags[0]
			}
		}
		require.NotEmpty(t, expand, fx.Lang)
		t.Run(fx.Lang, func(t *testing.T) {
			_, stderr, code := aidRun(t, data, nil, fx.File, expand, "--stdout", "--summary-type=off")
			require.Equal(t, 0, code, stderr)
			assert.Empty(t, stderr)

			_, stderr, code = aidRun(t, data, nil, fx.File, expand+",NoSuchConfSymbol,No*Either,NoSuchConfSymbol", "--stdout", "--summary-type=off")
			require.Equal(t, 0, code, stderr)
			assert.Equal(t, note, stderr)

			// --implementation=1 prints every body: --expand has nothing to do.
			_, stderr, code = aidRun(t, data, nil, fx.File, "--expand=NoSuchConfSymbol", "--implementation=1", "--stdout", "--summary-type=off")
			require.Equal(t, 0, code, stderr)
			assert.Empty(t, stderr)
		})
	}

	// One note for a whole directory run, and one for stdin.
	_, stderr, code := aidRun(t, data, nil, "python", "--expand=conf_public,NoSuchConfSymbol", "--stdout", "--summary-type=off")
	require.Equal(t, 0, code, stderr)
	assert.Equal(t, `Note: --expand pattern "NoSuchConfSymbol" matched no symbol the output shows`+"\n", stderr)
	_, stderr, code = aidRun(t, data, strings.NewReader("def conf_public():\n    return 1\n"), "--lang=python", "--expand=NoSuchConfSymbol")
	require.Equal(t, 0, code, stderr)
	assert.Equal(t, `Note: --expand pattern "NoSuchConfSymbol" matched no symbol the output shows`+"\n", stderr)
}

// A pattern that names a member hidden at the chosen visibility matched
// nothing the output shows; with that visibility on, it matches.
func TestExpandNoteCountsOnlyShownSymbols(t *testing.T) {
	dir := t.TempDir()
	writeProject(t, dir, map[string]string{
		"w.go": "package w\n\nfunc Public() int { return helper() }\n\nfunc helper() int { return 1 }\n",
	})
	_, stderr, code := aidRun(t, dir, nil, "w.go", "--expand=helper", "--stdout", "--summary-type=off")
	require.Equal(t, 0, code, stderr)
	assert.Equal(t, `Note: --expand pattern "helper" matched no symbol the output shows`+"\n", stderr)
	out, stderr, code := aidRun(t, dir, nil, "w.go", "--expand=helper", "--internal=1", "--stdout", "--summary-type=off")
	require.Equal(t, 0, code, stderr)
	assert.Empty(t, stderr)
	assert.Contains(t, out, "return 1")
}
