package rust

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/janreges/ai-distiller/internal/ir"
	"github.com/janreges/ai-distiller/internal/language/tsparse"
	sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_rust "github.com/tree-sitter/tree-sitter-rust/bindings/go"
)

// TreeSitterProcessor distils Rust source with the tree-sitter-rust grammar.
type TreeSitterProcessor struct {
	// impls are the impl blocks of the file of the last ProcessSource call,
	// with what each implements, and uses its use declarations with what each
	// binds.
	impls map[*ir.DistilledClass]implTarget
	uses  map[*ir.DistilledImport]useItem
}

// NewTreeSitterProcessor creates a new tree-sitter based processor
func NewTreeSitterProcessor() *TreeSitterProcessor {
	return &TreeSitterProcessor{}
}

// ProcessSource parses source and returns its IR. Items inside function
// bodies, macro_rules! bodies and the values of const and static items are
// not distilled; the items inside an item-level macro call with braces
// (s! { ... }, cfg_if! { ... }) are (walker.expand).
func (p *TreeSitterProcessor) ProcessSource(ctx context.Context, source []byte, filename string) (*ir.DistilledFile, error) {
	// The parser lives as long as this call: the tree and every node taken
	// from it are used only here.
	parser, err := tsparse.NewParser(rustLanguage())
	if err != nil {
		return nil, fmt.Errorf("failed to create Rust parser: %w", err)
	}
	defer parser.Close()

	tree, err := tsparse.Parse(ctx, parser, source)
	if err != nil {
		return nil, fmt.Errorf("failed to parse Rust code: %w", err)
	}
	defer tree.Close()

	root := tree.RootNode()
	file := &ir.DistilledFile{
		BaseNode: ir.BaseNode{
			Location: ir.Location{
				StartLine: 1,
				EndLine:   int(root.EndPosition().Row) + 1,
			},
		},
		Path:     filename,
		Language: "rust",
		Version:  "2021",
		Children: []ir.DistilledNode{},
		Errors:   []ir.DistilledError{},
	}

	cursor := root.Walk()
	defer cursor.Close()
	var walkErr error
	p.impls = map[*ir.DistilledClass]implTarget{}
	p.uses = map[*ir.DistilledImport]useItem{}
	w := &walker{ctx: ctx, source: source, file: file, cursor: cursor, err: &walkErr, impls: p.impls, uses: p.uses}
	w.items(root, nil, inFile)
	if walkErr != nil {
		return nil, walkErr
	}
	return file, nil
}

// rustLanguage returns the tree-sitter-rust grammar.
func rustLanguage() *sitter.Language {
	return sitter.NewLanguage(tree_sitter_rust.Language())
}

// maxMacroDepth is the deepest nesting of macro bodies whose items are
// distilled; a body counts one level, and so does each {} block expanded
// inside one (expandBlocksIn).
const maxMacroDepth = 8

// blockOwners are the keywords whose item owns the first {} block after them
// in a macro body: a function body, or the members of an impl, struct, enum,
// union or trait, or the items of a mod (expand).
var blockOwners = map[string]bool{
	"fn": true, "impl": true, "struct": true, "enum": true, "union": true, "trait": true, "mod": true,
}

// container is the kind of item list being walked; it decides which items a
// list holds and the default visibility of its members.
type container int

const (
	inFile      container = iota // the source file
	inMod                        // the body of an inline mod
	inImpl                       // the body of an inherent impl
	inTraitImpl                  // the body of impl Trait for Type
	inTrait                      // the body of a trait
	inExtern                     // the body of an extern block
)

// walker builds the IR of one parsed file, or of one macro body parsed on its
// own (expand). Its cursor belongs to the tree being walked and is only used
// to list children.
type walker struct {
	ctx    context.Context
	source []byte
	file   *ir.DistilledFile
	cursor *sitter.TreeCursor
	// rowOffset and colOffset place source in the file: rowOffset is added
	// to every row and colOffset to the columns of the first row. Both are 0
	// for the file itself.
	rowOffset, colOffset uint
	// depth is the number of macro bodies around source (0 for the file).
	depth int
	// macro is set when source is a macro body parsed on its own.
	macro *macroBody
	// err is the first failure to parse a macro body, shared by the walkers
	// of one file.
	err *error
	// impls collects the impl blocks of the file with their targets, and uses
	// its use declarations with what they bind, shared by the walkers of one
	// file.
	impls map[*ir.DistilledClass]implTarget
	uses  map[*ir.DistilledImport]useItem
}

// macroBody links the walker of a macro body to the token tree it was cut
// from.
type macroBody struct {
	// outer is the walker of the tree that holds the token tree.
	outer *walker
	// blocks are the {} token trees at the top level of the token tree, as
	// nodes of the outer tree.
	blocks []sitter.Node
	// start is the byte offset of the body in outer.source.
	start uint
}

// children returns the children of node. One cursor pass is linear, while
// Child(i) walks from the first child on each call.
func (w *walker) children(node *sitter.Node) []sitter.Node {
	return node.Children(w.cursor)
}

// items adds the items of node (the source file, a declaration_list or an
// ERROR node among items) to parent, or to the file when parent is nil.
// Comments are added where they are, except a comment that starts on the
// line where the previous sibling that is not a comment ends (an item, an
// attribute, a brace): it remarks on that line and yields no IR. Outer
// attributes are the Decorators of the item after them and leave the docs
// above them to that item; a #[macro_export] among them makes the
// macro_rules! after them public. Inner attributes (#![...]) yield no IR.
// The doc comments right before a statement that yields no IR (a macro call,
// an inner attribute) are dropped, so they do not document the next item
// (appendStatement). The items inside a macro call with braces follow its
// place (expand).
//
// In a macro body, an ERROR node yields no IR; at the top level of the body,
// it and an expression statement with an error stand for the {} blocks of the
// body they hold (expand). An item of a macro body whose name the parser read
// across an error yields no IR either (misnamed).
func (w *walker) items(node *sitter.Node, parent *ir.DistilledClass, in container) {
	list := &w.file.Children
	if parent != nil {
		list = &parent.Children
	}
	top := w.macro != nil && node.Kind() == "source_file"
	// prev is the row where the previous sibling that is not a comment
	// ends. A macro body starts on the row of its opening brace.
	prev := -1
	if top {
		prev = 0
	}
	// attrs are the outer attributes waiting for their item.
	var attrs attributes
	kids := w.children(node)
	for i := range kids {
		child := &kids[i]
		if isComment(child) {
			if int(child.StartPosition().Row) != prev {
				*list = append(*list, w.comment(child))
			}
			continue
		}
		prev = lastRow(child)
		var decorators attributes
		if child.IsNamed() && child.Kind() != "attribute_item" {
			decorators, attrs = attrs, attributes{}
		}
		switch {
		case child.Kind() == "attribute_item":
			attrs.add(w, child)
		case !child.IsNamed():
		case top && (child.Kind() == "ERROR" || child.Kind() == "expression_statement" && child.HasError()):
			*list = appendStatement(*list, nil)
			w.expandBlocksIn(child, parent, in)
		case w.macro != nil && (child.Kind() == "ERROR" || w.misnamed(child)):
			*list = appendStatement(*list, nil)
		case child.Kind() == "ERROR":
			// Recovery: what the parser could not place is read as items of
			// this list, so the items around a broken region survive.
			w.items(child, parent, in)
		case child.Kind() == "macro_invocation":
			*list = appendStatement(*list, nil)
			if body := w.braceBody(child); body != nil {
				w.expand(body, parent, in, w.depth+1)
			}
		case child.Kind() == "macro_definition":
			*list = appendStatement(*list, decorated(w.macroDefinition(child, w.macroExported(kids[:i])), decorators))
		default:
			*list = appendStatement(*list, decorated(w.item(child, in), decorators))
		}
	}
}

