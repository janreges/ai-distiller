package stripper

import (
	"path/filepath"
	"strings"

	"github.com/janreges/ai-distiller/internal/ir"
)

// Options configures what to strip from the IR
type Options struct {
	RemovePublic          bool // Removes public/open members; public containers survive only with surviving children
	RemovePrivate         bool // Removes both private and protected (legacy)
	RemovePrivateOnly     bool // Removes only private members
	RemoveProtectedOnly   bool // Removes only protected members
	RemoveInternalOnly    bool // Removes only internal/package-private members
	RemoveImplementations bool
	RemoveComments        bool
	RemoveImports         bool
	RemoveDocstrings      bool // Remove documentation comments specifically
	RemoveAnnotations     bool // Remove decorators/annotations
	RemoveFields          bool // Remove class fields/properties
	RemoveMethods         bool // Remove methods/functions

	// ExpandSymbols holds glob patterns; functions/methods whose name matches,
	// every member of a type (class, struct, interface, enum) whose name
	// matches, and the methods declared outside such a type for it (a Go
	// receiver, a Rust impl block: DeclaredFor) keep their implementation
	// even when RemoveImplementations is set.
	ExpandSymbols []string
	// ExpandTracker, when set, records which ExpandSymbols patterns matched a
	// symbol the stripper keeps (type aliases included).
	ExpandTracker *ExpandTracker
}

// shouldExpand reports whether a symbol name matches any --expand glob pattern.
// A qualified name such as a C++ out-of-class definition ("Bar::vis") also
// matches by its member part after the last "::", the way a Go receiver method
// matches by its method name. A name that carries generic parameters
// ("longest<'a, T>", "Foo::longest<T>") also matches by its member cut at the
// first "<". Every candidate the name had before the generic cut stays one.
// A JavaScript or TypeScript accessor or generator, whose name carries its
// keyword or star ("get size", "set size", "*items"), also matches by its
// bare name ("size", "items"), and a computed or quoted member name by the
// text inside its brackets or quotes ("[Symbol.iterator]" by
// "Symbol.iterator", "'quoted-key'" by "quoted-key"), as a glob reads `[`
// as the start of a character class. With an ExpandTracker every pattern
// that matches is recorded.
func (o Options) shouldExpand(name string) bool {
	candidates := []string{name}
	bare := bareMemberName(name)
	if bare != name {
		candidates = append(candidates, bare)
	}
	if inner := innerMemberName(bare); inner != bare {
		candidates = append(candidates, inner)
	}
	if i := strings.LastIndex(name, "::"); i >= 0 {
		candidates = append(candidates, name[i+2:])
	}
	member := memberName(name)
	if member != name {
		candidates = append(candidates, member)
	}
	if strings.HasSuffix(member, ">") {
		if i := strings.Index(member, "<"); i > 0 {
			candidates = append(candidates, member[:i])
		}
	}
	expand := false
	for _, pattern := range o.ExpandSymbols {
		if pattern == "" {
			continue
		}
		for _, candidate := range candidates {
			if matched, _ := filepath.Match(pattern, candidate); matched {
				if o.ExpandTracker == nil {
					return true
				}
				o.ExpandTracker.record(pattern)
				expand = true
				break
			}
		}
	}
	return expand
}

// matchesExpand is shouldExpand without recording: a type is recorded by
// recordExpanded only once it is known to stay in the output.
func (o Options) matchesExpand(name string) bool {
	o.ExpandTracker = nil
	return o.shouldExpand(name)
}

// recordExpanded records the --expand patterns that the names of a symbol
// the output keeps match; an empty name matches nothing.
func (o Options) recordExpanded(names ...string) {
	if o.ExpandTracker == nil {
		return
	}
	for _, name := range names {
		if name != "" {
			o.shouldExpand(name)
		}
	}
}

// bareMemberName returns name without the leading "get " or "set " of an
// accessor and the "*" of a generator, or name itself.
func bareMemberName(name string) string {
	for _, prefix := range []string{"get ", "set "} {
		if rest, ok := strings.CutPrefix(name, prefix); ok {
			return rest
		}
	}
	return strings.TrimPrefix(name, "*")
}

