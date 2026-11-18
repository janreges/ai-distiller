package formatter

import (
	"strings"
	"testing"

	"github.com/janreges/ai-distiller/internal/ir"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGoFormatter_FunctionBody(t *testing.T) {
	format := func(fn *ir.DistilledFunction) string {
		var b strings.Builder
		require.NoError(t, NewGoFormatter().FormatNode(&b, fn, 0))
		return b.String()
	}
	body := "{\n\tif id == 0 {\n\t\treturn nil\n\t}\n\treturn &id\n}"
	ret := &ir.TypeRef{Name: "*int"}

	fn := &ir.DistilledFunction{Name: "Get", Returns: ret, Implementation: body,
		Parameters: []ir.Parameter{{Name: "id", Type: ir.TypeRef{Name: "int"}}}}
	assert.Equal(t, "\nfunc Get(id int) *int {\n\tif id == 0 {\n\t\treturn nil\n\t}\n\treturn &id\n}\n", format(fn))

	method := &ir.DistilledFunction{Name: "One", Modifiers: []ir.Modifier{ir.ModifierAbstract},
		Returns:        &ir.TypeRef{Name: "int"},
		Parameters:     []ir.Parameter{{Name: "w", Type: ir.TypeRef{Name: "*W"}}},
		Implementation: "{ return 1 }"}
	assert.Equal(t, "\nfunc (w *W) One() int { return 1 }\n", format(method))

	decl := &ir.DistilledFunction{Name: "Get", Returns: ret}
	assert.Equal(t, "\nfunc Get() *int\n", format(decl))
}

func TestGoFormatter_NestedBodyIndentation(t *testing.T) {
	body := "{\n\tfor i := 0; i < 3; i++ {\n\t\tif i == 1 {\n\t\t\tcontinue\n\t\t}\n\t}\n}"
	fn := &ir.DistilledFunction{Name: "Loop", Implementation: body}
	var b strings.Builder
	require.NoError(t, NewGoFormatter().FormatNode(&b, fn, 0))
	// The body keeps its source tabs: the output indents with tabs, as
	// gofmt does, and is never larger than the source.
	assert.Equal(t, "\nfunc Loop() "+body+"\n", b.String())
}

func TestGoFormatter_IndentsWithTabs(t *testing.T) {
	var b strings.Builder
	f := NewGoFormatter()
	nodes := []ir.DistilledNode{
		&ir.DistilledImport{Module: "io", Symbols: []ir.ImportedSymbol{{Name: "io"}}},
		&ir.DistilledImport{Module: "math", Symbols: []ir.ImportedSymbol{{Name: "math", Alias: "m"}}},
		&ir.DistilledClass{Name: "S", Children: []ir.DistilledNode{
			&ir.DistilledField{Name: "R", Type: &ir.TypeRef{Name: "io.Reader"}},
		}},
		&ir.DistilledInterface{Name: "I", Children: []ir.DistilledNode{
			&ir.DistilledFunction{Name: "Close", Returns: &ir.TypeRef{Name: "error"}},
		}},
	}
	require.NoError(t, f.(SiblingFormatter).FormatNodes(&b, nodes, 0))
	assert.Equal(t, "\nimport (\n\t\"io\"\n\tm \"math\"\n)\n"+
		"\ntype S struct {\n\tR io.Reader\n}\n"+
		"\ntype I interface {\n\tClose() error\n}\n", b.String())
}

func TestGoFormatter_DeclGroups(t *testing.T) {
	at := func(line, col, endCol int) ir.BaseNode {
		return ir.BaseNode{Location: ir.Location{StartLine: line, StartColumn: col, EndLine: line, EndColumn: endCol}}
	}
	final := []ir.Modifier{ir.ModifierFinal}
	consts := &ir.Location{StartLine: 4, StartColumn: 1, EndLine: 10, EndColumn: 2}
	vars := &ir.Location{StartLine: 11, StartColumn: 1, EndLine: 13, EndColumn: 2}
	nodes := []ir.DistilledNode{
		&ir.DistilledComment{BaseNode: at(3, 1, 10), Text: "Group doc.", Format: ir.CommentDoc},
		&ir.DistilledComment{BaseNode: at(5, 2, 12), Text: "A doc.", Format: ir.CommentDoc},
		&ir.DistilledComment{BaseNode: at(6, 11, 19), Text: "first", Format: ir.CommentLine},
		&ir.DistilledField{BaseNode: at(6, 2, 10), Name: "A", Modifiers: final, DefaultValue: "iota", DeclGroup: consts},
		&ir.DistilledField{BaseNode: at(7, 2, 3), Name: "B", Modifiers: final, DeclGroup: consts},
		&ir.DistilledComment{BaseNode: at(9, 2, 10), Text: "the end", Format: ir.CommentLine},
		// The next group starts right after: it closes the first
		&ir.DistilledField{BaseNode: at(12, 2, 12), Name: "X", Type: &ir.TypeRef{Name: "int"}, DeclGroup: vars},
		&ir.DistilledComment{BaseNode: at(15, 1, 8), Text: "after", Format: ir.CommentLine},
		&ir.DistilledField{BaseNode: at(16, 1, 14), Name: "Lone", Modifiers: final, DefaultValue: "1"},
	}
	var b strings.Builder
	f := NewGoFormatter()
	require.NoError(t, f.(SiblingFormatter).FormatNodes(&b, nodes, 0))
	// The group's doc above "const (", the comments inside it in place,
	// one line each; a const or var outside a group on its own
	assert.Equal(t, "\n// Group doc.\nconst (\n\t// A doc.\n\tA = iota // first\n\tB\n\t// the end\n)\n"+
		"\nvar (\n\tX int\n)\n"+
		"\n// after\nconst Lone = 1\n", b.String())

	// The last group of the file is closed at its end
	b.Reset()
	require.NoError(t, f.(SiblingFormatter).FormatNodes(&b, nodes[3:5], 0))
	assert.Equal(t, "\nconst (\n\tA = iota\n\tB\n)\n", b.String())

	// The group's doc sits on "const (" even when a comment set off by
	// blank lines inside the group comes before the first const
	group := &ir.Location{StartLine: 4, StartColumn: 1, EndLine: 9, EndColumn: 2}
	b.Reset()
	require.NoError(t, f.(SiblingFormatter).FormatNodes(&b, []ir.DistilledNode{
		&ir.DistilledComment{BaseNode: at(3, 1, 10), Text: "Group doc.", Format: ir.CommentDoc},
		&ir.DistilledComment{BaseNode: at(6, 2, 10), Text: "Section.", Format: ir.CommentLine},
		&ir.DistilledField{BaseNode: at(8, 2, 7), Name: "K", Modifiers: final, DefaultValue: "1", DeclGroup: group},
	}, 0))
	assert.Equal(t, "\n// Group doc.\nconst (\n\t// Section.\n\tK = 1\n)\n", b.String())
}

func TestGoFormatter_MultiNameSpecs(t *testing.T) {
	at := func(line, col, endCol int) ir.BaseNode {
		return ir.BaseNode{Location: ir.Location{StartLine: line, StartColumn: col, EndLine: line, EndColumn: endCol}}
	}
	final := []ir.Modifier{ir.ModifierFinal}
	format := func(nodes ...ir.DistilledNode) string {
		var b strings.Builder
		require.NoError(t, NewGoFormatter().(SiblingFormatter).FormatNodes(&b, nodes, 0))
		return b.String()
	}

	// All names left: the spec as written, on one line, the comment at
	// the end of its line there
	call := &ir.DeclSpec{Names: []string{"A", "b"}, Values: []string{"pair()"}}
	assert.Equal(t, "\nvar A, b = pair()\n", format(
		&ir.DistilledField{BaseNode: at(3, 5, 18), Name: "A", Spec: call},
		&ir.DistilledField{BaseNode: at(3, 8, 18), Name: "b", Spec: call}))
	values := &ir.DeclSpec{Names: []string{"X", "y"}, Values: []string{"1", "2"}}
	assert.Equal(t, "\nconst X, y = 1, 2 // note\n", format(
		&ir.DistilledField{BaseNode: at(3, 7, 18), Name: "X", Modifiers: final, DefaultValue: "1", Spec: values},
		&ir.DistilledComment{BaseNode: at(3, 20, 27), Text: "note", Format: ir.CommentLine},
		&ir.DistilledField{BaseNode: at(3, 10, 18), Name: "y", Modifiers: final, DefaultValue: "2", Spec: values}))

	// A hidden name prints as _, as go doc prints it, so that the name
	// left keeps its place among the values: of a var assigned from one
	// call, and of a const, whose values a later spec may repeat
	assert.Equal(t, "\nvar _, b = pair()\n", format(
		&ir.DistilledField{BaseNode: at(3, 8, 18), Name: "b", Spec: call}))
	assert.Equal(t, "\nconst X, _ = 1, 2\n", format(
		&ir.DistilledField{BaseNode: at(3, 7, 18), Name: "X", Modifiers: final, DefaultValue: "1", Spec: values}))
	// ... but from any other var it goes with its own value: no place
	// matters there
	secret := &ir.DeclSpec{Names: []string{"Key", "secret", "Other"}, Values: []string{`"public"`, `"s3cr3t-value"`, "3"}}
	assert.Equal(t, "\nvar Key, Other = \"public\", 3\n", format(
		&ir.DistilledField{BaseNode: at(3, 5, 40), Name: "Key", DefaultValue: `"public"`, Spec: secret},
		&ir.DistilledField{BaseNode: at(3, 18, 40), Name: "Other", DefaultValue: "3", Spec: secret}))
	intType := &ir.TypeRef{Name: "int"}
	typedVar := &ir.DeclSpec{Names: []string{"w", "H", "d"}}
	assert.Equal(t, "\nvar H int\n", format(
		&ir.DistilledField{BaseNode: at(3, 8, 16), Name: "H", Type: intType, Spec: typedVar}))

	// In a group: a typed spec, and a const that repeats the expressions
	// before it, whose hidden name keeps its place too
	group := &ir.Location{StartLine: 2, StartColumn: 1, EndLine: 6, EndColumn: 2}
	typed := &ir.DeclSpec{Names: []string{"G", "H"}, Values: []string{"1", "2"}}
	repeated := &ir.DeclSpec{Names: []string{"M", "n"}}
	assert.Equal(t, "\nconst (\n\tG, H int = 1, 2\n\tM, _\n)\n", format(
		&ir.DistilledField{BaseNode: at(3, 2, 17), Name: "G", Type: intType, Modifiers: final, DefaultValue: "1", Spec: typed, DeclGroup: group},
		&ir.DistilledField{BaseNode: at(3, 5, 17), Name: "H", Type: intType, Modifiers: final, DefaultValue: "2", Spec: typed, DeclGroup: group},
		&ir.DistilledField{BaseNode: at(4, 2, 6), Name: "M", Modifiers: final, Spec: repeated, DeclGroup: group}))
}

func TestGoFormatter_IotaCountsHidden(t *testing.T) {
	at := func(line, col, endCol int) ir.BaseNode {
		return ir.BaseNode{Location: ir.Location{StartLine: line, StartColumn: col, EndLine: line, EndColumn: endCol}}
	}
	final := []ir.Modifier{ir.ModifierFinal}
	group := &ir.Location{StartLine: 3, StartColumn: 1, EndLine: 7, EndColumn: 2}
	kind := &ir.TypeRef{Name: "Kind"}
	format := func(nodes ...ir.DistilledNode) string {
		var b strings.Builder
		require.NoError(t, NewGoFormatter().(SiblingFormatter).FormatNodes(&b, nodes, 0))
		return b.String()
	}
	kindA := &ir.DistilledField{BaseNode: at(4, 2, 18), Name: "KindA", Type: kind, Modifiers: final, DefaultValue: "iota", DeclGroup: group}
	kindC := &ir.DistilledField{BaseNode: at(6, 2, 7), Name: "KindC", Type: kind, Modifiers: final, IotaCountsHidden: true, DeclGroup: group}
	// A const that repeats a hidden spec using iota says so in a line
	// comment, ...
	assert.Equal(t, "\nconst (\n\tKindA Kind = iota\n\tKindC Kind // iota counts hidden specs\n)\n", format(kindA, kindC))
	// ... or, before a comment at the end of its line, in a block comment
	// (the final review's input go3/comments.go, group one)
	assert.Equal(t, "\nconst (\n\tKindA Kind = iota\n\tKindC Kind /* iota counts hidden specs */ // the third\n)\n", format(
		kindA, &ir.DistilledComment{BaseNode: at(6, 8, 20), Text: "the third", Format: ir.CommentLine}, kindC))
	// A spec with several names alike
	spec := &ir.DeclSpec{Names: []string{"X", "y"}}
	assert.Equal(t, "\nconst (\n\tX, _ /* iota counts hidden specs */ // both\n)\n", format(
		&ir.DistilledComment{BaseNode: at(6, 8, 15), Text: "both", Format: ir.CommentLine},
		&ir.DistilledField{BaseNode: at(6, 2, 6), Name: "X", Modifiers: final, IotaCountsHidden: true, Spec: spec, DeclGroup: group}))
	// The field itself keeps its mark
	assert.True(t, kindC.IotaCountsHidden)
}

func TestGoFormatter_StructTags(t *testing.T) {
	var b strings.Builder
	file := goTaggedStructFile()
	require.NoError(t, NewGoFormatter().(SiblingFormatter).FormatNodes(&b, file.Children, 0))
	// A tag prints as written after the field's type, an embedded field's
	// after its type name.
	assert.Equal(t, "\ntype User struct {\n\tName string `json:\"name,omitempty\"`\n\tAge int\n\tBase `json:\"base\"`\n}\n",
		b.String())
}

func TestGoFormatter_InterfaceEmbedsAndMethods(t *testing.T) {
	format := func(intf *ir.DistilledInterface) string {
		var b strings.Builder
		require.NoError(t, NewGoFormatter().FormatNode(&b, intf, 0))
		return b.String()
	}
	extra := &ir.DistilledFunction{Name: "Extra", Returns: &ir.TypeRef{Name: "int"}}

	// Embedded elements one per line, then the methods; none is lost.
	assert.Equal(t, "\ntype Two interface {\n\tio.Reader\n\tio.Closer\n\tExtra() int\n}\n",
		format(&ir.DistilledInterface{Name: "Two",
			Extends:  []ir.TypeRef{{Name: "io.Reader"}, {Name: "io.Closer"}},
			Children: []ir.DistilledNode{extra}}))
	// A type-set union is one element and keeps its "|".
	assert.Equal(t, "\ntype Number interface {\n\t~int | ~string\n}\n",
		format(&ir.DistilledInterface{Name: "Number", Extends: []ir.TypeRef{{Name: "~int | ~string"}}}))
	assert.Equal(t, "\ntype Any interface {}\n", format(&ir.DistilledInterface{Name: "Any"}))
}

func TestGoFormatter_MemberComments(t *testing.T) {
	at := func(line, col int) ir.BaseNode {
		return ir.BaseNode{Location: ir.Location{StartLine: line, StartColumn: col, EndLine: line, EndColumn: col + 10}}
	}
	comment := func(line, col int, text string) *ir.DistilledComment {
		return &ir.DistilledComment{BaseNode: at(line, col), Text: text, Format: ir.CommentLine}
	}
	format := func(n ir.DistilledNode) string {
		var b strings.Builder
		require.NoError(t, NewGoFormatter().FormatNode(&b, n, 0))
		return b.String()
	}

	// type S struct {          line 1
	// 	// doc of A            line 2
	// 	A int // end of A      line 3
	// 	// free                line 4
	// }
	s := &ir.DistilledClass{Name: "S", Children: []ir.DistilledNode{
		comment(2, 2, "doc of A"),
		comment(3, 8, "end of A"),
		&ir.DistilledField{BaseNode: at(3, 2), Name: "A", Type: &ir.TypeRef{Name: "int"}},
		comment(4, 2, "free"),
	}}
	assert.Equal(t, "\ntype S struct {\n\t// doc of A\n\tA int // end of A\n\t// free\n}\n", format(s))

	// type I interface {           line 1
	// 	// doc of Reader           line 2
	// 	io.Reader                  line 3
	// 	io.Writer // end of Writer line 4
	// 	// doc of Close            line 5
	// 	Close() error // end       line 6
	// }
	// Each element prints where it is written, with its own comments.
	i := &ir.DistilledInterface{Name: "I",
		Extends:   []ir.TypeRef{{Name: "io.Reader"}, {Name: "io.Writer"}},
		ExtendsAt: []ir.Location{at(3, 2).Location, at(4, 2).Location},
		Children: []ir.DistilledNode{
			comment(2, 2, "doc of Reader"),
			comment(4, 12, "end of Writer"),
			comment(5, 2, "doc of Close"),
			comment(6, 16, "end"),
			&ir.DistilledFunction{BaseNode: at(6, 2), Name: "Close", Returns: &ir.TypeRef{Name: "error"}},
		}}
	assert.Equal(t, "\ntype I interface {\n\t// doc of Reader\n\tio.Reader\n\tio.Writer // end of Writer\n"+
		"\t// doc of Close\n\tClose() error // end\n}\n", format(i))

	// type J interface {               line 1
	// 	// doc of M                    line 2
	// 	M()                            line 3
	// 	// doc of Reader: J also reads line 4
	// 	io.Reader                      line 5
	// 	// doc of N                    line 6
	// 	N()                            line 7
	// }
	// An embedded element after a method stays there, under its doc.
	j := &ir.DistilledInterface{Name: "J",
		Extends:   []ir.TypeRef{{Name: "io.Reader"}},
		ExtendsAt: []ir.Location{at(5, 2).Location},
		Children: []ir.DistilledNode{
			comment(2, 2, "doc of M"),
			&ir.DistilledFunction{BaseNode: at(3, 2), Name: "M"},
			comment(4, 2, "doc of Reader: J also reads"),
			comment(6, 2, "doc of N"),
			&ir.DistilledFunction{BaseNode: at(7, 2), Name: "N"},
		}}
	assert.Equal(t, "\ntype J interface {\n\t// doc of M\n\tM()\n\t// doc of Reader: J also reads\n\tio.Reader\n"+
		"\t// doc of N\n\tN()\n}\n", format(j))

	// Without the locations, the embedded elements come first.
	j.ExtendsAt = nil
	assert.Equal(t, "\ntype J interface {\n\tio.Reader\n\t// doc of M\n\tM()\n\t// doc of Reader: J also reads\n"+
		"\t// doc of N\n\tN()\n}\n", format(j))
}

func TestGoFormatter_ImportComments(t *testing.T) {
	span := func(line, col int) ir.BaseNode {
		return ir.BaseNode{Location: ir.Location{StartLine: line, StartColumn: col, EndLine: line, EndColumn: col + 5}}
	}
	comment := func(line, col int, text string) *ir.DistilledComment {
		return &ir.DistilledComment{BaseNode: span(line, col), Text: text, Format: ir.CommentLine}
	}
	imp := func(line int, module string) *ir.DistilledImport {
		return &ir.DistilledImport{BaseNode: span(line, 2), Module: module, Symbols: []ir.ImportedSymbol{{Name: module}}}
	}

	// package p                 line 1
	// // decl doc               line 3
	// import (                  line 4
	// 	// doc of fmt            line 5
	// 	"fmt" // printing        line 6
	//
	// 	// free                  line 8
	//
	// 	"os"                     line 10
	// )
	// // after                  line 13
	// var V int                 line 15
	declDoc := comment(3, 1, "decl doc")
	declDoc.Extensions = &ir.NodeExtensions{Go: &ir.GoExtensions{ImportDoc: true}}
	nodes := []ir.DistilledNode{
		&ir.DistilledPackage{BaseNode: span(1, 9), Name: "p"},
		declDoc,
		comment(5, 2, "doc of fmt"),
		comment(6, 8, "printing"),
		imp(6, "fmt"),
		comment(8, 2, "free"),
		imp(10, "os"),
		comment(13, 1, "after"),
		&ir.DistilledField{BaseNode: span(15, 5), Name: "V", Type: &ir.TypeRef{Name: "int"}},
	}
	var b strings.Builder
	require.NoError(t, NewGoFormatter().(SiblingFormatter).FormatNodes(&b, nodes, 0))
	// The comments directly above an import and those between imports go in
	// the block, the one at the end of an import's line stays there; the
	// declaration's doc sits on the block, and a comment away from the
	// imports stays out of it.
	assert.Equal(t, "package p\n\n// decl doc\n"+
		"import (\n\t// doc of fmt\n\t\"fmt\" // printing\n\t// free\n\t\"os\"\n)\n"+
		"\n// after\n\nvar V int\n", b.String())

	// A file that ends with its imports closes the block.
	b.Reset()
	require.NoError(t, NewGoFormatter().(SiblingFormatter).FormatNodes(&b, nodes[:5], 0))
	assert.True(t, strings.HasSuffix(b.String(), "\t\"fmt\" // printing\n)\n"), b.String())

	// A comment before the imports that is not the declaration's doc (a
	// file header set off by a blank line) stays a free comment, with its
	// blank line, and is set off from the doc after it.
	//   without a doc:          with one:
	//   package p     line 1    package p      line 1
	//   // header     line 3    // header      line 3
	//   import "fmt"  line 5    // decl doc    line 5
	//                           import (       line 6
	//                           	"fmt"       line 7
	for _, doc := range []bool{false, true} {
		nodes = []ir.DistilledNode{&ir.DistilledPackage{BaseNode: span(1, 9), Name: "p"}, comment(3, 1, "header")}
		want := "package p\n\n// header\n\nimport (\n\t\"fmt\"\n)\n"
		if doc {
			declDoc = comment(5, 1, "decl doc")
			declDoc.Extensions = &ir.NodeExtensions{Go: &ir.GoExtensions{ImportDoc: true}}
			nodes = append(nodes, declDoc, imp(7, "fmt"))
			want = "package p\n\n// header\n\n// decl doc\nimport (\n\t\"fmt\"\n)\n"
		} else {
			nodes = append(nodes, &ir.DistilledImport{BaseNode: span(5, 8), Module: "fmt", Symbols: []ir.ImportedSymbol{{Name: "fmt"}}})
		}
		b.Reset()
		require.NoError(t, NewGoFormatter().(SiblingFormatter).FormatNodes(&b, nodes, 0))
		assert.Equal(t, want, b.String(), "with an import doc: %v", doc)
	}
}

func TestGoFormatter_SpecLineComments(t *testing.T) {
	span := func(from, to, col int) ir.BaseNode {
		return ir.BaseNode{Location: ir.Location{StartLine: from, StartColumn: col, EndLine: to, EndColumn: col + 10}}
	}
	comment := func(line, col int, text string) *ir.DistilledComment {
		return &ir.DistilledComment{BaseNode: span(line, line, col), Text: text, Format: ir.CommentLine}
	}

	// const Max = 10 // the limit     line 1
	//
	// // free                         line 3
	//
	// type S struct {                 line 5
	// 	X int
	// } // after S                    line 7
	nodes := []ir.DistilledNode{
		comment(1, 16, "the limit"),
		&ir.DistilledField{BaseNode: span(1, 1, 7), Name: "Max", DefaultValue: "10", Modifiers: []ir.Modifier{ir.ModifierFinal}},
		comment(3, 1, "free"),
		comment(7, 3, "after S"),
		&ir.DistilledClass{BaseNode: span(5, 7, 8), Name: "S", Children: []ir.DistilledNode{
			&ir.DistilledField{Name: "X", Type: &ir.TypeRef{Name: "int"}}}},
	}
	var b strings.Builder
	require.NoError(t, NewGoFormatter().(SiblingFormatter).FormatNodes(&b, nodes, 0))
	assert.Equal(t, "\nconst Max = 10 // the limit\n\n// free\n\ntype S struct {\n\tX int\n} // after S\n", b.String())
}

func TestGoFormatter_CommentsInsideADeclaration(t *testing.T) {
	at := func(from, col, to int) ir.BaseNode {
		return ir.BaseNode{Location: ir.Location{StartLine: from, StartColumn: col, EndLine: to, EndColumn: 2}}
	}
	comment := func(line, col int, text string) *ir.DistilledComment {
		return &ir.DistilledComment{BaseNode: at(line, col, line), Text: text, Format: ir.CommentLine}
	}

	// // Get doc                     line 1
	// func Get(                      line 2
	// 	id int, // the id             line 3
	// ) int {                        line 4
	// 	return id
	// }                              line 6
	//
	// // Table doc                   line 8
	// var Table = map[string]int{    line 9
	// 	// section                    line 10
	// 	"a": 1, // first              line 11
	// } // after Table               line 12
	//
	// type S struct {                line 14
	// 	Inner struct {                line 15
	// 		X int // nested           line 16
	// 	}                             line 17
	// 	Read(                         (an interface method, for the test)
	// 		p []byte, // the buffer   line 19
	// 	) int                         line 20
	// }
	get := &ir.DistilledFunction{
		BaseNode: at(2, 1, 6), Name: "Get", Visibility: ir.VisibilityPublic,
		Parameters:      []ir.Parameter{{Name: "id", Type: ir.TypeRef{Name: "int"}}},
		Returns:         &ir.TypeRef{Name: "int"},
		Implementation:  "{\n\treturn id\n}",
		SourceSignature: "func Get(\n\tid int, // the id\n) int",
	}
	read := &ir.DistilledFunction{
		BaseNode: at(18, 2, 20), Name: "Read",
		Parameters:      []ir.Parameter{{Name: "p", Type: ir.TypeRef{Name: "[]byte"}}},
		Returns:         &ir.TypeRef{Name: "int"},
		SourceSignature: "Read(\n\tp []byte, // the buffer\n) int",
	}
	nodes := []ir.DistilledNode{
		&ir.DistilledComment{BaseNode: at(1, 1, 1), Text: "Get doc", Format: ir.CommentDoc},
		comment(3, 10, "the id"),
		get,
		comment(8, 1, "Table doc"),
		comment(10, 2, "section"),
		comment(11, 10, "first"),
		comment(12, 3, "after Table"),
		&ir.DistilledField{BaseNode: at(9, 5, 12), Name: "Table", DefaultValue: "map[string]int{...}"},
		&ir.DistilledInterface{BaseNode: at(14, 6, 21), Name: "S", Children: []ir.DistilledNode{
			comment(16, 9, "nested"),
			&ir.DistilledField{BaseNode: at(15, 2, 17), Name: "Inner", Type: &ir.TypeRef{Name: "struct{...}"}},
			comment(19, 13, "the buffer"),
			read,
		}},
	}
	var b strings.Builder
	require.NoError(t, NewGoFormatter().(SiblingFormatter).FormatNodes(&b, nodes, 0))
	// A doc still sits on its declaration; a signature that holds a comment
	// prints as written; the comments in a value printed as {...} or in a
	// nested type print under it, one level deeper, in source order, and the
	// one at the end of the declaration's last line stays at its end.
	assert.Equal(t, "\n// Get doc\nfunc Get(\n\tid int, // the id\n) int {\n\treturn id\n}\n"+
		"\n// Table doc\nvar Table = map[string]int{...} // after Table\n\t// section\n\t// first\n"+
		"\ntype S interface {\n\tInner struct{...}\n\t\t// nested\n\tRead(\n\t\tp []byte, // the buffer\n\t) int\n}\n",
		b.String())

	// Without the comments (--comments=0) the signature is rebuilt.
	b.Reset()
	require.NoError(t, NewGoFormatter().(SiblingFormatter).FormatNodes(&b, []ir.DistilledNode{get}, 0))
	assert.Equal(t, "\nfunc Get(id int) int {\n\treturn id\n}\n", b.String())

	// A comment after the last import of a block stays in it, set off from
	// the import of the next declaration.
	end := comment(4, 2, "\"example.com/x\"")
	end.Extensions = &ir.NodeExtensions{Go: &ir.GoExtensions{ImportBlockEnd: true}}
	b.Reset()
	require.NoError(t, NewGoFormatter().(SiblingFormatter).FormatNodes(&b, []ir.DistilledNode{
		&ir.DistilledImport{BaseNode: at(3, 2, 3), Module: "fmt", Symbols: []ir.ImportedSymbol{{Name: "fmt"}}},
		end,
		&ir.DistilledImport{BaseNode: at(7, 8, 7), Module: "os", Symbols: []ir.ImportedSymbol{{Name: "os"}}},
		&ir.DistilledField{BaseNode: at(9, 5, 9), Name: "V", Type: &ir.TypeRef{Name: "int"}},
	}, 0))
	assert.Equal(t, "\nimport (\n\t\"fmt\"\n\t// \"example.com/x\"\n\n\t\"os\"\n)\n\nvar V int\n", b.String())
}

func TestGoFormatter_DocSitsOnItsDeclaration(t *testing.T) {
	at := func(line int) ir.BaseNode {
		return ir.BaseNode{Location: ir.Location{StartLine: line, StartColumn: 1, EndLine: line, EndColumn: 10}}
	}
	doc := func(line int, text string) *ir.DistilledComment {
		return &ir.DistilledComment{BaseNode: at(line), Text: text, Format: ir.CommentDoc}
	}
	free := &ir.DistilledComment{BaseNode: at(9), Text: "free", Format: ir.CommentLine}
	method := &ir.DistilledFunction{BaseNode: at(7), Name: "M", Modifiers: []ir.Modifier{ir.ModifierAbstract},
		Parameters: []ir.Parameter{{Name: "r", Type: ir.TypeRef{Name: "*R"}}}}

	// package p            line 1
	// // F doc             line 3
	// func F()             line 4
	// // M doc             line 6
	// func (r *R) M()      line 7
	// // free              line 9
	// // T doc             line 11
	// type T int           line 12
	nodes := []ir.DistilledNode{
		&ir.DistilledPackage{BaseNode: at(1), Name: "p"},
		doc(3, "F doc"), &ir.DistilledFunction{BaseNode: at(4), Name: "F"},
		doc(6, "M doc"), method,
		free,
		doc(11, "T doc"), &ir.DistilledTypeAlias{BaseNode: at(12), Name: "T", Type: ir.TypeRef{Name: "int"}},
	}
	var b strings.Builder
	require.NoError(t, NewGoFormatter().(SiblingFormatter).FormatNodes(&b, nodes, 0))
	// One blank line between declarations, a method included, above the doc;
	// none between a doc and its declaration.
	assert.Equal(t, "package p\n\n// F doc\nfunc F()\n\n// M doc\nfunc (r *R) M()\n\n// free\n\n// T doc\ntype T int\n", b.String())

	// The comment at the end of the package clause's or a one-line
	// function's line (the parser puts it right before the node) prints at
	// the end of that line, not as the next function's doc.
	// package p // import "x"     line 1
	// func A() int { ... } // a   line 3
	// func B()                    line 4
	at3 := func(line, col int) ir.BaseNode {
		return ir.BaseNode{Location: ir.Location{StartLine: line, StartColumn: col, EndLine: line, EndColumn: col + 20}}
	}
	b.Reset()
	require.NoError(t, NewGoFormatter().(SiblingFormatter).FormatNodes(&b, []ir.DistilledNode{
		&ir.DistilledComment{BaseNode: at3(1, 11), Text: "import \"x\"", Format: ir.CommentLine},
		&ir.DistilledPackage{BaseNode: at3(1, 9), Name: "p"},
		&ir.DistilledComment{BaseNode: at3(3, 28), Text: "a", Format: ir.CommentLine},
		&ir.DistilledFunction{BaseNode: at3(3, 1), Name: "A", Returns: &ir.TypeRef{Name: "int"}},
		&ir.DistilledFunction{BaseNode: at3(4, 1), Name: "B"},
	}, 0))
	assert.Equal(t, "package p // import \"x\"\n\nfunc A() int // a\n\nfunc B()\n", b.String())

	// A comment set off from the package doc by a blank line (a copyright
	// header) stays set off from it.
	// // Copyright           line 1
	// // Package p doc       line 3
	// package p              line 4
	header := &ir.DistilledComment{BaseNode: at(1), Text: "Copyright", Format: ir.CommentLine}
	pkgDoc := &ir.DistilledComment{BaseNode: at(3), Text: "Package p doc"}
	b.Reset()
	require.NoError(t, NewGoFormatter().(SiblingFormatter).FormatNodes(&b,
		[]ir.DistilledNode{header, pkgDoc, &ir.DistilledPackage{BaseNode: at(4), Name: "p"}}, 0))
	assert.Equal(t, "// Copyright\n\n// Package p doc\npackage p\n", b.String())

	// Without a package doc, too: the header does not stand on the package
	// clause as if it were its doc.
	b.Reset()
	require.NoError(t, NewGoFormatter().(SiblingFormatter).FormatNodes(&b,
		[]ir.DistilledNode{header, &ir.DistilledPackage{BaseNode: at(3), Name: "p"}}, 0))
	assert.Equal(t, "// Copyright\n\npackage p\n", b.String())
}

func TestGoFormatter_DefinedTypeAndAlias(t *testing.T) {
	format := func(n ir.DistilledNode) string {
		var b strings.Builder
		require.NoError(t, NewGoFormatter().FormatNode(&b, n, 0))
		return b.String()
	}
	alias := []ir.Modifier{ir.ModifierTypeAlias}
	assert.Equal(t, "\ntype Named int\n", format(&ir.DistilledTypeAlias{Name: "Named", Type: ir.TypeRef{Name: "int"}}))
	assert.Equal(t, "\ntype Alias = int\n", format(&ir.DistilledTypeAlias{Name: "Alias", Type: ir.TypeRef{Name: "int"},
		Modifiers: alias}))

	// An alias of a struct or interface literal keeps its "=" too.
	field := &ir.DistilledField{Name: "X", Type: &ir.TypeRef{Name: "int"}}
	assert.Equal(t, "\ntype Point struct {\n\tX int\n}\n",
		format(&ir.DistilledClass{Name: "Point", Children: []ir.DistilledNode{field}}))
	assert.Equal(t, "\ntype Pair = struct {\n\tX int\n}\n",
		format(&ir.DistilledClass{Name: "Pair", Modifiers: alias, Children: []ir.DistilledNode{field}}))
	assert.Equal(t, "\ntype Any = interface {}\n", format(&ir.DistilledInterface{Name: "Any", Modifiers: alias}))
}

// A method's receiver prints as written: its name and type, or its type
// alone when it has no name.
func TestGoFormatter_ReceiverAsWritten(t *testing.T) {
	method := []ir.Modifier{ir.ModifierAbstract}
	format := func(receiver ir.Parameter, params ...ir.Parameter) string {
		var b strings.Builder
		require.NoError(t, NewGoFormatter().FormatNode(&b, &ir.DistilledFunction{Name: "M", Modifiers: method,
			Parameters: append([]ir.Parameter{receiver}, params...)}, 0))
		return b.String()
	}
	n := ir.Parameter{Name: "n", Type: ir.TypeRef{Name: "int"}}
	assert.Equal(t, "\nfunc (Kind) M()\n", format(ir.Parameter{Type: ir.TypeRef{Name: "Kind"}}))
	assert.Equal(t, "\nfunc (*T) M(n int)\n", format(ir.Parameter{Type: ir.TypeRef{Name: "*T"}}, n))
	assert.Equal(t, "\nfunc (Set[T]) M()\n", format(ir.Parameter{Type: ir.TypeRef{Name: "Set[T]"}}))
	assert.Equal(t, "\nfunc (k Kind) M()\n", format(ir.Parameter{Name: "k", Type: ir.TypeRef{Name: "Kind"}}))
	// A receiver named "receiver" keeps its name, also before parameters
	assert.Equal(t, "\nfunc (receiver *T) M(n int)\n", format(ir.Parameter{Name: "receiver", Type: ir.TypeRef{Name: "*T"}}, n))
}
