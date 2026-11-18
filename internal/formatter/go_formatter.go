package formatter

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/janreges/ai-distiller/internal/ir"
)

// GoFormatter implements language-specific formatting for Go
type GoFormatter struct {
	BaseLanguageFormatter
	// inImports is true while the "import (" block is open
	inImports bool
	// group is the span of the const or var group that is open, nil when
	// none is (DistilledField.DeclGroup)
	group *ir.Location
}

// Reset resets the formatter state for a new file
func (f *GoFormatter) Reset() {
	f.inImports = false
	f.group = nil
}

// NewGoFormatter creates a new Go formatter
func NewGoFormatter() LanguageFormatter {
	return &GoFormatter{
		BaseLanguageFormatter: NewBaseLanguageFormatter("go"),
	}
}

// goIndent returns the indentation of nesting level n. Go output indents with
// one tab per level, as gofmt does, so it is never larger than the source.
func goIndent(n int) string {
	return strings.Repeat("\t", n)
}

// FormatNodes implements SiblingFormatter: it writes the top-level nodes of
// a file, all imports in one "import (" block, and places a comment by the
// nodes around it:
//   - a comment that ends the line of the node after it (the parser puts the
//     comment at the end of an import's or a const, var or type spec's line
//     right before that node) is written at the end of the node's last line;
//   - a comment inside the declaration after it (written in its signature,
//     type or value, which the parser also puts right before it) is written
//     with it (formatWithComments);
//   - a comment between two imports, or directly above an import (its doc),
//     goes in the import block, indented, so that the import filter drops it
//     with its import, as does one written after the last import of a block
//     (importBlockEnd); any other node closes the block;
//   - the consts or vars of one parenthesized declaration (DeclGroup) print
//     in one "const (" or "var (" block, one line each, with the comments
//     written inside the declaration between them, indented, in place
//     (groupOf); any other node closes the block;
//   - the comments that sit on a declaration or on the import block
//     (sitsOn: a doc) are held until it is written, and the blank line that
//     sets it off from the node before, or that sets the first of them off
//     from a comment it is apart from, goes above them, so that a doc stands
//     directly on its declaration;
//   - any other comment is set off by a blank line from a node before it, or
//     from a comment it is apart from in the source.
func (f *GoFormatter) FormatNodes(w io.Writer, nodes []ir.DistilledNode, indent int) error {
	nodes = mergeSpecs(nodes)
	var held, trailing []string
	heldApart := false // the held comments are apart from the node before
	write := func(text string) error {
		if len(held) > 0 {
			blank := ""
			if strings.HasPrefix(text, "\n") {
				blank, text = "\n", text[1:]
			}
			if heldApart {
				blank = "\n"
			}
			text = blank + strings.Join(held, "") + text
			held, heldApart = nil, false
		}
		_, err := io.WriteString(w, text)
		return err
	}
	var prev ir.DistilledNode        // the last node written
	var inner []*ir.DistilledComment // comments inside the next declaration
	for i, node := range nodes {
		c, isComment := node.(*ir.DistilledComment)
		if isComment && i+1 < len(nodes) && endsLineOf(c, nodes[i+1]) {
			trailing = append(trailing, c.Text)
			continue
		}
		if isComment && inside(c, nextNonComment(nodes, i)) {
			inner = append(inner, c)
			continue
		}
		_, isImport := node.(*ir.DistilledImport)
		inBlock := isImport || isComment && (f.inImportBlock(nodes, i) || f.inImports && importBlockEnd(c))
		if !inBlock && f.inImports {
			if err := write(goIndent(indent) + ")\n"); err != nil {
				return err
			}
			f.inImports = false
		}
		if inBlock && !f.inImports {
			if err := write("\n" + goIndent(indent) + "import (\n"); err != nil {
				return err
			}
			f.inImports = true
		}
		group := f.groupOf(nodes, i)
		if f.group != nil && !sameGroup(f.group, group) {
			if err := write(goIndent(indent) + ")\n"); err != nil {
				return err
			}
			f.group = nil
		}
		if group != nil {
			// A line of the group; the comments held above it go above
			// "const (", set off from the node before by a blank line
			if f.group == nil {
				if err := write("\n" + goIndent(indent) + groupKeyword(nodes, i) + " (\n"); err != nil {
					return err
				}
				f.group = group
			}
			var b strings.Builder
			if err := f.formatWithComments(&b, node, indent+1, trailing, inner); err != nil {
				return err
			}
			trailing, inner = nil, nil
			if err := write(b.String()); err != nil {
				return err
			}
			prev = node
			continue
		}
		nodeIndent := indent
		if inBlock {
			nodeIndent++
		}
		var b strings.Builder
		if err := f.formatWithComments(&b, node, nodeIndent, trailing, inner); err != nil {
			return err
		}
		trailing, inner = nil, nil
		text := b.String()
		switch {
		case isComment && !inBlock && sitsOn(nodes, i):
			if len(held) == 0 {
				heldApart = prev != nil && apart(prev, c)
			}
			held = append(held, text)
			continue
		case isComment && !inBlock && prev != nil && apart(prev, c):
			text = "\n" + text
		case !isComment && !inBlock && prev != nil && prev.GetNodeKind() == ir.KindComment &&
			!strings.HasPrefix(text, "\n") && apart(prev, node):
			// The package clause, set off from a comment above it that is
			// not its doc (a copyright header)
			text = "\n" + text
		case isImport && prev != nil && prev.GetNodeKind() == ir.KindComment && importBlockEnd(prev.(*ir.DistilledComment)):
			// The import of the next declaration, set off from the end of
			// the block before
			text = "\n" + text
		}
		if err := write(text); err != nil {
			return err
		}
		prev = node
	}
	if f.inImports || f.group != nil {
		if err := write(goIndent(indent) + ")\n"); err != nil {
			return err
		}
		f.inImports, f.group = false, nil
	}
	return write("")
}

