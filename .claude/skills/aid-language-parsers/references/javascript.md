# JavaScript

## Parser

- Wired: `internal/language/javascript/processor.go#Processor.ProcessWithOptions`
  creates `NewTreeSitterProcessor()` per call and runs
  `internal/language/javascript/tree_sitter_processor.go#TreeSitterProcessor.ProcessSource`.
- Grammar: `github.com/tree-sitter/tree-sitter-javascript/bindings/go`, wrapped
  with `sitter.NewLanguage`. Tree: `go run ./cmd/ast-dump --lang javascript`.
- Extensions: `.js`, `.mjs`, `.cjs`, `.jsx`.
- Before the walk, `internal/language/javascript/tree_sitter_processor.go#TreeSitterProcessor.collectJSDocComments`
  reads every `/** */` block and keys its tags by the line of the next code
  line; members look their JSDoc up by their own start line.
- Dispatch: `internal/language/javascript/tree_sitter_processor.go#TreeSitterProcessor.processNode`
  recurses into node types it does not list.
  `internal/language/javascript/tree_sitter_processor.go#TreeSitterProcessor.processClassBody`
  and `internal/language/javascript/tree_sitter_processor.go#TreeSitterProcessor.processExport`
  have no default: unlisted child types yield nothing.

## Visibility

- Everything is `public` unless one of these applies; not being exported does
  not make a declaration less visible.
- A `#name` field or method is `private` and keeps the `#` in its name.
- A JSDoc `@private` tag makes the member `private`, `@protected` makes it
  `protected` (`internal/language/javascript/tree_sitter_processor.go#TreeSitterProcessor.parseJSDoc`).
- A name starting with `_` is `private` by convention: class methods and fields
  (unless their JSDoc says `@public`,
  `internal/language/javascript/tree_sitter_processor.go#isUnderscorePrivate`),
  and top-level functions and variables.

## Methods and types

- Methods and fields are nested in their `DistilledClass`. Getters and setters
  are named `get x` and `set x`, generator methods `*name`; `static` and `async`
  become modifiers.
- A variable named by an identifier whose value is an arrow function, a
  `function` expression or a generator function becomes a `DistilledFunction`; a `function` or generator
  expression has `Extensions.JavaScript.IsFunctionExpression`, so the formatter
  prints `const f = function (a)` instead of an arrow. Other variables become
  `DistilledField`s, a destructuring declaration named by its pattern as
  written, on one line (`{ useUser, useLogin }`, `[a, b]`). The keyword is a modifier: `const` is `final`, `let`
  and `var` are `let` and `var`. A field whose value is
  a call that takes a function (`forwardRef((props, ref) => ...)`) has the
  call with the function bodies left out as in TypeScript
  (`forwardRef((props, ref) => {...})`), and an object literal argument
  longer than 80 characters as `{...}`, as `DefaultValue` and the whole
  initializer as `Implementation`, as in TypeScript
  (`internal/language/esutil/esutil.go#TakesFunction`). Any other value is
  `DefaultValue` as written when it is short and on one line, joined on one
  line when it spans lines only by layout and fits, else an object literal's
  shape (`{ title: 'Home', del: url => ..., current(), home: {...} }`,
  `internal/language/esutil/esutil.go#objectShape`) or a placeholder of its
  kind (`{...}`, `[...]`, `configureStore(...)`) with the whole initializer
  as `Implementation`, the rule TypeScript uses
  (`internal/language/esutil/esutil.go#Value`). A class field's initializer
  follows the same rule, a function in it printing its signature
  (`internal/language/javascript/tree_sitter_processor.go#TreeSitterProcessor.processField`).
- `export class/function/const ...` is parsed as the declaration itself and
  gets the modifier `export`, and `default` after `export default`
  (`internal/language/javascript/tree_sitter_processor.go#TreeSitterProcessor.processExport`);
  `export default class {}` is a class without a name.

## IR specifics

- No namespace node.
- `Implementation` is the body's `statement_block` text with its braces; an
  arrow function with an expression body keeps the expression.
- Exports that are not declarations (`export * from "m"`, `export { a, b as
  c } from "m"`, `export { a }`, `export default <expression>`) are
  `DistilledExport` nodes, read by
  `internal/language/esutil/esutil.go#Export`, the same function TypeScript
  uses. `module.exports = X` is a comment with format `export`
  (`internal/ir/comment.go#CommentExport`); it is not `doc`, so it follows
  `--comments` and does not appear by default.
- Comments go through `internal/language/commentutil/commentutil.go#StripJSStyle`:
  `/** */` is `doc`, `/* */` `block`, `//` and `///` `line`; a file-level doc with
  a file tag is `Inner`. JSDoc `@param {T} name` (also `[name=x]`), `@returns {T}`
  and `@type {T}` also fill parameter, return and variable types; a type is
  read up to the brace that closes it, also over lines
  (`internal/language/javascript/tree_sitter_processor.go#jsdocType`), but a
  line that starts with `@` starts the next tag: a `{` that never closes
  leaves only its own tag untyped. A `@typedef` types nothing.
- `Extensions` holds only `JavaScript.IsFunctionExpression` (see above) and,
  on the `DistilledFile`, `JavaScript.HasJSX` when the source has JSX (noted in
  the first pass, `internal/language/javascript/tree_sitter_processor.go#TreeSitterProcessor.collectJSDocComments`);
  the import filter then keeps the React import.

## Unused files

None. When the tree-sitter parse fails, the processor returns the error; there
is no fallback that returns an empty file.

## Known gaps

See keys starting with `javascript/` in `internal/conformance/known_gaps_test.go`.
