package golang

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/janreges/ai-distiller/internal/ir"
	"github.com/janreges/ai-distiller/internal/processor"
)

func TestProcessWithOptions_PrivateShowsUnexported(t *testing.T) {
	src := "package p\n\n" +
		"func Exported() {}\n\n" +
		"func unexported() {}\n"
	// The options the CLI builds for the visibility flags
	// (internal/cli/root.go): with any non-public level on, each level that
	// is off is removed on its own.
	levels := func(public, protected, internal, private bool) processor.ProcessOptions {
		opts := processor.ProcessOptions{IncludeDocstrings: true, IncludeImports: true, IncludeFields: true, IncludeMethods: true}
		opts.RemovePublic = !public
		if public && !protected && !internal && !private {
			return opts
		}
		opts.IncludePrivate = private
		opts.RemovePrivateOnly = !private
		opts.RemoveProtectedOnly = !protected
		opts.RemoveInternalOnly = !internal
		return opts
	}
	names := func(opts processor.ProcessOptions) []string {
		file, err := NewProcessor().ProcessWithOptions(context.Background(), strings.NewReader(src), "p.go", opts)
		require.NoError(t, err)
		var got []string
		for _, node := range file.Children {
			if fn, ok := node.(*ir.DistilledFunction); ok {
				got = append(got, fn.Name)
			}
		}
		return got
	}

	// Go has no private level: --private=1 shows an unexported name as
	// --internal=1 does, and it goes only when both are off.
	assert.Equal(t, []string{"Exported"}, names(levels(true, false, false, false)), "default")
	assert.Equal(t, []string{"Exported", "unexported"}, names(levels(true, false, false, true)), "--private=1")
	assert.Equal(t, []string{"Exported", "unexported"}, names(levels(true, false, true, false)), "--internal=1")
	assert.Equal(t, []string{"Exported"}, names(levels(true, true, false, false)), "--protected=1")
	assert.Equal(t, []string{"unexported"}, names(levels(false, false, false, true)), "--public=0 --private=1")
}

func TestProcessWithOptions_ConstGroupWithHiddenSpecs(t *testing.T) {
	src := "package p\n\n" +
		"type Kind int\n\n" +
		"// Kinds of things.\n" +
		"const (\n" +
		"\t_ Kind = iota\n" +
		"\tKindA\n" +
		"\tKindB\n" +
		"\tkindC = 7\n" +
		"\tKindD\n" +
		"\tkindE Kind = 9\n" +
		"\tkindF\n" +
		"\tKindG\n" +
		")\n\n" +
		"// Hidden ones.\n" +
		"const (\n" +
		"\tx = 1\n\n" +
		"\t// a note\n" +
		")\n"
	run := func(opts processor.ProcessOptions) (types map[string]string, docs []string) {
		file, err := NewProcessor().ProcessWithOptions(context.Background(), strings.NewReader(src), "p.go", opts)
		require.NoError(t, err)
		types = map[string]string{}
		for _, node := range file.Children {
			switch n := node.(type) {
			case *ir.DistilledField:
				types[n.Name] = ""
				if n.Type != nil {
					types[n.Name] = n.Type.Name
				}
			case *ir.DistilledComment:
				docs = append(docs, n.Text)
			}
		}
		return types, docs
	}
	public := processor.ProcessOptions{IncludeDocstrings: true, IncludeFields: true, IncludeMethods: true}

	// A const that repeats a hidden spec takes the hidden spec's type, as
	// in go doc; one after a shown spec, or after an untyped hidden one,
	// stays as written. The group's doc stays while a spec of it is left.
	types, docs := run(public)
	assert.Equal(t, map[string]string{"KindA": "Kind", "KindB": "", "KindD": "", "KindG": "Kind"}, types)
	assert.Equal(t, []string{"Kinds of things."}, docs)

	// Nothing is hidden: everything as written
	all := public
	all.IncludePrivate, all.RemovePrivateOnly = true, false
	types, docs = run(all)
	assert.Equal(t, "Kind", types["_"])
	assert.Equal(t, "", types["KindA"])
	assert.Equal(t, "", types["KindG"])
	assert.Equal(t, []string{"Kinds of things.", "Hidden ones."}, docs)

	// --docstrings=0 keeps no doc
	noDocs := public
	noDocs.IncludeDocstrings = false
	_, docs = run(noDocs)
	assert.Empty(t, docs)

	// A group none of whose specs is left gets no doc back, even when a
	// comment inside it is left
	comments := public
	comments.IncludeComments = true
	_, docs = run(comments)
	assert.Equal(t, []string{"Kinds of things.", "a note"}, docs)
}