// attributes are the outer attributes before an item, field or variant.
type attributes struct {
	// texts are the attributes in source order, each one on a line.
	texts []string
}

// add appends the attribute_item node.
func (a *attributes) add(w *walker, node *sitter.Node) {
	a.texts = append(a.texts, w.flat(node))
}

// decorated sets the Decorators of node, the IR of an item, to the attributes
// and returns node. A use declaration takes none: its attributes are not
// printed. The item keeps its own location, which starts after its attributes.
func decorated(node ir.DistilledNode, attrs attributes) ir.DistilledNode {
	if len(attrs.texts) == 0 {
		return node
	}
	switch n := node.(type) {
	case *ir.DistilledFunction:
		n.Decorators = attrs.texts
	case *ir.DistilledClass:
		n.Decorators = attrs.texts
	case *ir.DistilledField:
		n.Decorators = attrs.texts
	}
	return node
}

// bodyMembers adds the members of a field_declaration_list or an
// enum_variant_list to class: the comments of the body, placed as items()
// places them, and, for each child of kind member, the node that add returns
// (nil for none) with the outer attributes before it as Decorators.
func (w *walker) bodyMembers(body *sitter.Node, class *ir.DistilledClass, member string, add func(*sitter.Node) ir.DistilledNode) {
	prev := -1
	var attrs attributes
	for _, child := range w.children(body) {
		if isComment(&child) {
			if int(child.StartPosition().Row) != prev {
				class.Children = append(class.Children, w.comment(&child))
			}
			continue
		}
		prev = lastRow(&child)
		switch child.Kind() {
		case "attribute_item":
			attrs.add(w, &child)
		case member:
			if node := add(&child); node != nil {
				class.Children = append(class.Children, decorated(node, attrs))
			}
			attrs = attributes{}
		}
	}
}

// braceBody returns the argument of a macro call when it is written in
// braces (name! { ... }), or nil.
func (w *walker) braceBody(call *sitter.Node) *sitter.Node {
	for _, child := range w.children(call) {
		if child.Kind() == "token_tree" {
			if w.isBraceTree(&child) {
				return &child
			}
			return nil
		}
	}
	return nil
}

// isBraceTree reports whether node is a token tree in braces ({ ... }) rather
// than in parentheses or brackets.
func (w *walker) isBraceTree(node *sitter.Node) bool {
	start := node.StartByte()
	return node.Kind() == "token_tree" && start < uint(len(w.source)) && w.source[start] == '{'
}

// expand adds the items inside body, the {} token tree of an item-level macro
// call or a {} block inside one, to parent as items of a list of kind in,
// with their true positions in the file. Macros take any tokens, so this is a
// best effort that never fails on what it cannot read. The text between the
// braces is parsed on its own as Rust source, and the items the parser
// recognises at its top level are walked like any others, also when the parse
// has errors elsewhere (pub safe fn, libc's pub {const} fn). Each top-level
// ERROR node, and each top-level expression statement with an error (the
// if #[cfg(unix)] { ... } else { ... } of cfg_if!), stands for the {} blocks
// of body that lie entirely inside it: they are expanded the same way, in
// place (expandBlocksIn). A {} block outside them, such as the body of a
// recognised function, is never read as items, nor is the first {} block
// after fn, impl, struct, enum, union, trait or mod inside them (the body or
// the members of an item the parser could not read); other ERROR nodes yield
// no IR.
//
// A body that does not start like items (startsLikeItems), and a body whose
// parse needs more than its budget (parseBudget), yield no IR. depth is the
// nesting level of body; deeper than maxMacroDepth, nothing is added. A
// failure to parse is recorded in w.err and ends the expansion.
func (w *walker) expand(body *sitter.Node, parent *ir.DistilledClass, in container, depth int) {
	if depth > maxMacroDepth || *w.err != nil {
		return
	}
	kids := w.children(body)
	if len(kids) < 2 || kids[0].Kind() != "{" || kids[len(kids)-1].Kind() != "}" {
		return
	}
	if !w.startsLikeItems(kids[1 : len(kids)-1]) {
		return
	}
	open := kids[0].EndPosition()
	macro := &macroBody{outer: w, start: kids[0].EndByte()}
	owned := false
	for i := 1; i < len(kids)-1; i++ {
		switch kid := &kids[i]; {
		case blockOwners[kid.Kind()]:
			owned = true
		case kid.Kind() == ";":
			owned = false
		case w.isBraceTree(kid):
			// The first block after fn is the body of a function, and after
			// impl, struct, enum, union, trait or mod the members of that
			// item. It is never read as items of this list, also when the
			// parser cannot read the item around it.
			if !owned {
				macro.blocks = append(macro.blocks, *kid)
			}
			owned = false
		}
	}
	sub := &walker{
		ctx:       w.ctx,
		source:    w.source[kids[0].EndByte():kids[len(kids)-1].StartByte()],
		file:      w.file,
		rowOffset: w.rowOffset + open.Row,
		colOffset: w.column(open),
		depth:     depth,
		macro:     macro,
		err:       w.err,
		impls:     w.impls,
		uses:      w.uses,
	}

	// A fresh parser and tree for this body; no node of them outlives this
	// call.
	parser, err := tsparse.NewParser(rustLanguage())
	if err != nil {
		*w.err = fmt.Errorf("failed to create Rust parser: %w", err)
		return
	}
	defer parser.Close()
	tree, err := tsparse.ParseBudget(w.ctx, parser, sub.source, parseBudget(len(sub.source)))
	if errors.Is(err, tsparse.ErrBudget) {
		// The parse needs more than the budget of the body (parseBudget): the
		// body yields no IR.
		return
	}
	if err != nil {
		*w.err = fmt.Errorf("failed to parse a Rust macro body: %w", err)
		return
	}
	defer tree.Close()

	root := tree.RootNode()
	if root.Kind() == "ERROR" {
		// Nothing in the body parses: the root is one top-level ERROR node,
		// and only the {} blocks inside it are read.
		sub.expandBlocksIn(root, parent, in)
		return
	}
	cursor := root.Walk()
	defer cursor.Close()
	sub.cursor = cursor
	sub.items(root, parent, in)
}

