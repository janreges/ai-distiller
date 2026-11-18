package ir

// Package-level nodes

// DistilledPackage represents a package/module declaration
type DistilledPackage struct {
	BaseNode
	Name string `json:"name"`
	// Modifiers are the keywords written before a TypeScript namespace:
	// `export` and `declare` (`export declare namespace X`, `declare
	// module "x"`, `declare global`).
	Modifiers []Modifier      `json:"modifiers,omitempty"`
	Children  []DistilledNode `json:"children,omitempty"`
}

// GetNodeKind implements DistilledNode
func (n *DistilledPackage) GetNodeKind() NodeKind {
	return KindPackage
}

// GetChildren implements DistilledNode
func (n *DistilledPackage) GetChildren() []DistilledNode {
	return n.Children
}

// Accept implements DistilledNode
func (n *DistilledPackage) Accept(visitor Visitor) DistilledNode {
	return visitor.Visit(n)
}

// Import nodes

// DistilledImport represents an import statement. TypeScript's import alias
// `import G = ns.H` has the import type "alias", the entity name as Module and
// the symbol "*" aliased G.
type DistilledImport struct {
	BaseNode
	ImportType string           `json:"import_type"` // "import", "from", "require", "alias", etc.
	Module     string           `json:"module"`
	Symbols    []ImportedSymbol `json:"symbols,omitempty"`
	IsType     bool             `json:"is_type,omitempty"`   // TypeScript `import type ...`
	IsExport   bool             `json:"is_export,omitempty"` // TypeScript `export import G = ns.H`, `export import x = require('m')`
}

// ImportedSymbol represents an imported symbol. Alias, when set, is the name
// the code uses. In JavaScript and TypeScript a default import (`import D from
// "m"`) is the symbol "default" with the alias D, a namespace import (`import *
// as ns from "m"`) the symbol "*" with the alias ns, and IsType marks a
// specifier written `type A` inside braces.
type ImportedSymbol struct {
	Name   string `json:"name"`
	Alias  string `json:"alias,omitempty"`
	IsType bool   `json:"is_type,omitempty"`
}

// GetNodeKind implements DistilledNode
func (n *DistilledImport) GetNodeKind() NodeKind {
	return KindImport
}

// GetChildren implements DistilledNode
func (n *DistilledImport) GetChildren() []DistilledNode {
	return nil
}

// Accept implements DistilledNode
func (n *DistilledImport) Accept(visitor Visitor) DistilledNode {
	return visitor.Visit(n)
}

// DistilledExport is a JavaScript or TypeScript export statement that
// declares nothing itself: a re-export (`export * from "m"`, `export * as ns
// from "m"`, `export { a, b as c } from "m"`), an export list of names of
// the file (`export { a }`), `export default <expression>` or TypeScript's
// `export = <expression>` and `export as namespace Lib`. An exported
// declaration carries ModifierExport instead.
type DistilledExport struct {
	BaseNode
	// Module is the module re-exported from; empty for names of this file.
	Module string `json:"module,omitempty"`
	// Symbols are the exported names: Name as the module or the file has
	// it, Alias the name it is exported under. Name "*" exports every name
	// of Module, as one namespace when it has an Alias.
	Symbols []ImportedSymbol `json:"symbols,omitempty"`
	// Value is the expression of `export default` (IsDefault) or of
	// `export =`: a function or a call that takes one with the bodies of
	// the functions left out, else the expression as written when it is
	// short and on one line, else a placeholder of its kind (`{...}`,
	// `[...]`, `defineConfig(...)`, `...`).
	Value string `json:"value,omitempty"`
	// Implementation is that expression as written when it differs from
	// Value. Like a function's Implementation, the stripper keeps it only
	// with --implementation=1, and the text formatters then print it
	// instead of Value.
	Implementation string `json:"implementation,omitempty"`
	IsDefault      bool   `json:"is_default,omitempty"`
	IsType         bool   `json:"is_type,omitempty"` // `export type { T } ...`
	// Namespace is the global name of TypeScript's `export as namespace
	// Lib` (the global of a UMD module).
	Namespace string `json:"namespace,omitempty"`
}

// GetNodeKind implements DistilledNode
func (n *DistilledExport) GetNodeKind() NodeKind {
	return KindExport
}

// GetChildren implements DistilledNode
func (n *DistilledExport) GetChildren() []DistilledNode {
	return nil
}

// Accept implements DistilledNode
func (n *DistilledExport) Accept(visitor Visitor) DistilledNode {
	return visitor.Visit(n)
}

