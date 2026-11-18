// Package esutil holds what the JavaScript and TypeScript processors read the
// same way from their tree-sitter trees: export statements that declare
// nothing (re-exports, export lists, `export default <expression>`) and the
// signature text of an expression with its function bodies left out. The two
// grammars share these node types.
package esutil

import (
	"bytes"
	"strings"
	"unicode/utf8"

	"github.com/janreges/ai-distiller/internal/ir"
	sitter "github.com/tree-sitter/go-tree-sitter"
)

// MaxValueLen is the longest value, in characters, printed as written: the
// initializer of a variable or class field, or the expression of `export
// default` or `export =`, that is not a function (Value). It also caps a
// joined value and a placeholder (Placeholder).
const MaxValueLen = 80

// MaxShapeLen bounds the shape form of an object literal (Value), in
// characters: the members that would make it longer read a final `...`.
const MaxShapeLen = 400

// MaxScalarLen is the longest scalar value, in characters, that the shape
// of an object literal keeps as written (shortScalar).
const MaxScalarLen = 30

// Initializer returns how the initializer of a variable or class field, or
// the expression of `export default` or `export =`, prints by default, and
// the initializer as written when that differs, which prints with
// --implementation=1. A function, also in parentheses or with `as T`,
// `satisfies T` or `!` (`(async (ctx) => {...}) satisfies Handler`), or a
// call that takes one (`forwardRef((props, ref) => {...})`), prints its
// Signature, without the bodies in braces; any other value prints its Value.
func Initializer(node *sitter.Node, source []byte) (value, whole string) {
	if IsFunction(unwrap(node)) || TakesFunction(node) {
		value = Signature(node, source)
	} else {
		value, _ = Value(node, source)
	}
	if w := text(node, source); w != value {
		whole = w
	}
	return value, whole
}

// Value returns how a value that is not a function prints, and whether that
// differs from the value as written:
//
//   - as written, when it is on one line and at most MaxValueLen long;
//   - joined on one line, when its line breaks are only layout (it holds no
//     comment, and no string, template or other literal whose content holds
//     a line break; JSX text joins by JSX's own rule, jsxText) and the
//     joined value is at most MaxValueLen long: first
//     with the bodies of the functions in it as written (keepAll), then,
//     when that is too long, with only those written on one line
//     (keepOneLine), then with none (keepNone). A body in braces that spans
//     lines is always left out, and a class body that spans lines reads
//     {...} (`class {...}`): only a line break may separate their
//     statements and members, and joining them would change what they say
//     (`return\n x` returns nothing). An arrow function whose body is an
//     expression has no statements and joins whole, also over several
//     lines. A left-out body of an arrow function or function expression
//     reads {...} after its arrow or parameters, as in a Signature
//     (`setToken: _token => {...}`, `(() => {...})()`, `function () {...}`;
//     an expression body reads ...), a method's is left out
//     (`{ get value() }`);
//   - an object literal with a named member (also inside `as const` or
//     `satisfies T`), its shape: its members in source order on one line,
//     each value left out by its kind, a short scalar kept (objectShape),
//     at most MaxShapeLen characters long with the `as T` or `satisfies T`
//     after it;
//   - else its Placeholder.
//
// The work is linear in the size of the value: joining stops as soon as the
// result is longer than MaxValueLen, only a value whose joined form fits
// is checked for comments and literals, and the shape stops at MaxShapeLen.
func Value(node *sitter.Node, source []byte) (string, bool) {
	raw := source[node.StartByte():node.EndByte()]
	if len(raw) <= capBytes && bytes.IndexByte(raw, '\n') < 0 && fitsCap(raw) {
		return string(raw), false
	}
	for _, keep := range []keepBodies{keepAll, keepOneLine, keepNone} {
		if j, ok := joined(node, source, keep); ok {
			if layoutOnly(node, source) {
				return j, true
			}
			break // the same comment or literal is in the other form too
		}
	}
	if s, ok := shape(node, source, MaxShapeLen); ok {
		return s, true
	}
	return Placeholder(node, source), true
}

// shape returns the shape of an object literal (objectShape), at most bound
// characters long, also of one inside `as T` or `satisfies T`, which stays
// after it when it is at most MaxValueLen long and counts toward bound
// (`{ home: {...}, auth: {...} } as const`), and false for any other value
// or an object literal without a named member.
func shape(node *sitter.Node, source []byte, bound int) (string, bool) {
	switch node.Kind() {
	case "object":
		return objectShape(node, source, bound)
	case "as_expression", "satisfies_expression":
		inner := node.NamedChild(0)
		if inner == nil {
			return "", false
		}
		tail := strings.Join(strings.Fields(string(source[inner.EndByte():node.EndByte()])), " ")
		if tail == "" || width(tail) > MaxValueLen {
			tail = ""
		} else {
			bound -= 1 + width(tail)
		}
		s, ok := shape(inner, source, bound)
		if !ok {
			return "", false
		}
		if tail != "" {
			s += " " + tail
		}
		return s, true
	}
	return "", false
}