// mergeSpecs returns nodes with the names of each const or var spec that
// declares several (DistilledField.Spec) merged into one field, which
// prints the spec on one line as written: `a, b int`, `x, y = 1, 2`,
// `a, b = f()`. The merged field takes the place of the spec's last name
// left, spanning from its first one, so the comments between the names
// (inside a value) stay before it, inside it, and the one at the end of
// the spec's line right before it. Where the places of the names matter,
// a hidden name prints as _ and the values stay, as go doc prints it: in a
// const, whose values a later spec may repeat (`const _, Y = 1, 2`, then
// `M, _`), and in a var assigned from one call (`var _, B = f()`). From
// any other var it is left out with its own value (`var Key = "public"` of
// `var Key, secret = "public", "s3cr3t"`, `var A int` of `var A, b int`).
func mergeSpecs(nodes []ir.DistilledNode) []ir.DistilledNode {
	out := make([]ir.DistilledNode, 0, len(nodes))
	for i := 0; i < len(nodes); i++ {
		first, ok := nodes[i].(*ir.DistilledField)
		if !ok || first.Spec == nil {
			out = append(out, nodes[i])
			continue
		}
		// The names of the spec left, with the comments between them
		names := []*ir.DistilledField{first}
		var between, pending []ir.DistilledNode
		last := i
		for j := i + 1; j < len(nodes); j++ {
			if c, ok := nodes[j].(*ir.DistilledComment); ok {
				pending = append(pending, c)
				continue
			}
			next, ok := nodes[j].(*ir.DistilledField)
			if !ok || next.Spec != first.Spec {
				break
			}
			names = append(names, next)
			between = append(between, pending...)
			pending, last = nil, j
		}
		merged := *names[len(names)-1]
		merged.Location.StartLine = first.Location.StartLine
		merged.Location.StartColumn = first.Location.StartColumn
		merged.Location.StartByte = first.Location.StartByte
		merged.Type = first.Type
		spec := first.Spec
		call := len(spec.Values) > 0 && len(spec.Values) != len(spec.Names)
		var printed, values []string
		if call || slices.Contains(first.Modifiers, ir.ModifierFinal) {
			left := make(map[string]bool, len(names))
			for _, n := range names {
				left[n.Name] = true
			}
			for _, name := range spec.Names {
				if !left[name] {
					name = "_"
				}
				printed = append(printed, name)
			}
			values = spec.Values
		} else {
			// A var with one value per name or none: no place matters
			for _, n := range names {
				printed = append(printed, n.Name)
				if n.DefaultValue != "" {
					values = append(values, n.DefaultValue)
				}
			}
		}
		merged.Name = strings.Join(printed, ", ")
		merged.DefaultValue = strings.Join(values, ", ")
		merged.Spec = nil
		out = append(append(out, between...), &merged)
		i = last
	}
	return out
}

