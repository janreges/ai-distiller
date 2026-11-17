package processor_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/janreges/ai-distiller/internal/ir"
	"github.com/janreges/ai-distiller/internal/processor"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBaseDir(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a/x.py", "a/b/y.py", "c/z.py"} {
		path := filepath.Join(root, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte("def f():\n    pass\n"), 0o644))
	}
	at := func(name string) string { return filepath.Join(root, filepath.FromSlash(name)) }
	for _, tc := range []struct {
		paths []string
		want  string
	}{
		{[]string{"a/x.py"}, "a"}, // a file counts as its directory
		{[]string{"a"}, "a"},      // a directory as itself
		{[]string{"a/x.py", "a/b/y.py"}, "a"},
		{[]string{"a/b", "a/b/y.py"}, "a/b"},
		{[]string{"a/b/y.py", "c/z.py"}, ""}, // root itself
	} {
		var paths []string
		for _, p := range tc.paths {
			paths = append(paths, at(p))
		}
		got, err := processor.BaseDir(paths)
		require.NoError(t, err)
		assert.Equal(t, at(tc.want), got, "%v", tc.paths)
	}
	_, err := processor.BaseDir([]string{at("a/x.py"), at("missing")})
	assert.Error(t, err)
}

// A file named twice, or also selected by a directory named before it, is
// distilled once, where it first appears.
func TestProcessPathsListsEachFileOnce(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"x.py", "pkg/y.py", "pkg/z.py"} {
		path := filepath.Join(root, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte("def f():\n    pass\n"), 0o644))
	}
	opts := processor.DefaultProcessOptions()
	opts.BasePath = root
	paths := []string{filepath.Join(root, "pkg", "z.py"), filepath.Join(root, "pkg"), filepath.Join(root, "x.py"), filepath.Join(root, "pkg", "y.py"), filepath.Join(root, "x.py")}
	res, err := processor.New().ProcessPaths(paths, opts)
	require.NoError(t, err)
	dir, ok := res.(*ir.DistilledDirectory)
	require.True(t, ok, "%T", res)
	var got []string
	for _, child := range dir.Children {
		got = append(got, child.(*ir.DistilledFile).Path)
	}
	assert.Equal(t, []string{"pkg/z.py", "pkg/y.py", "x.py"}, got)
}

// Paths in two repositories that import the same file outside both skip it
// once each; the stats list it once. A file one path's repository skipped
// and the other path's followed was read and is not listed.
func TestProcessWithDependenciesListsEachSkippedImportOnce(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"r1/.git/HEAD": "ref: refs/heads/main\n",
		"r1/a.ts":      "import { x } from \"../shared/x\";\nimport { lib } from \"../r2/lib\";\nexport const a = [x, lib];\n",
		"r2/.git/HEAD": "ref: refs/heads/main\n",
		"r2/b.ts":      "import { x } from \"../shared/x\";\nimport { lib } from \"./lib\";\nexport const b = [x, lib];\n",
		"r2/lib.ts":    "export const lib = 2;\n",
		"shared/x.ts":  "export const x = 1;\n",
	}
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	}
	t.Setenv("AID_CONFINE_ROOT", "")
	paths := []string{filepath.Join(root, "r1", "a.ts"), filepath.Join(root, "r2", "b.ts")}
	base, err := processor.BaseDir(paths)
	require.NoError(t, err)
	opts := processor.DefaultProcessOptions()
	opts.BasePath = base
	opts.MaxDepth = 2
	_, stats, err := processor.New().ProcessWithDependencies(paths, opts)
	require.NoError(t, err)
	assert.Equal(t, 1, stats.Followed, "r2/lib.ts, skipped from r1 but followed from r2")
	assert.Equal(t, 1, stats.Outside)
	assert.Equal(t, []processor.SkippedImport{{Path: "shared/x.ts", Outside: true, Reason: "outside the repository"}}, stats.Skipped)
}