// objectShape returns an object literal's members in source order on one
// line, each value left out by its kind:
//
//	del: url => superagent.del(url)      del: url => ...
//	save: (user) => { ... }              save: (user) => {...}
//	current() { ... }                    current()
//	title: 'Bulletproof React'           title: 'Bulletproof React'
//	description: '<over 30 characters>'  description: ...
//	home: { path: '/' }                  home: {...}
//	store: configureStore({ ... })       store: configureStore(...)
//	a, ...rest                           a, ...rest (as written)
//	...makeDefaults({ ... })             ...makeDefaults(...)
//	...(cond && { ... })                 ...(...)
//
// A function keeps its signature with its body left out, as in a
// Signature; a short scalar value prints as written (shortScalar), any other
// value reads its Placeholder; a shorthand member or a spread of a short
// value prints as written, a longer spread by its kind (spreadArg).
// Comments are left out. Once a member would make the shape longer than
// bound characters, it and the members after it read a final `...`. It
// returns false when no member has a name: the literal holds only spreads or
// computed keys (`[k]: v`), or no member fits.
func objectShape(node *sitter.Node, source []byte, bound int) (string, bool) {
	// The members, read with a cursor (a step each) and only as far as the
	// shape goes: a member is printed once it is known whether one follows.
	cursor := node.Walk()
	defer cursor.Close()
	more := cursor.GotoFirstChild()
	next := func() *sitter.Node {
		for ; more; more = cursor.GotoNextSibling() {
			if n := cursor.Node(); n.IsNamed() && n.Kind() != "comment" {
				more = cursor.GotoNextSibling()
				return n
			}
		}
		return nil
	}
	var b strings.Builder
	b.WriteString("{ ")
	w, n, named := 2, 0, false
	for m, after := next(), (*sitter.Node)(nil); m != nil; m = after {
		after = next()
		part, ok := memberShape(m, source)
		sep := ""
		if n > 0 {
			sep = ", "
		}
		// Room for the closing ` }`, and for `, ...` when more follow.
		rest := 2
		if after != nil {
			rest = 7
		}
		pw := width(sep + part)
		if !ok || w+pw+rest > bound {
			if n == 0 {
				return "", false
			}
			b.WriteString(", ...")
			break
		}
		b.WriteString(sep + part)
		w += pw
		n++
		named = named || hasName(m)
	}
	if !named {
		return "", false
	}
	b.WriteString(" }")
	return b.String(), true
}

// memberShape returns how a member of an object literal reads in its shape
// (objectShape), and false when that is longer than MaxShapeLen.
func memberShape(m *sitter.Node, source []byte) (string, bool) {
	oneLine := func(n *sitter.Node) (string, bool) {
		s := &signer{source: source, prevEnd: n.StartByte(), limit: 4 * MaxShapeLen}
		s.walk(n)
		return s.b.String(), !s.over && width(s.b.String()) <= MaxShapeLen
	}
	switch m.Kind() {
	case "pair":
		key, value := m.ChildByFieldName("key"), m.ChildByFieldName("value")
		if key == nil || value == nil {
			return oneLine(m)
		}
		k, ok := oneLine(key)
		if !ok {
			return "", false
		}
		if IsFunction(unwrap(value)) { // also `((a) => a) as F`
			v, ok := oneLine(value)
			return k + ": " + v, ok
		}
		if v, ok := shortScalar(value, source); ok {
			return k + ": " + v, true
		}
		return k + ": " + Placeholder(value, source), true
	case "method_definition":
		return oneLine(m) // its body is left out: `current()`, `get value()`
	case "spread_element":
		arg := m.NamedChild(0)
		if arg == nil {
			return oneLine(m)
		}
		if raw := source[arg.StartByte():arg.EndByte()]; len(raw) <= capBytes && bytes.IndexByte(raw, '\n') < 0 && fitsCap(raw) {
			return "..." + string(raw), true
		}
		return "..." + spreadArg(arg, source), true
	}
	return oneLine(m) // a shorthand member: as written
}

// spreadArg returns how the argument of a spread that does not fit as
// written reads in an object literal's shape: a name or member chain on one
// line (callChain), else its Placeholder (`{...}`, `[...]`,
// `makeDefaults(...)`, `new Map(...)`), and `(...)` for any other
// expression, so the spread reads `...(...)`, never `......`.
func spreadArg(arg *sitter.Node, source []byte) string {
	if k := arg.Kind(); k == "identifier" || k == "member_expression" {
		if chain, ok := callChain(arg, source); ok {
			return chain
		}
	}
	if p := Placeholder(arg, source); !strings.HasPrefix(p, "...") {
		return p
	}
	return "(...)"
}