// groupOf returns the span of the const or var group that nodes[i] prints
// in, or nil: a field's DeclGroup; for a comment written inside a group's
// span, after its keyword and before its ")", the open group or the group of
// the field after it (the doc of a group's first spec goes in the group,
// the group's own doc above it). A comment of a group none of whose fields
// is left prints outside.
func (f *GoFormatter) groupOf(nodes []ir.DistilledNode, i int) *ir.Location {
	switch n := nodes[i].(type) {
	case *ir.DistilledField:
		return n.DeclGroup
	case *ir.DistilledComment:
		if f.group != nil && withinGroup(n.Location, f.group) {
			return f.group
		}
		if next, ok := nextNonComment(nodes, i).(*ir.DistilledField); ok && next.DeclGroup != nil &&
			withinGroup(n.Location, next.DeclGroup) {
			return next.DeclGroup
		}
	}
	return nil
}

// withinGroup reports whether at starts inside group, after its first
// position and before its last line's end.
func withinGroup(at ir.Location, group *ir.Location) bool {
	if at.StartLine <= 0 {
		return false
	}
	afterStart := at.StartLine > group.StartLine || at.StartLine == group.StartLine && at.StartColumn > group.StartColumn
	beforeEnd := at.StartLine < group.EndLine || at.StartLine == group.EndLine && at.StartColumn < group.EndColumn
	return afterStart && beforeEnd
}

// sameGroup reports whether a and b are the span of one group.
func sameGroup(a, b *ir.Location) bool {
	return a != nil && b != nil && a.StartLine == b.StartLine && a.StartColumn == b.StartColumn
}

// groupKeyword returns the keyword of the group nodes[i] opens, that of the
// field it is or comes before: const for a const, var for a var.
func groupKeyword(nodes []ir.DistilledNode, i int) string {
	field, ok := nodes[i].(*ir.DistilledField)
	if !ok {
		field, ok = nextNonComment(nodes, i).(*ir.DistilledField)
	}
	if ok && slices.Contains(field.Modifiers, ir.ModifierFinal) {
		return "const"
	}
	return "var"
}

// sitsOn reports whether the comment nodes[i] sits on the node after the
// comments that follow it: on the import block as the import declaration's
// doc (ImportDoc; a free comment before the imports, such as a file header,
// does not), or on a declaration (the package clause included) as one of
// the comments right above it, each a doc comment or ending on the line above
// the next one, or above "const (" for a const or var of a group. The
// comment at the end of the declaration's line and those inside it, or
// inside its group, are skipped.
func sitsOn(nodes []ir.DistilledNode, i int) bool {
	j := i + 1
	for j < len(nodes) && nodes[j].GetNodeKind() == ir.KindComment {
		j++
	}
	if j == len(nodes) {
		return false
	}
	switch nodes[j].(type) {
	case *ir.DistilledImport:
		c, ok := nodes[i].(*ir.DistilledComment)
		return ok && importDoc(c)
	case *ir.DistilledPackage, *ir.DistilledField, *ir.DistilledClass, *ir.DistilledInterface,
		*ir.DistilledFunction, *ir.DistilledTypeAlias:
	default:
		return false
	}
	decl := nodes[j]
	below := decl.GetLocation().StartLine
	// A const or var of a group: the comments above sit on its "const ("
	// line, those inside the group print in it
	var group *ir.Location
	if field, ok := decl.(*ir.DistilledField); ok && field.DeclGroup != nil {
		group = field.DeclGroup
		below = group.StartLine
	}
	for k := j - 1; k >= i; k-- {
		c, ok := nodes[k].(*ir.DistilledComment)
		if !ok {
			return false
		}
		if endsLineOf(c, decl) || inside(c, decl) || group != nil && withinGroup(c.Location, group) {
			continue
		}
		loc := c.Location
		if !c.IsDoc() && (loc.StartLine <= 0 || loc.EndLine+1 != below) {
			return false
		}
		if loc.StartLine > 0 {
			below = loc.StartLine
		}
	}
	return true
}

// importDoc reports whether c is the doc of an import declaration.
func importDoc(c *ir.DistilledComment) bool {
	return c.Extensions != nil && c.Extensions.Go != nil && c.Extensions.Go.ImportDoc
}

// importBlockEnd reports whether c is written in an import block after its
// last import.
func importBlockEnd(c *ir.DistilledComment) bool {
	return c.Extensions != nil && c.Extensions.Go != nil && c.Extensions.Go.ImportBlockEnd
}