// itemStarts are the first tokens of a macro body that holds items: the
// keywords an item can start with, an attribute (#) and the if of cfg_if!.
// extern, macro_rules, union and default are identifiers in a token tree.
var itemStarts = map[string]bool{
	"pub": true, "fn": true, "struct": true, "enum": true, "union": true, "trait": true,
	"impl": true, "mod": true, "use": true, "const": true, "static": true, "type": true,
	"extern": true, "unsafe": true, "async": true, "crate": true, "macro_rules": true,
	"default": true, "#": true, "if": true,
}

// startsLikeItems reports whether tokens, the tokens of a macro body, start
// like items: with one of itemStarts or a macro call (a name or path followed
// by !), after any comments, docs included; a body of comments only does too.
// Any other body (match arms, tables, a language of the macro's own) is not
// parsed as items: tree-sitter's error recovery takes time quadratic in the
// length of text that is not items.
func (w *walker) startsLikeItems(tokens []sitter.Node) bool {
	i := 0
	for i < len(tokens) && isComment(&tokens[i]) {
		i++
	}
	if i == len(tokens) {
		// Comments only: they are kept, and cost nothing to parse.
		return true
	}
	first := tokens[i].Kind()
	if first == "identifier" {
		first = w.text(&tokens[i])
	}
	if itemStarts[first] {
		return true
	}
	// A macro call: a path such as cfg_if or cfg_if::cfg_if, then !.
	for start := i; i < len(tokens); i++ {
		switch tokens[i].Kind() {
		case "identifier", "self", "super", "::":
		case "!":
			return i > start && tokens[i-1].Kind() != "::"
		default:
			return false
		}
	}
	return false
}

// parseBudget is the number of progress checks (tsparse.ParseBudget) the
// parse of a macro body of n bytes may take: budgetChecksPerKiB for each KiB
// plus budgetChecksBase, and never more than budgetChecksMax. The parser
// checks its progress at an almost constant rate per byte, also while it
// recovers from errors, but recovery over a long run of text that is not
// items takes time quadratic in its length (a 720 KiB table took 15,400
// checks and 18 s), so only the cap bounds that time.
func parseBudget(n int) int {
	return min(n*budgetChecksPerKiB/1024+budgetChecksBase, budgetChecksMax)
}

// The parse budget of a macro body, measured on the 2,585 macro bodies of
// 2,165 Rust files of 21 crates: a body took at most 22.1 checks per KiB
// (the median of the bodies over 1 KiB is 5.5) and 412 checks in all (62 KiB
// of nix). The budget is four times both; the cap is about 75 KiB of the
// densest code, and a table that long parses in about 0.25 s.
const (
	budgetChecksPerKiB = 89
	budgetChecksBase   = 100
	budgetChecksMax    = 1648
)

// expandBlocksIn expands the {} blocks of the macro body w walks that lie
// entirely inside node, a top-level node of the body's parse, one level
// deeper.
func (w *walker) expandBlocksIn(node *sitter.Node, parent *ir.DistilledClass, in container) {
	start, end := w.macro.start+node.StartByte(), w.macro.start+node.EndByte()
	for i := range w.macro.blocks {
		block := &w.macro.blocks[i]
		if block.StartByte() >= start && block.EndByte() <= end {
			w.macro.outer.expand(block, parent, in, w.depth+1)
		}
	}
}

// misnamed reports whether the parser read the name of item, a node of a
// macro body, across an error: an ERROR or missing node lies between the
// keyword before the name (fn, struct, const, for) and the name, or inside
// the name. A macro can give an item a name that is not Rust (bitflags'
// pub struct Mode: libc::mode_t, paste's pub fn [<get_ $name>]), and the
// parser then takes a later token for the name. An error before the keyword
// (Rust 2024 pub safe fn, libc's pub {const} fn) or after the name (syn's
// pub struct ExprArray #full { ... }) leaves the name right. The name of an
// impl is its type.
func (w *walker) misnamed(item *sitter.Node) bool {
	field := "name"
	if item.Kind() == "impl_item" {
		field = "type"
	}
	name := item.ChildByFieldName(field)
	if name == nil {
		return false
	}
	if name.IsMissing() || name.HasError() {
		return true
	}
	broken := false
	for _, child := range w.children(item) {
		switch {
		case child.Equals(*name):
			return broken
		case child.IsError() || child.IsMissing():
			broken = true
		case isKeyword(&child):
			// What comes before the keyword does not touch the name.
			broken = false
		}
	}
	return broken
}

// isKeyword reports whether node is a keyword token (fn, struct, for).
func isKeyword(node *sitter.Node) bool {
	kind := node.Kind()
	return !node.IsNamed() && kind != "" && kind[0] >= 'a' && kind[0] <= 'z'
}

// appendStatement appends the IR of one statement, or nil for a statement
// that yields none, to list. A nil statement takes the outer doc comments
// right before it along, as commentutil.AppendStatement does, so they do not
// appear to document the next item. Inner docs (//!, /*!) document the
// enclosing file or module and stay: a crate doc is often followed by
// #![...] attributes, which yield no IR.
func appendStatement(list []ir.DistilledNode, node ir.DistilledNode) []ir.DistilledNode {
	if node != nil {
		return append(list, node)
	}
	start := len(list)
	for start > 0 {
		if _, ok := list[start-1].(*ir.DistilledComment); !ok {
			break
		}
		start--
	}
	kept := list[:start]
	for _, waiting := range list[start:] {
		if c := waiting.(*ir.DistilledComment); c.Inner || !c.IsDoc() {
			kept = append(kept, c)
		}
	}
	return kept
}

// item returns the IR of one item in a list of kind in, or nil for an item
// that yields none in this list (a macro call statement such as m!(...);, an
// inner attribute, a type with a default in a trait).
func (w *walker) item(node *sitter.Node, in container) ir.DistilledNode {
	result := w.itemNode(node, in)
	w.setVisibilityPath(result, node)
	return result
}

// setVisibilityPath records the path of a pub(in path) visibility of node on
// result, the item it became.
func (w *walker) setVisibilityPath(result ir.DistilledNode, node *sitter.Node) {
	modifier := w.visibilityModifier(node)
	if modifier == nil {
		return
	}
	switch n := result.(type) {
	case *ir.DistilledFunction:
		w.recordVisibilityPath(&n.BaseNode, modifier)
	case *ir.DistilledClass:
		w.recordVisibilityPath(&n.BaseNode, modifier)
	case *ir.DistilledField:
		w.recordVisibilityPath(&n.BaseNode, modifier)
	}
}

