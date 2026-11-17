package formatter

import (
	"bytes"
	"fmt"
	"io"
	"strings"

	"github.com/janreges/ai-distiller/internal/ir"
)

// esImportLine returns a JavaScript or TypeScript import as the source wrote
// it, with the module in single quotes and no semicolon:
//
//	import './polyfill'                  (no symbols: a side-effect import)
//	import D from 'm'                    (the symbol "default" aliased D)
//	import D, { A, B as C } from 'm'
//	import * as ns from 'm'              (the symbol "*" aliased ns)
//	import type { T } from 'm'           (IsType)
//	import { type T, V } from 'm'        (a symbol's IsType)
//	import x = require('m')              (import type "require", TypeScript)
//	import G = ns.H                      (import type "alias", TypeScript)
//	export import G = ns.H               (an alias with IsExport)
//
// A default import is recognised only as the first symbol, where the clause
// writes it; a later "default" symbol prints as `default as X` in braces.
func esImportLine(imp *ir.DistilledImport) string {
	if imp.ImportType == "require" || imp.ImportType == "alias" {
		local := ""
		if len(imp.Symbols) > 0 {
			local = imp.Symbols[0].Alias
		}
		export := ""
		if imp.IsExport {
			export = "export "
		}
		if imp.ImportType == "require" {
			return fmt.Sprintf("%simport %s = require('%s')", export, local, imp.Module)
		}
		return fmt.Sprintf("%simport %s = %s", export, local, imp.Module)
	}

	var clause []string
	var named []string
	for i, sym := range imp.Symbols {
		switch {
		case i == 0 && sym.Name == "default" && sym.Alias != "" && !sym.IsType:
			clause = append(clause, sym.Alias)
		case sym.Name == "*" && sym.Alias != "":
			clause = append(clause, "* as "+sym.Alias)
		case sym.Name != "":
			named = append(named, esSpecifier(sym))
		}
	}
	if len(named) > 0 {
		clause = append(clause, "{ "+strings.Join(named, ", ")+" }")
	}

	if len(clause) == 0 {
		return fmt.Sprintf("import '%s'", imp.Module)
	}
	typePrefix := ""
	if imp.IsType {
		typePrefix = "type "
	}
	return fmt.Sprintf("import %s%s from '%s'", typePrefix, strings.Join(clause, ", "), imp.Module)
}

// writeExport prints an export statement that declares nothing at indent:
// esExportLine, or with --implementation=1 the whole expression of
// `export default` or `export =` (the export's Implementation) as written.
func writeExport(w io.Writer, exp *ir.DistilledExport, indent string) {
	if exp.Implementation != "" && exp.Namespace == "" {
		keyword := "export ="
		if exp.IsDefault {
			keyword = "export default"
		}
		fmt.Fprint(w, indent+keyword)
		value, kept := renderValue(exp.Implementation, indent)
		writeKept(w, value, kept)
		return
	}
	fmt.Fprintf(w, "%s%s\n", indent, esExportLine(exp))
}

// renderValue renders the whole expression of a variable, class field or
// export, which starts on the line of its `=` or `export default`; indent is
// the indentation of that line. As in renderBody, the lines in between are
// indented one level deeper, and when the first line ends with `{`, `[` or
// `(`, a last line that starts with `}`, `]` or `)` closes it at indent. A
// string or template literal is printed as written, its lines unmoved: they
// are its content. It also reports which lines of the result are kept as
// written (kept[i] for line i; line 0 continues the line of the `=`): the
// lines of a string, and those dedentLinesKept keeps.
func renderValue(impl, indent string) (string, []bool) {
	if strings.HasPrefix(impl, "`") || strings.HasPrefix(impl, "'") || strings.HasPrefix(impl, `"`) {
		kept := make([]bool, strings.Count(impl, "\n")+1)
		for i := 1; i < len(kept); i++ {
			kept[i] = true
		}
		return " " + impl + "\n", kept
	}
	raw := trimBlankEdges(strings.Split(strings.ReplaceAll(impl, "\r\n", "\n"), "\n"))
	if len(raw) == 0 {
		return "\n", nil
	}
	var b strings.Builder
	b.WriteString(" " + strings.TrimSpace(raw[0]) + "\n")
	rest := raw[1:]
	closing := ""
	// The last line closes the bracket the first line opens; in a chain
	// (`z` on the first line, `.and(` ... `)` below) it closes a line of its
	// own and is indented with the rest.
	if first := strings.TrimSpace(raw[0]); len(rest) > 0 && strings.ContainsAny(first[len(first)-1:], "{[(") {
		if last := strings.TrimSpace(rest[len(rest)-1]); last != "" && strings.ContainsAny(last[:1], "}])") {
			closing, rest = last, rest[:len(rest)-1]
		}
	}
	lines, kept := dedentLinesKept(rest, indent+"    ")
	for _, l := range lines {
		b.WriteString(l + "\n")
	}
	if closing != "" {
		b.WriteString(indent + closing + "\n")
	}
	return b.String(), append([]bool{false}, kept...)
}