// shortScalar returns value as written when it is a short scalar, on one
// line and at most MaxScalarLen characters long: a string, a template
// literal without substitutions, a number (`-1` too), `true`, `false`,
// `null`, `undefined`, a name or a plain member chain (`a.b.c`, no `?.` or
// `[k]`), each also followed by `as T` (`"z.object" as const`). It returns
// false for any other value.
func shortScalar(value *sitter.Node, source []byte) (string, bool) {
	raw := source[value.StartByte():value.EndByte()]
	if len(raw) > 4*MaxScalarLen || bytes.IndexByte(raw, '\n') >= 0 || !isScalar(value) {
		return "", false
	}
	s := &signer{source: source, prevEnd: value.StartByte()}
	s.walk(value) // drops a comment
	if width(s.b.String()) > MaxScalarLen {
		return "", false
	}
	return s.b.String(), true
}

// isScalar reports whether node is a scalar for shortScalar.
func isScalar(node *sitter.Node) bool {
	switch node.Kind() {
	case "string", "number", "true", "false", "null", "undefined", "identifier":
		return true
	case "template_string":
		for i := uint(0); i < node.NamedChildCount(); i++ {
			if node.NamedChild(i).Kind() == "template_substitution" {
				return false
			}
		}
		return true
	case "unary_expression":
		op, arg := node.Child(0), node.ChildByFieldName("argument")
		return op != nil && (op.Kind() == "-" || op.Kind() == "+") && arg != nil && arg.Kind() == "number"
	case "member_expression":
		object, property := node.ChildByFieldName("object"), node.ChildByFieldName("property")
		if object == nil || property == nil || property.Kind() != "property_identifier" || node.ChildByFieldName("optional_chain") != nil {
			return false
		}
		return object.Kind() == "identifier" || object.Kind() == "this" || (object.Kind() == "member_expression" && isScalar(object))
	case "as_expression":
		inner := node.NamedChild(0)
		return inner != nil && isScalar(inner)
	}
	return false
}

// hasName reports whether m, a member of an object literal, has a name: a
// key or method name that is not computed, or a shorthand member.
func hasName(m *sitter.Node) bool {
	switch m.Kind() {
	case "pair":
		key := m.ChildByFieldName("key")
		return key != nil && key.Kind() != "computed_property_name"
	case "method_definition":
		name := m.ChildByFieldName("name")
		return name != nil && name.Kind() != "computed_property_name"
	case "shorthand_property_identifier":
		return true
	}
	return false
}

// capBytes is the length in bytes past which a value is over the cap for
// sure, as a character takes at most 4 bytes in UTF-8; joining stops there.
const capBytes = 4 * MaxValueLen

// fitsCap reports whether text is at most MaxValueLen characters long.
func fitsCap(text []byte) bool {
	return utf8.RuneCount(text) <= MaxValueLen
}

// width returns the length of s in characters.
func width(s string) int {
	return utf8.RuneCountInString(s)
}

// layoutOnly reports whether every line break in node is layout: node holds
// no comment, and no string, template, regex or other token whose own text
// holds a line break (a template's substitutions count as its text). The
// line breaks of JSX text are layout: JSX joins its lines (jsxText).
func layoutOnly(node *sitter.Node, source []byte) bool {
	switch node.Kind() {
	case "comment", "html_comment":
		return false
	case "string", "template_string", "regex":
		return bytes.IndexByte(source[node.StartByte():node.EndByte()], '\n') < 0
	case "jsx_text":
		return true
	}
	if node.ChildCount() == 0 {
		return bytes.IndexByte(source[node.StartByte():node.EndByte()], '\n') < 0
	}
	for i := uint(0); i < node.ChildCount(); i++ {
		if child := node.Child(i); child != nil && !layoutOnly(child, source) {
			return false
		}
	}
	return true
}

// keepBodies says which bodies of the functions in a value its joined form
// keeps as written.
type keepBodies int

const (
	keepNone    keepBodies = iota // none: they are left out
	keepOneLine                   // those written on one line
	keepAll                       // those, and an arrow function's expression body over several lines
)

// joined returns node on one line, as Signature writes it, with the bodies
// of the functions in it that keep says kept as written, and false when
// that is longer than MaxValueLen: writing stops there.
func joined(node *sitter.Node, source []byte, keep keepBodies) (string, bool) {
	s := &signer{source: source, prevEnd: node.StartByte(), keepBodies: keep, limit: capBytes}
	s.walk(node)
	if s.over || !fitsCap(s.b.Bytes()) {
		return "", false
	}
	return s.b.String(), true
}

