package formatter

import (
	"fmt"
	"io"
	"strings"

	"github.com/janreges/ai-distiller/internal/ir"
)

// PHPFormatter formats IR nodes as PHP code
type PHPFormatter struct {
	BaseLanguageFormatter
}

// NewPHPFormatter creates a new PHP formatter
func NewPHPFormatter() *PHPFormatter {
	return &PHPFormatter{
		BaseLanguageFormatter: NewBaseLanguageFormatter("php"),
	}
}

// FormatNode formats an IR node as PHP code
func (f *PHPFormatter) FormatNode(w io.Writer, node ir.DistilledNode, indent int) error {
	switch n := node.(type) {
	case *ir.DistilledComment:
		_, err := fmt.Fprintln(w, f.formatComment(n, indent))
		return err
	case *ir.DistilledImport:
		_, err := fmt.Fprintln(w, f.formatImport(n))
		return err
	case *ir.DistilledClass:
		_, err := fmt.Fprintln(w, f.formatClass(n, indent))
		return err
	case *ir.DistilledInterface:
		_, err := fmt.Fprintln(w, f.formatInterface(n, indent))
		return err
	case *ir.DistilledEnum:
		_, err := fmt.Fprintln(w, f.formatEnum(n, indent))
		return err
	case *ir.DistilledFunction:
		_, err := fmt.Fprintln(w, f.formatFunction(n, indent))
		return err
	case *ir.DistilledField:
		// Top-level fields in PHP are constants or global variables
		if indent == 0 {
			_, err := fmt.Fprintln(w, f.formatGlobalField(n))
			return err
		}
		_, err := fmt.Fprintln(w, f.formatField(n, indent))
		return err
	default:
		// Report the node, then process any children recursively
		reportUnhandled("php", node)
		children := node.GetChildren()
		for _, child := range children {
			if err := f.FormatNode(w, child, indent); err != nil {
				return err
			}
		}
		return nil
	}
}

func (f *PHPFormatter) formatImport(imp *ir.DistilledImport) string {
	if imp.ImportType == "namespace" {
		return fmt.Sprintf("namespace %s;", imp.Module)
	}

	// ImportType is `use`, `use function` or `use const`.
	keyword := imp.ImportType
	if !strings.HasPrefix(keyword, "use") {
		keyword = "use"
	}

	// A group use keeps its prefix (ending in a backslash) as the Module and
	// its members as the symbols: `use Foo\{A, B as C};`.
	if strings.HasSuffix(imp.Module, "\\") {
		members := make([]string, 0, len(imp.Symbols))
		for _, sym := range imp.Symbols {
			members = append(members, phpUseName(sym))
		}
		return fmt.Sprintf("%s %s{%s};", keyword, imp.Module, strings.Join(members, ", "))
	}

	if len(imp.Symbols) == 1 && imp.Symbols[0].Name == imp.Module {
		return fmt.Sprintf("%s %s;", keyword, phpUseName(imp.Symbols[0]))
	}
	return fmt.Sprintf("%s %s;", keyword, imp.Module)
}

// phpUseName prints one imported name of a use statement with its alias.
func phpUseName(sym ir.ImportedSymbol) string {
	if sym.Alias != "" {
		return sym.Name + " as " + sym.Alias
	}
	return sym.Name
}

