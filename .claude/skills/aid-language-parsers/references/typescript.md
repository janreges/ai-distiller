# TypeScript

## Parser

- Wired: `internal/language/typescript/processor.go#Processor.ProcessWithOptions`
  calls `Processor.Process`, which creates `NewASTParser()` per call and runs
  `internal/language/typescript/ast_parser.go#ASTParser.ProcessSource`.
- Grammar: Go module `tree-sitter-typescript`, replaced in `go.mod` by the
  wrapper in `internal/parser/grammars/tree-sitter-typescript`, whose C sources
  are the git submodule `internal/parser/grammars/tree-sitter-typescript/source`
  (`references/tree-sitter-cgo.md`).
- Two grammars: a file name ending in `.tsx` selects `LanguageTSX()`, any other
  `Language()` (`internal/language/typescript/processor.go#Processor.Process`).
  On stdin, `--lang tsx`, or detected TypeScript that contains JSX
  (`internal/language/detector.go#HasJSX`), passes the name `stdin.tsx`. Tree:
  `go run ./cmd/ast-dump --lang typescript` or `--lang tsx`; the TypeScript
  grammar reads JSX as a type assertion.
- Extensions: `.ts`, `.tsx` (a `.d.ts` file arrives as `.ts`).
- Dispatch: `internal/language/typescript/ast_parser.go#ASTParser.parseStatement`
  is shared by the program, `export` statements and namespace bodies and has no
  default: a statement of any unlisted type yields nothing. Class bodies:
  `internal/language/typescript/ast_parser.go#ASTParser.parseClassBody`;
  interface bodies:
  `internal/language/typescript/ast_parser.go#ASTParser.parseInterfaceBody`.

## Visibility

- Top-level declarations: exported is `public`, not exported is `internal`
  (`internal/language/typescript/ast_parser.go#ASTParser.getVisibility`). A
  non-exported function or variable whose name starts with `_` is `private`.
- Class members default to `public`; `private`, `protected` and `public`
  accessibility modifiers set it; a `#name` member is `private` and keeps the
  `#` in its name. Constructor parameter properties (`constructor(private x: T)`,
  `constructor(readonly y: T)`) become fields with the parameter's modifier,
  `readonly` and, for `y?: T`, `optional`
  (`internal/language/typescript/ast_parser.go#ASTParser.parseParameterProperties`).
  A parameter's `Name` is its pattern as written, so a destructuring pattern
  (`{ a, b = 1 }`) is the name; `...` sets `IsVariadic`, `?` `IsOptional`
  (`internal/language/typescript/ast_parser.go#ASTParser.parseParameters`).
  A type annotation (of a parameter, a return type, a variable or a field) is
  its text on one line
  (`internal/language/typescript/ast_parser.go#ASTParser.typeFromAnnotation`).
- Interface members and enum members are `public`.
- Inside a namespace, members follow the same export rule (`export` is
  `public`, the rest `internal`). Inside an ambient declaration (`declare
  namespace`, `declare module "x"` and namespaces nested in them) every member
  is `public` (`internal/language/typescript/ast_parser.go#makePublic`), without
  an `export` modifier being added.

## Methods and types

- Methods are nested in their `DistilledClass`; interfaces are
  `DistilledInterface` with their members as children; enums are
  `DistilledEnum`; `type X = ...` is a `DistilledTypeAlias`.
- The `?` of an optional property or method is the modifier `optional`;
  interface members keep `readonly` like class members. An index signature
  of an interface or class is a `DistilledField` whose `Name` is the
  bracketed part as written (`[key: string]`)
  (`internal/language/typescript/ast_parser.go#ASTParser.parseIndexSignature`).
- `parseClassBody` reorders the members: fields first, then the constructor,
  then the methods, then trailing comments.
- Accessors are named `get x` and `set x`, generators `*name` (a generator
  function declaration too), as in JavaScript
  (`internal/language/typescript/ast_parser.go#ASTParser.accessorName`); the
  formatter prints `function* name` for a generator function. A type
  parameter's default is `TypeParam.Default`.