// overCap reports whether the Signature of node is longer than MaxValueLen;
// writing it stops as soon as it is.
func overCap(node *sitter.Node, source []byte) bool {
	s := &signer{source: source, prevEnd: node.StartByte(), elideObjects: TakesFunction(node), limit: capBytes}
	s.walk(node)
	return s.over || !fitsCap(s.b.Bytes())
}

// Placeholder returns what a value that Value cannot print on one line within
// MaxValueLen prints instead of itself, so the reader still sees that there
// is a value and of which kind:
//
//	{ a: 1, ... }                  {...}
//	[ 1, 2, ... ]                  [...]
//	{ ... } as const               {...} as const (a short `as T` or `satisfies T` stays)
//	configureStore({ ... })        configureStore(...)
//	z.object({ ... }).strict()     z.object(...).strict()
//	new Map([ ... ])               new Map(...)
//	styled.div`...`                styled.div`...`
//	anything else                  ...
//
// A call or `new` keeps its callee as written when that is on one line and
// the placeholder fits MaxValueLen (`connect(mapState)(...)`), else as a
// chain of names, member accesses and calls in which every argument list
// that is not empty reads (...). A placeholder longer than MaxValueLen is
// "..." too.
func Placeholder(node *sitter.Node, source []byte) string {
	if p := placeholder(node, source); p != "" && width(p) <= MaxValueLen {
		return p
	}
	return "..."
}

func placeholder(node *sitter.Node, source []byte) string {
	switch node.Kind() {
	case "object":
		return "{...}"
	case "array":
		return "[...]"
	case "call_expression", "new_expression":
		// The callee as written when it is on one line and short enough,
		// else as a chain whose calls all read (...).
		if args := node.ChildByFieldName("arguments"); args != nil {
			callee := string(source[node.StartByte():args.StartByte()])
			argsText, _ := callChain(args, source)
			if p := callee + argsText; !strings.Contains(callee, "\n") && width(p) <= MaxValueLen {
				return p
			}
		}
		chain, _ := callChain(node, source)
		return chain
	case "as_expression", "satisfies_expression":
		inner := node.NamedChild(0)
		if inner == nil {
			return ""
		}
		p := Placeholder(inner, source)
		tail := strings.TrimSpace(string(source[inner.EndByte():node.EndByte()]))
		if !strings.Contains(tail, "\n") && width(p)+1+width(tail) <= MaxValueLen {
			return p + " " + tail
		}
		return p
	}
	return ""
}

// callChain returns the one-line text of a call, `new` or callee chain with
// every argument list that is not empty read as (...) and a template
// argument as `...`, and false when the chain holds anything but names,
// member accesses, calls, `new`, `!` and type arguments.
func callChain(node *sitter.Node, source []byte) (string, bool) {
	switch node.Kind() {
	case "identifier", "property_identifier", "private_property_identifier", "this", "super":
		return text(node, source), true
	case "type_arguments":
		return Signature(node, source), true
	case "template_string":
		return "`...`", true
	case "arguments":
		for i := uint(0); i < node.NamedChildCount(); i++ {
			if node.NamedChild(i).Kind() != "comment" {
				return "(...)", true
			}
		}
		return "()", true
	case "member_expression", "call_expression", "new_expression", "non_null_expression",
		"instantiation_expression", "optional_chain":
	default:
		return "", false
	}
	var b strings.Builder
	for i := uint(0); i < node.ChildCount(); i++ {
		child := node.Child(i)
		switch {
		case child == nil || child.Kind() == "comment":
		case !child.IsNamed():
			b.WriteString(text(child, source)) // . ?. ! new
			if child.Kind() == "new" {
				b.WriteString(" ")
			}
		default:
			s, ok := callChain(child, source)
			if !ok {
				return "", false
			}
			b.WriteString(s)
		}
	}
	return b.String(), true
}

// IsFunction reports whether node is a function expression: an arrow
// function, a function expression or a generator function.
func IsFunction(node *sitter.Node) bool {
	if node == nil {
		return false
	}
	switch node.Kind() {
	case "arrow_function", "function_expression", "function", "generator_function":
		return true
	}
	return false
}

// unwrap returns the expression inside `(x)`, `x as T`, `x satisfies T`
// and `x!`.
func unwrap(node *sitter.Node) *sitter.Node {
	for node != nil {
		switch node.Kind() {
		case "parenthesized_expression", "as_expression", "satisfies_expression", "non_null_expression":
			node = node.NamedChild(0)
		default:
			return node
		}
	}
	return node
}

// ContainsJSX reports whether the tree under node holds JSX: an element, a
// self-closing element or a fragment.
func ContainsJSX(node *sitter.Node) bool {
	cursor := node.Walk()
	defer cursor.Close()
	for {
		if strings.HasPrefix(cursor.Node().Kind(), "jsx_") {
			return true
		}
		if cursor.GotoFirstChild() || cursor.GotoNextSibling() {
			continue
		}
		for !cursor.GotoNextSibling() {
			if !cursor.GotoParent() {
				return false
			}
		}
	}
}

