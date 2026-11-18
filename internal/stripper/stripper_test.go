package stripper

import (
	"reflect"
	"testing"

	"github.com/janreges/ai-distiller/internal/ir"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewStripper(t *testing.T) {
	opts := Options{
		RemoveComments: true,
		RemovePrivate:  true,
	}
	stripper := New(opts)

	assert.NotNil(t, stripper)
	assert.Equal(t, opts, stripper.options)
}

func TestShouldRemoveByVisibility(t *testing.T) {
	tests := []struct {
		name       string
		options    Options
		nodeName   string
		visibility ir.Visibility
		expected   bool
	}{
		// Legacy RemovePrivate behavior (removes both private and protected)
		{"LegacyPrivate", Options{RemovePrivate: true}, "MyClass", ir.VisibilityPrivate, true},
		{"LegacyProtected", Options{RemovePrivate: true}, "MyClass", ir.VisibilityProtected, true},
		{"LegacyInternal", Options{RemovePrivate: true}, "MyClass", ir.VisibilityInternal, true},
		{"LegacyFilePrivate", Options{RemovePrivate: true}, "MyClass", ir.VisibilityFilePrivate, true},
		{"LegacyPublic", Options{RemovePrivate: true}, "MyClass", ir.VisibilityPublic, false},
		{"LegacyOpen", Options{RemovePrivate: true}, "MyClass", ir.VisibilityOpen, false},

		// RemovePrivateOnly behavior
		{"PrivateOnlyPrivate", Options{RemovePrivateOnly: true}, "MyClass", ir.VisibilityPrivate, true},
		{"PrivateOnlyProtected", Options{RemovePrivateOnly: true}, "MyClass", ir.VisibilityProtected, false},
		{"PrivateOnlyPublic", Options{RemovePrivateOnly: true}, "MyClass", ir.VisibilityPublic, false},

		// RemoveProtectedOnly behavior
		{"ProtectedOnlyPrivate", Options{RemoveProtectedOnly: true}, "MyClass", ir.VisibilityPrivate, false},
		{"ProtectedOnlyProtected", Options{RemoveProtectedOnly: true}, "MyClass", ir.VisibilityProtected, true},
		{"ProtectedOnlyPublic", Options{RemoveProtectedOnly: true}, "MyClass", ir.VisibilityPublic, false},

		// Python convention with RemovePrivate
		{"PythonPrivate", Options{RemovePrivate: true}, "_private_func", "", true},
		{"PythonDunder", Options{RemovePrivate: true}, "__init__", "", true},
		{"PythonPublic", Options{RemovePrivate: true}, "public_func", "", false},

		// Python convention with RemovePrivateOnly
		{"PythonPrivateOnly", Options{RemovePrivateOnly: true}, "_private_func", "", true},
		{"PythonPublicOnly", Options{RemovePrivateOnly: true}, "public_func", "", false},

		// No removal options
		{"NoRemoval", Options{}, "MyClass", ir.VisibilityPrivate, false},

		// Edge cases
		{"EmptyName", Options{RemovePrivate: true}, "", "", false},
		{"Underscore", Options{RemovePrivate: true}, "_", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stripper := New(tt.options)
			result := stripper.shouldRemoveByVisibility(tt.nodeName, tt.visibility)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// RemovesVisibility answers for an explicit visibility as the stripper
// decides it, per flag: --private=1 alone keeps private and removes internal.
func TestRemovesVisibility(t *testing.T) {
	privateOnly := New(Options{RemovePrivate: false, RemoveProtectedOnly: true, RemoveInternalOnly: true})
	assert.False(t, privateOnly.RemovesVisibility(ir.VisibilityPrivate))
	assert.True(t, privateOnly.RemovesVisibility(ir.VisibilityInternal))
	assert.True(t, privateOnly.RemovesVisibility(ir.VisibilityProtected))
	assert.False(t, privateOnly.RemovesVisibility(ir.VisibilityPublic))

	defaults := New(Options{RemovePrivate: true})
	assert.True(t, defaults.RemovesVisibility(ir.VisibilityPrivate))
	assert.True(t, defaults.RemovesVisibility(ir.VisibilityInternal))
	assert.False(t, defaults.RemovesVisibility(ir.VisibilityPublic))

	// --public=0 removes public members by another rule, not for their
	// visibility.
	assert.False(t, New(Options{RemovePublic: true}).RemovesVisibility(ir.VisibilityPublic))
}

func TestVisit(t *testing.T) {
	// Create a test file with various nodes
	file := &ir.DistilledFile{
		Path:     "test.py",
		Language: "python",
		Children: []ir.DistilledNode{
			&ir.DistilledComment{
				BaseNode: ir.BaseNode{},
				Text:     "File comment",
			},
			&ir.DistilledImport{
				BaseNode: ir.BaseNode{},
				Module:   "typing",
			},
			&ir.DistilledFunction{
				BaseNode:       ir.BaseNode{},
				Name:           "public_function",
				Visibility:     ir.VisibilityPublic,
				Implementation: "return 42",
			},
			&ir.DistilledFunction{
				BaseNode:       ir.BaseNode{},
				Name:           "_private_function",
				Visibility:     "",
				Implementation: "return secret",
			},
			&ir.DistilledClass{
				BaseNode:   ir.BaseNode{},
				Name:       "PublicClass",
				Visibility: ir.VisibilityPublic,
				Children: []ir.DistilledNode{
					&ir.DistilledField{
						BaseNode:   ir.BaseNode{},
						Name:       "_private_field",
						Visibility: "",
					},
					&ir.DistilledField{
						BaseNode:   ir.BaseNode{},
						Name:       "protected_field",
						Visibility: ir.VisibilityProtected,
					},
					&ir.DistilledFunction{
						BaseNode:   ir.BaseNode{},
						Name:       "protected_method",
						Visibility: ir.VisibilityProtected,
					},
				},
			},
		},
	}

	tests := []struct {
		name      string
		options   Options
		checkFunc func(t *testing.T, result *ir.DistilledFile)
	}{
		{
			name: "StripComments",
			options: Options{
				RemoveComments: true,
			},
			checkFunc: func(t *testing.T, result *ir.DistilledFile) {
				// Should not have comments
				for _, child := range result.Children {
					_, isComment := child.(*ir.DistilledComment)
					assert.False(t, isComment, "Should not have comments")
				}
			},
		},
		{
			name: "StripImports",
			options: Options{
				RemoveImports: true,
			},
			checkFunc: func(t *testing.T, result *ir.DistilledFile) {
				// Should not have imports
				for _, child := range result.Children {
					_, isImport := child.(*ir.DistilledImport)
					assert.False(t, isImport, "Should not have imports")
				}
			},
		},
		{
			name: "StripPrivate",
			options: Options{
				RemovePrivate: true,
			},
			checkFunc: func(t *testing.T, result *ir.DistilledFile) {
				// Should not have private functions
				for _, child := range result.Children {
					if fn, ok := child.(*ir.DistilledFunction); ok {
						assert.NotEqual(t, "_private_function", fn.Name)
					}
				}
			},
		},
		{
			name: "StripImplementation",
			options: Options{
				RemoveImplementations: true,
			},
			checkFunc: func(t *testing.T, result *ir.DistilledFile) {
				// Functions should have empty implementation
				for _, child := range result.Children {
					if fn, ok := child.(*ir.DistilledFunction); ok {
						assert.Empty(t, fn.Implementation)
					}
				}
			},
		},
		{
			name: "StripPrivateOnly",
			options: Options{
				RemovePrivateOnly: true,
			},
			checkFunc: func(t *testing.T, result *ir.DistilledFile) {
				// Should not have private members but should keep protected
				hasProtected := false
				hasPrivate := false

				for _, child := range result.Children {
					if class, ok := child.(*ir.DistilledClass); ok {
						for _, member := range class.Children {
							if field, ok := member.(*ir.DistilledField); ok {
								if field.Name == "protected_field" {
									hasProtected = true
								}
								if field.Name == "_private_field" {
									hasPrivate = true
								}
							}
						}
					}
				}

				assert.True(t, hasProtected, "Should keep protected members")
				assert.False(t, hasPrivate, "Should remove private members")
			},
		},
		{
			name: "StripProtectedOnly",
			options: Options{
				RemoveProtectedOnly: true,
			},
			checkFunc: func(t *testing.T, result *ir.DistilledFile) {
				// Should not have protected members but should keep private
				hasProtected := false
				hasPrivate := false

				for _, child := range result.Children {
					if class, ok := child.(*ir.DistilledClass); ok {
						for _, member := range class.Children {
							if field, ok := member.(*ir.DistilledField); ok {
								if field.Name == "protected_field" {
									hasProtected = true
								}
								if field.Name == "_private_field" {
									hasPrivate = true
								}
							}
						}
					}
				}

				assert.False(t, hasProtected, "Should remove protected members")
				assert.True(t, hasPrivate, "Should keep private members")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stripper := New(tt.options)
			walker := ir.NewWalker(stripper)
			result := walker.Walk(file)

			assert.NotNil(t, result)
			resultFile := result.(*ir.DistilledFile)
			assert.Equal(t, file.Path, resultFile.Path)

			if tt.checkFunc != nil {
				tt.checkFunc(t, resultFile)
			}
		})
	}
}

// TestVisitPackageStripsChildren verifies that declarations nested inside a
// DistilledPackage (e.g. C# namespaces) are stripped by visibility and
// implementation options. Before the visitPackage handler existed, package
// subtrees fell through to visitChildren and were returned unchanged (issue #3).
func TestVisitPackageStripsChildren(t *testing.T) {
	makeFile := func() *ir.DistilledFile {
		return &ir.DistilledFile{
			Path:     "demo.cs",
			Language: "csharp",
			Children: []ir.DistilledNode{
				&ir.DistilledPackage{
					Name: "Demo",
					Children: []ir.DistilledNode{
						&ir.DistilledClass{
							Name:       "Hidden",
							Visibility: ir.VisibilityInternal,
						},
						&ir.DistilledClass{
							Name:       "Calc",
							Visibility: ir.VisibilityPublic,
							Children: []ir.DistilledNode{
								&ir.DistilledFunction{
									Name:           "Add",
									Visibility:     ir.VisibilityPublic,
									Implementation: "{ return a + b; }",
								},
							},
						},
					},
				},
			},
		}
	}

	t.Run("internal class inside namespace is removed", func(t *testing.T) {
		s := New(Options{RemoveInternalOnly: true})
		result := makeFile().Accept(s).(*ir.DistilledFile)

		pkg := result.Children[0].(*ir.DistilledPackage)
		assert.Len(t, pkg.Children, 1, "internal class should be stripped from package")
		assert.Equal(t, "Calc", pkg.Children[0].(*ir.DistilledClass).Name)
	})

	t.Run("implementation inside namespace is stripped", func(t *testing.T) {
		s := New(Options{RemoveImplementations: true})
		result := makeFile().Accept(s).(*ir.DistilledFile)

		pkg := result.Children[0].(*ir.DistilledPackage)
		calc := pkg.Children[1].(*ir.DistilledClass)
		method := calc.Children[0].(*ir.DistilledFunction)
		assert.Empty(t, method.Implementation, "method body inside namespace should be stripped")
	})

	t.Run("no options preserves package subtree", func(t *testing.T) {
		s := New(Options{})
		// HasAnyOption is false, but Accept should still round-trip the package.
		result := makeFile().Accept(s).(*ir.DistilledFile)
		pkg := result.Children[0].(*ir.DistilledPackage)
		assert.Len(t, pkg.Children, 2)
	})
}

// TestExpandSymbols verifies that --expand keeps the implementation of symbols
// whose name matches an expand glob, even when implementations are otherwise
// stripped, while leaving non-matching symbols as signatures only.
func TestExpandSymbols(t *testing.T) {
	makeFile := func() *ir.DistilledFile {
		return &ir.DistilledFile{
			Path: "demo.go",
			Children: []ir.DistilledNode{
				&ir.DistilledFunction{
					Name:           "GetUser",
					Visibility:     ir.VisibilityPublic,
					Implementation: "{ return db.find(id) }",
				},
				&ir.DistilledFunction{
					Name:           "GetOrder",
					Visibility:     ir.VisibilityPublic,
					Implementation: "{ return db.order(id) }",
				},
			},
		}
	}

	t.Run("exact name match keeps only that body", func(t *testing.T) {
		s := New(Options{RemoveImplementations: true, ExpandSymbols: []string{"GetUser"}})
		result := makeFile().Accept(s).(*ir.DistilledFile)

		got := map[string]string{}
		for _, c := range result.Children {
			fn := c.(*ir.DistilledFunction)
			got[fn.Name] = fn.Implementation
		}
		assert.Equal(t, "{ return db.find(id) }", got["GetUser"], "matched symbol keeps body")
		assert.Empty(t, got["GetOrder"], "non-matched symbol is stripped to signature")
	})

	t.Run("glob pattern matches multiple", func(t *testing.T) {
		s := New(Options{RemoveImplementations: true, ExpandSymbols: []string{"Get*"}})
		result := makeFile().Accept(s).(*ir.DistilledFile)
		for _, c := range result.Children {
			fn := c.(*ir.DistilledFunction)
			assert.NotEmpty(t, fn.Implementation, "Get* should expand %s", fn.Name)
		}
	})

	t.Run("no expand patterns strips all bodies", func(t *testing.T) {
		s := New(Options{RemoveImplementations: true})
		result := makeFile().Accept(s).(*ir.DistilledFile)
		for _, c := range result.Children {
			fn := c.(*ir.DistilledFunction)
			assert.Empty(t, fn.Implementation)
		}
	})
}

// TestExpandSymbols_ClassLevel verifies that matching a class name with --expand
// keeps the implementation of ALL methods inside that class, while methods of
// non-matching classes are still stripped to signatures.
func TestExpandSymbols_ClassLevel(t *testing.T) {
	mkClass := func(name string) *ir.DistilledClass {
		return &ir.DistilledClass{
			Name:       name,
			Visibility: ir.VisibilityPublic,
			Children: []ir.DistilledNode{
				&ir.DistilledFunction{Name: "Get", Visibility: ir.VisibilityPublic, Implementation: "{ get }"},
				&ir.DistilledFunction{Name: "Set", Visibility: ir.VisibilityPublic, Implementation: "{ set }"},
			},
		}
	}
	file := &ir.DistilledFile{
		Path:     "demo.cs",
		Children: []ir.DistilledNode{mkClass("UserService"), mkClass("OrderService")},
	}

	s := New(Options{RemoveImplementations: true, ExpandSymbols: []string{"UserService"}})
	result := file.Accept(s).(*ir.DistilledFile)

	classes := map[string]*ir.DistilledClass{}
	for _, c := range result.Children {
		cl := c.(*ir.DistilledClass)
		classes[cl.Name] = cl
	}

	for _, m := range classes["UserService"].Children {
		fn := m.(*ir.DistilledFunction)
		assert.NotEmpty(t, fn.Implementation, "matched class: UserService.%s body should be kept", fn.Name)
	}
	for _, m := range classes["OrderService"].Children {
		fn := m.(*ir.DistilledFunction)
		assert.Empty(t, fn.Implementation, "non-matched class: OrderService.%s body should be stripped", fn.Name)
	}
}

// TestExpandSymbols_StructLevel verifies that class-level expansion also works
// for structs (Go/Rust/Swift/C#), exercising the visitStruct path.
func TestExpandSymbols_StructLevel(t *testing.T) {
	file := &ir.DistilledFile{
		Path: "demo.go",
		Children: []ir.DistilledNode{
			&ir.DistilledStruct{
				Name:       "Server",
				Visibility: ir.VisibilityPublic,
				Children: []ir.DistilledNode{
					&ir.DistilledFunction{Name: "Start", Visibility: ir.VisibilityPublic, Implementation: "{ listen() }"},
					&ir.DistilledFunction{Name: "Stop", Visibility: ir.VisibilityPublic, Implementation: "{ close() }"},
				},
			},
		},
	}

	s := New(Options{RemoveImplementations: true, ExpandSymbols: []string{"Server"}})
	result := file.Accept(s).(*ir.DistilledFile)

	strct := result.Children[0].(*ir.DistilledStruct)
	for _, m := range strct.Children {
		fn := m.(*ir.DistilledFunction)
		assert.NotEmpty(t, fn.Implementation, "matched struct: Server.%s body should be kept", fn.Name)
	}
}

// TestExpandSymbols_InterfaceAndEnumLevel verifies that type-level expansion
// works for interfaces and enums as for classes: a Java default method or an
// enum's method keeps its body when the type is named.
func TestExpandSymbols_InterfaceAndEnumLevel(t *testing.T) {
	member := func(name string) *ir.DistilledFunction {
		return &ir.DistilledFunction{Name: name, Visibility: ir.VisibilityPublic, Implementation: "{ return 1; }"}
	}
	file := &ir.DistilledFile{
		Path: "Demo.java",
		Children: []ir.DistilledNode{
			&ir.DistilledInterface{Name: "Repo", Visibility: ir.VisibilityPublic, Children: []ir.DistilledNode{member("find")}},
			&ir.DistilledEnum{Name: "Color", Visibility: ir.VisibilityPublic, Children: []ir.DistilledNode{member("code")}},
			&ir.DistilledInterface{Name: "Other", Visibility: ir.VisibilityPublic, Children: []ir.DistilledNode{member("get")}},
		},
	}

	s := New(Options{RemoveImplementations: true, ExpandSymbols: []string{"Repo", "Color"}})
	result := file.Accept(s).(*ir.DistilledFile)

	assert.NotEmpty(t, result.Children[0].(*ir.DistilledInterface).Children[0].(*ir.DistilledFunction).Implementation, "Repo.find")
	assert.NotEmpty(t, result.Children[1].(*ir.DistilledEnum).Children[0].(*ir.DistilledFunction).Implementation, "Color.code")
	assert.Empty(t, result.Children[2].(*ir.DistilledInterface).Children[0].(*ir.DistilledFunction).Implementation, "Other.get")
}

// TestExpandSymbols_DeclaredFor verifies that naming a type expands the
// methods declared outside it for that type: a Go method by its receiver's
// base type, every member of a Rust impl block by the block's self type. A
// pattern matched only that way is recorded, also when the type itself is
// not in the file.
func TestExpandSymbols_DeclaredFor(t *testing.T) {
	body := "{ return 1 }"
	method := func(name, declaredFor string) *ir.DistilledFunction {
		return &ir.DistilledFunction{Name: name, Visibility: ir.VisibilityPublic, Implementation: body, DeclaredFor: declaredFor}
	}
	file := &ir.DistilledFile{
		Path: "demo",
		Children: []ir.DistilledNode{
			method("Run", "Server"),
			method("Stop", "Client"),
			method("NewServer", ""),
			&ir.DistilledClass{Name: "impl fmt::Display for Color", Visibility: ir.VisibilityPublic, DeclaredFor: "Color",
				Children: []ir.DistilledNode{method("fmt", "")}},
			&ir.DistilledClass{Name: "impl<T> Named for T", Visibility: ir.VisibilityPublic,
				Children: []ir.DistilledNode{method("name", "")}},
		},
	}
	tracker := &ExpandTracker{}
	opts := Options{RemoveImplementations: true, ExpandSymbols: []string{"Server", "Color", "T"}, ExpandTracker: tracker}
	result := file.Accept(New(opts)).(*ir.DistilledFile)

	assert.Equal(t, body, result.Children[0].(*ir.DistilledFunction).Implementation, "Server.Run")
	assert.Empty(t, result.Children[1].(*ir.DistilledFunction).Implementation, "Client.Stop")
	assert.Empty(t, result.Children[2].(*ir.DistilledFunction).Implementation, "NewServer is no method")
	assert.Equal(t, body, result.Children[3].(*ir.DistilledClass).Children[0].(*ir.DistilledFunction).Implementation, "impl Display for Color")
	assert.Empty(t, result.Children[4].(*ir.DistilledClass).Children[0].(*ir.DistilledFunction).Implementation, "impl<T> Named for T")
	assert.Equal(t, []string{"T"}, tracker.Unmatched(opts.ExpandSymbols))
}

// fillNonZero sets every settable exported field it understands to a non-zero value.
// depth stops the recursion for self-referential types such as TypeRef.TypeArgs.
func fillNonZero(v reflect.Value, depth int) {
	if depth > 3 {
		return
	}
	switch v.Kind() {
	case reflect.String:
		v.SetString("x")
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int, reflect.Int64:
		v.SetInt(7)
	case reflect.Pointer:
		if v.Type().Elem().Kind() == reflect.Struct {
			v.Set(reflect.New(v.Type().Elem()))
			fillNonZero(v.Elem(), depth+1)
		}
	case reflect.Slice:
		if k := v.Type().Elem().Kind(); k == reflect.String || k == reflect.Struct {
			s := reflect.MakeSlice(v.Type(), 1, 1)
			fillNonZero(s.Index(0), depth+1)
			v.Set(s)
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if v.Field(i).CanSet() {
				fillNonZero(v.Field(i), depth+1)
			}
		}
	}
}

func TestStripperPreservesEveryField(t *testing.T) {
	nodes := []ir.DistilledNode{
		&ir.DistilledFunction{}, &ir.DistilledClass{}, &ir.DistilledInterface{},
		&ir.DistilledStruct{}, &ir.DistilledEnum{}, &ir.DistilledField{},
		&ir.DistilledTypeAlias{}, &ir.DistilledPackage{}, &ir.DistilledFile{},
	}
	for _, n := range nodes {
		fillNonZero(reflect.ValueOf(n).Elem(), 0)
		if f := reflect.ValueOf(n).Elem().FieldByName("Visibility"); f.IsValid() {
			f.SetString(string(ir.VisibilityPublic))
		}
		// RemoveComments makes the stripper run without touching these node types.
		got := New(Options{RemoveComments: true}).Visit(n)
		assert.Equal(t, n, got, "%T lost a field in the stripper", n)
	}
}

// TestExpandSymbols_QualifiedName verifies that a pattern matches the member
// part of a qualified function name (a C++ out-of-class definition such as
// "Bar::vis"), like the method name of a Go receiver method, as well as the
// whole qualified name. The class part alone does not match: the definition
// is not nested inside the class.
func TestExpandSymbols_QualifiedName(t *testing.T) {
	body := "{ return 1; }"
	cases := []struct {
		pattern string
		name    string
		want    bool
	}{
		{"vis", "Bar::vis", true},
		{"vis", "ns::Bar::In::vis", true},
		{"v*", "Tp<T>::vis", true},
		{"Bar::vis", "Bar::vis", true},
		{"Bar::*", "Bar::vis", true},
		{"Bar", "Bar::vis", false},
		{"is", "Bar::vis", false},
		{"vis", "Bar::visible", false},
	}
	for _, tc := range cases {
		file := &ir.DistilledFile{Children: []ir.DistilledNode{
			&ir.DistilledFunction{Name: tc.name, Visibility: ir.VisibilityPublic, Implementation: body},
		}}
		s := New(Options{RemoveImplementations: true, ExpandSymbols: []string{tc.pattern}})
		fn := file.Accept(s).(*ir.DistilledFile).Children[0].(*ir.DistilledFunction)
		assert.Equal(t, tc.want, fn.Implementation == body, "--expand=%s on %s", tc.pattern, tc.name)
	}
}

func TestRemovePublic_RemovesPublicMembers(t *testing.T) {
	file := &ir.DistilledFile{Children: []ir.DistilledNode{
		&ir.DistilledFunction{Name: "Top", Visibility: ir.VisibilityPublic},
		&ir.DistilledFunction{Name: "low", Visibility: ir.VisibilityPrivate},
	}}
	got := New(Options{RemovePublic: true}).Visit(file).(*ir.DistilledFile)
	require.Len(t, got.Children, 1)
	assert.Equal(t, "low", got.Children[0].(*ir.DistilledFunction).Name)
}

func TestRemovePublic_KeepsContainersWithSurvivors(t *testing.T) {
	file := &ir.DistilledFile{Children: []ir.DistilledNode{
		&ir.DistilledClass{Name: "A", Visibility: ir.VisibilityPublic, Children: []ir.DistilledNode{
			&ir.DistilledFunction{Name: "pub", Visibility: ir.VisibilityPublic},
			&ir.DistilledFunction{Name: "priv", Visibility: ir.VisibilityPrivate},
		}},
		&ir.DistilledClass{Name: "Empty", Visibility: ir.VisibilityPublic, Children: []ir.DistilledNode{
			&ir.DistilledFunction{Name: "onlyPub", Visibility: ir.VisibilityPublic},
		}},
	}}
	got := New(Options{RemovePublic: true}).Visit(file).(*ir.DistilledFile)
	require.Len(t, got.Children, 1)
	a := got.Children[0].(*ir.DistilledClass)
	assert.Equal(t, "A", a.Name)
	require.Len(t, a.Children, 1)
	assert.Equal(t, "priv", a.Children[0].(*ir.DistilledFunction).Name)
}

func TestRemovePublic_ContainerKindsAndInputUnchanged(t *testing.T) {
	mk := func() *ir.DistilledFile {
		return &ir.DistilledFile{Children: []ir.DistilledNode{
			&ir.DistilledInterface{Name: "I", Visibility: ir.VisibilityPublic, Children: []ir.DistilledNode{
				&ir.DistilledFunction{Name: "m", Visibility: ir.VisibilityPublic}}},
			&ir.DistilledStruct{Name: "S", Visibility: ir.VisibilityPublic, Children: []ir.DistilledNode{
				&ir.DistilledField{Name: "f", Visibility: ir.VisibilityPublic},
				&ir.DistilledField{Name: "g", Visibility: ir.VisibilityPrivate}}},
			&ir.DistilledEnum{Name: "E", Visibility: ir.VisibilityPublic, Children: []ir.DistilledNode{
				&ir.DistilledField{Name: "V", Visibility: ir.VisibilityPublic}}},
			&ir.DistilledPackage{Name: "P", Children: []ir.DistilledNode{
				&ir.DistilledTypeAlias{Name: "T", Visibility: ir.VisibilityPublic}}},
			&ir.DistilledPackage{Name: "Q", Children: []ir.DistilledNode{
				&ir.DistilledTypeAlias{Name: "U", Visibility: ir.VisibilityPrivate}}},
			&ir.DistilledPackage{Name: "clause"},
		}}
	}
	in := mk()
	got := New(Options{RemovePublic: true}).Visit(in).(*ir.DistilledFile)
	require.Len(t, got.Children, 3)
	s := got.Children[0].(*ir.DistilledStruct)
	require.Len(t, s.Children, 1)
	assert.Equal(t, "g", s.Children[0].(*ir.DistilledField).Name)
	assert.Equal(t, "Q", got.Children[1].(*ir.DistilledPackage).Name)
	assert.Equal(t, "clause", got.Children[2].(*ir.DistilledPackage).Name, "childless package clause is kept")
	assert.Equal(t, mk(), in, "input IR must stay unchanged")
}

func TestRemovePublic_CountsAsOption(t *testing.T) {
	assert.True(t, Options{RemovePublic: true}.HasAnyOption())
}

func TestRemovePublic_NonPublicContainerKeepsPublicTaggedMembers(t *testing.T) {
	file := &ir.DistilledFile{Children: []ir.DistilledNode{
		&ir.DistilledEnum{Name: "Color", Visibility: ir.VisibilityPrivate, Children: []ir.DistilledNode{
			&ir.DistilledField{Name: "RED", Visibility: ir.VisibilityPublic},
			&ir.DistilledField{Name: "GREEN", Visibility: ir.VisibilityPublic}}},
		&ir.DistilledInterface{Name: "Cb", Visibility: ir.VisibilityPackage, Children: []ir.DistilledNode{
			&ir.DistilledFunction{Name: "call", Visibility: ir.VisibilityPublic}}},
		&ir.DistilledClass{Name: "Pub", Visibility: ir.VisibilityPublic, Children: []ir.DistilledNode{
			&ir.DistilledFunction{Name: "gone", Visibility: ir.VisibilityPublic},
			&ir.DistilledClass{Name: "Inner", Visibility: ir.VisibilityPrivate, Children: []ir.DistilledNode{
				&ir.DistilledFunction{Name: "kept", Visibility: ir.VisibilityPublic}}},
			&ir.DistilledFunction{Name: "gone2", Visibility: ir.VisibilityPublic}}},
	}}
	got := New(Options{RemovePublic: true}).Visit(file).(*ir.DistilledFile)
	require.Len(t, got.Children, 3)
	assert.Len(t, got.Children[0].(*ir.DistilledEnum).Children, 2)
	assert.Len(t, got.Children[1].(*ir.DistilledInterface).Children, 1)
	pub := got.Children[2].(*ir.DistilledClass)
	require.Len(t, pub.Children, 1, "scope flag restored after the non-public inner class")
	assert.Equal(t, "Inner", pub.Children[0].(*ir.DistilledClass).Name)
	assert.Len(t, pub.Children[0].(*ir.DistilledClass).Children, 1)
}

func doc(text string) *ir.DistilledComment { return &ir.DistilledComment{Text: text, Format: "doc"} }

func childLabels(nodes []ir.DistilledNode) []string {
	var out []string
	for _, n := range nodes {
		switch v := n.(type) {
		case *ir.DistilledComment:
			out = append(out, "doc:"+v.Text)
		case *ir.DistilledFunction:
			out = append(out, "fn:"+v.Name)
		case *ir.DistilledClass:
			out = append(out, "class:"+v.Name)
		case *ir.DistilledTypeAlias:
			out = append(out, "alias:"+v.Name)
		case *ir.DistilledImport:
			out = append(out, "import")
		case *ir.DistilledExport:
			out = append(out, "export")
		case *ir.DistilledPackage:
			out = append(out, "package:"+v.Name)
		}
	}
	return out
}

func TestDocCommentOfRemovedDeclarationIsRemoved(t *testing.T) {
	file := &ir.DistilledFile{Children: []ir.DistilledNode{
		doc("Foo"), &ir.DistilledFunction{Name: "Foo", Visibility: ir.VisibilityPublic},
		doc("bar 1"), doc("bar 2"), &ir.DistilledFunction{Name: "bar", Visibility: ir.VisibilityPrivate},
		doc("T"), &ir.DistilledClass{Name: "T", Visibility: ir.VisibilityPublic},
	}}
	got := New(Options{RemovePrivate: true}).Visit(file).(*ir.DistilledFile)
	assert.Equal(t, []string{"doc:Foo", "fn:Foo", "doc:T", "class:T"}, childLabels(got.Children))
}

// An export statement is public API: --imports=0 keeps it with its doc,
// --public=0 removes both.
func TestExportsFollowPublicNotImports(t *testing.T) {
	file := func() *ir.DistilledFile {
		return &ir.DistilledFile{Children: []ir.DistilledNode{
			&ir.DistilledImport{Module: "x"},
			doc("re-export"), &ir.DistilledExport{Module: "./a", Symbols: []ir.ImportedSymbol{{Name: "*"}}},
		}}
	}
	got := New(Options{RemoveImports: true}).Visit(file()).(*ir.DistilledFile)
	assert.Equal(t, []string{"doc:re-export", "export"}, childLabels(got.Children))
	got = New(Options{RemovePublic: true}).Visit(file()).(*ir.DistilledFile)
	assert.Equal(t, []string{"import"}, childLabels(got.Children))
}

// The full initializer of a JavaScript or TypeScript variable is
// implementation: kept only when implementations are, or the name is
// expanded.
func TestFieldImplementationFollowsImplementation(t *testing.T) {
	field := func() *ir.DistilledField {
		return &ir.DistilledField{Name: "Button", Visibility: ir.VisibilityPublic, DefaultValue: "forwardRef((p, r))", Implementation: "forwardRef((p, r) => {\n  return p;\n})"}
	}
	got := New(Options{RemoveImplementations: true}).Visit(field()).(*ir.DistilledField)
	assert.Equal(t, "", got.Implementation)
	assert.Equal(t, "forwardRef((p, r))", got.DefaultValue)
	got = New(Options{}).Visit(field()).(*ir.DistilledField)
	assert.Equal(t, field().Implementation, got.Implementation)
	got = New(Options{RemoveImplementations: true, ExpandSymbols: []string{"Button"}}).Visit(field()).(*ir.DistilledField)
	assert.Equal(t, field().Implementation, got.Implementation)
}

// The whole value of `export default` or `export =` is implementation too;
// the stripper does not change the node it was given.
func TestExportImplementationFollowsImplementation(t *testing.T) {
	exp := &ir.DistilledExport{IsDefault: true, Value: "{...}", Implementation: "{\n  a: 1,\n}"}
	got := New(Options{RemoveImplementations: true}).Visit(exp).(*ir.DistilledExport)
	assert.Equal(t, "", got.Implementation)
	assert.Equal(t, "{...}", got.Value)
	assert.Equal(t, "{\n  a: 1,\n}", exp.Implementation)
	got = New(Options{}).Visit(exp).(*ir.DistilledExport)
	assert.Equal(t, exp.Implementation, got.Implementation)
}

func TestDocCommentBeforeTypeAliasIsKept(t *testing.T) {
	file := &ir.DistilledFile{Children: []ir.DistilledNode{doc("A"), &ir.DistilledTypeAlias{Name: "A", Visibility: ir.VisibilityPublic}}}
	got := New(Options{RemoveComments: true}).Visit(file).(*ir.DistilledFile)
	assert.Equal(t, []string{"doc:A", "alias:A"}, childLabels(got.Children))
}

func TestDocCommentWithoutDeclarationIsRemoved(t *testing.T) {
	file := &ir.DistilledFile{Children: []ir.DistilledNode{
		&ir.DistilledFunction{Name: "F", Visibility: ir.VisibilityPublic}, doc("trailing"),
		doc("before import"), &ir.DistilledImport{Module: "x"},
	}}
	got := New(Options{RemoveComments: true}).Visit(file).(*ir.DistilledFile)
	assert.Equal(t, []string{"fn:F", "import"}, childLabels(got.Children))
}

func TestDocCommentRuleAppliesInsideClasses(t *testing.T) {
	cls := &ir.DistilledClass{Name: "C", Visibility: ir.VisibilityPublic, Children: []ir.DistilledNode{
		doc("secret"), &ir.DistilledFunction{Name: "secret", Visibility: ir.VisibilityPrivate},
		doc("open"), &ir.DistilledFunction{Name: "open", Visibility: ir.VisibilityPublic},
	}}
	got := New(Options{RemovePrivate: true}).Visit(cls).(*ir.DistilledClass)
	assert.Equal(t, []string{"doc:open", "fn:open"}, childLabels(got.Children))
}

func TestLeadingFileDocCommentIsKept(t *testing.T) {
	file := &ir.DistilledFile{Children: []ir.DistilledNode{doc("module"), &ir.DistilledImport{Module: "x"}}}
	got := New(Options{RemoveComments: true}).Visit(file).(*ir.DistilledFile)
	assert.Equal(t, []string{"doc:module", "import"}, childLabels(got.Children))
}

func TestFileHeaderBeforeImportIsKept(t *testing.T) {
	file := &ir.DistilledFile{Children: []ir.DistilledNode{
		&ir.DistilledComment{Text: "license", Format: "line"}, doc("header 1"), doc("header 2"),
		&ir.DistilledImport{Module: "x"},
		doc("hidden"), &ir.DistilledFunction{Name: "hidden", Visibility: ir.VisibilityPrivate},
	}}
	got := New(Options{RemovePrivate: true, RemoveComments: true}).Visit(file).(*ir.DistilledFile)
	assert.Equal(t, []string{"doc:header 1", "doc:header 2", "import"}, childLabels(got.Children))
}

// Doc comments that open a file belong to the declaration right after them.
func TestLeadingDocBelongsToFirstDeclaration(t *testing.T) {
	file := &ir.DistilledFile{Children: []ir.DistilledNode{
		doc("helper doc."), &ir.DistilledFunction{Name: "helper", Visibility: ir.VisibilityPrivate},
		doc("Public api."), &ir.DistilledFunction{Name: "api", Visibility: ir.VisibilityPublic},
	}}
	got := New(Options{RemovePrivate: true}).Visit(file).(*ir.DistilledFile)
	assert.Equal(t, []string{"doc:Public api.", "fn:api"}, childLabels(got.Children))
}

func TestInnerDocStaysInPlace(t *testing.T) {
	inner := func(text string) *ir.DistilledComment {
		return &ir.DistilledComment{Text: text, Format: "doc", Inner: true}
	}
	file := &ir.DistilledFile{Children: []ir.DistilledNode{
		inner("crate 1"), inner("crate 2"),
		doc("helper doc."), &ir.DistilledFunction{Name: "helper", Visibility: ir.VisibilityPrivate},
		&ir.DistilledClass{Name: "M", Visibility: ir.VisibilityPublic, Children: []ir.DistilledNode{
			inner("module doc"), &ir.DistilledFunction{Name: "secret", Visibility: ir.VisibilityPrivate}}},
		&ir.DistilledFunction{Name: "api", Visibility: ir.VisibilityPublic},
	}}
	got := New(Options{RemovePrivate: true}).Visit(file).(*ir.DistilledFile)
	require.Equal(t, []string{"doc:crate 1", "doc:crate 2", "class:M", "fn:api"}, childLabels(got.Children))
	assert.Equal(t, []string{"doc:module doc"}, childLabels(got.Children[2].(*ir.DistilledClass).Children))

	got = New(Options{RemoveDocstrings: true}).Visit(file).(*ir.DistilledFile)
	assert.Equal(t, []string{"fn:helper", "class:M", "fn:api"}, childLabels(got.Children), "an inner doc still follows --docstrings")
}

func TestDocCommentBeforePackage(t *testing.T) {
	file := &ir.DistilledFile{Children: []ir.DistilledNode{
		doc("package doc"), &ir.DistilledPackage{Name: "p"},
		&ir.DistilledImport{Module: "x"},
		doc("namespace doc"), &ir.DistilledPackage{Name: "Q", Children: []ir.DistilledNode{
			&ir.DistilledTypeAlias{Name: "U", Visibility: ir.VisibilityPublic}}},
	}}
	got := New(Options{RemovePrivate: true}).Visit(file).(*ir.DistilledFile)
	assert.Equal(t, []string{"doc:package doc", "package:p", "import", "doc:namespace doc", "package:Q"}, childLabels(got.Children))

	got = New(Options{RemovePublic: true}).Visit(file).(*ir.DistilledFile)
	assert.Equal(t, []string{"doc:package doc", "package:p", "import"}, childLabels(got.Children), "the doc of an emptied namespace goes with it")
}

func TestDocCommentRuleLeavesOtherCommentsInPlace(t *testing.T) {
	mk := func() *ir.DistilledFile {
		return &ir.DistilledFile{Children: []ir.DistilledNode{
			&ir.DistilledImport{Module: "x"},
			doc("hidden"), &ir.DistilledComment{Text: "note", Format: "line"},
			&ir.DistilledFunction{Name: "hidden", Visibility: ir.VisibilityPrivate},
			&ir.DistilledComment{Text: "block", Format: "block"}, doc("Open"),
			&ir.DistilledFunction{Name: "Open", Visibility: ir.VisibilityPublic},
		}}
	}
	in := mk()
	got := New(Options{RemovePrivate: true}).Visit(in).(*ir.DistilledFile)
	assert.Equal(t, []string{"import", "doc:note", "doc:block", "doc:Open", "fn:Open"}, childLabels(got.Children))
	assert.Equal(t, "line", got.Children[1].(*ir.DistilledComment).Format)
	assert.Equal(t, mk(), in, "input IR must stay unchanged")
}

func TestRemovePublic_DocCommentLeavesWithPublicDeclaration(t *testing.T) {
	file := &ir.DistilledFile{Children: []ir.DistilledNode{
		doc("Public api."), &ir.DistilledFunction{Name: "api", Visibility: ir.VisibilityPublic},
		doc("helper doc."), &ir.DistilledFunction{Name: "helper", Visibility: ir.VisibilityPrivate},
	}}
	got := New(Options{RemovePublic: true}).Visit(file).(*ir.DistilledFile)
	assert.Equal(t, []string{"doc:helper doc.", "fn:helper"}, childLabels(got.Children))
}

// onLines returns a base node placed on lines start to end.
func onLines(start, end int) ir.BaseNode {
	return ir.BaseNode{Location: ir.Location{StartLine: start, EndLine: end}}
}

func lineCommentOn(text string, start, end int) *ir.DistilledComment {
	return &ir.DistilledComment{BaseNode: onLines(start, end), Text: text, Format: ir.CommentLine}
}

func fnOn(name string, visibility ir.Visibility, start, end int) *ir.DistilledFunction {
	return &ir.DistilledFunction{BaseNode: onLines(start, end), Name: name, Visibility: visibility}
}

// A comment directly above a removed declaration (no blank line between, by
// the IR line numbers) goes with it, at file level and in a class body.
func TestCommentDirectlyAboveRemovedDeclarationIsRemoved(t *testing.T) {
	file := &ir.DistilledFile{Children: []ir.DistilledNode{
		lineCommentOn("about hidden 1", 1, 1),
		&ir.DistilledComment{BaseNode: onLines(2, 4), Text: "about hidden 2", Format: ir.CommentBlock},
		fnOn("hidden", ir.VisibilityPrivate, 5, 6),
		&ir.DistilledClass{BaseNode: onLines(7, 12), Name: "C", Visibility: ir.VisibilityPublic, Children: []ir.DistilledNode{
			lineCommentOn("about secret", 8, 8),
			fnOn("secret", ir.VisibilityPrivate, 9, 10),
			fnOn("open", ir.VisibilityPublic, 11, 11),
		}},
	}}
	got := New(Options{RemovePrivate: true}).Visit(file).(*ir.DistilledFile)
	require.Equal(t, []string{"class:C"}, childLabels(got.Children))
	assert.Equal(t, []string{"fn:open"}, childLabels(got.Children[0].(*ir.DistilledClass).Children))
}

// A blank line ends the run: a comment separated from the removed
// declaration by a blank line stays, the comment right above it goes.
func TestCommentSeparatedByBlankLineIsKept(t *testing.T) {
	file := &ir.DistilledFile{Children: []ir.DistilledNode{
		lineCommentOn("section", 1, 1),
		lineCommentOn("about hidden", 3, 3),
		fnOn("hidden", ir.VisibilityPrivate, 4, 5),
		fnOn("api", ir.VisibilityPublic, 6, 7),
	}}
	got := New(Options{RemovePrivate: true}).Visit(file).(*ir.DistilledFile)
	assert.Equal(t, []string{"doc:section", "fn:api"}, childLabels(got.Children))
}

// A plain comment above the doc of a removed declaration goes with the doc.
func TestPlainCommentAndDocRunAreRemovedTogether(t *testing.T) {
	file := &ir.DistilledFile{Children: []ir.DistilledNode{
		lineCommentOn("note", 1, 1),
		&ir.DistilledComment{BaseNode: onLines(2, 3), Text: "hidden doc", Format: ir.CommentDoc},
		fnOn("hidden", ir.VisibilityPrivate, 4, 5),
		fnOn("api", ir.VisibilityPublic, 6, 7),
	}}
	got := New(Options{RemovePrivate: true}).Visit(file).(*ir.DistilledFile)
	assert.Equal(t, []string{"fn:api"}, childLabels(got.Children))
}

// Without line information there is no evidence that a comment is directly
// above the declaration, so it stays.
func TestCommentWithoutLineInformationIsKept(t *testing.T) {
	file := &ir.DistilledFile{Children: []ir.DistilledNode{
		&ir.DistilledComment{Text: "comment without lines", Format: ir.CommentLine},
		fnOn("hidden", ir.VisibilityPrivate, 2, 3),
		lineCommentOn("above a declaration without lines", 4, 4),
		&ir.DistilledFunction{Name: "other", Visibility: ir.VisibilityPrivate},
		fnOn("api", ir.VisibilityPublic, 6, 7),
	}}
	got := New(Options{RemovePrivate: true}).Visit(file).(*ir.DistilledFile)
	assert.Equal(t, []string{"doc:comment without lines", "doc:above a declaration without lines", "fn:api"}, childLabels(got.Children))
}

// A comment after code on the line where the previous declaration ends
// belongs to that declaration, and an inner doc to its container: neither is
// part of the run above the next declaration.
func TestTrailingCommentAndInnerDocAreNotPartOfTheRun(t *testing.T) {
	file := &ir.DistilledFile{Children: []ir.DistilledNode{
		fnOn("api", ir.VisibilityPublic, 1, 1),
		lineCommentOn("after api", 1, 1),
		fnOn("hidden", ir.VisibilityPrivate, 2, 2),
		lineCommentOn("above the inner doc", 3, 3),
		&ir.DistilledComment{BaseNode: onLines(4, 4), Text: "inner", Format: ir.CommentDoc, Inner: true},
		fnOn("other", ir.VisibilityPrivate, 5, 5),
	}}
	got := New(Options{RemovePrivate: true}).Visit(file).(*ir.DistilledFile)
	assert.Equal(t, []string{"fn:api", "doc:after api", "doc:above the inner doc", "doc:inner"}, childLabels(got.Children))
}

// When the declaration stays, so do the comments above it.
func TestCommentsAboveKeptDeclarationStay(t *testing.T) {
	file := &ir.DistilledFile{Children: []ir.DistilledNode{
		lineCommentOn("note", 1, 1),
		&ir.DistilledComment{BaseNode: onLines(2, 2), Text: "hidden doc", Format: ir.CommentDoc},
		fnOn("hidden", ir.VisibilityPrivate, 3, 4),
		fnOn("api", ir.VisibilityPublic, 5, 6),
	}}
	got := New(Options{}).Visit(file).(*ir.DistilledFile)
	assert.Equal(t, []string{"doc:note", "doc:hidden doc", "fn:hidden", "fn:api"}, childLabels(got.Children))
}

func TestShouldExpand_GenericName(t *testing.T) {
	cases := []struct {
		pattern string
		name    string
		want    bool
	}{
		{"longest", "longest<'a, T>", true},
		{"longest", "Foo::longest<T>", true},
		{"longest", "Foo::longest<std::string>", true},
		{"long*", "longest<T>", true},
		{"long", "longest<T>", false},
		{"Foo", "Foo::longest<T>", false},
		{"longest<T>", "longest<T>", true},
		// Names the code matched before the generic cut was added.
		{"operator>", "Foo::operator>", true},
		{"operator->", "Foo::operator->", true},
		{"operator>>", "Foo::operator>>", true},
		{"vis", "Bar::vis", true},
		{"Bar::vis", "Bar::vis", true},
		{"plain", "plain", true},
		{"pl*", "plain", true},
		{"method", "Type.method", false},
		{"Type.method", "Type.method", true},
		{"Type.*", "Type.method", true},
	}
	for _, tc := range cases {
		o := Options{ExpandSymbols: []string{tc.pattern}}
		assert.Equal(t, tc.want, o.shouldExpand(tc.name), "--expand=%s on %s", tc.pattern, tc.name)
	}
}

// A JavaScript or TypeScript accessor or generator matches by its name as
// written and by its bare name.
func TestShouldExpand_AccessorAndGenerator(t *testing.T) {
	cases := []struct {
		pattern string
		name    string
		want    bool
	}{
		{"size", "get size", true},
		{"size", "set size", true},
		{"get size", "get size", true},
		{"*size", "get size", true},
		{"items", "*items", true},
		{"*items", "*items", true},
		{"it*", "*items", true},
		{"gen", "*gen", true},
		{"size", "get sizes", false},
		{"get", "get", true},
		{"set", "set size", false},
		{"items", "**items", false},
		// A computed or quoted name also matches by the text inside its
		// brackets or quotes (a glob reads `[` as a character class).
		{"Symbol.iterator", "[Symbol.iterator]", true},
		{"Symbol.*", "*[Symbol.iterator]", true},
		{"k", "get [k]", true},
		{`\[k\]`, "get [k]", true},
		{"quoted-key", "'quoted-key'", true},
		{"dq", `"dq"`, true},
		{"'quoted-key'", "'quoted-key'", true},
		{"Symbol", "[Symbol.iterator]", false},
		{"x", "[x", false},
	}
	for _, tc := range cases {
		o := Options{ExpandSymbols: []string{tc.pattern}}
		assert.Equal(t, tc.want, o.shouldExpand(tc.name), "--expand=%s on %s", tc.pattern, tc.name)
	}
}