// recordVisibilityPath stores the path of visibility_modifier modifier, when
// it has one, in the Rust extensions of base.
func (w *walker) recordVisibilityPath(base *ir.BaseNode, modifier *sitter.Node) {
	if path := w.visibilityPath(modifier); path != "" {
		rustExtensions(base).VisibilityPath = path
	}
}

// itemNode returns the IR of one item, without its visibility path.
func (w *walker) itemNode(node *sitter.Node, in container) ir.DistilledNode {
	switch node.Kind() {
	case "function_item", "function_signature_item":
		return w.function(node, in)
	case "struct_item":
		return w.structItem(node, ir.ModifierStruct)
	case "union_item":
		return w.structItem(node, ir.ModifierUnion)
	case "enum_item":
		return w.enumItem(node)
	case "trait_item":
		return w.traitItem(node)
	case "impl_item":
		return w.implItem(node)
	case "mod_item":
		return w.modItem(node)
	case "foreign_mod_item":
		return w.externBlock(node)
	case "use_declaration":
		return w.useDeclaration(node)
	case "extern_crate_declaration":
		return w.externCrate(node)
	case "const_item":
		return w.valueItem(node, ir.ModifierFinal, in)
	case "static_item":
		return w.valueItem(node, ir.ModifierStatic, in)
	case "type_item":
		if in == inTrait {
			return nil
		}
		return w.typeItem(node, in)
	case "associated_type":
		return w.associatedType(node, in)
	}
	return nil
}

// function returns a free function, a method or a trait method. A function
// without a body (a required trait method) is abstract.
func (w *walker) function(node *sitter.Node, in container) ir.DistilledNode {
	name := w.nameWithGenerics(node)
	if name == "" {
		return nil
	}
	fn := &ir.DistilledFunction{
		BaseNode:   ir.BaseNode{Location: w.location(node)},
		Name:       name,
		Visibility: w.memberVisibility(node, in),
		Parameters: w.parameters(node.ChildByFieldName("parameters")),
	}
	fn.Modifiers = w.functionModifiers(node, &fn.BaseNode)

	returns := ""
	if ret := node.ChildByFieldName("return_type"); ret != nil {
		returns = w.flat(ret)
	}
	if where := w.whereClause(node); where != "" {
		returns = strings.TrimSpace(returns + " " + strings.TrimSuffix(where, ","))
	}
	if returns != "" {
		fn.Returns = &ir.TypeRef{Name: returns}
	}

	if body := node.ChildByFieldName("body"); body != nil {
		fn.Implementation = w.text(body)
	} else {
		fn.Modifiers = append(fn.Modifiers, ir.ModifierAbstract)
	}
	return fn
}

// functionModifiers returns the qualifiers of a function in Rust's order:
// const, async and extern. unsafe is IsUnsafe and the ABI string of an extern
// function is ABI, both in the Rust extensions of base. default and safe are
// not represented.
func (w *walker) functionModifiers(node *sitter.Node, base *ir.BaseNode) []ir.Modifier {
	var async, constant, extern bool
	for _, child := range w.children(node) {
		if child.Kind() != "function_modifiers" {
			continue
		}
		for _, keyword := range w.children(&child) {
			switch keyword.Kind() {
			case "async":
				async = true
			case "const":
				constant = true
			case "unsafe":
				rustExtensions(base).IsUnsafe = true
			case "extern_modifier":
				extern = true
				if abi := w.abi(&keyword); abi != "" {
					rustExtensions(base).ABI = abi
				}
			}
		}
	}
	var modifiers []ir.Modifier
	if constant {
		modifiers = append(modifiers, ir.ModifierConst)
	}
	if async {
		modifiers = append(modifiers, ir.ModifierAsync)
	}
	if extern {
		modifiers = append(modifiers, ir.ModifierExtern)
	}
	return modifiers
}

// abi returns the ABI string of an extern_modifier without its quotes
// (extern "C" is C), or "" for a bare extern.
func (w *walker) abi(modifier *sitter.Node) string {
	for _, child := range w.children(modifier) {
		if child.Kind() == "string_literal" || child.Kind() == "raw_string_literal" {
			return strings.Trim(w.text(&child), `"`)
		}
	}
	return ""
}

// hasKeyword reports whether node has an anonymous child of kind keyword
// (unsafe) before its body.
func (w *walker) hasKeyword(node *sitter.Node, keyword string) bool {
	for _, child := range w.children(node) {
		if child.Kind() == keyword {
			return true
		}
	}
	return false
}

// parameters returns the parameters of a parameters node. A self parameter
// keeps its whole text (&mut self) as its name and has no type; the name of
// any other parameter is its pattern, with mut when it is declared mut.
func (w *walker) parameters(node *sitter.Node) []ir.Parameter {
	params := []ir.Parameter{}
	if node == nil {
		return params
	}
	for _, child := range w.children(node) {
		switch child.Kind() {
		case "self_parameter", "variadic_parameter":
			params = append(params, ir.Parameter{Name: w.flat(&child)})
		case "parameter":
			pattern, typ := child.ChildByFieldName("pattern"), child.ChildByFieldName("type")
			if pattern == nil {
				continue
			}
			name, _ := w.flatRange(&child, child.StartByte(), pattern.EndByte())
			param := ir.Parameter{Name: name}
			if typ != nil {
				param.Type = ir.TypeRef{Name: w.flat(typ)}
			}
			params = append(params, param)
		}
	}
	return params
}

// structItem returns a struct (kind struct) or a union (kind union) with its
// fields and the where clause of its header. The fields of a tuple struct are
// named "0", "1", ... (tupleFields). The comments and the outer attributes of
// a braced body are distilled; those inside a tuple struct's parentheses are
// not, as they print inline.
func (w *walker) structItem(node *sitter.Node, kind ir.Modifier) ir.DistilledNode {
	name := w.nameWithGenerics(node)
	if name == "" {
		return nil
	}
	class := &ir.DistilledClass{
		BaseNode:   ir.BaseNode{Location: w.location(node)},
		Name:       name,
		Visibility: w.visibility(node),
		Modifiers:  []ir.Modifier{kind},
		Children:   []ir.DistilledNode{},
	}
	w.setWhere(class, node)
	body := node.ChildByFieldName("body")
	if body == nil {
		return class
	}
	if body.Kind() == "ordered_field_declaration_list" {
		w.tupleFields(class, body)
		return class
	}
	if body.Kind() != "field_declaration_list" {
		return class
	}
	private := 0
	w.bodyMembers(body, class, "field_declaration", func(child *sitter.Node) ir.DistilledNode {
		fieldName := child.ChildByFieldName("name")
		if fieldName == nil {
			return nil
		}
		field := &ir.DistilledField{
			BaseNode:   ir.BaseNode{Location: w.location(child)},
			Name:       w.text(fieldName),
			Visibility: w.visibility(child),
		}
		if field.Visibility != ir.VisibilityPublic {
			private++
		}
		if modifier := w.visibilityModifier(child); modifier != nil {
			w.recordVisibilityPath(&field.BaseNode, modifier)
		}
		if typ := child.ChildByFieldName("type"); typ != nil {
			field.Type = &ir.TypeRef{Name: w.flat(typ)}
		}
		return field
	})
	if private > 0 {
		rustExtensions(&class.BaseNode).PrivateFields = private
	}
	return class
}

