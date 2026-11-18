# Go Language Support

## Overview

AI Distiller provides support for Go (Golang) source code analysis and distillation. The Go processor uses the standard library parser (`go/parser`, `go/ast`) to build an Abstract Syntax Tree, which is then transformed into a simplified, AI-friendly format.

## Main Constructs

Go is a statically typed, compiled language with the following primary constructs:

- **Packages**: Organizational units (`package main`)
- **Imports**: Dependency management with aliasing support
- **Types**: Structs, interfaces, defined types (`type Named int`) and type aliases (`type Alias = int`, `type Pair = struct{...}`); the structured formats (jsonl, json-structured, xml) mark an alias with the modifier `type_alias`
- **Functions**: Standalone functions and methods with receivers
- **Variables/Constants**: Package and function-scoped declarations
- **Interfaces**: Behavioral contracts with implicit satisfaction
- **Generics**: Type parameters and constraints (Go 1.18+)

## Key Features

The Go distiller focuses on extracting the essential structure that helps AI understand:

1. **Type System**: All types are preserved including custom types, built-in types, and generic type parameters
2. **Method Receivers**: Distinction between value and pointer receivers; a receiver prints as written, its type alone when it has no name (`func (Kind) Zero()`, `func (*T) M()`)
3. **Visibility**: Uppercase = exported (public), lowercase = unexported (internal: shown with `--internal=1` or `--private=1`, since Go has no private level)
4. **Import Aliases**: Support for renamed imports (`import m "math"`)
5. **Function Bodies**: With `--implementation=1`, bodies are printed verbatim from the source, comments inside them included
6. **Tab Indentation**: The output indents with tabs, as gofmt does: bodies keep their source tabs, and struct fields, interface methods and imports are indented one tab per level
7. **Struct Tags**: A struct field prints with its tag as written (``Name string `json:"name,omitempty"` ``); jsonl, json-structured and xml carry it as `tag`
8. **Grouped Declarations**: A `const ( ... )` or `var ( ... )` block prints as a block, one spec per line (several names of one spec on one line, as written: see Known Issue 1), with its comments in place and its doc above it; a const that repeats the expression before it (`B` after `A = iota`) prints inside the block, never as a `const B` of its own. When a hidden spec is the one a const repeats, the first const shown after it would read as repeating the spec printed before it, so it shows the hidden spec's type, as go doc does, and its value: `KindC = 7` for `KindA Kind = iota; kindB = 7; KindC`. A value using `iota` is not shown, since `iota` counts the hidden specs too: the const gets the type and a comment instead (`KindA Kind // iota counts hidden specs` for `_ Kind = iota; KindA`); the structured formats mark it `iota_counts_hidden`. For the same reason the first const shown after a hidden spec without values gets the comment, with the type when typed, when it repeats an expression using `iota` that is printed before it: `First = iota; second; Third` prints `Third // iota counts hidden specs`, since Third is 2, not 1. A const's own value using `iota` stays as written and gets the comment too when the const is the first shown after hidden specs that uses `iota`: `_ = iota; KB ByteSize = 1 << (10 * iota); MB` prints `KB ByteSize = 1 << (10 * iota) // iota counts hidden specs` (KB is 1024, not 1); `MB` counts on from it. When the line has a comment of its own (`--comments=1`), the note is a block comment before it: `Third /* iota counts hidden specs */ // the third`. jsonl, json-structured and xml mark each const or var of a block with `decl_group`, the line and column of the block's keyword (`"12:1"`), unique also for two blocks on one line

## Text Format Output

The text format keeps Go syntax: types and functions print as in the source, methods stay at file level after their type with their receiver, and bodies (with `--implementation=1`) keep their braces. For this input:

```go
package main

import (
	"fmt"
	m "math"
)

type Writer interface {
	Write(p []byte) (int, error)
}

type Logger struct {
	prefix string
	writer Writer
}

func NewLogger(prefix string) *Logger {
	return &Logger{prefix: prefix}
}

func (l *Logger) Log(message string) {
	fmt.Printf("[%s] %s %f\n", l.prefix, message, m.Pi)
}
```

`aid example.go --internal=1 --implementation=1` prints:

```
<file path="example.go">
package main

import (
	"fmt"
	m "math"
)

type Writer interface {
	Write(p []byte) (int, error)
}

type Logger struct {
	prefix string
	writer Writer
}

func NewLogger(prefix string) *Logger {
	return &Logger{prefix: prefix}
}

func (l *Logger) Log(message string) {
	fmt.Printf("[%s] %s %f\n", l.prefix, message, m.Pi)
}
</file>
```