// innerMemberName returns the text inside the brackets of a computed member
// name ("[Symbol.iterator]") or the quotes of a quoted one ("'quoted-key'"),
// or name itself.
func innerMemberName(name string) string {
	if len(name) < 2 {
		return name
	}
	first, last := name[0], name[len(name)-1]
	if (first == '[' && last == ']') || ((first == '\'' || first == '"') && last == first) {
		return strings.TrimSpace(name[1 : len(name)-1])
	}
	return name
}

// memberName returns name after its last "::" that is outside angle brackets
// ("Foo::longest<std::string>" gives "longest<std::string>"), or name itself.
func memberName(name string) string {
	depth := 0
	for i := len(name) - 1; i > 0; i-- {
		switch name[i] {
		case '>':
			depth++
		case '<':
			if depth > 0 {
				depth--
			}
		case ':':
			if depth == 0 && name[i-1] == ':' {
				return name[i+1:]
			}
		}
	}
	return name
}

// HasAnyOption returns true if any stripping option is enabled
func (o Options) HasAnyOption() bool {
	return o.RemovePublic || o.RemovePrivate || o.RemovePrivateOnly || o.RemoveProtectedOnly || o.RemoveInternalOnly ||
		o.RemoveImplementations || o.RemoveComments || o.RemoveImports ||
		o.RemoveDocstrings || o.RemoveAnnotations || o.RemoveFields || o.RemoveMethods
}

// Stripper removes specified elements from the IR based on options
type Stripper struct {
	options Options

	// inExpandedScope is true while traversing the children of a type
	// (class, struct, interface, enum) whose name matched an --expand
	// pattern, so all of its members keep their implementation. Saved/restored around each scope to
	// support nesting. Safe as instance state: a Stripper is created per file
	// and the traversal is synchronous.
	inExpandedScope bool

	// inNonPublicScope is true while traversing the children of a container
	// that is not public (see removedAsPublicMember). Saved/restored per scope.
	inNonPublicScope bool
}

// New creates a new stripper with the given options
func New(options Options) *Stripper {
	return &Stripper{
		options: options,
	}
}

// Visit implements the Visitor interface
func (s *Stripper) Visit(node ir.DistilledNode) ir.DistilledNode {
	if node == nil {
		return nil
	}

	// Process different node types
	switch n := node.(type) {
	case *ir.DistilledFile:
		return s.visitFile(n)

	case *ir.DistilledPackage:
		return s.visitPackage(n)

	case *ir.DistilledComment:
		// Always preserve API docblocks (containing @property, @method, etc.)
		if n.Extensions != nil && n.Extensions.PHP != nil && n.Extensions.PHP.IsAPIDocblock {
			return n
		}

		// Documentation follows --docstrings, other comments --comments
		if n.IsDoc() {
			// For docstrings, only remove if RemoveDocstrings is true
			if s.options.RemoveDocstrings {
				return nil
			}
		} else {
			// For regular comments, only remove if RemoveComments is true
			if s.options.RemoveComments {
				return nil
			}
		}

		return n

	case *ir.DistilledImport:
		if s.options.RemoveImports {
			return nil
		}
		return n

	case *ir.DistilledExport:
		// A re-export or export list is the module's public API, not a
		// dependency: --imports=0 keeps it, --public=0 removes it.
		if s.options.RemovePublic {
			return nil
		}
		// The whole expression of `export default` or `export =` is
		// implementation, like a variable's initializer.
		if s.options.RemoveImplementations && n.Implementation != "" {
			result := *n
			result.Implementation = ""
			return &result
		}
		return n

	case *ir.DistilledFunction:
		return s.visitFunction(n)

	case *ir.DistilledClass:
		return s.visitClass(n)

	case *ir.DistilledInterface:
		return s.visitInterface(n)

	case *ir.DistilledStruct:
		return s.visitStruct(n)

	case *ir.DistilledEnum:
		return s.visitEnum(n)

	case *ir.DistilledField:
		return s.visitField(n)

	case *ir.DistilledTypeAlias:
		return s.visitTypeAlias(n)

	case *ir.DistilledRawContent:
		// Raw content is always preserved
		return n

	default:
		// For other nodes, visit children
		return s.visitChildren(node)
	}
}