// tupleFields adds the fields of a tuple struct's body (an
// ordered_field_declaration_list) to class, named "0", "1", ... in order, and
// records their number as its TupleArity. The body has no node per field: a
// field is an optional attribute, an optional visibility and its type.
func (w *walker) tupleFields(class *ir.DistilledClass, body *sitter.Node) {
	types := body.ChildrenByFieldName("type", w.cursor)
	var vis *sitter.Node
	n := 0
	for _, child := range w.children(body) {
		switch {
		case child.Kind() == "visibility_modifier":
			vis = &child
		case n < len(types) && child.Equals(types[n]):
			field := &ir.DistilledField{
				BaseNode:   ir.BaseNode{Location: w.location(&child)},
				Name:       strconv.Itoa(n),
				Visibility: ir.VisibilityPrivate,
				Type:       &ir.TypeRef{Name: w.flat(&child)},
			}
			if vis != nil {
				start := w.location(vis)
				field.Location.StartLine, field.Location.StartColumn = start.StartLine, start.StartColumn
				field.Visibility = w.visibilityOf(vis)
				w.recordVisibilityPath(&field.BaseNode, vis)
			}
			class.Children = append(class.Children, field)
			vis = nil
			n++
		}
	}
	rustExtensions(&class.BaseNode).TupleArity = n
}

// enumItem returns an enum whose variants are public fields: the payload as
// written ("(T, U)" or "{ x: T }", runs of white space collapsed, comments
// removed) is the type, and the discriminant is the default value.
func (w *walker) enumItem(node *sitter.Node) ir.DistilledNode {
	name := w.nameWithGenerics(node)
	if name == "" {
		return nil
	}
	class := &ir.DistilledClass{
		BaseNode:   ir.BaseNode{Location: w.location(node)},
		Name:       name,
		Visibility: w.visibility(node),
		Modifiers:  []ir.Modifier{ir.ModifierEnum},
		Children:   []ir.DistilledNode{},
	}
	w.setWhere(class, node)
	body := node.ChildByFieldName("body")
	if body == nil {
		return class
	}
	w.bodyMembers(body, class, "enum_variant", func(child *sitter.Node) ir.DistilledNode {
		variantName := child.ChildByFieldName("name")
		if variantName == nil {
			return nil
		}
		variant := &ir.DistilledField{
			BaseNode:   ir.BaseNode{Location: w.location(child)},
			Name:       w.text(variantName),
			Visibility: ir.VisibilityPublic,
		}
		if payload := child.ChildByFieldName("body"); payload != nil {
			variant.Type = &ir.TypeRef{Name: collapse(w.code(payload))}
		}
		if value := child.ChildByFieldName("value"); value != nil {
			variant.DefaultValue = collapse(w.code(value))
		}
		return variant
	})
	return class
}

// traitItem returns a trait: an abstract class whose children are its
// methods, associated types, consts and comments. Each supertrait bound
// (trait A: B + 'static) is one entry of Extends, and the where clause of the
// header is kept.
func (w *walker) traitItem(node *sitter.Node) ir.DistilledNode {
	name := w.nameWithGenerics(node)
	if name == "" {
		return nil
	}
	class := &ir.DistilledClass{
		BaseNode:   ir.BaseNode{Location: w.location(node)},
		Name:       name,
		Visibility: w.visibility(node),
		Modifiers:  []ir.Modifier{ir.ModifierAbstract},
		Children:   []ir.DistilledNode{},
	}
	if bounds := node.ChildByFieldName("bounds"); bounds != nil {
		for _, bound := range w.children(bounds) {
			if bound.IsNamed() && !isComment(&bound) {
				class.Extends = append(class.Extends, ir.TypeRef{Name: w.flat(&bound)})
			}
		}
	}
	w.setWhere(class, node)
	if w.hasKeyword(node, "unsafe") {
		rustExtensions(&class.BaseNode).IsUnsafe = true
	}
	if body := node.ChildByFieldName("body"); body != nil {
		w.items(body, class, inTrait)
	}
	return class
}

// implItem returns an impl block: a public class named after its header
// ("impl<T> Trait for Type<T>", white space collapsed) whose children are the
// items of the block. The where clause of the header is kept apart from the
// name. The block is recorded in w.impls with what it implements, so that it
// can go with a type the stripper removes (hideImplsOfRemovedTypes), and its
// self type's name is the class's DeclaredFor, so that --expand of the type
// expands the block.
func (w *walker) implItem(node *sitter.Node) ir.DistilledNode {
	typ := node.ChildByFieldName("type")
	if typ == nil {
		return nil
	}
	name := "impl"
	if params := node.ChildByFieldName("type_parameters"); params != nil {
		name += w.generics(params)
	}
	name += " "
	in := inImpl
	if trait := node.ChildByFieldName("trait"); trait != nil {
		in = inTraitImpl
		for _, child := range w.children(node) {
			if child.Kind() == "!" {
				name += "!"
			}
		}
		name += w.flat(trait) + " for "
	}
	class := &ir.DistilledClass{
		BaseNode:   ir.BaseNode{Location: w.location(node)},
		Name:       collapse(name + w.flat(typ)),
		Visibility: ir.VisibilityPublic,
		Modifiers:  []ir.Modifier{},
		Children:   []ir.DistilledNode{},
	}
	w.setWhere(class, node)
	if w.hasKeyword(node, "unsafe") {
		rustExtensions(&class.BaseNode).IsUnsafe = true
	}
	target := w.implTargetOf(node)
	w.impls[class] = target
	if n := len(target.self); n > 0 {
		// --expand of the self type expands the block's methods
		class.DeclaredFor = target.self[n-1]
	}
	if body := node.ChildByFieldName("body"); body != nil {
		w.items(body, class, in)
	}
	return class
}

// modItem returns a module: a class without modifiers whose children are the
// items of its body; "mod name;" has none.
func (w *walker) modItem(node *sitter.Node) ir.DistilledNode {
	name := node.ChildByFieldName("name")
	if name == nil {
		return nil
	}
	class := &ir.DistilledClass{
		BaseNode:   ir.BaseNode{Location: w.location(node)},
		Name:       w.text(name),
		Visibility: w.visibility(node),
		Modifiers:  []ir.Modifier{},
		Children:   []ir.DistilledNode{},
	}
	if body := node.ChildByFieldName("body"); body != nil {
		w.items(body, class, inMod)
	}
	return class
}

