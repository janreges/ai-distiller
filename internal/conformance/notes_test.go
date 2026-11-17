package conformance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dustin/go-humanize"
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

// sizeText prints a byte count as the notes and the summary line do.
func sizeText(n int) string {
	return humanize.Bytes(uint64(n))
}

// When --dependency-aware followed files, one note gives how many, the
// deepest level of imports they came from, --max-depth and the size of the
// whole output; it adds that --max-depth=1 keeps only the direct imports
// when files came from deeper.
func TestDependencyAwareNoteCountsWhatItAdded(t *testing.T) {
	// main.py imports models.py and services/mailer.py (level 1), which
	// imports services/templates.py (level 2).
	out, stderr := runDepAware(t, "python/app/main.py")
	assert.Equal(t, "Note: --dependency-aware added 3 imported files from 2 levels of imports (--max-depth=2); the output is "+
		sizeText(len(out))+"; --max-depth=1 keeps only the direct imports\n", stderr)

	out, stderr = runDepAware(t, "python/app/main.py", "--max-depth=1")
	assert.Equal(t, "Note: --dependency-aware added 2 imported files from 1 level of imports (--max-depth=1); the output is "+
		sizeText(len(out))+"\n", stderr)

	// mailer.py imports models.py and templates.py, which import nothing:
	// one level although two were allowed, so no advice.
	out, stderr = runDepAware(t, "python/app/services/mailer.py")
	assert.Equal(t, "Note: --dependency-aware added 2 imported files from 1 level of imports (--max-depth=2); the output is "+
		sizeText(len(out))+"\n", stderr)

	// The note does not depend on --summary-type and comes before the
	// summary; the size is that of the file written.
	dir := t.TempDir()
	outFile := filepath.Join(dir, "out.txt")
	_, stderr, code := aidRunEnv(t, depAwareDir(t), aidEnv("NO_COLOR=1"), nil, "python/app/main.py", "--dependency-aware", "-o", outFile, "--summary-type=ci-friendly")
	require.Equal(t, 0, code, stderr)
	written, err := os.ReadFile(outFile)
	require.NoError(t, err)
	lines := strings.Split(strings.TrimSpace(stderr), "\n")
	require.GreaterOrEqual(t, len(lines), 2, stderr)
	assert.Equal(t, "Note: --dependency-aware added 3 imported files from 2 levels of imports (--max-depth=2); the output is "+
		sizeText(len(written))+"; --max-depth=1 keeps only the direct imports", lines[0])
	assert.True(t, strings.HasPrefix(lines[1], "[aid] "), lines[1])
}

// In a run of several files, the text output leaves out the files whose
// distillation is empty; one note says how many and why. A single file and
// the other formats (which print an empty entry) get no note.
func TestEmptyFilesNoteCountsFilesLeftOut(t *testing.T) {
	dir := t.TempDir()
	writeProject(t, dir, map[string]string{
		"src/api.py":      "def visible():\n    return 1\n",
		"src/imports.py":  "import os\nimport sys\n",
		"src/private.py":  "def _hidden():\n    return 2\n",
		"src/__init__.py": "",
		"one/only.py":     "import os\n",
	})
	const both = "only imports that --filter-imports dropped as unused, or nothing that the chosen visibility and content flags keep\n"

	out, stderr, code := aidRun(t, dir, nil, "src", "--stdout", "--summary-type=off")
	require.Equal(t, 0, code, stderr)
	assert.Equal(t, []string{"api.py"}, filePaths(out))
	assert.Equal(t, "Note: 3 of the 4 files produced no output and are left out: each held "+both, stderr)

	// Without the import filter the imports print; the empty files stay out.
	out, stderr, code = aidRun(t, dir, nil, "src", "--filter-imports=false", "--stdout", "--summary-type=off")
	require.Equal(t, 0, code, stderr)
	assert.Equal(t, []string{"api.py", "imports.py"}, filePaths(out))
	assert.Equal(t, "Note: 2 of the 4 files produced no output and are left out: each held nothing that the chosen visibility and content flags keep\n", stderr)

	// Several paths count as one run; a file that prints is not counted.
	_, stderr, code = aidRun(t, dir, nil, "src/api.py", "one/only.py", "--stdout", "--summary-type=off")
	require.Equal(t, 0, code, stderr)
	assert.Equal(t, "Note: 1 of the 2 files produced no output and is left out: it held "+both, stderr)

	// --private=1 brings _hidden back; __init__.py and imports.py stay empty.
	_, stderr, code = aidRun(t, dir, nil, "src", "--private=1", "--stdout", "--summary-type=off")
	require.Equal(t, 0, code, stderr)
	assert.Equal(t, "Note: 2 of the 4 files produced no output and are left out: each held "+both, stderr)

	// Nothing to say: one file distilled, whatever the run, or no file left
	// out.
	for _, args := range [][]string{
		{"one/only.py"},                // a single file: its empty output is the whole output
		{"one/only.py", "one/only.py"}, // several paths naming one file
		{"one/only.py", "one"},         // a file and the directory that holds only it
		{"one"},                        // a directory of one file
		{"src", "--format=md"},         // an empty entry per file
		{"src/api.py", "src/api.py"},
	} {
		_, stderr, code := aidRun(t, dir, nil, append(args, "--stdout", "--summary-type=off")...)
		require.Equal(t, 0, code, stderr)
		assert.Empty(t, stderr, args)
	}
	// --dependency-aware that followed nothing distilled one file: only the
	// note that nothing was followed.
	_, stderr, code = aidRun(t, dir, nil, "one/only.py", "--dependency-aware", "--stdout", "--summary-type=off")
	require.Equal(t, 0, code, stderr)
	assert.True(t, strings.HasPrefix(stderr, "Note: --dependency-aware followed no imports of one/only.py"), stderr)
	assert.Equal(t, 1, strings.Count(stderr, "\n"), "one note: %q", stderr)
}