// apart reports whether node is set off by a blank line from prev, the node
// written before it: always after a node that is not a comment, after a
// comment only when a line lies between them in the source.
func apart(prev, node ir.DistilledNode) bool {
	if prev.GetNodeKind() != ir.KindComment {
		return true
	}
	end := prev.GetLocation().EndLine
	return end > 0 && node.GetLocation().StartLine > end+1
}

// inImportBlock reports whether the comment nodes[i] goes in the import
// block: an import follows the comments after it, and either the block is
// open (the comment lies between two imports) or the comment is one of the
// run of comments directly above that import, each on the line above the
// next, the last on the line above the import (a comment at the end of the
// import's line is skipped).
func (f *GoFormatter) inImportBlock(nodes []ir.DistilledNode, i int) bool {
	j := i + 1
	for j < len(nodes) && nodes[j].GetNodeKind() == ir.KindComment {
		j++
	}
	if j == len(nodes) || nodes[j].GetNodeKind() != ir.KindImport {
		return false
	}
	if f.inImports {
		return true
	}
	imp := nodes[j].GetLocation()
	below := imp.StartLine
	for k := j - 1; k >= i; k-- {
		loc := nodes[k].GetLocation()
		if loc.StartLine >= imp.StartLine && loc.StartLine > 0 {
			continue
		}
		if loc.StartLine <= 0 || loc.EndLine+1 != below {
			return false
		}
		below = loc.StartLine
	}
	return true
}

// formatWithComments writes node with the comments in trailing at the end of
// its last line, and the comments in inner, written inside it: a function
// whose signature holds them prints that signature as written, comments
// included (SourceSignature); under any other declaration, whose value or
// type prints as {...} or rebuilt, they print one level deeper, in source
// order, so that they read as part of it.
func (f *GoFormatter) formatWithComments(w io.Writer, node ir.DistilledNode, indent int, trailing []string,
	inner []*ir.DistilledComment) error {
	if len(trailing) == 0 && len(inner) == 0 {
		return f.FormatNode(w, node, indent)
	}
	// A const's note that iota counts hidden specs goes before the comments
	// at the end of its line as a block comment, so that the two read apart
	note := ""
	if field, ok := node.(*ir.DistilledField); ok && field.IotaCountsHidden && len(trailing) > 0 {
		plain := *field
		plain.IotaCountsHidden = false
		node, note = &plain, " /* "+iotaCountsHiddenNote+" */"
	}
	var b strings.Builder
	if fn, ok := node.(*ir.DistilledFunction); ok && fn.SourceSignature != "" && len(inner) > 0 {
		f.formatFunctionAsWritten(&b, fn, goIndent(indent))
		inner = nil
	} else if err := f.FormatNode(&b, node, indent); err != nil {
		return err
	}
	line := strings.TrimSuffix(b.String(), "\n") + note
	for _, text := range trailing {
		line += " // " + text
	}
	if _, err := fmt.Fprintln(w, line); err != nil {
		return err
	}
	for _, c := range inner {
		if err := f.formatComment(w, c, goIndent(indent+1)); err != nil {
			return err
		}
	}
	return nil
}

// formatFunctionAsWritten writes a top-level function or method with its
// signature as written (SourceSignature), set off by a blank line, then its
// body as formatFunction does.
func (f *GoFormatter) formatFunctionAsWritten(w io.Writer, fn *ir.DistilledFunction, indent string) {
	fmt.Fprintf(w, "\n%s%s", indent, indentLines(fn.SourceSignature, indent))
	if fn.Implementation != "" {
		fmt.Fprint(w, renderBodyVerbatim(fn.Implementation, indent))
	} else {
		fmt.Fprintln(w)
	}
}

// indentLines returns text with indent before each of its lines after the
// first that is not empty: a SourceSignature's lines keep only their
// indentation relative to its first line.
func indentLines(text, indent string) string {
	if indent == "" {
		return text
	}
	lines := strings.Split(text, "\n")
	for i := 1; i < len(lines); i++ {
		if lines[i] != "" {
			lines[i] = indent + lines[i]
		}
	}
	return strings.Join(lines, "\n")
}

// nextNonComment returns the first node after nodes[i] that is not a
// comment, or nil.
func nextNonComment(nodes []ir.DistilledNode, i int) ir.DistilledNode {
	for _, n := range nodes[i+1:] {
		if n.GetNodeKind() != ir.KindComment {
			return n
		}
	}
	return nil
}