func (f *PHPFormatter) formatClass(class *ir.DistilledClass, indent int) string {
	indentStr := strings.Repeat("    ", indent)
	var parts []string

	// Format decorators/attributes first
	for _, dec := range class.Decorators {
		parts = append(parts, fmt.Sprintf("%s#[%s]", indentStr, dec))
	}

	// Format API docblock if present
	if class.APIDocblock != "" {
		// Split and indent each line of the docblock
		lines := strings.Split(class.APIDocblock, "\n")
		for _, line := range lines {
			parts = append(parts, indentStr+line)
		}
	}

	// Check if this is an enum or trait
	isEnum := class.Extensions != nil && class.Extensions.PHP != nil && class.Extensions.PHP.IsEnum
	isTrait := class.Extensions != nil && class.Extensions.PHP != nil && class.Extensions.PHP.IsTrait

	// Class modifiers (but not for enums or traits), in source order:
	// `readonly final class`, `final readonly class`
	modifiers := []string{}
	if !isEnum && !isTrait {
		for _, mod := range class.Modifiers {
			switch mod {
			case ir.ModifierAbstract:
				modifiers = append(modifiers, "abstract")
			case ir.ModifierFinal:
				modifiers = append(modifiers, "final")
			case ir.ModifierReadonly:
				modifiers = append(modifiers, "readonly")
			}
		}
	}

	// Class type
	classType := "class"
	if isEnum {
		classType = "enum"
	} else if isTrait {
		classType = "trait"
	}

	// Class declaration
	classDecl := ""
	if len(modifiers) > 0 {
		classDecl = strings.Join(modifiers, " ") + " "
	}
	classDecl += classType + " " + class.Name

	// Enum backing type
	if isEnum && class.Extensions.PHP.EnumBackingType != "" {
		classDecl += ": " + class.Extensions.PHP.EnumBackingType
	}

	// Inheritance
	if len(class.Extends) > 0 {
		// Classes can only extend one class
		classDecl += " extends " + class.Extends[0].Name
	}

	// Implements
	if len(class.Implements) > 0 {
		implements := []string{}
		for _, impl := range class.Implements {
			implements = append(implements, impl.Name)
		}
		classDecl += " implements " + strings.Join(implements, ", ")
	}

	parts = append(parts, indentStr+classDecl+" {")

	// Format trait usage: `use A;` per trait, and a statement with a
	// conflict-resolution block as written, on one line
	for _, use := range phpTraitUses(class) {
		if len(use.Rules) == 0 {
			for _, trait := range use.Traits {
				parts = append(parts, fmt.Sprintf("%s    use %s;", indentStr, trait))
			}
			continue
		}
		parts = append(parts, fmt.Sprintf("%s    use %s { %s; }", indentStr, strings.Join(use.Traits, ", "), strings.Join(use.Rules, "; ")))
	}

	// Format children (methods, properties, etc.)
	parts = append(parts, formatCommentedNodes(class.Children, "", f.commentWriter(indent+1), func(child ir.DistilledNode) (string, bool) {
		switch n := child.(type) {
		case *ir.DistilledFunction:
			// Magic methods (__call, __get, __invoke, ...) print like any
			// other method, by their visibility: __call and __callStatic are
			// the dynamic API of macroable classes, facades and builders.
			//
			// Special case: a public __construct without parameters says
			// nothing a reader needs and is skipped. A private or protected
			// one prints (with --private=1 / --protected=1): it tells that the
			// class cannot be instantiated from outside.
			if n.Name == "__construct" && len(n.Parameters) == 0 && n.Visibility != ir.VisibilityPrivate && n.Visibility != ir.VisibilityProtected {
				return "", false
			}

			return f.formatFunction(n, indent+1), true
		case *ir.DistilledField:
			// Skip virtual fields from docblock - they're already shown in the docblock
			if n.Extensions != nil && n.Extensions.PHP != nil && n.Extensions.PHP.Origin == ir.FieldOriginDocblock {
				return "", false
			}
			return f.formatField(n, indent+1), true
		}
		return "", false
	})...)

	// Add closing brace
	parts = append(parts, indentStr+"}")

	return strings.Join(parts, "\n")
}

// commentWriter returns the comment writer formatCommentedNodes needs for
// members printed at the given indent level.
func (f *PHPFormatter) commentWriter(indent int) func(io.Writer, *ir.DistilledComment, string) {
	return func(w io.Writer, c *ir.DistilledComment, _ string) {
		fmt.Fprintln(w, f.formatComment(c, indent))
	}
}

func (f *PHPFormatter) formatInterface(intf *ir.DistilledInterface, indent int) string {
	indentStr := strings.Repeat("    ", indent)
	var parts []string

	// Interface declaration
	intfDecl := "interface " + intf.Name

	// Extends
	if len(intf.Extends) > 0 {
		extends := []string{}
		for _, ext := range intf.Extends {
			extends = append(extends, ext.Name)
		}
		intfDecl += " extends " + strings.Join(extends, ", ")
	}

	parts = append(parts, indentStr+intfDecl+" {")

	// Format children (constants, methods and their comments)
	parts = append(parts, formatCommentedNodes(intf.Children, "", f.commentWriter(indent+1), func(child ir.DistilledNode) (string, bool) {
		switch n := child.(type) {
		case *ir.DistilledFunction:
			return f.formatFunction(n, indent+1), true
		case *ir.DistilledField:
			return f.formatField(n, indent+1), true
		}
		return "", false
	})...)

	// Add closing brace
	parts = append(parts, indentStr+"}")

	return strings.Join(parts, "\n")
}

