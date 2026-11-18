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
	run := func(opts processor.ProcessOptions) (consts map[string]string, docs []string) {
		file, err := NewProcessor().ProcessWithOptions(context.Background(), strings.NewReader(src), "p.go", opts)
		require.NoError(t, err)
		consts = map[string]string{}
		for _, node := range file.Children {
			switch n := node.(type) {
			case *ir.DistilledField:
				consts[n.Name] = constLine(n)
			case *ir.DistilledComment:
				docs = append(docs, n.Text)
			}
		}
		return consts, docs
	}
	public := processor.ProcessOptions{IncludeDocstrings: true, IncludeFields: true, IncludeMethods: true}

	// The first const left that repeats a hidden spec takes the hidden
	// spec's type, as in go doc, and its value, unless that uses iota:
	// then it is marked; one after a const left stays as written. The
	// group's doc stays while a spec of it is left.
	consts, docs := run(public)
	assert.Equal(t, map[string]string{"KindA": "Kind marked", "KindB": "", "KindD": "= 7", "KindG": "Kind = 9"}, consts)
	assert.Equal(t, []string{"Kinds of things."}, docs)

	// Nothing is hidden: everything as written
	all := public
	all.IncludePrivate, all.RemovePrivateOnly = true, false
	consts, docs = run(all)
	assert.Equal(t, "Kind = iota", consts["_"])
	assert.Equal(t, "", consts["KindA"])
	assert.Equal(t, "", consts["KindD"])
	assert.Equal(t, "", consts["KindG"])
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

// constLine is what a const has besides its name: its type, its value
// after =, and "marked" when it is marked IotaCountsHidden (iota counts
// hidden specs).
func constLine(f *ir.DistilledField) string {
	var parts []string
	if f.Type != nil {
		parts = append(parts, f.Type.Name)
	}
	if f.DefaultValue != "" {
		parts = append(parts, "= "+f.DefaultValue)
	}
	if f.IotaCountsHidden {
		parts = append(parts, "marked")
	}
	return strings.Join(parts, " ")
}

