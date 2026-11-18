# Go

## Parser

- Wired: `internal/language/golang/processor.go#Processor.ProcessWithOptions`
  calls `Processor.Process`, which creates `NewASTParser()` per call and runs
  `internal/language/golang/ast_parser.go#ASTParser.ProcessSource`.
- Parser: the standard library's `go/parser` (`parser.ParseFile` with
  `parser.ParseComments`) and `go/ast`. No tree-sitter and no cgo for this
  package, but the `aid` binary as a whole still needs cgo.
- The package directory is `internal/language/golang/`; the processor registers
  as `go`.
- Tree: `ast-dump` does not cover Go. The parsed AST is printed by
  `go run ./cmd/aid <file.go> --stdout -vvv` as the dump block `Raw Go AST`
  (`aid-testing-debugging`, section 7).
- A syntax error is an error: `ParseFile` fails and the file produces no IR.
- Extensions: `.go`.
- Order: the package clause, then `file.Decls` in source order: the imports
  with their comments first
  (`internal/language/golang/ast_parser.go#ASTParser.importNodes`), functions
  through `internal/language/golang/ast_parser.go#ASTParser.processFunction`,
  `type`/`var`/`const` through `internal/language/golang/ast_parser.go#ASTParser.processGenDecl`;
  then the comments that are not doc comments are inserted by line
  (`internal/language/golang/ast_parser.go#ASTParser.processComments`).

## Visibility

- A name starting with an upper-case ASCII letter is `public`, any other name is
  `internal` (`internal/language/golang/ast_parser.go#ASTParser.getVisibility`).
  Go produces no `private`: `--internal=1` shows unexported names, and so does
  `--private=1`, because the Go processor drops the removal of `internal` when
  private members are kept
  (`internal/language/golang/processor.go#stripperOptions`).
- A method is as visible as the less visible of its own name and its receiver
  type, with `*` and type arguments removed (`func (q *sq) Area()` is `internal`
  because `sq` is).
- Named struct fields follow the same name rule. An embedded field is `public`,
  named after its type (`io.Reader`) and carries the modifier `embedded`.
  Interface methods are `public`.

## Methods and types

- Methods stay at file level in source order. They are not moved into their
  type. The receiver is the first entry of `Parameters` (named as in the source,
  without a name when the source gives none, as an unnamed parameter, type as
  written, e.g. `*sq`), and the modifier `abstract` marks the function as a
  method. The text prints it as written: `func (q *sq) Area()`,
  `func (Kind) Zero()` (`internal/formatter/go_formatter.go#GoFormatter.formatMethod`).
- A `struct` type is a `DistilledClass` whose children are its fields; an
  `interface` type is a `DistilledInterface` whose children are its methods.
  Each embedded element of an interface is one `Extends` entry as written: an
  embedded interface (`io.Reader`) or a whole type-set union
  (`~int | ~string`), with its location in `ExtendsAt` (not in JSON). The
  text prints them one per line where they are written among the methods,
  each under its doc, with the comment at the end of its line.
- Any other type declaration is a `DistilledTypeAlias`. Only a real alias
  (`type Alias = int`, also `type Pair = struct{...}` on the class and
  `type Any = interface{...}` on the interface) carries the modifier
  `type_alias` and prints with `=`; a defined type (`type Named int`) prints
  without it. The structured formats show the modifier on all three kinds.
- A function whose body contains a `go` statement gets the modifier `async`.
- `--expand` matches a method by its own name and by its receiver's base
  type, which the parser records as `DistilledFunction.DeclaredFor` (`Server`
  for `func (s *Server)`, `Set` for `func (s *Set[T])`;
  `internal/language/golang/ast_parser.go#receiverBase`): `--expand=Server`
  expands every method of `Server`, also in a file without the type.

## IR specifics

- The package clause is a `DistilledPackage` without children; the stripper
  keeps a childless package node.
- A const or var is a top-level `DistilledField`, one per name (`const` has
  the modifier `final`). In a parenthesized declaration (`const ( ... )`,
  `var ( ... )`) every field of it carries the declaration's span, from the
  keyword to `)`, in `DeclGroup`; the text prints them in one block. The
  names of a spec with several (`var a, b = f()`) share one `Spec` with all
  its names and values (a call that assigns them all is only there, no name
  has a `DefaultValue`; with one value per name each has its own too); the
  text prints the spec on one line. A struct field's tag is in `Tag`, as
  written.