// externBlock returns an extern block (extern "C" { ... }): a public class
// with the modifier extern, named after its ABI (extern "C", or extern), whose
// children are its foreign functions and statics, each with its own
// visibility.
func (w *walker) externBlock(node *sitter.Node) ir.DistilledNode {
	class := &ir.DistilledClass{
		BaseNode:   ir.BaseNode{Location: w.location(node)},
		Name:       "extern",
		Visibility: ir.VisibilityPublic,
		Modifiers:  []ir.Modifier{ir.ModifierExtern},
		Children:   []ir.DistilledNode{},
	}
	for _, child := range w.children(node) {
		if child.Kind() == "extern_modifier" {
			class.Name = collapse(w.code(&child))
		}
	}
	if w.hasKeyword(node, "unsafe") {
		rustExtensions(&class.BaseNode).IsUnsafe = true
	}
	if body := node.ChildByFieldName("body"); body != nil {
		w.items(body, class, inExtern)
	}
	return class
}

// macroExported reports whether the attributes right before a macro_rules!
// (the end of before, its preceding siblings) include #[macro_export].
func (w *walker) macroExported(before []sitter.Node) bool {
	for i := len(before) - 1; i >= 0; i-- {
		node := &before[i]
		switch {
		case isComment(node):
		case node.Kind() == "attribute_item":
			for _, attr := range w.children(node) {
				if attr.Kind() != "attribute" {
					continue
				}
				if path := attr.NamedChild(0); path != nil && w.text(path) == "macro_export" {
					return true
				}
			}
		default:
			return false
		}
	}
	return false
}

// macroDefinition returns a macro_rules! definition as a function with the
// modifier macro: public when it is exported (#[macro_export]), internal
// otherwise. Each rule is a parameter named after its matcher, normalised
// with its commas kept ("($x:expr, $(,)?)"); the implementation is the body
// from its opening to its closing delimiter.
func (w *walker) macroDefinition(node *sitter.Node, exported bool) ir.DistilledNode {
	name := node.ChildByFieldName("name")
	if name == nil {
		return nil
	}
	macro := &ir.DistilledFunction{
		BaseNode:   ir.BaseNode{Location: w.location(node)},
		Name:       w.text(name),
		Visibility: ir.VisibilityInternal,
		Modifiers:  []ir.Modifier{ir.ModifierMacro},
		Parameters: []ir.Parameter{},
	}
	if exported {
		macro.Visibility = ir.VisibilityPublic
	}
	var open, end uint
	for _, child := range w.children(node) {
		switch child.Kind() {
		case "macro_rule":
			if left := child.ChildByFieldName("left"); left != nil {
				macro.Parameters = append(macro.Parameters, ir.Parameter{Name: normalizeTokens(w.code(left))})
			}
		case "{", "(", "[":
			if open == 0 {
				open = child.StartByte() + 1
			}
		case "}", ")", "]":
			end = child.EndByte()
		}
	}
	if open > 0 && end >= open {
		macro.Implementation = string(w.source[open-1 : end])
	}
	return macro
}

// useDeclaration returns a use declaration. "use a::{b, c as d}" gives the
// module a with the symbols b and c (alias d); any other tree is the module.
// The import type is "use", after the visibility of a re-export ("pub use").
// The declaration is recorded in w.uses with its visibility and the names it
// binds (hideImplsOfRemovedTypes).
func (w *walker) useDeclaration(node *sitter.Node) ir.DistilledNode {
	arg := node.ChildByFieldName("argument")
	if arg == nil {
		return nil
	}
	imp := &ir.DistilledImport{
		BaseNode:   ir.BaseNode{Location: w.location(node)},
		ImportType: w.importType(node, "use"),
	}
	w.uses[imp] = useItem{visibility: w.visibility(node), bindings: w.useBindings(arg, nil, nil)}
	switch arg.Kind() {
	case "scoped_use_list":
		if path := arg.ChildByFieldName("path"); path != nil {
			imp.Module = normalize(w.code(path))
		}
		if list := arg.ChildByFieldName("list"); list != nil {
			imp.Symbols = w.useSymbols(list)
		}
	case "use_list":
		imp.Symbols = w.useSymbols(arg)
	default:
		imp.Module = normalize(w.code(arg))
	}
	return imp
}

// externCrate returns extern crate as an import of the type "extern crate"
// (after its visibility, if any) whose module is the crate, with its alias
// ("foo as bar").
func (w *walker) externCrate(node *sitter.Node) ir.DistilledNode {
	name := node.ChildByFieldName("name")
	if name == nil {
		return nil
	}
	module := w.text(name)
	if alias := node.ChildByFieldName("alias"); alias != nil {
		module += " as " + w.text(alias)
	}
	return &ir.DistilledImport{
		BaseNode:   ir.BaseNode{Location: w.location(node)},
		ImportType: w.importType(node, "extern crate"),
		Module:     module,
	}
}

// importType returns keyword after the normalised visibility of node, if it
// has one ("pub(crate) use").
func (w *walker) importType(node *sitter.Node, keyword string) string {
	if modifier := w.visibilityModifier(node); modifier != nil {
		return normalize(w.code(modifier)) + " " + keyword
	}
	return keyword
}

// useSymbols returns the items of a use_list, each as written with its text
// normalised; "X as Y" is the symbol X with the alias Y.
func (w *walker) useSymbols(list *sitter.Node) []ir.ImportedSymbol {
	var symbols []ir.ImportedSymbol
	for _, child := range w.children(list) {
		if !child.IsNamed() || isComment(&child) {
			continue
		}
		if child.Kind() == "use_as_clause" {
			path, alias := child.ChildByFieldName("path"), child.ChildByFieldName("alias")
			if path != nil && alias != nil {
				symbols = append(symbols, ir.ImportedSymbol{Name: normalize(w.code(path)), Alias: w.text(alias)})
				continue
			}
		}
		symbols = append(symbols, ir.ImportedSymbol{Name: normalize(w.code(&child))})
	}
	return symbols
}

// valueItem returns a const (modifier final) or static (modifier static) in a
// list of kind in as a field. Its value is kept when it fits on one line; a
// longer one is "...".
func (w *walker) valueItem(node *sitter.Node, kind ir.Modifier, in container) ir.DistilledNode {
	name := node.ChildByFieldName("name")
	if name == nil {
		return nil
	}
	field := &ir.DistilledField{
		BaseNode:   ir.BaseNode{Location: w.location(node)},
		Name:       w.text(name),
		Visibility: w.memberVisibility(node, in),
		Modifiers:  []ir.Modifier{kind},
		Type:       &ir.TypeRef{},
	}
	if kind == ir.ModifierStatic {
		for _, child := range w.children(node) {
			if child.Kind() == "mutable_specifier" {
				field.Modifiers = append(field.Modifiers, ir.ModifierMutable)
			}
		}
	}
	if typ := node.ChildByFieldName("type"); typ != nil {
		field.Type.Name = w.flat(typ)
	}
	if value := node.ChildByFieldName("value"); value != nil {
		if value.StartPosition().Row == value.EndPosition().Row {
			field.DefaultValue = w.text(value)
		} else {
			field.DefaultValue = "..."
		}
	}
	return field
}