// lineMarks is a writer that counts the lines written through it and
// remembers two kinds of line, which the TypeScript and JavaScript
// formatters mark when they write to one:
//
//   - an import (markImport), the only lines the import filter takes for
//     imports, so a line of a printed value or body that looks like one (in
//     a template literal) stays;
//   - a line of a printed value or body kept as written (writeKept): the
//     content of a multi-line string and a blank line, which a namespace
//     prints as it is instead of indenting it.
type lineMarks struct {
	w       io.Writer
	line    int // the index of the line being written: the lines written so far
	imports map[int]bool
	kept    map[int]bool
}

func newLineMarks(w io.Writer) *lineMarks {
	return &lineMarks{w: w, imports: map[int]bool{}, kept: map[int]bool{}}
}

func (m *lineMarks) Write(p []byte) (int, error) {
	n, err := m.w.Write(p)
	m.line += bytes.Count(p[:n], []byte{'\n'})
	return n, err
}

// markImport records that the line about to be written to w is an import,
// when w is a lineMarks.
func markImport(w io.Writer) {
	if m, ok := w.(*lineMarks); ok {
		m.imports[m.line] = true
	}
}

// writeKept writes text, which continues the line being written, and
// records which of its lines are kept as written (kept[i] for line i of
// text), when w is a lineMarks.
func writeKept(w io.Writer, text string, kept []bool) {
	if m, ok := w.(*lineMarks); ok {
		for i, k := range kept {
			if k {
				m.kept[m.line+i] = true
			}
		}
	}
	_, _ = io.WriteString(w, text)
}

// esIsRequire reports whether a variable's value, as printed, is a CommonJS
// import, `require('m')`: its line is an import for the import filter.
func esIsRequire(field *ir.DistilledField) bool {
	v := field.DefaultValue
	if field.Implementation != "" {
		v = field.Implementation
	}
	return strings.HasPrefix(v, "require(") && strings.HasSuffix(v, ")") && !strings.Contains(v, "\n")
}

// esExportLine returns an export statement that declares nothing as the
// source wrote it, the module in single quotes like an import's:
//
//	export * from './a'
//	export * as ns from './b'
//	export { x, y as z } from './c'
//	export { q }
//	export type { T } from './t'
//	export default Inner
//	export = Foo
//	export as namespace Lib
func esExportLine(exp *ir.DistilledExport) string {
	switch {
	case exp.Namespace != "":
		return "export as namespace " + exp.Namespace
	case exp.IsDefault:
		return "export default " + exp.Value
	case exp.Value != "":
		return "export = " + exp.Value
	}
	typePrefix := ""
	if exp.IsType {
		typePrefix = "type "
	}
	var clause string
	if len(exp.Symbols) == 1 && exp.Symbols[0].Name == "*" {
		clause = "*"
		if exp.Symbols[0].Alias != "" {
			clause += " as " + exp.Symbols[0].Alias
		}
	} else {
		named := make([]string, 0, len(exp.Symbols))
		for _, sym := range exp.Symbols {
			named = append(named, esSpecifier(sym))
		}
		clause = "{ " + strings.Join(named, ", ") + " }"
	}
	if exp.Module == "" {
		return "export " + typePrefix + clause
	}
	return fmt.Sprintf("export %s%s from '%s'", typePrefix, clause, exp.Module)
}

// esExportPrefix returns "export ", "export default " or "" for a
// declaration's modifiers.
func esExportPrefix(mods []ir.Modifier) string {
	export, def := false, false
	for _, m := range mods {
		switch m {
		case ir.ModifierExport:
			export = true
		case ir.ModifierDefault:
			def = true
		}
	}
	switch {
	case export && def:
		return "export default "
	case export:
		return "export "
	}
	return ""
}

// esDeclarationKeyword returns the keyword a variable was declared with,
// `const` (the modifier `final`), `let` or `var`, or "" for a declaration
// that is not a variable (a `function`).
func esDeclarationKeyword(mods []ir.Modifier) string {
	for _, m := range mods {
		switch m {
		case ir.ModifierFinal:
			return "const"
		case ir.ModifierLet:
			return "let"
		case ir.ModifierVar:
			return "var"
		}
	}
	return ""
}

// esSpecifier returns one specifier of an import or export list:
// `A`, `B as C`, `type T`.
func esSpecifier(sym ir.ImportedSymbol) string {
	s := sym.Name
	if sym.Alias != "" {
		s += " as " + sym.Alias
	}
	if sym.IsType {
		s = "type " + s
	}
	return s
}

// writeInitializer ends the line of a JavaScript or TypeScript variable or
// class field, whose line is indented by indent: ` = <initializer as
// written>` when the field keeps its Implementation (--implementation=1),
// else ` = <DefaultValue>`, else nothing.
func writeInitializer(w io.Writer, field *ir.DistilledField, indent string) {
	switch {
	case field.Implementation != "":
		fmt.Fprint(w, " =")
		value, kept := renderValue(field.Implementation, indent)
		writeKept(w, value, kept)
	case field.DefaultValue != "":
		fmt.Fprintf(w, " = %s\n", field.DefaultValue)
	default:
		fmt.Fprintln(w)
	}
}