- After stripping, the Go processor gives the names left of such a spec a
  copy of their `Spec` without the removed names, as the text prints the
  spec, so that no format shows a hidden name or its own value: `_` where
  the places matter, as go doc prints it (a const, whose values a later
  spec may repeat, and a var assigned from one call), the values kept;
  left out with its own value from any other var
  (`internal/language/golang/processor.go#hideSpecNames`). It puts back
  the spec's comments that the stripper dropped with a removed name (the
  doc before the first name, the comment at the end of the line before the
  last), in place, the comments after the last name left right before it,
  unless `--comments=0` or `--docstrings=0`
  (`internal/language/golang/processor.go#keepSpecComments`). It also
  mends two things the stripper loses with
  a hidden spec of a group: the first const left that repeats a removed
  spec's expressions (no type, no values), which would read as repeating
  the spec printed before it, takes that spec's type, as go doc does, and
  its values (`KindC = 7` of `KindA Kind = iota; kindB = 7; KindC`), or,
  when they use `iota`, which counts the removed specs too, the type and
  `IotaCountsHidden` (`KindA Kind // iota counts hidden specs` of
  `_ Kind = iota; KindA`), as does the first const left after removed
  specs whose value uses `iota`: one that repeats `iota` of a spec left
  (`Third` of `First = iota; second; Third`, which is 2) or has its own,
  kept as written (`KB` of `_ = iota; KB = 1 << (10 * iota)`, which is 1024;
  `internal/language/golang/processor.go#keepRepeatedConsts`), and the
  group's doc and the comment after
  `const (` on its line, which the stripper drops with a removed first spec,
  go back before the first node of the group left, unless `--docstrings=0`
  or `--comments=0` (`internal/language/golang/processor.go#keepGroupDocs`);
  a comment after a spec written on that line (`const ( q = 1 // nine`)
  ends the spec's line, so it goes with the spec.
- `Implementation` is the function body copied verbatim from the source,
  braces included (`{ ... }`), comments inside it included.
- Comments: the doc comments of functions and types are `doc`. The package doc
  comment and the `@build_constraint(...)` comment built from `//go:build` lines
  (located at the first of them) have an empty `Format`, so they follow `--comments`, not `--docstrings`. A
  package doc line loses `//` and one space, any further indentation stays
  (`internal/language/golang/ast_parser.go#packageDocText`). A `/* */`
  comment loses its markers and the indentation its lines share, a deeper
  one stays (`internal/language/golang/ast_parser.go#blockCommentText`).
  Every other comment (`//` or `/* */`) is `line`:
  - the comments of a struct or interface body are children of their type
    (`internal/language/golang/ast_parser.go#ASTParser.memberNodes`), one node
    per comment group, a field's doc before the field and the comment at the
    end of its line right before it too, inside its line span, so the stripper
    drops both with the field. The text prints the latter at the end of the
    field's line;
  - the comment at the end of a const, var or type spec's line goes the same
    way right before the spec's (last) node
    (`internal/language/golang/ast_parser.go#ASTParser.processGenDecl`); a
    const or var spans from its name to the end of its spec. A group's doc
    (above `const (`) comes first, then each spec's doc right before it; the
    text tells them apart by `DeclGroup`: a comment inside the span prints in
    the block;
  - an import declaration's comments come with its imports
    (`internal/language/golang/ast_parser.go#ASTParser.importNodes`): its
    doc (the group ending on the line directly above `import`, marked
    `Extensions.Go.ImportDoc`, so the text prints it on the import block), the
    groups before each import, the comments inside an import and at the end
    of its line right before it; a group after the last import of a block is
    marked `Extensions.Go.ImportBlockEnd`, so the text prints it before `)`. A
    comment set off from `import` by a blank line (a file header) is a free
    comment;
  - a comment inside a declaration that the output rebuilds or elides (a
    signature, a type printed rebuilt or as `struct{...}`, a value printed as
    `{...}`) is a node right before the declaration, inside its span
    (`internal/language/golang/ast_parser.go#ASTParser.innerComments`); in a
    multi-name spec, one in a value before the name it is assigned to. A
    function or interface method with one also gets its signature as written
    in `DistilledFunction.SourceSignature` (not in JSON), which the text
    prints while the comment node is kept; the text prints the others under
    the declaration. Text the parser copies verbatim (a value that is not a
    composite literal, through `ASTParser.sourceText`) keeps its comments;
  - any other comment inside a declaration (a function's body, a function
    literal in a value) is no node at all
    (`internal/language/golang/ast_parser.go#ASTParser.claimDeclComments`):
    the body in `Implementation` or the verbatim value holds it;
  - the rest is inserted at file level by its line number
    (`internal/language/golang/ast_parser.go#ASTParser.insertCommentAtPosition`);
    a one-line comment at the end of a node's last line (a one-line
    function, the package clause) goes right before that node, inside its
    line span, like a spec's.
- `Extensions` is used only for `Go.ImportDoc` on an import declaration's doc
  and `Go.ImportBlockEnd` on a comment after the last import of a block.

## Unused files

None.

## Known gaps

See keys starting with `go/` in `internal/conformance/known_gaps_test.go`.