// inside reports whether comment c is written inside decl, a declaration or
// member: within its lines, after its start. The parser puts such a comment
// (in a signature, a type or a value) right before decl.
func inside(c *ir.DistilledComment, decl ir.DistilledNode) bool {
	switch decl.(type) {
	case *ir.DistilledField, *ir.DistilledFunction, *ir.DistilledTypeAlias,
		*ir.DistilledClass, *ir.DistilledInterface:
	default:
		return false
	}
	at, d := c.Location, decl.GetLocation()
	return at.StartLine > 0 && at.EndLine <= d.EndLine &&
		(at.StartLine > d.StartLine || at.StartLine == d.StartLine && at.StartColumn > d.StartColumn)
}

// FormatNode implements LanguageFormatter. An import is one line of the
// import block, which FormatNodes opens and closes.
func (f *GoFormatter) FormatNode(w io.Writer, node ir.DistilledNode, indent int) error {
	indentStr := goIndent(indent)

	switch n := node.(type) {
	case *ir.DistilledPackage:
		return f.formatPackage(w, n, indentStr)
	case *ir.DistilledImport:
		return f.formatImport(w, n, indentStr)
	case *ir.DistilledComment:
		// The comments inside a function body are not nodes: the body
		// prints them verbatim (ASTParser.claimDeclComments)
		return f.formatComment(w, n, indentStr)
	case *ir.DistilledField:
		return f.formatField(w, n, indentStr)
	case *ir.DistilledClass:
		return f.formatStruct(w, n, indent)
	case *ir.DistilledInterface:
		return f.formatInterface(w, n, indent)
	case *ir.DistilledFunction:
		// Check if this is a method (has receiver) or regular function
		if f.isMethod(n) {
			receiverType := f.getReceiverTypeName(n)
			return f.formatMethod(w, n, receiverType, indentStr)
		} else {
			return f.formatFunction(w, n, indentStr)
		}
	case *ir.DistilledTypeAlias:
		return f.formatTypeAlias(w, n, indentStr)
	default:
		// Skip unknown nodes
		reportUnhandled("go", node)
		return nil
	}
}

func (f *GoFormatter) formatPackage(w io.Writer, pkg *ir.DistilledPackage, indent string) error {
	// Package comments are handled separately as DistilledComment nodes
	fmt.Fprintf(w, "%spackage %s\n", indent, pkg.Name)
	return nil
}

func (f *GoFormatter) formatImport(w io.Writer, imp *ir.DistilledImport, indent string) error {
	if len(imp.Symbols) > 0 && imp.Symbols[0].Alias != "" {
		// Aliased import
		fmt.Fprintf(w, "%s%s \"%s\"", indent, imp.Symbols[0].Alias, imp.Module)
	} else if len(imp.Symbols) > 0 && imp.Symbols[0].Name == "." {
		// Dot import
		fmt.Fprintf(w, "%s. \"%s\"", indent, imp.Module)
	} else if len(imp.Symbols) > 0 && imp.Symbols[0].Name == "_" {
		// Blank import
		fmt.Fprintf(w, "%s_ \"%s\"", indent, imp.Module)
	} else {
		// Standard import
		fmt.Fprintf(w, "%s\"%s\"", indent, imp.Module)
	}

	// Comments are handled separately as DistilledComment nodes
	fmt.Fprintln(w)

	return nil
}

func (f *GoFormatter) formatComment(w io.Writer, comment *ir.DistilledComment, indent string) error {
	// Handle build constraints specially
	if strings.HasPrefix(comment.Text, "@build_constraint(") {
		constraint := strings.TrimPrefix(comment.Text, "@build_constraint(")
		constraint = strings.TrimSuffix(constraint, ")")
		fmt.Fprintf(w, "//go:build %s\n", constraint)
		return nil
	}

	// Regular comment
	lines := strings.Split(comment.Text, "\n")
	for _, line := range lines {
		if line != "" {
			fmt.Fprintf(w, "%s// %s\n", indent, line)
		} else {
			fmt.Fprintf(w, "%s//\n", indent)
		}
	}
	return nil
}

// iotaCountsHiddenNote is the comment on a const marked IotaCountsHidden.
const iotaCountsHiddenNote = "iota counts hidden specs"

