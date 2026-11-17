package formatter

import (
	"fmt"
	"io"
	"strings"

	"github.com/janreges/ai-distiller/internal/ir"
)

// JavaScriptFormatter is a language-specific formatter for JavaScript
type JavaScriptFormatter struct {
	BaseLanguageFormatter

	// afterComment is set while the last node written was a comment. A class
	// then omits its leading blank line, so its doc comment stays directly
	// above it.
	afterComment bool
	// begun is set once a node of the file is formatted; first is set while
	// the file's first node is. A class that opens the file omits its
	// leading blank line: there is nothing above it to set it off.
	begun, first bool
}

// NewJavaScriptFormatter creates a new JavaScript formatter
func NewJavaScriptFormatter() *JavaScriptFormatter {
	return &JavaScriptFormatter{
		BaseLanguageFormatter: NewBaseLanguageFormatter("javascript"),
	}
}

// Reset clears the per-file state.
func (f *JavaScriptFormatter) Reset() {
	f.afterComment = false
	f.begun, f.first = false, false
}

// FormatNode formats a JavaScript node
func (f *JavaScriptFormatter) FormatNode(w io.Writer, node ir.DistilledNode, indent int) error {
	f.first, f.begun = !f.begun, true
	err := f.formatNode(w, node, indent)
	f.first = false
	_, f.afterComment = node.(*ir.DistilledComment)
	return err
}

func (f *JavaScriptFormatter) formatNode(w io.Writer, node ir.DistilledNode, indent int) error {
	switch n := node.(type) {
	case *ir.DistilledImport:
		return f.formatImport(w, n)
	case *ir.DistilledExport:
		writeExport(w, n, strings.Repeat("    ", indent))
		return nil
	case *ir.DistilledClass:
		return f.formatClass(w, n, indent)
	case *ir.DistilledFunction:
		return f.formatFunction(w, n, indent)
	case *ir.DistilledField:
		return f.formatField(w, n, indent)
	case *ir.DistilledComment:
		return f.formatComment(w, n, indent)
	default:
		// Fallback for unknown nodes
		reportUnhandled("javascript", node)
		return nil
	}
}

// formatImport prints the import as written (esImportLine).
func (f *JavaScriptFormatter) formatImport(w io.Writer, imp *ir.DistilledImport) error {
	markImport(w)
	fmt.Fprintln(w, esImportLine(imp))
	return nil
}

func (f *JavaScriptFormatter) formatClass(w io.Writer, class *ir.DistilledClass, indent int) error {
	indentStr := strings.Repeat("    ", indent)

	// JavaScript classes don't have visibility keywords (ES6)
	// Private fields use # prefix which is handled at field level

	// Format class declaration. It opens with a blank line unless a comment
	// was just written (that comment documents the class) or it opens the
	// file.
	if !f.afterComment && !f.first {
		fmt.Fprintln(w)
	}
	fmt.Fprintf(w, "%s%sclass", indentStr, esExportPrefix(class.Modifiers))
	if class.Name != "" {
		fmt.Fprintf(w, " %s", class.Name)
	}

	// Add extends clause
	if len(class.Extends) > 0 {
		extends := make([]string, len(class.Extends))
		for i, ext := range class.Extends {
			extends[i] = ext.Name
		}
		fmt.Fprintf(w, " extends %s", strings.Join(extends, ", "))
	}

	fmt.Fprintln(w, " {")

	// Format class members
	for _, child := range class.Children {
		f.FormatNode(w, child, indent+1)
	}

	fmt.Fprintf(w, "%s}\n", indentStr)
	return nil
}