func (f *PHPFormatter) formatEnum(enum *ir.DistilledEnum, indent int) string {
	indentStr := strings.Repeat("    ", indent)

	// Enum declaration (PHP 8.1+)
	enumDecl := "enum " + enum.Name

	// Base type (backed enum)
	if enum.Type != nil && enum.Type.Name != "" {
		enumDecl += ": " + enum.Type.Name
	}

	var parts []string
	parts = append(parts, indentStr+enumDecl+" {")

	// Format enum members and methods
	parts = append(parts, formatCommentedNodes(enum.Children, "", f.commentWriter(indent+1), func(child ir.DistilledNode) (string, bool) {
		switch n := child.(type) {
		case *ir.DistilledFunction:
			return f.formatFunction(n, indent+1), true
		case *ir.DistilledField:
			// Enum cases are represented as fields
			caseStr := indentStr + "    case " + n.Name
			if n.DefaultValue != "" {
				caseStr += " = " + n.DefaultValue
			}
			caseStr += ";"
			return caseStr, true
		}
		return "", false
	})...)

	// Add closing brace
	parts = append(parts, indentStr+"}")

	return strings.Join(parts, "\n")
}

func (f *PHPFormatter) formatFunction(fn *ir.DistilledFunction, indent int) string {
	indentStr := strings.Repeat("    ", indent)
	result := ""

	// Format decorators/attributes first
	for _, dec := range fn.Decorators {
		result += fmt.Sprintf("%s#[%s]\n", indentStr, dec)
	}

	// Check modifiers (but not visibility - that's handled by visibility prefix)
	modifiers := []string{}
	for _, mod := range fn.Modifiers {
		if mod == ir.ModifierStatic {
			modifiers = append(modifiers, "static")
		} else if mod == ir.ModifierAbstract {
			modifiers = append(modifiers, "abstract")
		} else if mod == ir.ModifierFinal {
			modifiers = append(modifiers, "final")
		}
	}

	// Function signature
	signature := ""
	if len(modifiers) > 0 {
		signature = strings.Join(modifiers, " ") + " "
	}
	// A function that returns by reference keeps its `&`: `public &ref(): array`
	if fn.Extensions != nil && fn.Extensions.PHP != nil && fn.Extensions.PHP.ReturnsReference {
		signature += "&"
	}
	signature += fn.Name

	// Parameters
	params := []string{}
	for _, p := range fn.Parameters {
		param := ""

		// Type hint
		if p.Type.Name != "" {
			typeName := p.Type.Name
			// Handle nullable types
			if p.IsOptional && !strings.HasPrefix(typeName, "?") {
				typeName = "?" + typeName
			}
			param = typeName + " "
		}

		// By reference and variadic, in PHP's order: `int &...$rest`
		if p.IsReference {
			param += "&"
		}
		if p.IsVariadic {
			param += "..."
		}

		// Parameter name (PHP variables start with $)
		paramName := p.Name
		if !strings.HasPrefix(paramName, "$") {
			paramName = "$" + paramName
		}
		param += paramName

		// Default value
		if p.DefaultValue != "" {
			param += " = " + p.DefaultValue
		}

		params = append(params, param)
	}
	signature += "(" + strings.Join(params, ", ") + ")"

	// Return type
	if fn.Returns != nil {
		returnType := fn.Returns.Name
		if returnType == "" {
			returnType = "void"
		}
		signature += ": " + returnType
	}

	// Add implementation if present
	if fn.Implementation != "" {
		// Check if implementation is just empty braces
		impl := strings.TrimSpace(fn.Implementation)
		if impl == "{}" || impl == "{\n}" {
			// Empty implementation - don't add anything
		} else if strings.HasPrefix(impl, "{") && !strings.Contains(impl, "\n") {
			// A body that opens and closes on the signature line stays there
			signature += " " + impl
		} else {
			signature += " {\n"
			// Strip leading and trailing braces from implementation if present
			lines := strings.Split(fn.Implementation, "\n")

			// Find first and last non-empty lines
			firstNonEmpty := -1
			lastNonEmpty := -1
			for i, line := range lines {
				if strings.TrimSpace(line) != "" {
					if firstNonEmpty == -1 {
						firstNonEmpty = i
					}
					lastNonEmpty = i
				}
			}

			// Check if first and last lines are braces
			if firstNonEmpty >= 0 && lastNonEmpty >= 0 && firstNonEmpty < lastNonEmpty {
				firstLine := strings.TrimSpace(lines[firstNonEmpty])
				lastLine := strings.TrimSpace(lines[lastNonEmpty])
				if firstLine == "{" && lastLine == "}" {
					// Remove brace lines
					lines = lines[firstNonEmpty+1 : lastNonEmpty]
				}
			}

			// Re-indent the body relative to the method
			for _, line := range dedentBody(strings.Join(lines, "\n"), indentStr+"    ") {
				signature += line + "\n"
			}
			signature += indentStr + "}"
		}
	}

	// Global functions (indent == 0) don't have visibility prefix
	if indent == 0 {
		return result + signature
	}
	// Add visibility keyword
	visKeyword := f.getPHPVisibilityKeyword(fn.Visibility)
	if visKeyword != "" {
		return result + indentStr + visKeyword + " " + signature
	}
	return result + indentStr + signature
}

