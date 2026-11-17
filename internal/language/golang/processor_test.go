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

func TestProcessWithOptions_GroupOpeningComment(t *testing.T) {
	// The comment after "const (" on its line belongs to the group, as its
	// doc does: both stay, in this order, when the first spec is hidden,
	// whether the comment is right above that spec or set off from it
	for name, src := range map[string]string{
		"above the first spec": "package o\n\n// Group doc.\nconst ( // open note\n\ta = 1\n\tB = 2\n\tC = 3\n)\n",
		"set off by a blank":   "package o\n\n// Group doc.\nconst ( // open note\n\n\ta = 1\n\tB = 2\n\tC = 3\n)\n",
	} {
		nodes := func(opts processor.ProcessOptions) []string {
			file, err := NewProcessor().ProcessWithOptions(context.Background(), strings.NewReader(src), "o.go", opts)
			require.NoError(t, err)
			var got []string
			for _, node := range file.Children {
				switch n := node.(type) {
				case *ir.DistilledField:
					got = append(got, n.Name)
				case *ir.DistilledComment:
					got = append(got, "// "+n.Text)
				}
			}
			return got
		}
		opts := processor.ProcessOptions{IncludeDocstrings: true, IncludeComments: true, IncludeFields: true, IncludeMethods: true}
		assert.Equal(t, []string{"// Group doc.", "// open note", "B", "C"}, nodes(opts), name)
		// It follows --comments, the doc --docstrings
		opts.IncludeComments = false
		assert.Equal(t, []string{"// Group doc.", "B", "C"}, nodes(opts), name)
		opts.IncludeComments, opts.IncludeDocstrings = true, false
		assert.Equal(t, []string{"// open note", "B", "C"}, nodes(opts), name)
	}
}

func TestProcessWithOptions_SpecHidesRemovedNames(t *testing.T) {
	src := "package p\n\n" +
		"func pair() (int, int) { return 1, 2 }\n\n" +
		"var a, B = pair()\n\n" +
		"const C, d, E = 1, 2, 3\n\n" +
		"var F, G int\n\n" +
		"var h, i = pair()\n\n" +
		"var Key, secret = \"public\", \"s3cr3t-value\"\n\n" +
		"var W, x int\n"
	specs := func(opts processor.ProcessOptions) map[string]ir.DeclSpec {
		file, err := NewProcessor().ProcessWithOptions(context.Background(), strings.NewReader(src), "p.go", opts)
		require.NoError(t, err)
		got := map[string]ir.DeclSpec{}
		for _, node := range file.Children {
			if f, ok := node.(*ir.DistilledField); ok && f.Spec != nil {
				got[f.Name] = *f.Spec
			}
		}
		return got
	}
	public := processor.ProcessOptions{IncludeFields: true, IncludeMethods: true}

	// No format shows a removed name: in a const and in a var assigned
	// from one call it is _ in the Spec of the names left and the values
	// stay; from any other var it goes with its own value. A spec all of
	// whose names are removed is gone with them.
	got := specs(public)
	assert.Equal(t, map[string]ir.DeclSpec{
		"B":   {Names: []string{"_", "B"}, Values: []string{"pair()"}},
		"C":   {Names: []string{"C", "_", "E"}, Values: []string{"1", "2", "3"}},
		"E":   {Names: []string{"C", "_", "E"}, Values: []string{"1", "2", "3"}},
		"F":   {Names: []string{"F", "G"}},
		"G":   {Names: []string{"F", "G"}},
		"Key": {Names: []string{"Key"}, Values: []string{`"public"`}},
		"W":   {Names: []string{"W"}},
	}, got)

	// Nothing removed: the names as written
	all := public
	all.IncludePrivate = true
	got = specs(all)
	assert.Equal(t, []string{"a", "B"}, got["B"].Names)
	assert.Equal(t, []string{"C", "d", "E"}, got["E"].Names)
	assert.Equal(t, []string{"h", "i"}, got["i"].Names)
	assert.Equal(t, ir.DeclSpec{Names: []string{"Key", "secret"}, Values: []string{`"public"`, `"s3cr3t-value"`}}, got["secret"])
}

func TestProcessWithOptions_SpecKeepsComments(t *testing.T) {
	src := "package p\n\n" +
		"func pair() (int, int) { return 1, 2 }\n\n" +
		"// Doc of a, B.\n" +
		"var a, B = pair()\n\n" +
		"// Doc of C, d.\n" +
		"var C, d = pair() // end of C, d\n\n" +
		"// Doc of e, f.\n" +
		"var e, f = pair() // end of e, f\n"
	nodes := func(opts processor.ProcessOptions) []string {
		file, err := NewProcessor().ProcessWithOptions(context.Background(), strings.NewReader(src), "p.go", opts)
		require.NoError(t, err)
		var got []string
		for _, node := range file.Children {
			switch n := node.(type) {
			case *ir.DistilledField:
				got = append(got, n.Name)
			case *ir.DistilledComment:
				got = append(got, "// "+n.Text)
			}
		}
		return got
	}
	public := processor.ProcessOptions{IncludeDocstrings: true, IncludeComments: true, IncludeFields: true, IncludeMethods: true}

	// The doc above a spec whose first name is removed, and the comment at
	// the end of the line of one whose last name is removed, stay with the
	// names left, the latter right before the last of them; a spec with
	// no name left keeps nothing
	assert.Equal(t, []string{"// Doc of a, B.", "B", "// Doc of C, d.", "// end of C, d", "C"}, nodes(public))

	// They follow --docstrings and --comments
	noDocs := public
	noDocs.IncludeDocstrings = false
	assert.Equal(t, []string{"B", "// end of C, d", "C"}, nodes(noDocs))
	noComments := public
	noComments.IncludeComments = false
	assert.Equal(t, []string{"// Doc of a, B.", "B", "// Doc of C, d.", "C"}, nodes(noComments))

	// Nothing removed: as the parser puts them
	all := public
	all.IncludePrivate = true
	assert.Equal(t, []string{"// Doc of a, B.", "a", "B", "// Doc of C, d.", "C", "// end of C, d", "d",
		"// Doc of e, f.", "e", "// end of e, f", "f"}, nodes(all))
}