- An exported declaration carries the modifier `export`, and `default` after
  `export default`; `export default class {}` is a `DistilledClass` without a
  name. Every other export statement (a re-export, an export list, `export
  default <expression>`, `export = x`, `export as namespace Lib` with
  `Namespace`) is a `DistilledExport`
  (`internal/language/esutil/esutil.go#Export`). The `Value` of `export
  default <value>` and `export = <value>` is the signature of a function or a
  call that takes one, else the value under the same rule as a constant's
  (`internal/language/esutil/esutil.go#Value`, below); `Implementation` is the
  value as written when that differs. An import alias, `import G =
  ns.H`, is a `DistilledImport` with the import type `alias`, the entity name as
  `Module` and the symbol `*` aliased `G`; `export import G = ns.H` sets
  `IsExport` (`internal/language/typescript/ast_parser.go#ASTParser.parseImportAlias`).
  The grammar reads `export import fs = require('fs')` as an alias of the
  entity `require` with a missing `;`, followed by the statement `('fs');`;
  the parser makes it the import type `require` of module `fs` with
  `IsExport` (`internal/language/typescript/ast_parser.go#ASTParser.requireArgument`). A declaration that an export
  list or `export default <name>` of the same file or namespace names is
  `public`, without an `export` modifier
  (`internal/language/typescript/ast_parser.go#publishExportedNames`); a
  destructuring declaration is when the list names one of the names it binds
  (`internal/language/esutil/esutil.go#BoundNames`). A variable named by an
  identifier whose value is an arrow function and that has no type
  annotation becomes a `DistilledFunction` with the arrow's type parameters;
  any other variable is a `DistilledField`, a destructuring declaration
  named by its pattern as written, on one line (`{ useUser, useLogin }`).
  Both carry the declaration's keyword: `const` is the
  modifier `final`, `let` and `var` are `let` and `var`
  (`internal/language/esutil/esutil.go#DeclarationModifier`); the formatter
  prints a function with one of them as `let f = (a: number)`. When the field's value
  is a function expression, a typed arrow function or a call that takes a
  function (`forwardRef((props, ref) => ...)`, `new Pool(() => ...)`,
  `internal/language/esutil/esutil.go#TakesFunction`), also in parentheses
  or with `as T`, `satisfies T` or `!`, `DefaultValue` is its
  text with the function bodies in braces left out, each function keeping
  its arrow or keyword and its body reading `{...}` (`{}` when empty), an
  expression body kept, joined, while the signature fits 80 characters, else
  `...` (`internal/language/esutil/esutil.go#Signature`; in a call that takes a
  function, an object literal argument longer than 80 characters reads
  `{...}`, and a string or template literal that spans lines reads as its
  quotes around `...`, also in a parameter default) and `Implementation` the
  whole initializer, which the stripper keeps only with `--implementation=1`
  (`internal/language/typescript/ast_parser.go#ASTParser.parseVariableDeclaration`).
  Any other initializer is `DefaultValue` as written when it is on one line
  and at most `internal/language/esutil/esutil.go#MaxValueLen` (80)
  characters long; joined on one line when its line breaks are only layout
  (no comment, no string or template spanning lines; JSX text joins by
  JSX's own rule, `internal/language/esutil/esutil.go#jsxText`) and the
  joined value fits, first with the function bodies in it, then with those written on
  one line, then with none; a body in braces that spans lines is always
  left out and a class body that spans lines reads `{...}`, as only a line
  break may separate their statements (ASI), while an arrow function's
  expression body joins over several lines; a left-out body of an arrow
  function or function expression reads `{...}` (an expression body `...`)
  after its arrow or parameters (`() => {...}`, `function () {...}`), a
  method keeps its signature (`{ get value() }`)
  (`internal/language/esutil/esutil.go#Value`); else, for an object literal
  with a named member (also inside `as const` or `satisfies T`), its shape:
  the members in source order, each value left out by its kind (a function
  its signature, `del: url => ...`, `current()`; a short scalar as written,
  `title: 'Home'`, `"z.object" as const`, at most
  `internal/language/esutil/esutil.go#MaxScalarLen` (30) characters on one
  line, `internal/language/esutil/esutil.go#shortScalar`; any other value its
  placeholder; a spread that does not fit by its kind,
  `internal/language/esutil/esutil.go#spreadArg`), at most
  `internal/language/esutil/esutil.go#MaxShapeLen` (400) characters with an
  `as T` or `satisfies T` after it, the rest a final `...`
  (`internal/language/esutil/esutil.go#objectShape`); else a placeholder of
  its kind (`internal/language/esutil/esutil.go#Placeholder`): `{...}`,
  `[...]`, `configureStore(...)`, `z.object(...).strict()`, `new Map(...)`,
  ``styled.div`...` ``, `{...} as const`, else `...`. The whole initializer
  is `Implementation` whenever `DefaultValue` differs from it
  (`internal/language/esutil/esutil.go#Initializer`). A class field's
  initializer follows the same rule
  (`internal/language/typescript/ast_parser.go#ASTParser.parseField`), so an
  arrow function field prints its signature; the formatter prints the
  `Implementation` indented under the field.
- Structural interface satisfaction
  (`internal/language/typescript/ast_parser.go#ASTParser.analyzeInterfaceSatisfaction`)
  is not called; only an explicit `implements` clause fills `Implements`.

## IR specifics

- A `.tsx` file whose source has JSX has `Extensions.TypeScript.HasJSX` on its
  `DistilledFile` (`internal/language/esutil/esutil.go#ContainsJSX`); the import
  filter then keeps the React import.
- Namespaces: `namespace X {}`, `module X {}` and `declare module "x" {}` are a
  `DistilledPackage` whose `Children` are the declarations of the body
  (`internal/language/typescript/ast_parser.go#ASTParser.parseNamespace`) and
  whose `Modifiers` are the keywords written before it, `export` and
  `declare`; the formatter prints `namespace` for both `namespace X` and
  `module X`. `declare global { ... }` is a `DistilledPackage` named `global`
  with the modifier `declare` and `Extensions.TypeScript.IsGlobal`
  (`internal/language/typescript/ast_parser.go#ASTParser.parseGlobalAugmentation`),
  printed `declare global {`. A `global { ... }` block inside `declare module
  "x"` is an `ERROR` node in the grammar and is not read.
- `Implementation` is the body's `statement_block` text with its braces
  (`{ return; }`).
- Comments go through `internal/language/commentutil/commentutil.go#StripJSStyle`:
  `/** */` is `doc`, `/* */` `block`, `//` and `///` `line`. A file-level doc that
  carries a file tag (`@file`, `@module`, `@packageDocumentation`, ...) is `Inner`.
  The doc comments of a statement that yields no declaration are dropped
  (`internal/language/commentutil/commentutil.go#AppendStatement`).
- `Extensions` holds only `TypeScript.HasJSX` on the file (above) and
  `TypeScript.IsGlobal` on the package of `declare global`.

## Unused files

Off the live path: `ASTParser.analyzeInterfaceSatisfaction`,
`ASTParser.classImplementsInterface` and `ASTParser.typesCompatible` in
`ast_parser.go`, and `Processor.ProcessFile` in `processor.go`.

## Known gaps

See keys starting with `typescript/` in `internal/conformance/known_gaps_test.go`.