// DeclarationModifier returns the modifier for the keyword of a
// `lexical_declaration` or `variable_declaration`: `final` for `const`,
// `let` for `let`, `var` for `var`, or "" for any other keyword.
func DeclarationModifier(node *sitter.Node) ir.Modifier {
	if node == nil {
		return ""
	}
	if node.Kind() == "variable_declaration" {
		return ir.ModifierVar
	}
	for i := uint(0); i < node.ChildCount(); i++ {
		switch node.Child(i).Kind() {
		case "const":
			return ir.ModifierFinal
		case "let":
			return ir.ModifierLet
		}
	}
	return ""
}

// TakesFunction reports whether node is a call or `new` that passes a
// function as an argument, directly or in a call it is chained to:
// `forwardRef((p, r) => ...)`, `memo(function List() {...})`,
// `connect(map)(function X() {...})`, `useCallback(() => ..., [])`,
// `new Pool(() => ...)`. A call written in parentheses or with `as`,
// `satisfies` or `!` counts too.
func TakesFunction(node *sitter.Node) bool {
	node = unwrap(node)
	for node != nil && (node.Kind() == "call_expression" || node.Kind() == "new_expression") {
		if args := node.ChildByFieldName("arguments"); args != nil {
			for i := uint(0); i < args.NamedChildCount(); i++ {
				if IsFunction(unwrap(args.NamedChild(i))) {
					return true
				}
			}
		}
		if node.Kind() == "new_expression" {
			return false
		}
		node = unwrap(node.ChildByFieldName("function"))
	}
	return false
}

// bodyStart returns the byte where the body of a function-like node starts
// to be left out, and whether node is one: after the return type, else the
// parameters, of an arrow function (its `=>` goes too), a function or
// generator expression, or a method of an object literal or class
// expression.
func bodyStart(node *sitter.Node) (uint, bool) {
	switch node.Kind() {
	case "arrow_function", "function_expression", "function", "generator_function", "method_definition":
	default:
		return 0, false
	}
	if node.ChildByFieldName("body") == nil {
		return 0, false
	}
	for _, field := range []string{"return_type", "parameters", "parameter"} {
		if c := node.ChildByFieldName(field); c != nil {
			return c.EndByte(), true
		}
	}
	return 0, false
}

// OneLine returns node as written when it is on one line, else joined on one
// line as Signature writes it: a computed name over several lines,
// `[\n  Symbol.for("k")\n]`, reads `[Symbol.for("k")]`.
func OneLine(node *sitter.Node, source []byte) string {
	if raw := source[node.StartByte():node.EndByte()]; bytes.IndexByte(raw, '\n') < 0 {
		return string(raw)
	}
	return Signature(node, source)
}

// Signature returns the source text of node, an expression, as written but
// with the body in braces of every function in it left out. An arrow
// function or function expression keeps everything before its body, its
// arrow or keyword too, and its body reads {...} ({} when it is empty), so
// it still reads as a function: `(e) => {...}`,
// `async function named(x) {...}`. A method keeps its signature without the
// body (`get value()`). An arrow function's expression body has no
// statements and follows the rule of a joined Value: it is kept, joined on
// one line, while the signature fits MaxValueLen (first every one, then
// those written on one line), else it reads ... (`(Story) => ...`). A class
// body that spans lines reads {...}. Comments are left out, and whitespace
// that holds a line break becomes one space (none after `(`, `[` or `<`,
// before `)`, `]`, `>`, `,`, `;` or the `.` or `?.` of a member access, or
// between the children of a JSX element, and a trailing comma before a
// closing bracket goes, unless it follows a hole: `[1,,]`), so the result
// is one line. JSX text that spans lines is joined by JSX's own rule
// (jsxText): `<p>\n  No items\n</p>` reads `<p>No items</p>`.
// Strings and template literals are kept verbatim, except one that spans
// lines: it reads three dots between its own quote characters, so the
// signature stays on one line; any other token that spans lines reads ... .
// In the signature of a call that takes a
// function (TakesFunction), an object literal passed to a call, at any
// depth, reads `{...}` when its own signature is longer than MaxValueLen.
//
//	forwardRef<B, P>(({ a = 1, ...rest }, ref) => { ... })
//	  -> forwardRef<B, P>(({ a = 1, ...rest }, ref) => {...})
//	core.$constructor("ZodType", (inst, def) => { ... }, { check(...chks) { ... }, ... })
//	  -> core.$constructor("ZodType", (inst, def) => {...}, {...})
//	(e) => e.key   -> (e) => e.key
func Signature(node *sitter.Node, source []byte) string {
	elide := TakesFunction(node)
	for _, keep := range []keepBodies{keepAll, keepOneLine} {
		s := &signer{source: source, prevEnd: node.StartByte(), elideObjects: elide,
			keepBodies: keep, noBraces: true, limit: capBytes}
		s.walk(node)
		if !s.over && fitsCap(s.b.Bytes()) {
			return s.b.String()
		}
	}
	s := &signer{source: source, prevEnd: node.StartByte(), elideObjects: elide}
	s.walk(node)
	return s.b.String()
}