// formatField writes a const or var: in an open group (FormatNodes) as a
// line of the group, Name [Type] [= Value], which a const without a value
// repeats the expression of the spec before; else as a declaration of its
// own, set off by a blank line at the top level. Its comments are nodes of
// their own.
func (f *GoFormatter) formatField(w io.Writer, field *ir.DistilledField, indent string) error {
	line := field.Name
	if field.Type != nil && field.Type.Name != "" {
		line += " " + field.Type.Name
	}
	if field.DefaultValue != "" {
		line += " = " + field.DefaultValue
	}
	if field.IotaCountsHidden {
		// Its value is none the specs printed before it give; a block
		// comment before a comment of the line (formatWithComments)
		line += " // " + iotaCountsHiddenNote
	}
	if f.group != nil {
		fmt.Fprintf(w, "%s%s\n", indent, line)
		return nil
	}
	if indent == "" {
		fmt.Fprintln(w)
	}
	keyword := "var"
	if slices.Contains(field.Modifiers, ir.ModifierFinal) {
		keyword = "const"
	}
	fmt.Fprintf(w, "%s%s %s\n", indent, keyword, line)
	return nil
}

func (f *GoFormatter) formatStruct(w io.Writer, class *ir.DistilledClass, indent int) error {
	indentStr := goIndent(indent)

	// Class comments are handled separately

	// Format struct declaration
	fmt.Fprintf(w, "\n%s%sstruct", indentStr, typeDeclHead(class.Name, class.Modifiers))

	if len(class.Children) == 0 {
		fmt.Fprintln(w, " {}")
		return nil
	}
	// Fields with their comments; methods print at file level, in source
	// order, as top-level functions
	fmt.Fprintln(w, " {")
	if err := f.formatMembers(w, class.Children, indent+1); err != nil {
		return err
	}
	fmt.Fprintf(w, "%s}\n", indentStr)
	return nil
}

func (f *GoFormatter) formatInterface(w io.Writer, intf *ir.DistilledInterface, indent int) error {
	indentStr := goIndent(indent)

	// Interface comments are handled separately

	fmt.Fprintf(w, "\n%s%sinterface", indentStr, typeDeclHead(intf.Name, intf.Modifiers))

	if len(intf.Extends) == 0 && len(intf.Children) == 0 {
		fmt.Fprintln(w, " {}")
		return nil
	}
	fmt.Fprintln(w, " {")
	// The embedded elements, one per line, an embedded interface
	// (io.Reader) or a type set (~int | ~string), each as written, and the
	// methods, each with its comments
	if err := f.formatMembers(w, interfaceMembers(intf), indent+1); err != nil {
		return err
	}
	fmt.Fprintf(w, "%s}\n", indentStr)
	return nil
}

// interfaceMembers returns the members of an interface in the order they
// print: each embedded element of Extends, as an embedded field, where
// ExtendsAt says it is written among the children (its doc above it, the
// comment at the end of its line before it, as for a field), so that every
// comment stays with its element. Without the locations, the embedded
// elements come first.
func interfaceMembers(intf *ir.DistilledInterface) []ir.DistilledNode {
	embeds := make([]ir.DistilledNode, len(intf.Extends))
	for i, ext := range intf.Extends {
		field := &ir.DistilledField{Name: ext.Name, Type: &ir.TypeRef{Name: ext.Name},
			Modifiers: []ir.Modifier{ir.ModifierEmbedded}}
		if len(intf.ExtendsAt) == len(intf.Extends) {
			field.Location = intf.ExtendsAt[i]
		}
		embeds[i] = field
	}
	if len(embeds) == 0 || len(intf.ExtendsAt) != len(intf.Extends) {
		return append(embeds, intf.Children...)
	}
	members := make([]ir.DistilledNode, 0, len(embeds)+len(intf.Children))
	for _, child := range intf.Children {
		for len(embeds) > 0 && writtenBefore(embeds[0].GetLocation(), child) {
			members, embeds = append(members, embeds[0]), embeds[1:]
		}
		members = append(members, child)
	}
	return append(members, embeds...)
}

// writtenBefore reports whether the member at loc is written before child:
// child starts after it, or is a comment that starts below its last line
// (a comment on that line is the member's own, at the end of its line).
func writtenBefore(loc ir.Location, child ir.DistilledNode) bool {
	at := child.GetLocation()
	if child.GetNodeKind() == ir.KindComment {
		return at.StartLine > loc.EndLine
	}
	return at.StartLine > loc.StartLine || at.StartLine == loc.StartLine && at.StartColumn > loc.StartColumn
}