## Known Issues

### 1. Parameter and Field Grouping
**Status**: Expanded  
**Impact**: Low - Cosmetic difference

Grouped parameters and struct fields are expanded, one name each (the parameters inside a function type keep their grouping: `f func(x, y int)`). A const or var that declares several names is not: it prints on one line, as written, in a `const (` or `var (` block or on its own:
```go
// Original
func Move(x, y int)
type Point struct { X, Y int }
var lo, Hi = bounds()
const Min, max = 1, 9
var Key, secret = "public", "s3cr3t-value"
var Width, height int

// Distilled
func Move(x int, y int)

type Point struct {
	X int
	Y int
}

var _, Hi = bounds()

const Min, _ = 1, 9

var Key = "public"

var Width int
```
A hidden name of such a const or var (`lo`, `max`, `secret` and `height` above, unexported) prints as `_` where the places of the names matter, as go doc prints it, and the values stay: in a var assigned from one call (`var _, Hi = bounds()`: Hi is the second result) and in a const, whose values a later const of its block may repeat. From any other var, with one value per name or none, it is left out with its own value (`var Key = "public"`, `var Width int`), as a lone hidden var is. The spec keeps its doc and its comments while any of its names is shown. The structured formats give each name the whole spec as `spec`: `names` and `values` as written, without a hidden name or its own value in the same way (`_` or left out); xml writes them as a `<spec>` child of the field, with a `<name>` and a `<value>` element each, so that a value holding a comma (`f(1, 2)`) stays one value.

### 2. Single Import Formatting
**Status**: Always uses parentheses  
**Impact**: Low - Cosmetic issue

Single imports are formatted with parentheses like multi-imports:
```go
// Original
import "fmt"

// Distilled
import (
	"fmt"
)
```

### 3. Generic Type Parameters
**Status**: Basic support  
**Impact**: Medium - Complex constraints may not be fully preserved

Type parameters and constraints are kept; grouped type parameters are expanded (`[T, V any]` prints as `[T any, V any]`).

### 4. CGO Support
**Status**: Minimal  
**Impact**: Low - C code blocks not properly preserved

CGO import "C" and associated C code blocks are not handled correctly.

## Examples

<details open><summary>Basic Go Constructs</summary><blockquote>
  <details><summary>construct_1_basic.go - source</summary><blockquote>

```go
// Package basic provides fundamental Go constructs.
// It serves as the baseline for parser testing.
package basic

import (
	"fmt" // Standard library import
	m "math" // Aliased import
)

// Global constant Pi, a fundamental value.
const Pi = 3.14159

// var block for multiple declarations.
var (
	// IsEnabled controls a feature. Doc comments for vars are important.
	IsEnabled = true
	// UserCount is a package-level counter.
	UserCount int64 = 100
)

// Add sums two integers. A trivial function.
// It tests basic function declaration and parameter parsing.
func Add(x int, y int) int { // Line comment on the function signature
	// A comment inside the function body.
	z := x + y // Short variable declaration
	var result = z // Standard variable declaration
	_ = m.Abs(-1) // Using an aliased import
	fmt.Println(result)
	return result
}
```

  </blockquote></details>
  <details open><summary>Default compact AI-friendly version (`default output (public only, no implementation)`)</summary><blockquote>

```
<file path="construct_1_basic.go">
package basic

// Global constant Pi, a fundamental value.
const Pi = 3.14159

// var block for multiple declarations.
var (
	// IsEnabled controls a feature. Doc comments for vars are important.
	IsEnabled = true
	// UserCount is a package-level counter.
	UserCount int64 = 100
)

// Add sums two integers. A trivial function.
// It tests basic function declaration and parameter parsing.
func Add(x int, y int) int
</file>
```

  </blockquote></details>
  <details><summary>Full version (`--public=1 --protected=1 --internal=1 --private=1 --implementation=1`)</summary><blockquote>

```
<file path="construct_1_basic.go">
package basic

import (
	"fmt"
	m "math"
)

// Global constant Pi, a fundamental value.
const Pi = 3.14159

// var block for multiple declarations.
var (
	// IsEnabled controls a feature. Doc comments for vars are important.
	IsEnabled = true
	// UserCount is a package-level counter.
	UserCount int64 = 100
)

// Add sums two integers. A trivial function.
// It tests basic function declaration and parameter parsing.
func Add(x int, y int) int { // Line comment on the function signature
	// A comment inside the function body.
	z := x + y // Short variable declaration
	var result = z // Standard variable declaration
	_ = m.Abs(-1) // Using an aliased import
	fmt.Println(result)
	return result
}
</file>
```

  </blockquote></details>
