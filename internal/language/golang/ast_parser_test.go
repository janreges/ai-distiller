package golang

import (
	"context"
	"testing"

	"github.com/janreges/ai-distiller/internal/ir"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func parseGoFunctions(t *testing.T, src string) map[string]*ir.DistilledFunction {
	t.Helper()
	file, err := NewASTParser().ProcessSource(context.Background(), []byte(src), "p.go")
	require.NoError(t, err)
	fns := map[string]*ir.DistilledFunction{}
	for _, node := range file.Children {
		if fn, ok := node.(*ir.DistilledFunction); ok {
			fns[fn.Name] = fn
		}
	}
	return fns
}

// A method is declared for its receiver's base type, so that --expand of the
// type expands it; a plain function is declared for none.
func TestASTParser_MethodDeclaredForReceiverBaseType(t *testing.T) {
	fns := parseGoFunctions(t, "package p\n\n"+
		"func (k Kind) String() string { return \"\" }\n"+
		"func (s *Server) Run() error { return nil }\n"+
		"func (s *Set[T]) Add(v T) {}\n"+
		"func (p Pair[K, V]) Key() K { var k K; return k }\n"+
		"func (Kind) Zero() int { return 0 }\n"+
		"func (s *(Server)) Stop() {}\n"+
		"func NewServer() *Server { return nil }\n")
	for name, want := range map[string]string{
		"String": "Kind", "Run": "Server", "Add": "Set", "Key": "Pair", "Zero": "Kind", "Stop": "Server", "NewServer": "",
	} {
		require.Contains(t, fns, name)
		assert.Equal(t, want, fns[name].DeclaredFor, name)
	}
}

// The receiver is the first parameter, named as in the source: without a
// name when the source gives none, as an unnamed parameter.
func TestASTParser_ReceiverAsWritten(t *testing.T) {
	fns := parseGoFunctions(t, "package p\n\n"+
		"func (k Kind) String() string { return \"\" }\n"+
		"func (Kind) Zero() int { return 0 }\n"+
		"func (*Server) Run(n int) error { return nil }\n"+
		"func (Set[T]) Len() int { return 0 }\n"+
		"func (_ Kind) Blank() {}\n"+
		"func (receiver *Server) Stop(n int) {}\n")
	for name, want := range map[string]ir.Parameter{
		"String": {Name: "k", Type: ir.TypeRef{Name: "Kind"}},
		"Zero":   {Type: ir.TypeRef{Name: "Kind"}},
		"Run":    {Type: ir.TypeRef{Name: "*Server"}},
		"Len":    {Type: ir.TypeRef{Name: "Set[T]"}},
		"Blank":  {Name: "_", Type: ir.TypeRef{Name: "Kind"}},
		"Stop":   {Name: "receiver", Type: ir.TypeRef{Name: "*Server"}},
	} {
		require.Contains(t, fns, name)
		require.NotEmpty(t, fns[name].Parameters, name)
		assert.Equal(t, want, fns[name].Parameters[0], name)
	}
}

func TestASTParser_BodyIsVerbatim(t *testing.T) {
	body := "{\n" +
		"\tif id == 0 {\n" +
		"\t\treturn nil, errNone\n" +
		"\t} else if id < 0 {\n" +
		"\t\tpanic(\"neg\") // never\n" +
		"\t} else {\n" +
		"\t\tid++\n" +
		"\t}\n" +
		"\tfor i := 0; i < 3; i++ {\n" +
		"\t\tgo work(i)\n" +
		"\t}\n" +
		"\treturn &id, nil\n" +
		"}"
	src := "package p\n\n" +
		"func Get(id int) (*int, error) " + body + "\n\n" +
		"func (w *W) One() int { return 1 }\n\n" +
		"func (w *W) Noop() {}\n\n" +
		"func Decl()\n"
	fns := parseGoFunctions(t, src)

	assert.Equal(t, body, fns["Get"].Implementation)
	assert.Equal(t, "{ return 1 }", fns["One"].Implementation)
	assert.Equal(t, "{}", fns["Noop"].Implementation)
	assert.Equal(t, "", fns["Decl"].Implementation, "a function without a body has no implementation")
}

func TestASTParser_StructTags(t *testing.T) {
	src := "package p\n\n" +
		"type User struct {\n" +
		"\tName string `json:\"name,omitempty\"`\n" +
		"\tA, B int \"raw:\\\"x\\\"\"\n" +
		"\tAge  int\n" +
		"\tBase `json:\"base\"`\n" +
		"}\n"
	file, err := NewASTParser().ProcessSource(context.Background(), []byte(src), "p.go")
	require.NoError(t, err)
	tags := map[string]string{}
	for _, node := range file.Children {
		if class, ok := node.(*ir.DistilledClass); ok {
			for _, child := range class.Children {
				if f, ok := child.(*ir.DistilledField); ok {
					tags[f.Name] = f.Tag
				}
			}
		}
	}
	// The tag as written, quotes included, for every name of its field
	assert.Equal(t, map[string]string{
		"Name": "`json:\"name,omitempty\"`",
		"A":    `"raw:\"x\""`,
		"B":    `"raw:\"x\""`,
		"Age":  "",
		"Base": "`json:\"base\"`",
	}, tags)
}

func TestASTParser_DeclGroup(t *testing.T) {
	src := "package p\n\n" +
		"const (\n" + // line 3
		"\tA = iota // first\n" +
		"\tB\n" +
		")\n" + // line 6
		"\n" +
		"const Lone = 1\n" +
		"\n" +
		"var (X, y = 1, 2)\n" + // line 10
		"\n" +
		"type (\n" +
		"\tT int\n" +
		")\n"
	file, err := NewASTParser().ProcessSource(context.Background(), []byte(src), "p.go")
	require.NoError(t, err)
	groups := map[string]*ir.Location{}
	for _, node := range file.Children {
		if f, ok := node.(*ir.DistilledField); ok {
			groups[f.Name] = f.DeclGroup
		}
	}
	require.Len(t, groups, 5)
	// Every field of a parenthesized const or var shares the span of its
	// declaration, from the keyword to ")"
	require.NotNil(t, groups["A"])
	assert.Equal(t, 3, groups["A"].StartLine)
	assert.Equal(t, 1, groups["A"].StartColumn)
	assert.Equal(t, 6, groups["A"].EndLine)
	assert.Equal(t, *groups["A"], *groups["B"])
	assert.Nil(t, groups["Lone"])
	require.NotNil(t, groups["X"])
	assert.Equal(t, 10, groups["X"].StartLine)
	assert.Equal(t, *groups["X"], *groups["y"])
}

func TestASTParser_MultiNameSpecs(t *testing.T) {
	src := "package p\n\n" +
		"func pair() (int, int) { return 1, 2 }\n\n" +
		"var A, b = pair()\n\n" +
		"const X, Y = 1, 2\n\n" +
		"var (\n\tG, H int\n\tLone = 3\n)\n"
	file, err := NewASTParser().ProcessSource(context.Background(), []byte(src), "p.go")
	require.NoError(t, err)
	fields := map[string]*ir.DistilledField{}
	for _, node := range file.Children {
		if f, ok := node.(*ir.DistilledField); ok {
			fields[f.Name] = f
		}
	}
	require.Len(t, fields, 7)
	// Every name of a spec with several shares its Spec, with all names
	// and values; the call that assigns them all is only there
	require.NotNil(t, fields["A"].Spec)
	assert.Same(t, fields["A"].Spec, fields["b"].Spec)
	assert.Equal(t, ir.DeclSpec{Names: []string{"A", "b"}, Values: []string{"pair()"}}, *fields["A"].Spec)
	assert.Empty(t, fields["A"].DefaultValue)
	assert.Empty(t, fields["b"].DefaultValue)
	// One value per name: each name has its own too
	assert.Equal(t, ir.DeclSpec{Names: []string{"X", "Y"}, Values: []string{"1", "2"}}, *fields["X"].Spec)
	assert.Equal(t, "1", fields["X"].DefaultValue)
	assert.Equal(t, "2", fields["Y"].DefaultValue)
	assert.Equal(t, ir.DeclSpec{Names: []string{"G", "H"}}, *fields["G"].Spec)
	assert.Same(t, fields["G"].Spec, fields["H"].Spec)
	assert.Equal(t, "int", fields["H"].Type.Name)
	assert.Nil(t, fields["Lone"].Spec)
	assert.Equal(t, "3", fields["Lone"].DefaultValue)
}

func TestASTParser_InterfaceEmbeddedElements(t *testing.T) {
	src := "package p\n\n" +
		"type Two interface {\n\tio.Reader\n\tio.Closer\n\tExtra() int\n}\n\n" +
		"type Number interface {\n\t~int | ~int64 | float64\n}\n\n" +
		"type Mixed interface {\n\tfmt.Stringer\n\t~string | ~[]byte\n}\n"
	file, err := NewASTParser().ProcessSource(context.Background(), []byte(src), "p.go")
	require.NoError(t, err)
	intfs := map[string]*ir.DistilledInterface{}
	for _, node := range file.Children {
		if intf, ok := node.(*ir.DistilledInterface); ok {
			intfs[intf.Name] = intf
		}
	}

	// Each embedded element is one entry, a type-set union stays whole, and
	// the methods are still the children.
	assert.Equal(t, []ir.TypeRef{{Name: "io.Reader"}, {Name: "io.Closer"}}, intfs["Two"].Extends)
	require.Len(t, intfs["Two"].Children, 1)
	assert.Equal(t, "Extra", intfs["Two"].Children[0].(*ir.DistilledFunction).Name)
	assert.Equal(t, []ir.TypeRef{{Name: "~int | ~int64 | float64"}}, intfs["Number"].Extends)
	assert.Equal(t, []ir.TypeRef{{Name: "fmt.Stringer"}, {Name: "~string | ~[]byte"}}, intfs["Mixed"].Extends)

	// Each entry has its location, so the text prints it where it is
	// written among the methods.
	require.Len(t, intfs["Two"].ExtendsAt, 2)
	assert.Equal(t, ir.Location{StartLine: 4, StartColumn: 2, EndLine: 4, EndColumn: 11}, intfs["Two"].ExtendsAt[0])
	assert.Equal(t, 5, intfs["Two"].ExtendsAt[1].StartLine)
}

func TestASTParser_DefinedTypeAndAlias(t *testing.T) {
	src := "package p\n\ntype Named int\ntype Alias = int\ntype List[T any] []T\ntype Same[T any] = List[T]\n" +
		"type Point struct{ X int }\ntype Pair = struct{ A, B int }\n" +
		"type Closer interface{ Close() error }\ntype Any = interface{}\n"
	file, err := NewASTParser().ProcessSource(context.Background(), []byte(src), "p.go")
	require.NoError(t, err)
	mods := map[string][]ir.Modifier{}
	for _, node := range file.Children {
		switch n := node.(type) {
		case *ir.DistilledTypeAlias:
			mods[n.Name] = n.Modifiers
		case *ir.DistilledClass:
			mods[n.Name] = n.Modifiers
		case *ir.DistilledInterface:
			mods[n.Name] = n.Modifiers
		}
	}

	// Only a declaration with "=" is an alias; a defined type is a new type.
	// A struct or interface literal is no exception.
	assert.Empty(t, mods["Named"])
	assert.Equal(t, []ir.Modifier{ir.ModifierTypeAlias}, mods["Alias"])
	assert.Empty(t, mods["List[T any]"])
	assert.Equal(t, []ir.Modifier{ir.ModifierTypeAlias}, mods["Same[T any]"])
	assert.Empty(t, mods["Point"])
	assert.Equal(t, []ir.Modifier{ir.ModifierTypeAlias}, mods["Pair"])
	assert.Empty(t, mods["Closer"])
	assert.Equal(t, []ir.Modifier{ir.ModifierTypeAlias}, mods["Any"])
}

func TestASTParser_FunctionTypesKeepTheirSignature(t *testing.T) {
	src := "package p\n\n" +
		"func F(a func(x, y int) (n int, err error), b func(), c ...func(func(int) bool) []func() error) func(string) {\n\treturn nil\n}\n\n" +
		"type H func(w io.Writer, n int) error\n\n" +
		"type S struct {\n\tf func(int) string\n}\n"
	file, err := NewASTParser().ProcessSource(context.Background(), []byte(src), "p.go")
	require.NoError(t, err)
	var fn *ir.DistilledFunction
	var alias *ir.DistilledTypeAlias
	var field *ir.DistilledField
	for _, node := range file.Children {
		switch n := node.(type) {
		case *ir.DistilledFunction:
			fn = n
		case *ir.DistilledTypeAlias:
			alias = n
		case *ir.DistilledClass:
			field = n.Children[0].(*ir.DistilledField)
		}
	}

	// Parameter, result, field and type definition all keep the whole
	// function type, names and grouping as written.
	require.Len(t, fn.Parameters, 3)
	assert.Equal(t, "func(x, y int) (n int, err error)", fn.Parameters[0].Type.Name)
	assert.Equal(t, "func()", fn.Parameters[1].Type.Name)
	assert.Equal(t, "...func(func(int) bool) []func() error", fn.Parameters[2].Type.Name)
	assert.Equal(t, "func(string)", fn.Returns.Name)
	assert.Equal(t, "func(w io.Writer, n int) error", alias.Type.Name)
	assert.Equal(t, "func(int) string", field.Type.Name)
}

func TestASTParser_MemberCommentsStayInTheirType(t *testing.T) {
	src := "package p\n\n" +
		"type S struct {\n" +
		"\t// doc of A\n" +
		"\t//\n" +
		"\t// more\n" +
		"\tA int // end of A\n" +
		"\n" +
		"\t// free\n" +
		"\n" +
		"\tInner struct {\n\t\tX int // nested\n\t}\n" +
		"}\n\n" +
		"type I interface {\n" +
		"\tio.Reader // end of Reader\n" +
		"\t// doc of Close\n" +
		"\tClose() error // end of Close\n" +
		"}\n"
	file, err := NewASTParser().ProcessSource(context.Background(), []byte(src), "p.go")
	require.NoError(t, err)

	type child struct{ kind, text string }
	describe := func(nodes []ir.DistilledNode) []child {
		var out []child
		for _, n := range nodes {
			switch n := n.(type) {
			case *ir.DistilledComment:
				out = append(out, child{"comment", n.Text})
			case *ir.DistilledField:
				out = append(out, child{"field", n.Name})
			case *ir.DistilledFunction:
				out = append(out, child{"method", n.Name})
			}
		}
		return out
	}
	var s *ir.DistilledClass
	var i *ir.DistilledInterface
	for _, node := range file.Children {
		switch n := node.(type) {
		case *ir.DistilledClass:
			s = n
		case *ir.DistilledInterface:
			i = n
		case *ir.DistilledComment:
			t.Errorf("a comment of a type body is at file level: %q", n.Text)
		}
	}

	// The doc group is one comment above its field, the comment at the end
	// of a field's line comes right before that field, a free comment keeps
	// its place, and a comment inside a nested struct type, which prints as
	// struct{...}, comes right before its field too.
	assert.Equal(t, []child{
		{"comment", "doc of A\n\nmore"}, {"comment", "end of A"}, {"field", "A"},
		{"comment", "free"}, {"comment", "nested"}, {"field", "Inner"},
	}, describe(s.Children))
	assert.Equal(t, []child{
		{"comment", "end of Reader"}, {"comment", "doc of Close"}, {"comment", "end of Close"}, {"method", "Close"},
	}, describe(i.Children))

	// The comment at the end of A's line lies within A's span, so the
	// stripper removes it together with A.
	a, end := s.Children[2].GetLocation(), s.Children[1].GetLocation()
	assert.Equal(t, a.StartLine, end.StartLine)
	assert.LessOrEqual(t, end.EndLine, a.EndLine)
}

func TestASTParser_SourceSignatureOfAnInterfaceMethod(t *testing.T) {
	// In a type group the method is written two levels deep; its signature
	// keeps only the indentation relative to its first line.
	src := "package p\n\n" +
		"type (\n" +
		"\tR interface {\n" +
		"\t\tRead(\n" +
		"\t\t\tp []byte, // the buffer\n" +
		"\t\t) int\n" +
		"\t}\n" +
		")\n"
	file, err := NewASTParser().ProcessSource(context.Background(), []byte(src), "p.go")
	require.NoError(t, err)
	var read *ir.DistilledFunction
	for _, node := range file.Children {
		if intf, ok := node.(*ir.DistilledInterface); ok {
			for _, child := range intf.Children {
				if fn, ok := child.(*ir.DistilledFunction); ok {
					read = fn
				}
			}
		}
	}
	require.NotNil(t, read)
	assert.Equal(t, "Read(\n\tp []byte, // the buffer\n) int", read.SourceSignature)
}

func TestASTParser_CommentsInsideADeclarationStayInIt(t *testing.T) {
	src := "package p\n\n" +
		"// Get doc\n" +
		"func Get(id int, // the id\n" +
		"\tname string) int {\n" +
		"\t// in the body\n" +
		"\treturn id /* inline */\n" +
		"} // after Get\n\n" +
		"var handler = func() {\n\t// in a literal\n}\n\n" +
		"type Fn func(\n\ta int, // in a type\n)\n\n" +
		"var Table = map[string]int{\n\t\"a\": 1, // in a value\n}\n\n" +
		"var x, y = []int{\n\t1, // in x\n}, 2 // after y\n\n" +
		"func raise() /* int32 */ {\n}\n\n" +
		"// free\n"
	file, err := NewASTParser().ProcessSource(context.Background(), []byte(src), "p.go")
	require.NoError(t, err)

	var got []string
	for i, node := range file.Children {
		switch n := node.(type) {
		case *ir.DistilledComment:
			got = append(got, "// "+n.Text)
			if n.Text == "Get doc" || n.Text == "free" {
				continue
			}
			// Inside its declaration, the next one that is not a comment
			var decl ir.DistilledNode
			for _, next := range file.Children[i+1:] {
				if next.GetNodeKind() != ir.KindComment {
					decl = next
					break
				}
			}
			require.NotNil(t, decl, n.Text)
			loc := decl.GetLocation()
			assert.GreaterOrEqual(t, n.Location.StartLine, loc.StartLine, n.Text)
			assert.LessOrEqual(t, n.Location.EndLine, loc.EndLine, n.Text)
		case *ir.DistilledFunction:
			got = append(got, n.Name)
		case *ir.DistilledField:
			got = append(got, n.Name)
		case *ir.DistilledTypeAlias:
			got = append(got, n.Name)
		}
	}
	// The body and a function literal keep their comments verbatim; a
	// comment in a signature, in a rebuilt type or in a value printed as
	// {...} is a node right before its declaration (in a value, the name it
	// is assigned to), inside its span, and a function keeps its signature
	// as written.
	assert.Equal(t, []string{
		"// Get doc", "// the id", "// after Get", "Get", "handler", "// in a type", "Fn",
		"// in a value", "Table", "// in x", "x", "// after y", "y", "// int32", "raise", "// free",
	}, got)
	fns := parseGoFunctions(t, src)
	assert.Contains(t, fns["Get"].Implementation, "// in the body")
	assert.Equal(t, "func Get(id int, // the id\n\tname string) int", fns["Get"].SourceSignature)
	assert.Equal(t, "func raise() /* int32 */", fns["raise"].SourceSignature)
}

func TestASTParser_SpecLineCommentsBeforeTheirSpec(t *testing.T) {
	src := "package p\n\n" +
		"const (\n\tA = 1 // one\n\tB, C = 2, 3 // two and three\n)\n\n" +
		"var F = func() {\n} // after F\n\n" +
		"type ID int // an id\n"
	file, err := NewASTParser().ProcessSource(context.Background(), []byte(src), "p.go")
	require.NoError(t, err)

	var got []string
	for i, node := range file.Children {
		switch n := node.(type) {
		case *ir.DistilledComment:
			// Each comment is right before its declaration, inside its span,
			// so that the stripper removes it with the declaration.
			decl := file.Children[i+1].GetLocation()
			assert.Equal(t, decl.EndLine, n.Location.StartLine, n.Text)
			assert.GreaterOrEqual(t, n.Location.StartLine, decl.StartLine, n.Text)
			got = append(got, "// "+n.Text)
		case *ir.DistilledField:
			got = append(got, n.Name)
		case *ir.DistilledTypeAlias:
			got = append(got, n.Name)
		}
	}
	assert.Equal(t, []string{"// one", "A", "B", "// two and three", "C", "// after F", "F", "// an id", "ID"}, got)
}

func TestASTParser_ImportComments(t *testing.T) {
	src := "package p\n\n" +
		"// header\n\n" +
		"// decl doc\n" +
		"import (\n" +
		"\t// doc of fmt\n" +
		"\t\"fmt\" // printing\n\n" +
		"\t// free\n\n" +
		"\tm /* inside m */ \"math\"\n" +
		"\t// after the last import\n" +
		")\n\n" +
		"// cgo preamble\n" +
		"import \"C\" // cgo\n\n" +
		"func F() {}\n"
	file, err := NewASTParser().ProcessSource(context.Background(), []byte(src), "p.go")
	require.NoError(t, err)

	var got, docs, ends []string
	for _, node := range file.Children {
		switch n := node.(type) {
		case *ir.DistilledComment:
			assert.Equal(t, ir.CommentLine, n.Format, n.Text)
			got = append(got, "// "+n.Text)
			if n.Extensions != nil && n.Extensions.Go != nil && n.Extensions.Go.ImportDoc {
				docs = append(docs, n.Text)
			}
			if n.Extensions != nil && n.Extensions.Go != nil && n.Extensions.Go.ImportBlockEnd {
				ends = append(ends, n.Text)
			}
		case *ir.DistilledImport:
			got = append(got, n.Module)
		case *ir.DistilledFunction:
			got = append(got, n.Name)
		}
	}
	// Each comment sits with the imports, the one inside an import and the
	// one at the end of its line right before it, a comment after the last
	// import of a block after it, marked as such.
	assert.Equal(t, []string{
		"// header", "// decl doc", "// doc of fmt", "// printing", "fmt", "// free", "// inside m", "math",
		"// after the last import", "// cgo preamble", "// cgo", "C", "F",
	}, got)
	// Only the group that ends on the line directly above "import" is a
	// declaration's doc; the header set off by a blank line is not.
	assert.Equal(t, []string{"decl doc", "cgo preamble"}, docs)
	assert.Equal(t, []string{"after the last import"}, ends)
}

func TestASTParser_LineEndCommentBeforeItsNode(t *testing.T) {
	src := "package p // import \"example.com/p\"\n\n" +
		"func A() int { return 1 } // returns 1\n" +
		"func B() int {\n" +
		"\treturn 2\n" +
		"} // B ends\n" +
		"// C doc\n" +
		"func C() {}\n"
	file, err := NewASTParser().ProcessSource(context.Background(), []byte(src), "p.go")
	require.NoError(t, err)

	var got []string
	for _, node := range file.Children {
		switch n := node.(type) {
		case *ir.DistilledComment:
			got = append(got, "// "+n.Text)
		case *ir.DistilledPackage:
			got = append(got, "package "+n.Name)
		case *ir.DistilledFunction:
			got = append(got, n.Name)
		}
	}
	// The comment at the end of the package clause's or a function's last
	// line goes right before that node, not on the next one.
	assert.Equal(t, []string{
		"// import \"example.com/p\"", "package p", "// returns 1", "A", "// B ends", "B", "// C doc", "C",
	}, got)
}

func TestASTParser_BlockCommentText(t *testing.T) {
	src := "package p\n\n" +
		"type R struct {\n" +
		"\t/* Field block doc\n" +
		"\t   line two */\n" +
		"\tA int\n" +
		"}\n\n" +
		"/*\n" +
		"F has a block doc.\n" +
		"*/\n" +
		"func F() {}\n\n" +
		"/*\n" +
		"\tExample:\n\n" +
		"\t\tG()\n" +
		"*/\n"
	file, err := NewASTParser().ProcessSource(context.Background(), []byte(src), "p.go")
	require.NoError(t, err)

	var texts []string
	for _, node := range file.Children {
		switch n := node.(type) {
		case *ir.DistilledComment:
			texts = append(texts, n.Text)
		case *ir.DistilledClass:
			for _, child := range n.Children {
				if c, ok := child.(*ir.DistilledComment); ok {
					texts = append(texts, c.Text)
				}
			}
		}
	}
	// No markers; the lines after the first lose the indentation they
	// share, a deeper one stays.
	assert.Equal(t, []string{"Field block doc\nline two", "F has a block doc.", "Example:\n\n\tG()"}, texts)
}

func TestASTParser_PackageDocText(t *testing.T) {
	src := "// Package p does things.\n" +
		"//\n" +
		"//   - a list item\n" +
		"//\tcode()\n" +
		"package p\n"
	file, err := NewASTParser().ProcessSource(context.Background(), []byte(src), "p.go")
	require.NoError(t, err)

	var texts []string
	for _, node := range file.Children {
		if c, ok := node.(*ir.DistilledComment); ok {
			texts = append(texts, c.Text)
		}
	}
	// "//" and the one space after it go (the formatter prints "// "
	// again); further indentation stays.
	assert.Equal(t, []string{"Package p does things.", "", "  - a list item", "\tcode()"}, texts)
}