// formatMembers writes the children of a struct or interface body, one line
// each at indent: a field, an interface method, or a comment, which keeps
// its place among them. A comment that ends a member's line in the source
// (the parser puts it right before that member) is written at the end of
// that member's line instead, and one written inside the member (in a
// nested struct type, in a method's parameters) with it, as
// formatWithComments does.
func (f *GoFormatter) formatMembers(w io.Writer, children []ir.DistilledNode, indent int) error {
	indentStr := goIndent(indent)
	var trailing []string
	var inner []*ir.DistilledComment
	for i, child := range children {
		switch n := child.(type) {
		case *ir.DistilledComment:
			if i+1 < len(children) && endsLineOf(n, children[i+1]) {
				trailing = append(trailing, n.Text)
				continue
			}
			if inside(n, nextNonComment(children, i)) {
				inner = append(inner, n)
				continue
			}
			if err := f.formatComment(w, n, indentStr); err != nil {
				return err
			}
			continue
		case *ir.DistilledField:
			fmt.Fprint(w, indentStr+goFieldLine(n))
		case *ir.DistilledFunction:
			if n.SourceSignature != "" && len(inner) > 0 {
				// Its signature as written holds the comments inside it
				fmt.Fprint(w, indentStr+indentLines(n.SourceSignature, indentStr))
				inner = nil
			} else {
				fmt.Fprint(w, indentStr+f.interfaceMethodLine(n))
			}
		default:
			continue
		}
		for _, text := range trailing {
			fmt.Fprintf(w, " // %s", text)
		}
		trailing = nil
		fmt.Fprintln(w)
		// The comments inside a field's type, which prints as struct{...},
		// one level deeper
		for _, c := range inner {
			if err := f.formatComment(w, c, goIndent(indent+1)); err != nil {
				return err
			}
		}
		inner = nil
	}
	return nil
}

// endsLineOf reports whether comment c is written at the end of member's
// (last) line: one line of text that starts on that line, after the member
// starts. A member is a field, an interface method or a function, a const,
// var or type, an import, or the package clause.
func endsLineOf(c *ir.DistilledComment, member ir.DistilledNode) bool {
	switch member.(type) {
	case *ir.DistilledField, *ir.DistilledFunction, *ir.DistilledTypeAlias,
		*ir.DistilledClass, *ir.DistilledInterface, *ir.DistilledImport, *ir.DistilledPackage:
	default:
		return false
	}
	at, m := c.Location, member.GetLocation()
	return at.StartLine > 0 && !strings.Contains(c.Text, "\n") && at.StartLine == m.EndLine &&
		(at.StartLine > m.StartLine || at.StartColumn > m.StartColumn)
}

// goFieldLine returns a struct field as it prints, without indentation: an
// embedded field as its type, any other as its name and type, then its tag
// as written.
func goFieldLine(field *ir.DistilledField) string {
	line := field.Name
	if !slices.Contains(field.Modifiers, ir.ModifierEmbedded) && field.Type != nil && field.Type.Name != "" {
		line += " " + field.Type.Name
	}
	if field.Tag != "" {
		line += " " + field.Tag
	}
	return line
}

// interfaceMethodLine returns an interface method as it prints, without
// indentation: its name, parameters and results.
func (f *GoFormatter) interfaceMethodLine(fn *ir.DistilledFunction) string {
	var b strings.Builder
	b.WriteString(fn.Name + "(")
	f.formatParameters(&b, fn.Parameters)
	b.WriteString(")")
	if fn.Returns != nil && fn.Returns.Name != "" {
		b.WriteString(" " + fn.Returns.Name)
	}
	return b.String()
}

func (f *GoFormatter) formatFunction(w io.Writer, fn *ir.DistilledFunction, indent string) error {
	// Function comments are handled separately

	// Format compiler directives
	for _, dec := range fn.Decorators {
		fmt.Fprintf(w, "%s%s\n", indent, dec)
	}

	// Format function signature
	fmt.Fprintf(w, "\n%sfunc %s", indent, fn.Name)

	// Add generic type parameters if present
	if fn.TypeParams != nil && len(fn.TypeParams) > 0 {
		fmt.Fprintf(w, "[")
		for i, tp := range fn.TypeParams {
			if i > 0 {
				fmt.Fprintf(w, ", ")
			}
			fmt.Fprintf(w, "%s", tp.Name)
			if len(tp.Constraints) > 0 {
				fmt.Fprintf(w, " %s", tp.Constraints[0].Name)
			}
		}
		fmt.Fprintf(w, "]")
	}

	// Parameters
	fmt.Fprintf(w, "(")
	f.formatParameters(w, fn.Parameters)
	fmt.Fprintf(w, ")")

	// Return type
	if fn.Returns != nil && fn.Returns.Name != "" {
		fmt.Fprintf(w, " %s", fn.Returns.Name)
	}

	// Comments are handled separately

	// Implementation: the verbatim body, braces included
	if fn.Implementation != "" {
		fmt.Fprint(w, renderBodyVerbatim(fn.Implementation, indent))
	} else {
		fmt.Fprintln(w)
	}

	return nil
}