func TestProcessWithOptions_ConstRepeatsHiddenSpec(t *testing.T) {
	consts := func(src string) map[string]string {
		file, err := NewProcessor().ProcessWithOptions(context.Background(), strings.NewReader(src), "k.go",
			processor.ProcessOptions{IncludeFields: true, IncludeMethods: true})
		require.NoError(t, err)
		got := map[string]string{}
		for _, node := range file.Children {
			if f, ok := node.(*ir.DistilledField); ok {
				got[f.Name] = constLine(f)
				if f.Spec != nil {
					got[f.Name] += " " + strings.Join(f.Spec.Names, ",") + " = " + strings.Join(f.Spec.Values, ",")
				}
			}
		}
		return got
	}

	// The reviewer's input: KindC is an untyped 7, not KindA's iota
	assert.Equal(t, map[string]string{"KindA": "Kind = iota", "KindC": "= 7"},
		consts("package k\n\ntype Kind int\n\nconst (\n\tKindA Kind = iota\n\tkindB = 7\n\tKindC\n)\n"))

	// Specs with several names: the values per place, or the mark
	assert.Equal(t, map[string]string{"X": "marked X,_ = ", "W": " _,W = "},
		consts("package m\n\nconst (\n\t_, _ = iota, iota\n\tX, y\n\tz, W\n)\n"))
	assert.Equal(t, map[string]string{"P": "= 1 P,_ = 1,2"},
		consts("package m\n\nconst (\n\tp, q = 1, 2\n\tP, r\n)\n"))

	// The final review's input (go1/consts.go): a hidden spec without
	// values before a const that repeats iota counts too, so that const is
	// marked, with the type when typed, whether the spec it repeats is
	// left (Third is 2, not 1) or removed (KindC is 3); the one after it
	// repeats it as written
	assert.Equal(t, map[string]string{"First": "= iota", "Third": "marked"},
		consts("package k\n\nconst (\n\tFirst = iota\n\tsecond\n\tThird\n)\n"))
	assert.Equal(t, map[string]string{"KindA": "Kind marked", "KindC": "Kind marked"},
		consts("package k\n\ntype Kind int\n\nconst (\n\t_ Kind = iota\n\tKindA\n\tkindB\n\tKindC\n)\n"))
	assert.Equal(t, map[string]string{"ILLEGAL": "Token = iota", "EOF": "", "IDENT": "Token marked", "INT": ""},
		consts("package token\n\ntype Token int\n\nconst (\n\tILLEGAL Token = iota\n\tEOF\n\n\tliteral_beg\n\tIDENT\n\tINT\n)\n"))
	// Without iota a hidden spec without values changes no value
	assert.Equal(t, map[string]string{"Seven": "= 7", "AlsoSeven": ""},
		consts("package k\n\nconst (\n\tSeven = 7\n\tseven\n\tAlsoSeven\n)\n"))

	// A const's own value using iota counts the hidden specs too: the
	// first such const left after them is marked and keeps its value
	// (KB is 1024, not 1); the ones after it count from it
	assert.Equal(t, map[string]string{"KB": "ByteSize = 1 << (10 * iota) marked", "MB": ""},
		consts("package k\n\ntype ByteSize int\n\nconst (\n\t_ = iota\n\tKB ByteSize = 1 << (10 * iota)\n\tMB\n)\n"))
	// ... also when consts without iota are left between (Y is 2, not 1),
	// and after a hidden value that a const left takes (D is 3, not 2)
	assert.Equal(t, map[string]string{"X": "= 5", "Y": "= iota marked", "Z": ""},
		consts("package k\n\nconst (\n\t_ = iota\n\tX = 5\n\tY = iota\n\tZ\n)\n"))
	assert.Equal(t, map[string]string{"A": "= iota", "C": "= 7", "D": "= iota marked"},
		consts("package k\n\nconst (\n\tA = iota\n\tb = 7\n\tC\n\tD = iota\n)\n"))
	// A const's own value without iota is not marked
	assert.Equal(t, map[string]string{"Two": "= 2", "Three": ""},
		consts("package k\n\nconst (\n\tone = iota\n\tTwo = 2\n\tThree\n)\n"))

	// The final review's input (go1/consts.go, groups eight and nine): only
	// the predeclared iota counts, not a name selected from a package or
	// one in a string, so the hidden value is copied
	assert.Equal(t, map[string]string{"X": "= pkg.iota"},
		consts("package k\n\nconst (\n\tx = pkg.iota\n\tX\n)\n"))
	assert.Equal(t, map[string]string{"Name": `= "iota"`},
		consts("package k\n\nconst (\n\tname = \"iota\"\n\tName\n)\n"))
	assert.Equal(t, map[string]string{"Y": "marked"},
		consts("package k\n\nconst (\n\ty = pkg. /* sel */ iota + iota\n\tY\n)\n"))
}

func TestUsesIota(t *testing.T) {
	assert.True(t, usesIota([]string{"iota"}))
	assert.True(t, usesIota([]string{`"x"`, "1 << (10 * iota)"}))
	assert.True(t, usesIota([]string{"pkg.iota + iota"}))
	assert.False(t, usesIota([]string{"pkg.iota"}))
	assert.False(t, usesIota([]string{"pkg . iota", "v.iota"}))
	assert.False(t, usesIota([]string{`"iota"`, "iotas", "// iota"}))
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

func TestProcessWithOptions_KeywordLineSpecComment(t *testing.T) {
	// The final review's input (go3/comments.go, group nine): a comment
	// after a spec written on the line of "const (" ends that spec's line,
	// so it is the spec's: it goes with the hidden spec, and stays with
	// one that is shown
	src := "package c\n\n// Group nine.\nconst ( q = 1 // nine\n\tR = 2\n)\n"
	nodes := func(opts processor.ProcessOptions) []string {
		file, err := NewProcessor().ProcessWithOptions(context.Background(), strings.NewReader(src), "c.go", opts)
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
	assert.Equal(t, []string{"// Group nine.", "R"}, nodes(opts))
	opts.IncludePrivate = true
	assert.Equal(t, []string{"// Group nine.", "// nine", "q", "R"}, nodes(opts))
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
