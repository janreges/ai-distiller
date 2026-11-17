package conformance

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// aid accepts several paths. Each is distilled as a run on it alone would
// distil it, the files follow in argument order, a file that an earlier path
// already selected prints once, and one summary counts them all. Paths print
// relative to the deepest directory that holds every path.

// multiPathProject writes a small project with a .aidrc (the project root)
// and returns its directory.
func multiPathProject(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	writeProject(t, tmp, map[string]string{
		".aidrc":           "",
		"a.py":             "def from_a():\n    return 1\n",
		"b.py":             "def from_b():\n    return 2\n",
		"pkg/c.py":         "def from_c():\n    return 3\n",
		"pkg/d.py":         "def from_d():\n    return 4\n",
		"pkg/.aidignore":   "d.py\n",
		"other/sub/e.py":   "def from_e():\n    return 5\n",
		"notes/readme.txt": "not source code\n",
	})
	return tmp
}

func TestSeveralPathsPrintInArgumentOrderOnce(t *testing.T) {
	dir := multiPathProject(t)

	out, stderr, code := aidRun(t, dir, nil, "b.py", "pkg", "a.py", "pkg/c.py", "b.py", "--stdout", "--summary-type=off")
	require.Equal(t, 0, code, stderr)
	// pkg is walked as "aid pkg" walks it (its .aidignore drops d.py); the
	// second pkg/c.py and b.py were already printed.
	assert.Equal(t, []string{"b.py", "pkg/c.py", "a.py"}, filePaths(out))

	// Each path alone prints what it prints in the combined run.
	for _, arg := range []string{"b.py", "pkg", "a.py"} {
		alone, _, code := aidRun(t, dir, nil, arg, "--stdout", "--summary-type=off")
		require.Equal(t, 0, code)
		body := alone[strings.Index(alone, "\n")+1:]
		assert.Contains(t, out, body, arg)
	}

	// Paths are relative to the deepest directory that holds every path.
	out, stderr, code = aidRun(t, dir, nil, "other/sub/e.py", "pkg/c.py", "--stdout", "--summary-type=off")
	require.Equal(t, 0, code, stderr)
	assert.Equal(t, []string{"other/sub/e.py", "pkg/c.py"}, filePaths(out))
	out, stderr, code = aidRun(t, filepath.Join(dir, "pkg"), nil, "c.py", "c.py", "--stdout", "--summary-type=off")
	require.Equal(t, 0, code, stderr)
	assert.Equal(t, []string{"c.py"}, filePaths(out))

	// An absolute path prints absolute paths, as for one path.
	out, stderr, code = aidRun(t, dir, nil, filepath.Join(dir, "a.py"), "b.py", "--stdout", "--summary-type=off")
	require.Equal(t, 0, code, stderr)
	real, err := filepath.EvalSymlinks(dir)
	require.NoError(t, err)
	paths := filePaths(out)
	require.Len(t, paths, 2)
	for i, name := range []string{"a.py", "b.py"} {
		assert.True(t, paths[i] == filepath.Join(dir, name) || paths[i] == filepath.Join(real, name), paths[i])
	}
}

func TestSeveralPathsWriteOneFileWithOneSummary(t *testing.T) {
	dir := multiPathProject(t)
	env := aidEnv("NO_COLOR=1")

	out, stderr, code := aidRunEnv(t, dir, env, nil, "a.py", "pkg", "b.py", "--summary-type=json")
	require.Equal(t, 0, code, stderr)
	assert.Empty(t, out)
	saved, err := os.ReadFile(filepath.Join(dir, ".aid", "aid.a.py+2-more.txt"))
	require.NoError(t, err, stderr)
	assert.Equal(t, []string{"a.py", "pkg/c.py", "b.py"}, filePaths(string(saved)))
	require.Equal(t, 1, strings.Count(stderr, "{"), stderr)
	var s struct {
		FileCount  int    `json:"file_count"`
		OutputPath string `json:"output_path"`
	}
	require.NoError(t, json.Unmarshal([]byte(stderr[strings.Index(stderr, "{"):]), &s))
	assert.Equal(t, 3, s.FileCount)
	assert.Equal(t, "aid.a.py+2-more.txt", filepath.Base(s.OutputPath))

	_, stderr, code = aidRunEnv(t, dir, env, nil, "pkg", "a.py", "--implementation=1", "--format=md", "--summary-type=off")
	require.Equal(t, 0, code, stderr)
	assert.FileExists(t, filepath.Join(dir, ".aid", "aid.pkg+1-more.impl.md"))
}