func (s *Stripper) visitFile(n *ir.DistilledFile) *ir.DistilledFile {
	result := *n
	result.Children = nil
	children := n.Children

	// Doc comments that open a file with no declaration after them (an import
	// comes next, or nothing) are the file's header and stay. When a
	// declaration comes next they are its doc, like any other run.
	head := 0
	for head < len(children) && isComment(children[head]) {
		head++
	}
	if head == len(children) || !isDeclaration(children[head]) {
		result.Children = s.visitComments(children[:head], true)
		children = children[head:]
	}
	result.Children = append(result.Children, s.visitChildList(children)...)

	return &result
}

// visitPackage strips the children of a package/namespace node. Without this,
// languages that nest their declarations inside a DistilledPackage (e.g. C#
// namespaces) fell through to visitChildren, which returned the subtree
// unchanged — so visibility and implementation filtering never applied to
// anything inside the namespace.
func (s *Stripper) visitPackage(n *ir.DistilledPackage) ir.DistilledNode {
	result := *n
	result.Children = s.visitChildList(n.Children)

	// A namespace block is dropped once all its members went. A childless
	// package clause (Go, Java) has nothing to lose and is kept.
	if len(n.Children) > 0 && s.publicContainerEmptied(ir.VisibilityPublic, result.Children) {
		return nil
	}

	return &result
}

func (s *Stripper) visitFunction(n *ir.DistilledFunction) ir.DistilledNode {
	// Check if methods should be removed entirely
	if s.options.RemoveMethods || s.removedAsPublicMember(n.Visibility) {
		return nil
	}

	// Check if should remove by visibility
	if s.shouldRemoveByVisibility(n.Name, n.Visibility) {
		return nil
	}

	// Copy every field, then change only what the options require
	result := *n

	// Strip implementation if requested, unless this symbol is explicitly
	// expanded via --expand: by its own name, by being inside a type whose
	// name matched, or by the type it is declared for outside that type (a
	// Go method's receiver).
	if s.options.RemoveImplementations && !s.options.shouldExpand(n.Name) && !s.inExpandedScope &&
		(n.DeclaredFor == "" || !s.options.shouldExpand(n.DeclaredFor)) {
		result.Implementation = ""
		result.DocOnlyBody = false
	}

	// Strip decorators/annotations if requested
	if s.options.RemoveAnnotations {
		result.Decorators = nil
	}

	// Functions don't have children in our IR

	return &result
}

func (s *Stripper) visitClass(n *ir.DistilledClass) ir.DistilledNode {
	// Check if should remove by visibility
	if s.shouldRemoveByVisibility(n.Name, n.Visibility) {
		return nil
	}

	// Copy every field, then change only what the options require
	result := *n
	defer s.enterContainer(n.Visibility)()
	var expanded bool
	// A Rust impl block also expands by the type it is declared for.
	result.Children, expanded = s.visitTypeMembers(n.Children, n.Name, n.DeclaredFor)

	if s.publicContainerEmptied(n.Visibility, result.Children) {
		return nil
	}
	if expanded {
		s.options.recordExpanded(n.Name, n.DeclaredFor)
	}

	// Strip decorators/annotations if requested
	if s.options.RemoveAnnotations {
		result.Decorators = nil
	}

	return &result
}

func (s *Stripper) visitInterface(n *ir.DistilledInterface) ir.DistilledNode {
	// Check if should remove by visibility
	if s.shouldRemoveByVisibility(n.Name, n.Visibility) {
		return nil
	}

	// Copy every field, then change only what the options require
	result := *n
	defer s.enterContainer(n.Visibility)()
	var expanded bool
	result.Children, expanded = s.visitTypeMembers(n.Children, n.Name)

	if s.publicContainerEmptied(n.Visibility, result.Children) {
		return nil
	}
	if expanded {
		s.options.recordExpanded(n.Name)
	}

	return &result
}