type signer struct {
	source  []byte
	b       bytes.Buffer
	prevEnd uint // end of the last byte consumed
	broken  bool // a line break, comment or left-out body since the last token
	// elideObjects: an object literal argument longer than MaxValueLen
	// reads {...}.
	elideObjects bool
	// keepBodies: which function bodies are written, not left out (joined).
	keepBodies keepBodies
	// noBraces: of those, only expression bodies (Signature); a body in
	// braces is always left out.
	noBraces bool
	// tight: a line break before the next token is no whitespace at all,
	// as between the children of a JSX element.
	tight bool
	// limit, when not 0, is the length past which writing stops and over
	// is set: the caller only wants to know that the result is too long.
	limit int
	over  bool
}

func (s *signer) walk(node *sitter.Node) {
	if s.over {
		return
	}
	switch node.Kind() {
	case "comment":
		s.skip(node.StartByte(), node.EndByte())
		return
	case "string", "template_string":
		start, end := node.StartByte(), node.EndByte()
		if text := string(s.source[start:end]); strings.Contains(text, "\n") {
			quote := text[:1]
			s.emit(quote+"..."+quote, start, end)
			return
		}
		s.token(start, end)
		return
	case "regex":
		s.token(node.StartByte(), node.EndByte())
		return
	case "jsx_text":
		start, end := node.StartByte(), node.EndByte()
		if text := jsxText(string(s.source[start:end])); text != "" {
			s.emit(text, start, end)
		} else {
			s.skip(start, end)
		}
		return
	}
	if node.ChildCount() == 0 {
		start, end := node.StartByte(), node.EndByte()
		if bytes.IndexByte(s.source[start:end], '\n') >= 0 {
			s.emit("...", start, end) // the text of a template literal type
			return
		}
		s.token(start, end)
		return
	}
	// A class body that spans lines reads {...}: its members may be
	// separated by line breaks alone, which joining would lose.
	if node.Kind() == "class_body" && bytes.IndexByte(s.source[node.StartByte():node.EndByte()], '\n') >= 0 {
		s.emit("{...}", node.StartByte(), node.EndByte())
		return
	}
	cut, isFn := bodyStart(node)
	var body *sitter.Node
	if isFn {
		body = node.ChildByFieldName("body")
	}
	// Joining keeps a body written on one line; a body in braces that spans
	// lines may hold statements that only a line break separates, so it is
	// left out. An arrow function's expression body has no statements: with
	// keepAll it stays, also over several lines.
	if isFn && s.keepBodies != keepNone && (!s.noBraces || body.Kind() != "statement_block") {
		oneLine := bytes.IndexByte(s.source[cut:node.EndByte()], '\n') < 0
		if oneLine || (s.keepBodies == keepAll && body.Kind() != "statement_block") {
			isFn = false
		}
	}
	// A left-out body of a function value reads {...} (or ...) after its
	// arrow or parameters, so the function still reads as one: `() => {...}`,
	// not `()`, which reads as a value. A method keeps its signature.
	placeholder := isFn && node.Kind() != "method_definition"
	for i := uint(0); i < node.ChildCount() && !s.over; i++ {
		child := node.Child(i)
		if child == nil {
			continue
		}
		if isFn && child.StartByte() >= cut {
			switch {
			case !placeholder:
			case child.Kind() == "=>":
				s.walk(child)
			case child.StartByte() == body.StartByte() && body.Kind() == "statement_block" && body.NamedChildCount() == 0:
				s.emit("{}", child.StartByte(), child.EndByte()) // empty: as written
			case child.StartByte() == body.StartByte() && body.Kind() == "statement_block":
				s.emit("{...}", child.StartByte(), child.EndByte())
			case child.StartByte() == body.StartByte():
				s.emit("...", child.StartByte(), child.EndByte())
			}
			continue
		}
		// An object literal passed to a call is left out as {...} when its
		// signature is longer than MaxValueLen: a long options object or
		// the method table of a constructor call. The other arguments, the
		// functions too, stay.
		if s.elideObjects && node.Kind() == "arguments" && child.Kind() == "object" && overCap(child, s.source) {
			s.emit("{...}", child.StartByte(), child.EndByte())
			continue
		}
		// JSX drops whitespace that holds a line break between the
		// children of an element, so such a break joins without a space.
		if node.Kind() == "jsx_element" && i > 0 {
			s.tight = true
		}
		s.walk(child)
	}
	if isFn {
		s.skip(cut, node.EndByte())
	}
}