// A pattern naming an interface, an enum or a type alias the output shows
// matched, as one naming a class does, and expanding the type keeps the
// bodies its members have (a Java default method, a Java enum's method). A
// type the output leaves out, hidden by visibility or emptied of every
// member by --public=0, matched nothing.
func TestExpandNoteCountsTypesTheOutputShows(t *testing.T) {
	dir := t.TempDir()
	writeProject(t, dir, map[string]string{
		"t.ts":       "export enum Status { A, B }\nexport type Id = string;\nexport interface Repo { find(): void }\n",
		"t.go":       "package t\n\ntype ID = string\n\ntype Kind int\n\ntype Writer interface {\n\tWrite(p []byte) (int, error)\n}\n\ntype writer interface {\n\twrite()\n}\n",
		"I.java":     "public interface I {\n    default int m() { return 1; }\n    int n();\n}\n",
		"Color.java": "public enum Color {\n    RED, GREEN;\n\n    public int code() {\n        return 7;\n    }\n}\n",
		"api.py":     "class Api:\n    def run(self):\n        return 1\n\n\ndef _helper():\n    return 2\n",
	})
	for _, tc := range []struct {
		args       []string
		shows      string // a line the expanded output has
		body       string // a body only the expansion prints, or ""
		unmatchedQ string // the quoted patterns of the note, or "" for none
	}{
		{[]string{"t.ts", "--expand=Status,Id,Repo"}, "export interface Repo", "", ""},
		{[]string{"t.go", "--expand=ID,Kind,Writer,writer"}, "type Writer interface", "", `pattern "writer"`},
		{[]string{"I.java", "--expand=I"}, "public interface I", "return 1;", ""},
		{[]string{"Color.java", "--expand=Color"}, "public enum Color", "return 7;", ""},
		{[]string{"api.py", "--public=0", "--private=1", "--expand=Api,_helper"}, "def _helper", "", `pattern "Api"`},
	} {
		what := strings.Join(tc.args, " ")
		out, stderr, code := aidRun(t, dir, nil, append(tc.args, "--stdout", "--summary-type=off")...)
		require.Equal(t, 0, code, "%s: %s", what, stderr)
		assert.Contains(t, out, tc.shows, what)
		if tc.unmatchedQ == "" {
			assert.Empty(t, stderr, what)
		} else {
			assert.Equal(t, "Note: --expand "+tc.unmatchedQ+" matched no symbol the output shows\n", stderr, what)
		}
		if tc.body != "" {
			assert.Contains(t, out, tc.body, what)
			plain, _, code := aidRun(t, dir, nil, tc.args[0], "--stdout", "--summary-type=off")
			require.Equal(t, 0, code, what)
			assert.NotContains(t, plain, tc.body, "%s: the body prints only when the type is expanded", what)
		}
	}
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