</blockquote></details>

<details><summary>Structs and Methods</summary><blockquote>
  <details><summary>construct_2_simple.go - source</summary><blockquote>

```go
package simple

import "io"

// Writer defines a simple interface for writing data.
type Writer interface {
	// Write accepts a byte slice and returns bytes written and an error.
	Write(p []byte) (n int, err error)
}

// Data represents a container for a piece of data.
// It demonstrates a basic struct with a single field.
type Data struct {
	value string // unexported field
}

// NewData is a constructor-like function, a common Go idiom.
func NewData(v string) *Data {
	return &Data{value: v}
}

// ReadValue returns the current value. This is a value receiver method.
// It can be called on both Data and *Data types.
func (d Data) ReadValue() string {
	return d.value
}

// UpdateValue modifies the value. This is a pointer receiver method.
// It can only be called on a *Data type.
func (d *Data) UpdateValue(v string) {
	d.value = v
}

// Ensure Data does not satisfy the io.Writer interface, but we use it
// to test how the distiller handles imported interfaces.
var _ io.Writer = (*customWriter)(nil) // compile-time check idiom
type customWriter struct{}
func (cw *customWriter) Write(p []byte) (n int, err error) { return 0, nil }
```

  </blockquote></details>
  <details open><summary>Default compact AI-friendly version</summary><blockquote>

```
<file path="construct_2_simple.go">
package simple

// Writer defines a simple interface for writing data.
type Writer interface {
	Write(p []byte) (n int, err error)
}

// Data represents a container for a piece of data.
// It demonstrates a basic struct with a single field.
type Data struct {}

// NewData is a constructor-like function, a common Go idiom.
func NewData(v string) *Data

// ReadValue returns the current value. This is a value receiver method.
// It can be called on both Data and *Data types.
func (d Data) ReadValue() string

// UpdateValue modifies the value. This is a pointer receiver method.
// It can only be called on a *Data type.
func (d *Data) UpdateValue(v string)
</file>
```

  </blockquote></details>
  <details><summary>Full version</summary><blockquote>

```
<file path="construct_2_simple.go">
package simple

import (
	"io"
)

// Writer defines a simple interface for writing data.
type Writer interface {
	Write(p []byte) (n int, err error)
}

// Data represents a container for a piece of data.
// It demonstrates a basic struct with a single field.
type Data struct {
	value string
}

// NewData is a constructor-like function, a common Go idiom.
func NewData(v string) *Data {
	return &Data{value: v}
}

// ReadValue returns the current value. This is a value receiver method.
// It can be called on both Data and *Data types.
func (d Data) ReadValue() string {
	return d.value
}

// UpdateValue modifies the value. This is a pointer receiver method.
// It can only be called on a *Data type.
func (d *Data) UpdateValue(v string) {
	d.value = v
}

// Ensure Data does not satisfy the io.Writer interface, but we use it
// to test how the distiller handles imported interfaces.
var _ io.Writer = (*customWriter)(nil)

type customWriter struct {}

func (cw *customWriter) Write(p []byte) (n int, err error) { return 0, nil }
</file>
```

  </blockquote></details>
</blockquote></details>

<details><summary>Generics and Type Constraints</summary><blockquote>
  <details><summary>construct_4_complex.go - source</summary><blockquote>

```go
package complex

// Number is a constraint that permits any integer or floating-point type.
type Number interface {
	~int | ~int64 | ~float32 | ~float64
}

// Node is a generic struct representing a node in a linked list.
type Node[T any] struct {
	Value T
	Next  *Node[T]
}

// Map applies a function to each element of a slice, returning a new slice.
// This is a generic function with a closure.
func Map[T, V any](input []T, f func(T) V) []V {
	output := make([]V, len(input))
	for i, v := range input {
		output[i] = f(v)
	}
	return output
}

// ProcessNumericChan processes a channel of generic Nodes.
// It uses a type constraint.
func ProcessNumericChan[T Number](ch <-chan *Node[T]) T {
	var total T
	for node := range ch {
		total += node.Value // This operation is only valid because of the Number constraint.
	}
	// This function literal captures 'total' from its surrounding scope.
	defer func() {
		println("Final total:", total)
	}()
	return total
}
```

  </blockquote></details>
  <details open><summary>Default compact AI-friendly version</summary><blockquote>