func (f *GoFormatter) formatMethod(w io.Writer, fn *ir.DistilledFunction, receiverType string, indent string) error {
	// Function comments are handled separately

	// Format compiler directives
	for _, dec := range fn.Decorators {
		fmt.Fprintf(w, "%s%s\n", indent, dec)
	}

	// Determine receiver from first parameter (if it exists)
	receiverStr := ""
	startParam := 0
	if len(fn.Parameters) > 0 {
		// Check if first parameter is the receiver
		// Methods have ModifierAbstract (though it might be removed)
		// or the first parameter might have special naming
		receiver := fn.Parameters[0]
		receiverName := receiver.Name
		if receiverName == "receiver" && len(fn.Parameters) > 1 {
			// Use second parameter name if available
			receiverName = "r"
		}
		receiverStr = fmt.Sprintf("(%s %s) ", receiverName, receiver.Type.Name)
		startParam = 1
	}

	// Format method signature, set off by a blank line like a function
	fmt.Fprintf(w, "\n%sfunc %s%s(", indent, receiverStr, fn.Name)

	// Parameters (skip receiver)
	params := fn.Parameters[startParam:]
	f.formatParameters(w, params)
	fmt.Fprintf(w, ")")

	// Return type
	if fn.Returns != nil && fn.Returns.Name != "" {
		fmt.Fprintf(w, " %s", fn.Returns.Name)
	}

	// Comments are handled separately

	// Implementation: the verbatim body, braces included
	if fn.Implementation != "" {
		fmt.Fprint(w, renderBodyVerbatim(fn.Implementation, indent))
	} else {
		fmt.Fprintln(w)
	}

	return nil
}

// formatTypeAlias prints a type declaration that is neither a struct nor an
// interface: an alias (modifier type_alias) as "type Alias = int", a defined
// type, which is a new type and not another name for its underlying one, as
// "type Named int".
func (f *GoFormatter) formatTypeAlias(w io.Writer, alias *ir.DistilledTypeAlias, indent string) error {
	// Type alias comments are handled separately

	fmt.Fprintf(w, "\n%s%s%s\n", indent, typeDeclHead(alias.Name, alias.Modifiers), alias.Type.Name)
	return nil
}

// typeDeclHead returns the start of a type declaration up to its type:
// "type Name " for a defined type, "type Name = " for an alias (the modifier
// type_alias), so that "type ID int" and "type Name = string" stay apart.
func typeDeclHead(name string, modifiers []ir.Modifier) string {
	if slices.Contains(modifiers, ir.ModifierTypeAlias) {
		return "type " + name + " = "
	}
	return "type " + name + " "
}

func (f *GoFormatter) formatParameters(w io.Writer, params []ir.Parameter) {
	for i, param := range params {
		if i > 0 {
			fmt.Fprintf(w, ", ")
		}
		if param.Name != "" {
			fmt.Fprintf(w, "%s", param.Name)
			if param.Type.Name != "" {
				fmt.Fprintf(w, " %s", param.Type.Name)
			}
		} else if param.Type.Name != "" {
			// Unnamed parameter
			fmt.Fprintf(w, "%s", param.Type.Name)
		}
	}
}

// isMethod checks if a function is a method (has receiver)
func (f *GoFormatter) isMethod(fn *ir.DistilledFunction) bool {
	// Check if function has AbstractMethod modifier (indicating it has a receiver)
	for _, mod := range fn.Modifiers {
		if mod == ir.ModifierAbstract {
			return true
		}
	}
	return false
}

// getReceiverTypeName extracts the receiver type name from a method
func (f *GoFormatter) getReceiverTypeName(fn *ir.DistilledFunction) string {
	if f.isMethod(fn) && len(fn.Parameters) > 0 {
		receiverType := fn.Parameters[0].Type.Name
		// Strip pointer if present (*User -> User)
		if strings.HasPrefix(receiverType, "*") {
			receiverType = receiverType[1:]
		}
		// Extract base type name for generic types (Cache[K,V] -> Cache)
		if bracketIndex := strings.Index(receiverType, "["); bracketIndex != -1 {
			return receiverType[:bracketIndex]
		}
		return receiverType
	}
	return ""
}