func (s *Stripper) visitStruct(n *ir.DistilledStruct) ir.DistilledNode {
	// Check if should remove by visibility
	if s.shouldRemoveByVisibility(n.Name, n.Visibility) {
		return nil
	}

	// Copy every field, then change only what the options require
	result := *n
	defer s.enterContainer(n.Visibility)()
	var expanded bool
	result.Children, expanded = s.visitTypeMembers(n.Children, n.Name)

	if s.publicContainerEmptied(n.Visibility, result.Children) {
		return nil
	}
	if expanded {
		s.options.recordExpanded(n.Name)
	}

	return &result
}

func (s *Stripper) visitEnum(n *ir.DistilledEnum) ir.DistilledNode {
	// Check if should remove by visibility
	if s.shouldRemoveByVisibility(n.Name, n.Visibility) {
		return nil
	}

	// Copy every field, then change only what the options require
	result := *n
	defer s.enterContainer(n.Visibility)()
	var expanded bool
	result.Children, expanded = s.visitTypeMembers(n.Children, n.Name)

	if s.publicContainerEmptied(n.Visibility, result.Children) {
		return nil
	}
	if expanded {
		s.options.recordExpanded(n.Name)
	}

	return &result
}

// visitTypeMembers visits the members of a class, struct, interface or enum.
// When one of its names (its own; for a Rust impl block also the type it is
// declared for) matches an --expand pattern, every member keeps its
// implementation (a method's body, an interface's default method, an enum
// constant's body), as if each were named. It reports whether a name
// matched; the caller records the pattern once the type is known to stay.
func (s *Stripper) visitTypeMembers(children []ir.DistilledNode, names ...string) ([]ir.DistilledNode, bool) {
	expanded := false
	for _, name := range names {
		if name != "" && s.options.matchesExpand(name) {
			expanded = true
		}
	}
	prevExpandedScope := s.inExpandedScope
	if expanded {
		s.inExpandedScope = true
	}
	visited := s.visitChildList(children)
	s.inExpandedScope = prevExpandedScope
	return visited, expanded
}

func (s *Stripper) visitField(n *ir.DistilledField) ir.DistilledNode {
	// Check if fields should be removed entirely
	if s.options.RemoveFields || s.removedAsPublicMember(n.Visibility) {
		return nil
	}

	// Check if should remove by visibility
	if s.shouldRemoveByVisibility(n.Name, n.Visibility) {
		return nil
	}

	// Copy every field, then change only what the options require.
	// Enum case values are always kept: they are API, not implementation.
	// The full initializer of a variable is implementation.
	result := *n
	if s.options.RemoveAnnotations {
		result.Decorators = nil
	}
	if s.options.RemoveImplementations && !s.options.shouldExpand(n.Name) && !s.inExpandedScope {
		result.Implementation = ""
	}
	return &result
}

func (s *Stripper) visitTypeAlias(n *ir.DistilledTypeAlias) ir.DistilledNode {
	if s.removedAsPublicMember(n.Visibility) {
		return nil
	}
	// Check if should remove by visibility
	if s.shouldRemoveByVisibility(n.Name, n.Visibility) {
		return nil
	}

	// A type alias has no body to keep, but the output shows it: a pattern
	// naming it matched.
	s.options.recordExpanded(n.Name)

	// Copy every field
	result := *n
	return &result
}

func (s *Stripper) visitChildren(node ir.DistilledNode) ir.DistilledNode {
	// For unknown node types, just return as-is
	// In a real implementation, we'd need to handle all node types
	return node
}

// removedAsPublicMember reports whether RemovePublic drops a leaf member
// (function, field, type alias) of this visibility.
// Members of a non-public type are only as visible as the type (enum
// constants and interface methods are tagged public), so the rule is off there.
func (s *Stripper) removedAsPublicMember(visibility ir.Visibility) bool {
	return s.options.RemovePublic && !s.inNonPublicScope && isPublicVisibility(visibility)
}