// Type nodes

// DistilledClass represents a class/interface declaration
type DistilledClass struct {
	BaseNode
	Name        string           `json:"name"`
	Visibility  Visibility       `json:"visibility"`
	Modifiers   []Modifier       `json:"modifiers,omitempty"`
	Decorators  []string         `json:"decorators,omitempty"`
	TypeParams  []TypeParam      `json:"type_params,omitempty"`
	Extends     []TypeRef        `json:"extends,omitempty"`
	Implements  []TypeRef        `json:"implements,omitempty"`
	Mixins      []TypeRef        `json:"mixins,omitempty"`
	Children    []DistilledNode  `json:"children,omitempty"`
	Deprecated  *DeprecationInfo `json:"deprecated,omitempty"`
	Description string           `json:"description,omitempty"`
	APIDocblock string           `json:"api_docblock,omitempty"` // PHP: Docblock with @property/@method tags
	// DeclaredFor names the type whose methods this class holds outside
	// that type: a Rust impl block's self type, without its path, generic
	// arguments and & ("Color" for "impl fmt::Display for &crate::Color<T>").
	// --expand of that name keeps the bodies of the class's members, as for
	// the type's own. Empty for every other class.
	DeclaredFor string `json:"-"`
}

// GetNodeKind implements DistilledNode
func (n *DistilledClass) GetNodeKind() NodeKind {
	return KindClass
}

// GetChildren implements DistilledNode
func (n *DistilledClass) GetChildren() []DistilledNode {
	return n.Children
}

// Accept implements DistilledNode
func (n *DistilledClass) Accept(visitor Visitor) DistilledNode {
	return visitor.Visit(n)
}

// DistilledInterface represents an interface declaration
type DistilledInterface struct {
	BaseNode
	Name       string      `json:"name"`
	Visibility Visibility  `json:"visibility"`
	Modifiers  []Modifier  `json:"modifiers,omitempty"`
	TypeParams []TypeParam `json:"type_params,omitempty"`
	Extends    []TypeRef   `json:"extends,omitempty"`
	// ExtendsAt holds where each entry of Extends is written, when the
	// parser records it: in Go an embedded element sits among the methods,
	// and the text formatter prints it there, between the children.
	ExtendsAt []Location      `json:"-"`
	Permits   []TypeRef       `json:"permits,omitempty"`
	Children  []DistilledNode `json:"children,omitempty"`
}

// GetNodeKind implements DistilledNode
func (n *DistilledInterface) GetNodeKind() NodeKind {
	return KindInterface
}

// GetChildren implements DistilledNode
func (n *DistilledInterface) GetChildren() []DistilledNode {
	return n.Children
}

// Accept implements DistilledNode
func (n *DistilledInterface) Accept(visitor Visitor) DistilledNode {
	return visitor.Visit(n)
}

// DistilledStruct represents a struct declaration
type DistilledStruct struct {
	BaseNode
	Name       string          `json:"name"`
	Visibility Visibility      `json:"visibility"`
	TypeParams []TypeParam     `json:"type_params,omitempty"`
	Children   []DistilledNode `json:"children,omitempty"`
}

// GetNodeKind implements DistilledNode
func (n *DistilledStruct) GetNodeKind() NodeKind {
	return KindStruct
}

// GetChildren implements DistilledNode
func (n *DistilledStruct) GetChildren() []DistilledNode {
	return n.Children
}

// Accept implements DistilledNode
func (n *DistilledStruct) Accept(visitor Visitor) DistilledNode {
	return visitor.Visit(n)
}

// DistilledEnum represents an enum declaration
type DistilledEnum struct {
	BaseNode
	Name       string     `json:"name"`
	Visibility Visibility `json:"visibility"`
	// Modifiers: TypeScript sets export on an enum declared with `export`.
	Modifiers []Modifier      `json:"modifiers,omitempty"`
	Type      *TypeRef        `json:"type,omitempty"`
	Children  []DistilledNode `json:"children,omitempty"`
}

// GetNodeKind implements DistilledNode
func (n *DistilledEnum) GetNodeKind() NodeKind {
	return KindEnum
}

// GetChildren implements DistilledNode
func (n *DistilledEnum) GetChildren() []DistilledNode {
	return n.Children
}

// Accept implements DistilledNode
func (n *DistilledEnum) Accept(visitor Visitor) DistilledNode {
	return visitor.Visit(n)
}

