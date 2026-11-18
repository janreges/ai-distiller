# IR conventions

The IR is defined in `internal/ir/types.go` (file, visibility, modifiers,
extensions), `internal/ir/nodes.go` (the node types) and `internal/ir/comment.go`
(comment formats). Every processor builds the same node types; what differs per
language is listed in the last section.

## Nodes

Every node embeds `internal/ir/types.go#BaseNode`: `Location` (`StartLine` and
`EndLine` counted from 1, plus columns), `SymbolID` and `Extensions`. The
stripper uses the lines to decide which comments sit directly above a
declaration, so a parser has to fill them.

| Node | Holds children | Main fields |
|---|---|---|
| `DistilledFile` | yes (`Children`, JSON `nodes`) | `Path`, `Language`, `Version`, `Errors` (`DistilledError`: `Message`, `Severity`) |
| `DistilledPackage` | yes | `Name`; `Modifiers` (TypeScript: `export` and `declare` written before a namespace) |
| `DistilledImport` | no | `ImportType` (`import`, `from`, `require`, `alias`, `use`, `include`, `namespace`, ...), `Module`, `Symbols` (`Name`, `Alias`, `IsType`; in JavaScript and TypeScript a default import is `Name` `default` with the local name as `Alias`, a namespace import `*` with its alias), `IsType`, `IsExport` (TypeScript `export import G = ns.H` and `export import x = require('m')`) |
| `DistilledExport` | no | JavaScript and TypeScript only: an export statement that declares nothing. `Module` (empty for names of the file), `Symbols` (as an import's; `*` re-exports everything), `Value` (the expression of `export default` or `export =`: function bodies left out, or as written or joined on one line when short, else a placeholder such as `{...}`), `Implementation` (that expression as written when it differs from `Value`; kept only with `--implementation=1`), `IsDefault`, `IsType`, `Namespace` (TypeScript `export as namespace Lib`). Public API: `--imports=0` keeps it, `--public=0` removes it |
| `DistilledClass` | yes | `Name`, `Visibility`, `Modifiers`, `Decorators`, `TypeParams`, `Extends`, `Implements`, `Mixins`, `Deprecated`, `Description`, `APIDocblock` |
| `DistilledInterface` | yes | `Name`, `Visibility`, `Modifiers`, `TypeParams`, `Extends`, `Permits` |
| `DistilledStruct` | yes | `Name`, `Visibility`, `TypeParams` |
| `DistilledEnum` | yes | `Name`, `Visibility`, `Modifiers` (TypeScript: `export`), `Type` |
| `DistilledTypeAlias` | no | `Name`, `Visibility`, `Modifiers`, `TypeParams`, `Type` |
| `DistilledFunction` | no | `Name`, `Visibility`, `Modifiers`, `Decorators`, `TypeParams`, `Parameters`, `Returns`, `Throws`, `Implementation`, `Deprecated`, `Description` |
| `DistilledField` | no | `Name`, `Visibility`, `Modifiers`, `Type`, `DefaultValue`, `Decorators`, `IsProperty`, `HasGetter`, `HasSetter`, `GetterVisibility`, `SetterVisibility`; `Implementation` (JavaScript and TypeScript only): the whole initializer of a variable or class field when `DefaultValue` is its signature with function bodies left out, its joined form or a placeholder (`{...}`, `configureStore(...)`); `Tag` (Go only): a struct field's tag as written, quotes included, on every name of the field; `DeclGroup` (Go only): the span of the parenthesized `const ( ... )` or `var ( ... )` the field is declared in, shared by all its fields, nil outside one; the structured formats print its start line and column as `decl_group`, `"12:1"` (`internal/formatter/jsonl.go#declGroupID`); `Spec` (Go only): the `const` or `var` spec with several names the field is one name of (`Names`, after stripping without a removed one, which is `_` in a const and in a var assigned from one call and is left out of any other var with its own value, and `Values` as written: one per name, which each field also has as `DefaultValue`, or the one call of `a, b = f()`, which no field has), shared by all its names, nil for a spec with one name; `IotaCountsHidden` (Go only): set after stripping on the first const of a group left after hidden specs whose value, its own or the one it repeats, uses `iota`; one with its own value keeps it, one that repeats the expressions of a spec, hidden or printed before it, has that spec's type and no value (`internal/language/golang/processor.go#keepRepeatedConsts`), printed as `iota_counts_hidden` |
| `DistilledComment` | no | `Text` (without delimiters), `Format`, `Inner` |
| `DistilledRawContent` | no | `Content`, printed as is |

A `Parameter` has `Name`, `Type`, `DefaultValue`, `IsVariadic`, `IsOptional`,
`Decorators` and `IsReference` (a PHP `&$x`); a `TypeRef` has `Name`, `Package`, `TypeArgs` and nullability
and array flags. Nothing else in the IR has children: a method is a child of
its type, never a child of another function.

Not every language uses every node. Struct, enum and type alias in particular
are encoded differently (Rust and Swift use `DistilledClass` with a modifier,
Go uses `DistilledClass` for a struct); the language's reference says which.

## Visibility

`internal/ir/types.go#Visibility` is set by the parser on every declaration.
The stripper maps the values to the flags
(`internal/stripper/stripper.go#Stripper.shouldRemoveByVisibility`):

| Value | Shown with |
|---|---|
| `public`, `open` | `--public=1` (default) |
| `protected` | `--protected=1` |
| `internal`, `package` | `--internal=1`; in Go also `--private=1` (`internal/language/golang/processor.go#stripperOptions`) |
| `private`, `fileprivate` | `--private=1` |
| `protected internal`, `private protected` (C#) | by the rule in `docs/user/COMMAND-LINE-OPTIONS.md` (visibility section) |
| empty | always, unless the name starts with `_` and private members are removed |

A member of a non-public type is removed with its type. With `--public=0`, a
public type whose members are all removed goes too
(`internal/stripper/stripper.go#Stripper.publicContainerEmptied`).

## Modifiers

`internal/ir/types.go#Modifier` values are plain words (`static`, `final`,
`abstract`, `async`, `const`, `readonly`, `virtual`, `data`, `sealed`,
`embedded`, `struct`, `enum`, `type_alias`, `export`, `default` (with `export`
after `export default`), `let` and `var` (JavaScript and TypeScript
variables; their `const` is `final`), `optional` (a TypeScript member's `?`),
...). Some processors
reuse a word with their own meaning: Go marks methods with `abstract`, Swift
marks actors with `async`, Kotlin objects and Ruby singleton methods are
`static`, Rust marks `struct`, `union`, `enum`, `extern` (an extern block),
`macro` (a `macro_rules!`) and `type_alias`. Read the language's reference
before relying on a modifier.

## Comments

`Format` is one of the constants in `internal/ir/comment.go`:

- `line` (`internal/ir/comment.go#CommentLine`): `// x`, `# x`;
- `block` (`internal/ir/comment.go#CommentBlock`): `/* x */`, Ruby `=begin`;
- `doc` (`internal/ir/comment.go#CommentDoc`): documentation of the
  declaration that follows it;
- `export` (`internal/ir/comment.go#CommentExport`): JavaScript
  `module.exports = ...`;
- `docblock`: the legacy format of PHP `/** */` docblocks.
  `internal/ir/comment.go#DistilledComment.IsDoc` is true for `doc` and
  `docblock`.

A doc comment follows `--docstrings`; every other format, an empty one
included, follows `--comments`.

Placement matters as much as the format. A doc comment is a sibling placed
directly before the declaration it documents, in the same `Children` list. The
stripper keeps a run of doc comments only when the next non-comment sibling is
a declaration that survives
(`internal/stripper/stripper.go#Stripper.visitChildList`), and drops the
comments directly above a removed declaration with it. A doc that documents its
container instead (a module docstring, Rust `//!`, a file doc with `@file`)
sets `Inner` and follows only its own flag. Shared helpers for C-style comments
are in `internal/language/commentutil/commentutil.go` (`StripCStyle`,
`StripJSStyle`, `StripDoxygen`, `AppendStatement`, `JoinLineDoc`).

## What the stripper changes

`internal/stripper/stripper.go#Stripper.Visit` copies each node it keeps with
`result := *n`, every field included, and then changes only:

- `Implementation`, cleared with `--implementation=0` unless `--expand` matches
  the function, an enclosing type, or the type it is declared for outside
  that type (`DeclaredFor`, not in JSON: a Go method's receiver base type, a
  Rust impl block's self type);
- `Decorators`, cleared with `--annotations=0`;
- `Children`, filtered by the same rules;
- whole nodes, removed by visibility, `--fields=0`, `--methods=0`,
  `--imports=0`, `--comments=0` and `--docstrings=0`.

A field added to a node therefore survives stripping without a stripper
change, but a formatter still has to print it. `DistilledRawContent` is never
removed. A childless `DistilledPackage` (a package clause) is kept. A namespace
whose members were all removed is dropped only when public members are removed
(`--public=0`); comments and imports do not count as members
(`internal/stripper/stripper.go#Stripper.visitPackage`,
`internal/stripper/stripper.go#Stripper.publicContainerEmptied`). With default
flags it stays: a C# namespace holding only an internal class prints
`namespace N;`.

`Extensions` carries language-specific data (`internal/ir/types.go#NodeExtensions`).
On the live path Go (`Extensions.Go`: `ImportDoc` and `ImportBlockEnd`
on the comments of an import declaration), Java (`Extensions.Java`), PHP
(`Extensions.PHP`), Rust (`Extensions.Rust`: `IsUnsafe`, the `ABI` of an
`extern` function, the `VisibilityPath` of `pub(in path)`, a tuple struct's
arity, the number of private named fields of a struct or union and a header's
`where` clause), JavaScript (`IsFunctionExpression`, a file's `HasJSX`) and
TypeScript (a file's `HasJSX`, `IsGlobal` on the package of `declare global`)
set it.

## Encoded differently per language

| Language | Namespace or module | Methods outside their type | `Implementation` text |
|---|---|---|---|
| python | none: the file is the module | none: methods are children of the class | body after the docstring, without the `def` line |
| typescript | `DistilledPackage` with children (`namespace`, `module`, `declare module`, `declare global`) and its `export` and `declare` as `Modifiers` | none | body with braces |
| javascript | none | none | body with braces; an arrow function's expression body as is |
| go | `DistilledPackage` without children (package clause) | every method: file level, receiver as first parameter, modifier `abstract` | body with braces, verbatim |
| rust | `mod` is a `DistilledClass` with children | in `impl T` / `impl Trait for T` classes, separate from the struct | from `{` to `}`, braces included |
| swift | none | in `extension X` classes, separate from `X` | body with braces |
| ruby | a module is a `DistilledInterface` | a reopened class is a second class node | body without `def` and `end` |
| java | `DistilledPackage` without children | none | body without its outer braces, trimmed |
| csharp | block namespace: `DistilledPackage` with children; file-scoped: without children | none | body with braces, or `=> expr` |
| kotlin | `DistilledPackage` without children | extension functions `R.name`, where declared | body with braces, or `= expr` |
| cpp | `DistilledPackage` with children (`anonymous` when unnamed) | out-of-class definitions `C::name`, at file or namespace level | body with braces; `= default`, `= delete` |
| php | `DistilledImport` with `ImportType` `namespace`; declarations are siblings | none | body with braces |

A formatter or a feature that walks the IR (for example `--expand`, which
matches a function by its own name and a type by its name) has to handle each
row, not only the nested shape. For `--expand`, the Go and Rust parsers record
the type a method or impl block is declared for in `DeclaredFor`
(`internal/ir/nodes.go#DistilledFunction`, `internal/ir/nodes.go#DistilledClass`);
Swift extensions, C++ out-of-class definitions and Kotlin extension functions
do not set it, so naming their type does not expand them.