func (f *JavaScriptFormatter) formatFunction(w io.Writer, fn *ir.DistilledFunction, indent int) error {
	indentStr := strings.Repeat("    ", indent)
	isArrow := false // top-level variable function, printed in its "const f = (...)" form

	// JavaScript methods don't have visibility keywords (except # for private)
	// The # prefix is part of the method name itself

	// Handle different function types
	if strings.HasPrefix(fn.Name, "get ") {
		// Getter
		fmt.Fprintf(w, "%sget %s()", indentStr, strings.TrimPrefix(fn.Name, "get "))
	} else if strings.HasPrefix(fn.Name, "set ") {
		// Setter
		setterName := strings.TrimPrefix(fn.Name, "set ")
		params := f.formatParameters(fn.Parameters)
		if params == "" {
			params = "value" // Default parameter for setter
		}
		fmt.Fprintf(w, "%sset %s(%s)", indentStr, setterName, params)
	} else if fn.Name == "constructor" {
		// Constructor
		fmt.Fprintf(w, "%sconstructor(%s)", indentStr, f.formatParameters(fn.Parameters))
	} else {
		// Regular function or method
		// modifiers := ""
		isAsync := false
		isStatic := false
		isGenerator := strings.HasPrefix(fn.Name, "*")
		functionName := fn.Name

		if isGenerator {
			functionName = strings.TrimPrefix(functionName, "*")
		}

		for _, mod := range fn.Modifiers {
			if mod == ir.ModifierAsync {
				isAsync = true
			} else if mod == ir.ModifierStatic {
				isStatic = true
			}
		}

		// A function declared as a variable keeps its keyword: const, let or var
		keyword := esDeclarationKeyword(fn.Modifiers)

		// Format based on context
		if indent == 0 && keyword != "" {
			// Top-level arrow function, `const f = async (a)`, or function
			// expression, `const f = async function (a)`, `const g = function* ()`
			head := "" // what comes between `=` and the parameters
			if isAsync {
				head = "async "
			}
			if fn.Extensions != nil && fn.Extensions.JavaScript != nil && fn.Extensions.JavaScript.IsFunctionExpression {
				head += "function"
				if isGenerator {
					head += "*"
				}
				head += " "
			} else {
				isArrow = true
			}
			fmt.Fprintf(w, "%s%s%s %s = %s(%s)", indentStr, esExportPrefix(fn.Modifiers), keyword, functionName, head, f.formatParameters(fn.Parameters))
		} else if indent == 0 {
			// Top-level function declaration: `export async function* name(...)`
			prefix := esExportPrefix(fn.Modifiers)
			if isAsync {
				prefix += "async "
			}
			keyword := "function "
			if isGenerator {
				keyword = "function* "
			}
			fmt.Fprintf(w, "%s%s%s%s(%s)", indentStr, prefix, keyword, functionName, f.formatParameters(fn.Parameters))
		} else {
			// Method inside a class
			prefixParts := []string{}
			if isStatic {
				prefixParts = append(prefixParts, "static")
			}
			if isAsync {
				prefixParts = append(prefixParts, "async")
			}
			prefix := ""
			if len(prefixParts) > 0 {
				prefix = strings.Join(prefixParts, " ") + " "
			}
			// The star of a generator method sits on its name: `async *gen()`
			if isGenerator {
				prefix += "*"
			}
			fmt.Fprintf(w, "%s%s%s(%s)", indentStr, prefix, functionName, f.formatParameters(fn.Parameters))
		}
	}

	// Add return type if available (from JSDoc)
	if fn.Returns != nil && fn.Returns.Name != "" {
		fmt.Fprintf(w, " -> %s", fn.Returns.Name)
	}

	impl := strings.TrimSpace(fn.Implementation)
	switch {
	case impl == "":
		fmt.Fprintln(w)
	case strings.HasPrefix(impl, "{"):
		if isArrow {
			fmt.Fprint(w, " =>")
		}
		body, kept := renderBodyKept(fn.Implementation, indentStr)
		writeKept(w, body, kept)
	default:
		fmt.Fprintf(w, " => %s\n", impl)
	}

	return nil
}

func (f *JavaScriptFormatter) formatField(w io.Writer, field *ir.DistilledField, indent int) error {
	indentStr := strings.Repeat("    ", indent)

	// JavaScript uses # prefix for private fields (part of the name)
	// No visibility keywords in JavaScript

	// Check for modifiers
	isStatic := false
	for _, mod := range field.Modifiers {
		if mod == ir.ModifierStatic {
			isStatic = true
		}
	}

	if indent == 0 {
		// Top-level variable declaration, with its keyword as written
		varType := esDeclarationKeyword(field.Modifiers)
		if varType == "" {
			varType = "let"
		}

		if esIsRequire(field) {
			markImport(w)
		}
		fmt.Fprintf(w, "%s%s %s", esExportPrefix(field.Modifiers), varType, field.Name)

		// Add type annotation if available (from JSDoc)
		if field.Type != nil && field.Type.Name != "" {
			fmt.Fprintf(w, ": %s", field.Type.Name)
		}

		writeInitializer(w, field, "")
	} else {
		// Class field
		prefixParts := []string{}
		if isStatic {
			prefixParts = append(prefixParts, "static")
		}
		prefix := ""
		if len(prefixParts) > 0 {
			prefix = strings.Join(prefixParts, " ") + " "
		}

		fmt.Fprintf(w, "%s%s%s", indentStr, prefix, field.Name)

		// Add type annotation if available (from JSDoc)
		if field.Type != nil && field.Type.Name != "" {
			fmt.Fprintf(w, ": %s", field.Type.Name)
		}

		writeInitializer(w, field, indentStr)
	}

	return nil
}

func (f *JavaScriptFormatter) formatComment(w io.Writer, comment *ir.DistilledComment, indent int) error {
	indentStr := strings.Repeat("    ", indent)
	if comment.Format == ir.CommentExport {
		// Export markers (module.exports, export { ... }) are not source comments.
		fmt.Fprintf(w, "%s// %s\n", indentStr, comment.Text)
		return nil
	}
	writeCStyleComment(w, comment, indentStr)
	return nil
}

// Helper methods

func (f *JavaScriptFormatter) formatParameters(params []ir.Parameter) string {
	if len(params) == 0 {
		return ""
	}

	paramStrs := make([]string, 0, len(params))
	for _, param := range params {
		if param.Name == "" {
			continue
		}

		paramStr := param.Name

		// Add type annotation if available (from JSDoc)
		if param.Type.Name != "" {
			paramStr += ": " + param.Type.Name
		}

		// Add default value
		if param.DefaultValue != "" {
			paramStr += " = " + param.DefaultValue
		}

		paramStrs = append(paramStrs, paramStr)
	}

	return strings.Join(paramStrs, ", ")
}