// DistilledTypeAlias represents a type alias
type DistilledTypeAlias struct {
	BaseNode
	Name       string      `json:"name"`
	Visibility Visibility  `json:"visibility"`
	Modifiers  []Modifier  `json:"modifiers,omitempty"`
	TypeParams []TypeParam `json:"type_params,omitempty"`
	Type       TypeRef     `json:"type"`
}

// GetNodeKind implements DistilledNode
func (n *DistilledTypeAlias) GetNodeKind() NodeKind {
	return KindTypeAlias
}

// GetChildren implements DistilledNode
func (n *DistilledTypeAlias) GetChildren() []DistilledNode {
	return nil
}

// Accept implements DistilledNode
func (n *DistilledTypeAlias) Accept(visitor Visitor) DistilledNode {
	return visitor.Visit(n)
}

// Member nodes

// DistilledFunction represents a function/method declaration
type DistilledFunction struct {
	BaseNode
	Name           string      `json:"name"`
	Visibility     Visibility  `json:"visibility"`
	Modifiers      []Modifier  `json:"modifiers,omitempty"`
	Decorators     []string    `json:"decorators,omitempty"`
	TypeParams     []TypeParam `json:"type_params,omitempty"`
	Parameters     []Parameter `json:"parameters"`
	Returns        *TypeRef    `json:"returns,omitempty"`
	Throws         []TypeRef   `json:"throws,omitempty"`
	Implementation string      `json:"implementation,omitempty"`
	// DocOnlyBody marks a Python function whose body is only its docstring:
	// there is no Implementation text, but the text formatter still prints the
	// `def name():` notation of a function that has a body. The stripper
	// clears it together with the implementation.
	DocOnlyBody bool `json:"-"`
	// SourceSignature is the signature as written in the source, set by the
	// Go parser when a comment is written inside it: from "func" (an
	// interface method: from its name) to the body, its lines after the
	// first indented only relative to the first. The comment is also a
	// comment node right before the function, inside its span; while that
	// node is kept (--comments=1), the Go text formatter prints this text
	// instead of the signature it rebuilds, so the comment stays on its line.
	SourceSignature string           `json:"-"`
	ThrowsInfo      []ThrowsInfo     `json:"throws_info,omitempty"`
	Deprecated      *DeprecationInfo `json:"deprecated,omitempty"`
	Description     string           `json:"description,omitempty"`
	// DeclaredFor names the type a method declared outside that type
	// belongs to: a Go method's receiver base type ("Server" for
	// "func (s *Server)", "Set" for "func (s *Set[T])"). --expand of that
	// name keeps the body, as for a method nested in its class. Empty for
	// every other function.
	DeclaredFor string `json:"-"`
}

// GetNodeKind implements DistilledNode
func (n *DistilledFunction) GetNodeKind() NodeKind {
	return KindFunction
}

// GetChildren implements DistilledNode
func (n *DistilledFunction) GetChildren() []DistilledNode {
	return nil
}

// Accept implements DistilledNode
func (n *DistilledFunction) Accept(visitor Visitor) DistilledNode {
	return visitor.Visit(n)
}

// DistilledField represents a field/property declaration
type DistilledField struct {
	BaseNode
	Name         string     `json:"name"`
	Visibility   Visibility `json:"visibility"`
	Modifiers    []Modifier `json:"modifiers,omitempty"`
	Type         *TypeRef   `json:"type,omitempty"`
	DefaultValue string     `json:"default_value,omitempty"`
	Decorators   []string   `json:"decorators,omitempty"`
	// Implementation is the whole initializer of a JavaScript or TypeScript
	// variable whose DefaultValue is that initializer's signature with the
	// function bodies left out (`forwardRef((props, ref) => {...})`). Like a
	// function's Implementation, the stripper keeps it only with
	// --implementation=1, and the text formatters then print it instead of
	// DefaultValue.
	Implementation string `json:"implementation,omitempty"`
	// Tag is a Go struct field's tag as written, quotes included
	// (`json:"name,omitempty"`).
	Tag string `json:"tag,omitempty"`
	// DeclGroup is the span of the parenthesized Go declaration the field
	// is declared in (const ( ... ) or var ( ... ), from the keyword to the
	// ")"); every field of the group shares it. Nil outside a group.
	DeclGroup *Location `json:"decl_group,omitempty"`
	// Spec is the Go const or var spec the field is one name of, when the
	// spec declares several names (var a, b = f()); every name's field
	// shares it. Nil for a spec with one name.
	Spec *DeclSpec `json:"spec,omitempty"`
	// IotaCountsHidden marks a Go const of a group, the first left after
	// hidden specs whose value, its own or the one it repeats, uses iota:
	// iota counts the specs of the source, hidden ones included, so its
	// value is none the specs printed before it give. It keeps its own
	// value; one that repeats expressions has the repeated spec's type and
	// no value (internal/language/golang/processor.go#keepRepeatedConsts).
	IotaCountsHidden bool `json:"iota_counts_hidden,omitempty"`
	// Property-specific fields (mainly for C#)
	IsProperty       bool        `json:"is_property,omitempty"`
	HasGetter        bool        `json:"has_getter,omitempty"`
	HasSetter        bool        `json:"has_setter,omitempty"`
	GetterVisibility *Visibility `json:"getter_visibility,omitempty"`
	SetterVisibility *Visibility `json:"setter_visibility,omitempty"`
	// PSR-19 support fields
	Description string           `json:"description,omitempty"`
	Deprecated  *DeprecationInfo `json:"deprecated,omitempty"`
}