// jsxText returns the text of a JSX text node as JSX reads it: when it
// spans lines, each line loses the whitespace next to its line breaks, a line
// left empty goes and the others are joined by one space, as the JSX
// transform does (`\n    No items\n  ` reads `No items`, `!\n  Bye` reads
// `! Bye`); text on one line is as written.
func jsxText(text string) string {
	if !strings.ContainsAny(text, "\r\n") {
		return text
	}
	lines := strings.Split(strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text), "\n")
	parts := make([]string, 0, len(lines))
	for i, line := range lines {
		line = strings.ReplaceAll(line, "\t", " ")
		if i > 0 {
			line = strings.TrimLeft(line, " ")
		}
		if i < len(lines)-1 {
			line = strings.TrimRight(line, " ")
		}
		if line != "" {
			parts = append(parts, line)
		}
	}
	return strings.Join(parts, " ")
}

// skip consumes source[start:end] without writing it.
func (s *signer) skip(start, end uint) {
	if start < s.prevEnd {
		start = s.prevEnd
	}
	if end > start {
		s.gap(start)
		s.broken = true
		s.prevEnd = end
	}
}

// gap records the whitespace between the last consumed byte and start.
func (s *signer) gap(start uint) {
	if start > s.prevEnd && strings.Contains(string(s.source[s.prevEnd:start]), "\n") {
		s.broken = true
	}
}

// token writes source[start:end] after the separator it needs.
func (s *signer) token(start, end uint) {
	s.emit(string(s.source[start:end]), start, end)
}

// emit writes text, which stands for source[start:end], after the separator
// it needs.
func (s *signer) emit(text string, start, end uint) {
	if s.over || start < s.prevEnd {
		return
	}
	s.gap(start)
	if s.b.Len() > 0 {
		if s.broken {
			s.writeBreak(text)
		} else {
			s.b.WriteString(string(s.source[s.prevEnd:start]))
		}
	}
	s.b.WriteString(text)
	s.prevEnd = end
	s.broken = false
	s.tight = false
	if s.limit > 0 && s.b.Len() > s.limit {
		s.over = true
	}
}

// writeBreak writes the separator for a line break or a left-out part
// before the token next.
func (s *signer) writeBreak(next string) {
	closing := strings.HasPrefix(next, ")") || strings.HasPrefix(next, "]") || strings.HasPrefix(next, "}") || next == ">"
	if closing && bytes.HasSuffix(s.b.Bytes(), []byte(",")) && !afterHole(s.b.Bytes()) {
		s.b.Truncate(s.b.Len() - 1) // in place: no copy of what is written
	}
	out := s.b.Bytes()
	switch {
	case s.tight:
	case bytes.HasSuffix(out, []byte("(")) || bytes.HasSuffix(out, []byte("[")) || bytes.HasSuffix(out, []byte("<")):
	case strings.HasPrefix(next, ")") || strings.HasPrefix(next, "]") || next == ">":
	case strings.HasPrefix(next, ",") || strings.HasPrefix(next, ";"):
	case next == "." || next == "?.": // a chain broken before its member access
	default:
		s.b.WriteString(" ")
	}
}

// afterHole reports whether the comma that out ends with follows a hole of
// an array (`[1,,` or `[,`): it is not a trailing comma that may go, as
// `[1,,]` holds two elements and `[1,]` one.
func afterHole(out []byte) bool {
	before := bytes.TrimRight(out[:len(out)-1], " \t")
	return bytes.HasSuffix(before, []byte(",")) || bytes.HasSuffix(before, []byte("["))
}