// typeItem returns a type alias in a list of kind in as a field with the
// modifier type_alias; its generics stay in the name, and a where clause
// follows the type.
func (w *walker) typeItem(node *sitter.Node, in container) ir.DistilledNode {
	name := w.nameWithGenerics(node)
	if name == "" {
		return nil
	}
	typ := ""
	if t := node.ChildByFieldName("type"); t != nil {
		typ = w.flat(t)
	}
	if where := w.whereClause(node); where != "" {
		typ = strings.TrimSpace(typ + " " + where)
	}
	return &ir.DistilledField{
		BaseNode:   ir.BaseNode{Location: w.location(node)},
		Name:       name,
		Visibility: w.memberVisibility(node, in),
		Modifiers:  []ir.Modifier{ir.ModifierTypeAlias},
		Type:       &ir.TypeRef{Name: typ},
	}
}

// associatedType returns an associated type of a trait (type Item: Bound
// where ...;) as a type_alias field whose type is its bounds. It is public in
// a trait; elsewhere (an extern type in an extern block) it has its own
// visibility.
func (w *walker) associatedType(node *sitter.Node, in container) ir.DistilledNode {
	name := w.nameWithGenerics(node)
	if name == "" {
		return nil
	}
	field := &ir.DistilledField{
		BaseNode:   ir.BaseNode{Location: w.location(node)},
		Name:       name,
		Visibility: w.memberVisibility(node, in),
		Modifiers:  []ir.Modifier{ir.ModifierTypeAlias},
	}
	if bounds := node.ChildByFieldName("bounds"); bounds != nil {
		typ := strings.TrimSpace(strings.TrimPrefix(w.flat(bounds), ":"))
		if where := w.whereClause(node); where != "" {
			typ += " " + where
		}
		field.Type = &ir.TypeRef{Name: typ}
	}
	return field
}

// comment returns the comment of a line_comment or block_comment node. The
// text loses its delimiters and the doc marker ("/" or "!") after them. The
// grammar's markers decide the format: doc for ///, //!, /** and /*!
// (inner for //! and /*!), line for other // comments (also ////) and block
// for other /* */ comments.
func (w *walker) comment(node *sitter.Node) *ir.DistilledComment {
	raw := w.text(node)
	format, text, marker := ir.CommentLine, strings.TrimPrefix(raw, "//"), "/"
	if node.Kind() == "block_comment" {
		format, marker = ir.CommentBlock, "*"
		text = strings.TrimSuffix(strings.TrimPrefix(raw, "/*"), "*/")
		text = strings.ReplaceAll(text, "\r\n", "\n")
	}
	text = strings.TrimPrefix(strings.TrimPrefix(text, marker), "!")
	inner := node.ChildByFieldName("inner") != nil
	if inner || node.ChildByFieldName("outer") != nil {
		format = ir.CommentDoc
	}

	loc := w.location(node)
	if end := node.EndPosition(); end.Column == 0 && end.Row > node.StartPosition().Row {
		// A doc line comment ends at column 0 of the next line, after its
		// newline; its text is on the line before.
		loc.EndLine = int(end.Row + w.rowOffset)
		loc.EndColumn = loc.StartColumn + len(strings.TrimRight(raw, "\r\n"))
	}
	if node.Kind() == "block_comment" && format == ir.CommentDoc {
		text = stripGutters(text)
	}
	return &ir.DistilledComment{
		BaseNode: ir.BaseNode{Location: loc},
		Text:     strings.TrimSpace(text),
		Format:   format,
		Inner:    inner,
	}
}

// stripGutters removes the " * " that starts each line of a block doc comment
// after the first, when every such line has one or is blank, as rustdoc does.
// Text that is indented more than the gutter keeps its relative indent.
func stripGutters(text string) string {
	lines := strings.Split(text, "\n")
	if len(lines) < 2 {
		return text
	}
	for _, line := range lines[1:] {
		if t := strings.TrimSpace(line); t != "" && t[0] != '*' {
			return text
		}
	}
	for i := 1; i < len(lines); i++ {
		line := strings.TrimLeft(lines[i], " \t")
		if strings.HasPrefix(line, "*") {
			line = strings.TrimPrefix(strings.TrimPrefix(line, "*"), " ")
		}
		lines[i] = strings.TrimRight(line, " \t")
	}
	return strings.Join(lines, "\n")
}

// visibilityModifier returns the visibility_modifier child of node, or nil.
func (w *walker) visibilityModifier(node *sitter.Node) *sitter.Node {
	for _, child := range w.children(node) {
		if child.Kind() == "visibility_modifier" {
			return &child
		}
	}
	return nil
}

// visibility maps the visibility of node: none is private, and a
// visibility_modifier maps as visibilityOf says.
func (w *walker) visibility(node *sitter.Node) ir.Visibility {
	modifier := w.visibilityModifier(node)
	if modifier == nil {
		return ir.VisibilityPrivate
	}
	return w.visibilityOf(modifier)
}

// memberVisibility is the visibility of node, an item in a list of kind in.
// Trait members, and the members of a trait impl that have no visibility of
// their own, are public: they take no visibility keyword and are as visible
// as the trait.
func (w *walker) memberVisibility(node *sitter.Node, in container) ir.Visibility {
	if in == inTrait || in == inTraitImpl && w.visibilityModifier(node) == nil {
		return ir.VisibilityPublic
	}
	return w.visibility(node)
}

// visibilityOf maps a visibility_modifier: pub(crate) and the 2015 crate are
// internal, pub(super) and pub(in path) protected, pub(self) private, and
// any other pub public.
func (w *walker) visibilityOf(modifier *sitter.Node) ir.Visibility {
	vis := strings.Join(strings.Fields(w.code(modifier)), "")
	switch {
	case vis == "crate", strings.HasPrefix(vis, "pub(crate)"):
		return ir.VisibilityInternal
	case strings.HasPrefix(vis, "pub(super)"), strings.HasPrefix(vis, "pub(in"):
		return ir.VisibilityProtected
	case strings.HasPrefix(vis, "pub(self)"):
		return ir.VisibilityPrivate
	case strings.HasPrefix(vis, "pub"):
		return ir.VisibilityPublic
	}
	return ir.VisibilityPrivate
}