// enterContainer marks the children of a non-public container and returns the
// function that restores the previous scope.
func (s *Stripper) enterContainer(visibility ir.Visibility) func() {
	prev := s.inNonPublicScope
	if visibility != "" && !isPublicVisibility(visibility) {
		s.inNonPublicScope = true
	}
	return func() { s.inNonPublicScope = prev }
}

// publicContainerEmptied reports whether a public container (class, interface,
// struct, enum, package) has to go under RemovePublic: it is public itself and
// none of its visited children survived. Comments and imports do not count as
// surviving members.
func (s *Stripper) publicContainerEmptied(visibility ir.Visibility, visitedChildren []ir.DistilledNode) bool {
	if !s.options.RemovePublic || !isPublicVisibility(visibility) {
		return false
	}
	for _, child := range visitedChildren {
		switch child.(type) {
		case *ir.DistilledComment, *ir.DistilledImport:
			continue
		}
		return false
	}
	return true
}

func isPublicVisibility(v ir.Visibility) bool {
	return v == ir.VisibilityPublic || v == ir.VisibilityOpen
}

// RemovesVisibility reports whether the options remove a declaration of this
// explicit visibility because of it. A language processor asks it before
// stripping to remove what stands or falls with a declaration, such as the
// impl blocks of a Rust type (internal/language/rust/impls.go).
func (s *Stripper) RemovesVisibility(visibility ir.Visibility) bool {
	return s.shouldRemoveByVisibility("", visibility)
}

// shouldRemoveByVisibility checks if a node should be removed based on visibility settings
func (s *Stripper) shouldRemoveByVisibility(name string, visibility ir.Visibility) bool {
	// Check specific visibility removal options first
	if s.options.RemovePrivateOnly || s.options.RemoveProtectedOnly || s.options.RemoveInternalOnly {
		switch visibility {
		case ir.VisibilityPrivate, ir.VisibilityFilePrivate:
			// Remove if private-only flag is set
			return s.options.RemovePrivateOnly
		case ir.VisibilityInternal, ir.VisibilityPackage:
			// Remove if internal-only flag is set
			return s.options.RemoveInternalOnly
		case ir.VisibilityProtected:
			// Remove if protected-only flag is set
			return s.options.RemoveProtectedOnly
		case ir.VisibilityProtectedInternal:
			// C# combined modifier: shown when either word's flag shows it
			// (docs/user/COMMAND-LINE-OPTIONS.md, visibility section).
			return s.options.RemoveProtectedOnly && s.options.RemoveInternalOnly
		case ir.VisibilityPrivateProtected:
			return s.options.RemovePrivateOnly && s.options.RemoveProtectedOnly
		case ir.VisibilityPublic, ir.VisibilityOpen:
			return false
		default:
			// For implicit visibility, check language conventions
			if strings.HasPrefix(name, "_") && s.options.RemovePrivateOnly {
				return true
			}
			// Go convention: lowercase = package-private (internal)
			if len(name) > 0 && name[0] >= 'a' && name[0] <= 'z' && s.options.RemoveInternalOnly {
				// This should be handled by the language processor setting proper visibility
				// but we keep it as a fallback
				return false // Let the language processor handle this
			}
			return false
		}
	}

	// Legacy behavior: RemovePrivate removes both private and protected
	if s.options.RemovePrivate {
		switch visibility {
		case ir.VisibilityPrivate, ir.VisibilityProtected, ir.VisibilityInternal,
			ir.VisibilityFilePrivate, ir.VisibilityPackage, ir.VisibilityProtectedInternal,
			ir.VisibilityPrivateProtected:
			return true
		case ir.VisibilityPublic, ir.VisibilityOpen:
			return false
		}

		// If no explicit visibility, use language conventions
		if strings.HasPrefix(name, "_") {
			return true
		}
	}

	// Default to not removing
	return false
}