func (f *PHPFormatter) formatField(field *ir.DistilledField, indent int) string {
	indentStr := strings.Repeat("    ", indent)
	result := ""

	// Format decorators/attributes first
	for _, dec := range field.Decorators {
		result += fmt.Sprintf("%s#[%s]\n", indentStr, dec)
	}

	// Check if this is an enum case
	if field.Extensions != nil && field.Extensions.PHP != nil && field.Extensions.PHP.IsEnumCase {
		// Format as enum case
		caseDecl := "case " + field.Name
		if field.DefaultValue != "" {
			caseDecl += " = " + field.DefaultValue
		}
		return result + indentStr + caseDecl + ";"
	}

	// Check if this is a magic property from PHP docblock
	isPropertyFromDocblock := false
	var accessMode string
	if field.Extensions != nil && field.Extensions.PHP != nil {
		if field.Extensions.PHP.Origin == ir.FieldOriginDocblock {
			isPropertyFromDocblock = true
			switch field.Extensions.PHP.AccessMode {
			case ir.FieldAccessReadOnly:
				accessMode = "property-read "
			case ir.FieldAccessWriteOnly:
				accessMode = "property-write "
			default:
				accessMode = "property "
			}
		}
	}

	// For magic properties, return special format
	if isPropertyFromDocblock {
		fieldDecl := field.Name
		if field.Type != nil && field.Type.Name != "" {
			fieldDecl = field.Type.Name + " $" + field.Name
		} else {
			fieldDecl = "$" + field.Name
		}

		if field.Description != "" {
			fieldDecl += " " + field.Description
		}

		return result + indentStr + accessMode + fieldDecl
	}

	// Check if this is a constant (has both static and final modifiers)
	isConst := false
	hasStatic := false
	hasFinal := false
	for _, mod := range field.Modifiers {
		if mod == ir.ModifierStatic {
			hasStatic = true
		}
		if mod == ir.ModifierFinal {
			hasFinal = true
		}
	}
	isConst = hasStatic && hasFinal

	// For constants, use const syntax
	if isConst {
		fieldDecl := "const " + field.Name
		if field.Type != nil && field.Type.Name != "" {
			// A typed class constant (PHP 8.3+): `const int LIMIT = 10;`
			fieldDecl = "const " + field.Type.Name + " " + field.Name
		}
		if field.DefaultValue != "" {
			fieldDecl += " = " + field.DefaultValue
		}
		fieldDecl += ";"

		// Add visibility keyword
		visKeyword := f.getPHPVisibilityKeyword(field.Visibility)
		if visKeyword != "" {
			fieldDecl = visKeyword + " " + fieldDecl
		}
		// `final` comes first, as PSR-12 orders it: `final public const X`
		if field.Extensions != nil && field.Extensions.PHP != nil && field.Extensions.PHP.FinalConstant {
			fieldDecl = "final " + fieldDecl
		}
		return result + indentStr + fieldDecl
	}

	// Check modifiers (but not visibility - that's handled by visibility prefix)
	modifiers := []string{}
	for _, mod := range field.Modifiers {
		if mod == ir.ModifierStatic {
			modifiers = append(modifiers, "static")
		} else if mod == ir.ModifierReadonly {
			modifiers = append(modifiers, "readonly")
		}
	}

	// Field declaration
	fieldDecl := ""
	if len(modifiers) > 0 {
		fieldDecl = strings.Join(modifiers, " ") + " "
	}

	// Type (PHP 7.4+ typed properties)
	if field.Type != nil && field.Type.Name != "" {
		fieldDecl += field.Type.Name + " "
	}

	// Property name (PHP variables start with $)
	fieldName := field.Name
	if !strings.HasPrefix(fieldName, "$") {
		fieldName = "$" + fieldName
	}
	fieldDecl += fieldName

	// Initializer
	if field.DefaultValue != "" {
		fieldDecl += " = " + field.DefaultValue
	}

	fieldDecl += ";"

	// Add visibility keyword
	visKeyword := f.getPHPVisibilityKeyword(field.Visibility)
	if visKeyword != "" {
		return result + indentStr + visKeyword + " " + fieldDecl
	}
	return result + indentStr + fieldDecl
}