// visibilityPath returns the path of a pub(in path) modifier ("crate::outer"),
// or "" for any other visibility.
func (w *walker) visibilityPath(modifier *sitter.Node) string {
	text := strings.Join(strings.Fields(w.code(modifier)), " ")
	text = strings.TrimSpace(strings.TrimPrefix(text, "pub"))
	text = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(text, "("), ")"))
	if !strings.HasPrefix(text, "in ") {
		return ""
	}
	return strings.Join(strings.Fields(text[3:]), "")
}

// nameWithGenerics returns the name of node followed by its generic
// parameters as written ("longest<'a, T>"), or "" when it has no name.
func (w *walker) nameWithGenerics(node *sitter.Node) string {
	name := node.ChildByFieldName("name")
	if name == nil {
		return ""
	}
	text := w.text(name)
	if params := node.ChildByFieldName("type_parameters"); params != nil {
		text += w.generics(params)
	}
	return text
}

// generics returns the text of a type_parameters node. A list written over
// several lines is normalised, and its angle brackets lose the spaces and
// the trailing comma inside them: "<\n    T,\n>" becomes "<T>".
func (w *walker) generics(node *sitter.Node) string {
	text, changed := w.flatRange(node, node.StartByte(), node.EndByte())
	if changed && strings.HasPrefix(text, "<") && strings.HasSuffix(text, ">") {
		inner := strings.TrimSpace(text[1 : len(text)-1])
		text = "<" + strings.TrimSpace(strings.TrimSuffix(inner, ",")) + ">"
	}
	return text
}

// whereClause returns the where clause of node ("where T: Clone,"), with a
// clause written over several lines normalised; its trailing comma stays.
func (w *walker) whereClause(node *sitter.Node) string {
	for _, child := range w.children(node) {
		if child.Kind() == "where_clause" {
			return w.flat(&child)
		}
	}
	return ""
}

// setWhere records the where clause of node, the header of class, in its
// Rust extensions, without a trailing comma: the header goes on with " {" or
// ";".
func (w *walker) setWhere(class *ir.DistilledClass, node *sitter.Node) {
	if where := w.whereClause(node); where != "" {
		rustExtensions(&class.BaseNode).Where = strings.TrimSuffix(where, ",")
	}
}

// rustExtensions returns the Rust extensions of base, created when it has
// none.
func rustExtensions(base *ir.BaseNode) *ir.RustExtensions {
	if base.Extensions == nil {
		base.Extensions = &ir.NodeExtensions{}
	}
	if base.Extensions.Rust == nil {
		base.Extensions.Rust = &ir.RustExtensions{}
	}
	return base.Extensions.Rust
}

// text returns the source text of node.
func (w *walker) text(node *sitter.Node) string {
	return string(w.source[node.StartByte():node.EndByte()])
}

// flat returns the text of node for a signature: as written when it is one
// line without comments, otherwise without its comments and normalised.
func (w *walker) flat(node *sitter.Node) string {
	text, _ := w.flatRange(node, node.StartByte(), node.EndByte())
	return text
}

// flatRange is flat for the bytes start to end of node, and also reports
// whether the text was normalised.
func (w *walker) flatRange(node *sitter.Node, start, end uint) (string, bool) {
	text, cut := w.codeRange(node, start, end)
	if cut || strings.ContainsAny(text, "\r\n") {
		return normalize(text), true
	}
	return text, false
}

// code returns the source text of node without the comments inside it.
func (w *walker) code(node *sitter.Node) string {
	text, _ := w.codeRange(node, node.StartByte(), node.EndByte())
	return text
}

// codeRange returns the source bytes start to end, which lie inside node,
// with each comment inside them replaced by a space, and whether there was
// one.
func (w *walker) codeRange(node *sitter.Node, start, end uint) (string, bool) {
	text := string(w.source[start:end])
	if !strings.Contains(text, "//") && !strings.Contains(text, "/*") {
		return text, false
	}
	var b strings.Builder
	pos := start
	w.cutComments(node, start, end, &pos, &b)
	if pos == start {
		return text, false
	}
	b.Write(w.source[pos:end])
	return b.String(), true
}

// cutComments writes to b the source from *pos up to each comment inside
// node that lies between start and end, writes a space for the comment, and
// moves *pos past it.
func (w *walker) cutComments(node *sitter.Node, start, end uint, pos *uint, b *strings.Builder) {
	for _, child := range w.children(node) {
		if child.EndByte() <= start || child.StartByte() >= end {
			continue
		}
		if isComment(&child) {
			b.Write(w.source[*pos:child.StartByte()])
			b.WriteByte(' ')
			*pos = child.EndByte()
			continue
		}
		if child.ChildCount() > 0 {
			w.cutComments(&child, start, end, pos, b)
		}
	}
}

// isComment reports whether node is a Rust comment.
func isComment(node *sitter.Node) bool {
	return node.Kind() == "line_comment" || node.Kind() == "block_comment"
}

// location converts the position of node to an IR location in the file.
func (w *walker) location(node *sitter.Node) ir.Location {
	start, end := node.StartPosition(), node.EndPosition()
	return ir.Location{
		StartLine:   int(start.Row+w.rowOffset) + 1,
		StartColumn: int(w.column(start)) + 1,
		EndLine:     int(end.Row+w.rowOffset) + 1,
		EndColumn:   int(w.column(end)) + 1,
	}
}

// column returns the 0-based column in the file of point, a position in
// w.source.
func (w *walker) column(point sitter.Point) uint {
	if point.Row == 0 {
		return point.Column + w.colOffset
	}
	return point.Column
}

// lastRow returns the row of the last character of node: a node that ends
// after a newline (a doc line comment at its end) ends on the row before.
func lastRow(node *sitter.Node) int {
	end := node.EndPosition()
	if end.Column == 0 && end.Row > node.StartPosition().Row {
		return int(end.Row) - 1
	}
	return int(end.Row)
}

// collapse replaces each run of white space in s with one space and trims
// its ends.
func collapse(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// normalize returns s on one line: runs of white space collapsed to one
// space, no space after "(", "[" or "{" nor before ")", "]" or "}", and no
// comma directly before a closing bracket.
func normalize(s string) string {
	return squeeze(s, true)
}

// normalizeTokens is normalize for the tokens a macro matches, whose commas
// are tokens too: they all stay.
func normalizeTokens(s string) string {
	return squeeze(s, false)
}

// squeeze is normalize; dropCommas says whether a comma directly before a
// closing bracket goes.
func squeeze(s string, dropCommas bool) string {
	s = collapse(s)
	closes := func(i int) bool { return i < len(s) && strings.IndexByte(")]}", s[i]) >= 0 }
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == ' ' && (len(out) > 0 && strings.IndexByte("([{", out[len(out)-1]) >= 0 || closes(i+1)):
			continue
		case dropCommas && c == ',' && (closes(i+1) || i+1 < len(s) && s[i+1] == ' ' && closes(i+2)):
			continue
		}
		out = append(out, c)
	}
	return string(out)
}