```
<file path="construct_4_complex.go">
package complex

// Number is a constraint that permits any integer or floating-point type.
type Number interface {
	~int | ~int64 | ~float32 | ~float64
}

// Node is a generic struct representing a node in a linked list.
type Node[T any] struct {
	Value T
	Next *Node[T]
}

// Map applies a function to each element of a slice, returning a new slice.
// This is a generic function with a closure.
func Map[T any, V any](input []T, f func(T) V) []V

// ProcessNumericChan processes a channel of generic Nodes.
// It uses a type constraint.
func ProcessNumericChan[T Number](ch <-chan *Node[T]) T
</file>
```

  </blockquote></details>
</blockquote></details>

## Recent Fixes (2025-06-15)

1. **Generic type parameters** (✅ Fixed)
   - **Issue**: Generic type parameters were missing from function signatures
   - **Fix**: Added proper extraction of type parameters from function declarations in AST parser
   - **Impact**: Generics now properly displayed for functions like `Map[T any, V any]`

2. **Verbatim function bodies** (✅ Fixed)
   - **Issue**: Function bodies were rebuilt as lossy pseudo-code (an `if` lost its body and `else` branch, a `for` its header)
   - **Fix**: The body is copied verbatim from the source
   - **Impact**: `--implementation=1` and `--expand` print the real code with braces

## Usage Notes

1. **Visibility Rules**: Go's visibility is determined by the first character of identifiers:
   - Uppercase first letter = Exported (public)
   - Lowercase first letter = Unexported (internal). Go has no private level, so `--internal=1` and `--private=1` each show it; it is hidden only when both are off
   - A method is as visible as the less visible of its own name and its receiver type

2. **Import Organization**: Imports print as one `import ( ... )` block; in text output, an import that the printed code does not use is dropped (`--filter-imports=false` keeps it), and when none is left, so is the block. Blank imports (`_ "embed"`), dot imports (`. "math"`, whose names are used unqualified) and `"C"` are always kept.

3. **Generic Support**: Type parameters and constraints of Go 1.18+ generics are kept.

4. **Best Practices**: 
   - Use appropriate visibility flags to focus on public API
   - The text format provides the most compact representation for AI consumption
   - Methods print at file level with their receiver, after their type, not inside it

## Future Improvements

The following improvements are planned:

1. **Parameter Grouping**: Preserve original parameter grouping syntax
2. **Import Formatting**: Distinguish between single and multi-import blocks
3. **Generic Type Parameters**: Complete support for complex generic constraints
4. **CGO Support**: Handle C code blocks in CGO files

## Technical Implementation

The Go processor uses:
- **Parser**: Standard `go/parser` with `ParseComments` mode
- **AST Processing**: Native `go/ast` traversal
- **Visibility**: Detection based on naming conventions
- **Formatter**: Custom text formatter with Go-specific syntax rules

A file with a syntax error produces no output: in a directory run `aid` prints `Warning: failed to process ...` on stderr and goes on with the other files; a single Go file or Go stdin with a syntax error makes `aid` exit 1. Declarations are emitted in source order, one blank line between two of them (a method included), above the doc of the second; a doc comment stands directly on its declaration, and a comment set off from the declaration or package clause below it by a blank line (a copyright header) stays set off. Doc comments of functions and types are documentation (`--docstrings`), the package comment and other comments follow `--comments`. The comments of struct fields and interface methods also follow `--comments`; they print inside their type, above their field or at the end of its line, and go with the field when it is hidden. An interface prints its embedded types (`io.Reader`) and methods in source order, so the comments of an embedded type stay with it too. So does the comment at the end of a `const`, `var` or `type` line, of a function's last line (`func (s *S) A() int { return s.a } // returns a`) or of the package clause: it prints at the end of that line. The comments of the imports print in the import block, indented, the one at the end of an import's line (or inside it, `m /* math */ "math"`) on that line, one after the last import of a block (a commented-out import) at the end of that block; when the import filter drops an import, the comments directly above it and at the end of its line go with it. The doc of an import declaration (the comment directly above `import`) prints directly above the block and goes with it when the filter drops the whole block; a comment set off from `import` by a blank line, such as a file header, is a free comment and stays. A comment inside a declaration is part of it and goes with it when it is hidden. In a function body it prints with the body (`--implementation=1`). In a signature (a parameter's comment, `func Open(path string, // the file`) it follows `--comments`: with `--comments=1` the signature prints as written, over several lines if it is written so, and with `--comments=0` it is rebuilt on one line without the comment. In a part that prints as `{...}` or rebuilt (a composite value such as a table, `var Table = map[string]int{...}`, a struct type, a function type) it also follows `--comments` and prints directly under the declaration, one level deeper, in source order; a value printed verbatim (`var call = max(1, // one`) keeps its comments in place.

For more details, see the implementation in `internal/language/golang/`.