func (f *PHPFormatter) formatGlobalField(field *ir.DistilledField) string {
	// Global fields are usually constants in PHP
	isConst := false
	for _, mod := range field.Modifiers {
		if mod == ir.ModifierStatic || mod == ir.ModifierFinal {
			isConst = true
			break
		}
	}

	fieldDecl := ""
	if isConst {
		fieldDecl = "const " + field.Name
	} else {
		// Global variable with $ prefix
		fieldName := field.Name
		if !strings.HasPrefix(fieldName, "$") {
			fieldName = "$" + fieldName
		}
		fieldDecl = fieldName
	}

	// Add value if specified
	if field.DefaultValue != "" {
		fieldDecl += " = " + field.DefaultValue
	}

	// A statement ends with `;`, as a class constant does: `const TOP = 1;`
	return fieldDecl + ";"
}

func (f *PHPFormatter) getPHPVisibilityKeyword(visibility ir.Visibility) string {
	switch visibility {
	case ir.VisibilityPublic:
		return "public"
	case ir.VisibilityPrivate:
		return "private"
	case ir.VisibilityProtected:
		return "protected"
	case ir.VisibilityInternal:
		// PHP doesn't have internal, use protected
		return "protected"
	default:
		return "public" // Default is public in PHP
	}
}

// formatComment formats a comment node
func (f *PHPFormatter) formatComment(n *ir.DistilledComment, indent int) string {
	indentStr := strings.Repeat("    ", indent)

	switch n.Format {
	case "docblock", "doc":
		// Format as docblock
		lines := strings.Split(n.Text, "\n")
		if len(lines) == 1 {
			// Single line docblock
			return fmt.Sprintf("%s/** %s */", indentStr, lines[0])
		}
		// Multi-line docblock
		result := indentStr + "/**\n"
		for _, line := range lines {
			if line == "" {
				result += indentStr + " *\n"
			} else {
				result += fmt.Sprintf("%s * %s\n", indentStr, line)
			}
		}
		result += indentStr + " */"
		return result

	case "block":
		// Format as block comment
		lines := strings.Split(n.Text, "\n")
		if len(lines) == 1 {
			// Single line block comment
			return fmt.Sprintf("%s/* %s */", indentStr, lines[0])
		}
		// Multi-line block comment
		result := indentStr + "/*\n"
		for _, line := range lines {
			result += fmt.Sprintf("%s%s\n", indentStr, line)
		}
		result += indentStr + "*/"
		return result

	default:
		// Format as line comment (default)
		lines := strings.Split(n.Text, "\n")
		result := make([]string, len(lines))
		for i, line := range lines {
			result[i] = fmt.Sprintf("%s// %s", indentStr, line)
		}
		return strings.Join(result, "\n")
	}
}

// phpTraitUses returns the trait use statements of a class body. A class
// built without Extensions.PHP.TraitUses gets one plain statement per mixin.
func phpTraitUses(class *ir.DistilledClass) []ir.PHPTraitUse {
	if class.Extensions != nil && class.Extensions.PHP != nil && len(class.Extensions.PHP.TraitUses) > 0 {
		return class.Extensions.PHP.TraitUses
	}
	uses := make([]ir.PHPTraitUse, 0, len(class.Mixins))
	for _, trait := range class.Mixins {
		uses = append(uses, ir.PHPTraitUse{Traits: []string{trait.Name}})
	}
	return uses
}