// DeclSpec is a Go const or var spec that declares several names.
type DeclSpec struct {
	// Names are all its names, in order; after stripping, a removed one
	// is _ (internal/language/golang/processor.go#hideSpecNames).
	Names []string `json:"names"`
	// Values are its values as written: one per name (each name's field
	// also has its own as DefaultValue), or the one call that assigns
	// them all (a, b = f(); the fields then have no DefaultValue), or none.
	Values []string `json:"values,omitempty"`
}

// GetNodeKind implements DistilledNode
func (n *DistilledField) GetNodeKind() NodeKind {
	return KindField
}

// GetChildren implements DistilledNode
func (n *DistilledField) GetChildren() []DistilledNode {
	return nil
}

// Accept implements DistilledNode
func (n *DistilledField) Accept(visitor Visitor) DistilledNode {
	return visitor.Visit(n)
}

// Documentation nodes

// DistilledComment represents a comment
type DistilledComment struct {
	BaseNode
	Text   string `json:"text"`
	Format string `json:"format"` // CommentLine, CommentBlock, CommentDoc (comment.go)
	// Inner marks a doc comment that documents its enclosing container (the
	// file, module or type it sits in, like Rust //! and /*!), not the
	// declaration after it.
	Inner bool `json:"inner,omitempty"`
}

// GetNodeKind implements DistilledNode
func (n *DistilledComment) GetNodeKind() NodeKind {
	return KindComment
}

// GetChildren implements DistilledNode
func (n *DistilledComment) GetChildren() []DistilledNode {
	return nil
}

// Accept implements DistilledNode
func (n *DistilledComment) Accept(visitor Visitor) DistilledNode {
	return visitor.Visit(n)
}

// DistilledRawContent represents raw text content without parsing
type DistilledRawContent struct {
	BaseNode
	Content string `json:"content"`
}

// GetNodeKind implements DistilledNode
func (n *DistilledRawContent) GetNodeKind() NodeKind {
	return KindRawContent
}

// GetChildren implements DistilledNode
func (n *DistilledRawContent) GetChildren() []DistilledNode {
	return nil
}

// Accept implements DistilledNode
func (n *DistilledRawContent) Accept(visitor Visitor) DistilledNode {
	return visitor.Visit(n)
}

// Type system helpers

// TypeRef represents a type reference
type TypeRef struct {
	Name       string    `json:"name"`
	Package    string    `json:"package,omitempty"`
	TypeArgs   []TypeRef `json:"type_args,omitempty"`
	IsNullable bool      `json:"is_nullable,omitempty"`
	IsArray    bool      `json:"is_array,omitempty"`
	ArrayDims  int       `json:"array_dims,omitempty"`
}

// TypeParam represents a type parameter
type TypeParam struct {
	Name        string    `json:"name"`
	Constraints []TypeRef `json:"constraints,omitempty"`
	Default     *TypeRef  `json:"default,omitempty"`
}

// Parameter represents a function parameter
type Parameter struct {
	Name         string   `json:"name"`
	Type         TypeRef  `json:"type"`
	DefaultValue string   `json:"default_value,omitempty"`
	IsVariadic   bool     `json:"is_variadic,omitempty"`
	IsOptional   bool     `json:"is_optional,omitempty"`
	Decorators   []string `json:"decorators,omitempty"`
	// IsReference marks a parameter passed by reference (PHP `&$x`).
	IsReference bool `json:"is_reference,omitempty"`
}