// Export returns the export statement node as a DistilledExport, or nil when
// it exports a declaration (`export class X`, `export default function f`),
// which the processor parses itself, or a class expression. Handled:
//
//	export * from "m"               symbol "*"
//	export * as ns from "m"         symbol "*" aliased ns
//	export { a, b as c } from "m"   symbols a and b (alias c); IsType for `export type {...}`
//	export { a }                    no module: names of this file
//	export default <expression>     IsDefault, Value: the expression's Signature
//	export = <expression>           Value (TypeScript)
//	export as namespace Lib         Namespace (TypeScript)
//
// The Value of `export default` or `export =` is the expression's
// Initializer: its Signature when it is a function or a call that takes one,
// else its Value (as written or joined when short, else a placeholder such
// as `export default {...}`). Implementation is the expression as written
// when that differs from Value.
func Export(node *sitter.Node, source []byte) *ir.DistilledExport {
	if node.ChildByFieldName("declaration") != nil {
		return nil
	}
	exp := &ir.DistilledExport{BaseNode: ir.BaseNode{Location: location(node)}}
	if src := node.ChildByFieldName("source"); src != nil {
		exp.Module = strings.Trim(text(src, source), "\"'`")
	}
	if value := node.ChildByFieldName("value"); value != nil {
		if value.Kind() == "class" {
			return nil
		}
		exp.IsDefault = true
		exportValue(exp, value, source)
		return exp
	}
	afterEquals, asNamespace := false, false
	for i := uint(0); i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child == nil {
			continue
		}
		switch child.Kind() {
		case "type":
			exp.IsType = true
		case "*":
			exp.Symbols = append(exp.Symbols, ir.ImportedSymbol{Name: "*"})
		case "namespace_export":
			alias := ""
			for j := uint(0); j < child.NamedChildCount(); j++ {
				alias = text(child.NamedChild(j), source)
			}
			exp.Symbols = append(exp.Symbols, ir.ImportedSymbol{Name: "*", Alias: alias})
		case "export_clause":
			for j := uint(0); j < child.NamedChildCount(); j++ {
				spec := child.NamedChild(j)
				if spec == nil || spec.Kind() != "export_specifier" {
					continue
				}
				name := text(spec.ChildByFieldName("name"), source)
				if name == "" {
					continue
				}
				isType := false
				for k := uint(0); k < spec.ChildCount(); k++ {
					if c := spec.Child(k); c != nil && c.Kind() == "type" {
						isType = true
					}
				}
				exp.Symbols = append(exp.Symbols, ir.ImportedSymbol{
					Name:   name,
					Alias:  text(spec.ChildByFieldName("alias"), source),
					IsType: isType,
				})
			}
		case "=":
			afterEquals = true
		case "namespace":
			asNamespace = true
		default:
			switch {
			case asNamespace && child.Kind() == "identifier" && exp.Namespace == "":
				exp.Namespace = text(child, source)
			case afterEquals && child.IsNamed() && child.Kind() != "comment" && exp.Value == "":
				exportValue(exp, child, source)
			}
		}
	}
	if len(exp.Symbols) == 0 && exp.Value == "" && exp.Namespace == "" {
		return nil
	}
	return exp
}

// exportValue sets exp.Value and exp.Implementation for value, the
// expression of `export default` or `export =`.
func exportValue(exp *ir.DistilledExport, value *sitter.Node, source []byte) {
	exp.Value, exp.Implementation = Initializer(value, source)
}

// LocalNames returns the names of this file that exp exports: the names of
// an export list without a module, and the value of `export default` or
// `export =` when it is a plain identifier.
func LocalNames(exp *ir.DistilledExport) []string {
	var names []string
	if exp.Module == "" {
		for _, sym := range exp.Symbols {
			if sym.Name != "*" {
				names = append(names, sym.Name)
			}
		}
	}
	if isIdentifier(exp.Value) {
		names = append(names, exp.Value)
	}
	return names
}

func isIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		ok := r == '_' || r == '$' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r > 127 || (i > 0 && r >= '0' && r <= '9')
		if !ok {
			return false
		}
	}
	return true
}

// BoundNames returns the names that pattern, a destructuring pattern,
// binds, in order: `{ a, b: c, d = 1, ...e }` binds a, c, d and e, and
// `[f, [g = 2], ...h]` binds f, g and h. A key and a default value bind
// nothing.
func BoundNames(pattern *sitter.Node, source []byte) []string {
	var names []string
	var walk func(n *sitter.Node)
	walk = func(n *sitter.Node) {
		switch n.Kind() {
		case "identifier", "shorthand_property_identifier_pattern":
			names = append(names, text(n, source))
			return
		case "pair_pattern":
			if v := n.ChildByFieldName("value"); v != nil {
				walk(v)
			}
			return
		case "assignment_pattern", "object_assignment_pattern":
			if l := n.ChildByFieldName("left"); l != nil {
				walk(l)
			}
			return
		}
		for i := uint(0); i < n.NamedChildCount(); i++ {
			walk(n.NamedChild(i))
		}
	}
	walk(pattern)
	return names
}

func text(node *sitter.Node, source []byte) string {
	if node == nil || node.EndByte() > uint(len(source)) {
		return ""
	}
	return string(source[node.StartByte():node.EndByte()])
}

func location(node *sitter.Node) ir.Location {
	return ir.Location{
		StartLine:   int(node.StartPosition().Row) + 1,
		StartColumn: int(node.StartPosition().Column) + 1,
		EndLine:     int(node.EndPosition().Row) + 1,
		EndColumn:   int(node.EndPosition().Column) + 1,
		StartByte:   int(node.StartByte()),
		EndByte:     int(node.EndByte()),
	}
}