// visitChildList visits a container's children in order. A run of doc
// comments belongs to the next non-comment sibling and is kept only when that
// sibling is a declaration that survives, so the doc of a removed member never
// appears to document the next one. The comments of any kind directly above a
// removed declaration go with it too (commentsAbove). Other comments, inner
// docs included, are kept or removed on their own; the comments waiting for
// their sibling keep their order.
func (s *Stripper) visitChildList(children []ir.DistilledNode) []ir.DistilledNode {
	var out, pending []ir.DistilledNode
	prevEnd := 0
	for _, child := range children {
		if isComment(child) {
			pending = append(pending, child)
			continue
		}
		visited := child.Accept(s)
		comments := pending
		if visited == nil && isDeclaration(child) {
			comments = comments[:len(comments)-commentsAbove(comments, child, prevEnd)]
		}
		out = append(out, s.visitComments(comments, visited != nil && isDeclaration(child))...)
		pending = pending[:0]
		prevEnd = child.GetLocation().EndLine
		if visited != nil {
			out = append(out, visited)
		}
	}
	return append(out, s.visitComments(pending, false)...)
}

// commentsAbove returns how many comments at the end of comments sit directly
// above the declaration decl by their IR line numbers: the last one ends on
// the line before decl starts, each one before it on the line before the start
// of the one after it, with no blank line between. Doc comments that lie
// inside decl's lines right before it in the list (a Python docstring, which
// the parser puts before its function) are part of the run. The run stops at
// a comment without line information (no evidence it is next to the
// declaration), at a comment that follows its own rules (an inner doc, a PHP
// API docblock) and at a comment that starts on prevEnd, the line where the
// previous sibling ends (a comment after that sibling's code belongs to it).
func commentsAbove(comments []ir.DistilledNode, decl ir.DistilledNode, prevEnd int) int {
	span := decl.GetLocation()
	below := span.StartLine
	n := 0
	for i := len(comments) - 1; i >= 0 && below > 0; i-- {
		c := comments[i].(*ir.DistilledComment)
		loc := c.GetLocation()
		if loc.StartLine <= 0 || loc.EndLine < loc.StartLine || keptOnItsOwn(c) {
			break
		}
		inside := below == span.StartLine && loc.StartLine >= span.StartLine && loc.EndLine <= span.EndLine
		if !inside {
			if loc.EndLine+1 != below || loc.StartLine == prevEnd {
				break
			}
			below = loc.StartLine
		}
		n++
	}
	return n
}

// visitComments visits comments in order. Doc comments are dropped unless
// keepDocs is set; the other comments follow their own rules in Visit.
func (s *Stripper) visitComments(comments []ir.DistilledNode, keepDocs bool) []ir.DistilledNode {
	var out []ir.DistilledNode
	for _, comment := range comments {
		if !keepDocs && isDocComment(comment) {
			continue
		}
		if visited := comment.Accept(s); visited != nil {
			out = append(out, visited)
		}
	}
	return out
}

func isComment(node ir.DistilledNode) bool {
	_, ok := node.(*ir.DistilledComment)
	return ok
}

// isDocComment reports whether a node is a doc comment that documents the
// declaration after it. An inner doc (Rust //!) documents its enclosing
// container instead, and a PHP API docblock is always kept (see Visit); both
// follow only their own rules.
func isDocComment(node ir.DistilledNode) bool {
	c, ok := node.(*ir.DistilledComment)
	if !ok || keptOnItsOwn(c) {
		return false
	}
	return c.IsDoc()
}

// keptOnItsOwn reports whether a comment follows only its own rules, whatever
// happens to the declaration after it: an inner doc or a PHP API docblock.
func keptOnItsOwn(c *ir.DistilledComment) bool {
	return c.Inner || (c.Extensions != nil && c.Extensions.PHP != nil && c.Extensions.PHP.IsAPIDocblock)
}

// isDeclaration reports whether a node is a declaration a doc comment can
// document. A package clause or namespace counts: its doc stays with it and
// goes when the namespace is removed. So does a JavaScript or TypeScript
// export statement (a re-export documented in a barrel file).
func isDeclaration(node ir.DistilledNode) bool {
	switch node.(type) {
	case *ir.DistilledFunction, *ir.DistilledField, *ir.DistilledClass, *ir.DistilledInterface,
		*ir.DistilledStruct, *ir.DistilledEnum, *ir.DistilledTypeAlias, *ir.DistilledPackage,
		*ir.DistilledExport:
		return true
	}
	return false
}