func TestSeveralPathsFailLikeOnePath(t *testing.T) {
	dir := multiPathProject(t)
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"a.py", "missing.py"}, "Error: path does not exist: missing.py"},
		// A named file aid cannot distill fails the run, as it does alone;
		// inside a directory it would be skipped.
		{[]string{"a.py", "notes/readme.txt"}, "no processor found for file: "},
		{[]string{"a.py", "-"}, `Error: "-" reads stdin and cannot be combined with other paths (got 2 paths)`},
		{[]string{"-", "a.py"}, `Error: "-" reads stdin and cannot be combined with other paths (got 2 paths)`},
		{[]string{"a.py", "--ai-action", "prompt-for-bug-hunting", "b.py"}, "Error: --ai-action takes exactly one path (got 2 paths)"},
	}
	for _, tc := range cases {
		out, stderr, code := aidRunEnv(t, dir, aidEnv("NO_COLOR=1"), strings.NewReader("def x():\n    pass\n"), append(tc.args, "--stdout", "--summary-type=off")...)
		assert.Equal(t, 1, code, "%v: %s", tc.args, stderr)
		assert.Contains(t, stderr, tc.want, tc.args)
		assert.Empty(t, out, tc.args)
	}
	assert.NoDirExists(t, filepath.Join(dir, ".aid"))

	// Git mode takes one path.
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".git"), 0o755))
	_, stderr, code := aidRunEnv(t, dir, aidEnv("NO_COLOR=1"), nil, ".git", "a.py")
	assert.Equal(t, 1, code, stderr)
	assert.Contains(t, stderr, "Error: a .git path starts git mode, which takes exactly one path (got 2 paths)")
}

// --dependency-aware follows the imports of every path, each inside its own
// boundary, and prints every file once: a path's own file is not printed
// again as a followed one.
func TestSeveralPathsDependencyAware(t *testing.T) {
	out, _ := runDepAware(t, "python/app/services/templates.py", "python/app/main.py")
	assert.Equal(t, []string{"services/templates.py", "main.py", "models.py", "services/mailer.py"}, filePaths(out))

	// Two repositories: each path follows inside its own, and what one
	// cannot follow (outside its repository) the other still can.
	tmp := t.TempDir()
	writeProject(t, tmp, map[string]string{
		"one/.git/HEAD": "ref: refs/heads/main\n",
		"one/app.js":    "import { util } from './util.js';\nimport { lib } from '../two/lib.js';\nexport function app() { return [util, lib]; }\n",
		"one/util.js":   "export function util() { return 1; }\n",
		"two/.git/HEAD": "ref: refs/heads/main\n",
		"two/main.js":   "import { lib } from './lib.js';\nimport { util } from '../one/util.js';\nexport function main() { return [lib, util]; }\n",
		"two/lib.js":    "export function lib() { return 2; }\n",
	})
	out, stderr, code := aidRun(t, tmp, nil, "one/app.js", "two/main.js", "--dependency-aware", "--stdout", "--summary-type=off", "-v")
	require.Equal(t, 0, code, stderr)
	assert.Equal(t, []string{"one/app.js", "two/main.js", "one/util.js", "two/lib.js"}, filePaths(out))
	assert.Regexp(t, `Not following \S+/two/lib\.js \(imported by \S+/one/app\.js\): outside the repository \S+/one\n`, stderr)

	// Nothing to follow from any of the paths: one note for all of them.
	_, stderr, code = aidRun(t, depAwareDir(t), nil, "js/index.js", "python/app/services/templates.py", "--dependency-aware", "--stdout", "--summary-type=off")
	require.Equal(t, 0, code, stderr)
	assert.Equal(t, noImportsNote+" of the 2 paths: none resolved to another project file aid can distill\n", stderr)

	// Paths in two repositories that both import a file outside either:
	// the note names it once.
	tmp = t.TempDir()
	writeProject(t, tmp, map[string]string{
		"r1/.git/HEAD": "ref: refs/heads/main\n",
		"r1/a.ts":      "import { x } from \"../shared/x\";\nexport const a = x;\n",
		"r2/.git/HEAD": "ref: refs/heads/main\n",
		"r2/b.ts":      "import { x } from \"../shared/x\";\nexport const b = x;\n",
		"shared/x.ts":  "export const x = 1;\n",
	})
	_, stderr, code = aidRun(t, tmp, nil, "r1/a.ts", "r2/b.ts", "--dependency-aware", "--stdout", "--summary-type=off")
	require.Equal(t, 0, code, stderr)
	assert.Equal(t, noImportsNote+" of the 2 paths: none resolved to another project file aid can distill; skipped shared/x.ts (outside the repository)\n", stderr)
}
