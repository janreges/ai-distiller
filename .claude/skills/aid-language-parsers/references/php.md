# PHP

## Parser

- Wired: `internal/language/php/processor.go#Processor.ProcessWithOptions`
  creates `NewTreeSitterProcessor()` per call and runs
  `internal/language/php/tree_sitter_processor.go#TreeSitterProcessor.ProcessSource`.
- Grammar: `github.com/tree-sitter/tree-sitter-php/bindings/go` (v0.25.0 in
  `go.mod`, ABI 15; before v0.24 a `const` in an enum body was a syntax
  error; v0.25.1 makes `f(Double::for(1))` and `#[Cast(Integer::class)]` an
  ERROR, since a cast type name before `::` in an argument list is taken for
  a cast keyword, and can drop the whole class, so do not upgrade to it;
  `TestPHP_GrammarParsesCastNamedClasses` guards this), the `php` grammar (`LanguagePHP()`, which includes the HTML text
  around `<?php`), wrapped with `sitter.NewLanguage`. Tree: `go run ./cmd/ast-dump --lang php`.
- Extensions: `.php`, `.phtml`, `.php3`, `.php4`, `.php5`, `.php7`, `.phps`,
  `.inc`.
- Before the walk,
  `internal/language/php/tree_sitter_processor.go#TreeSitterProcessor.collectPHPDocComments`
  reads every `/** */` docblock and keys it by the next code line; declarations
  take `@param`, `@return` and `@var` types from it.
  `internal/language/php/tree_sitter_processor.go#phpDocType` reads only the
  type expression of a tag (generics, shapes, callable signatures,
  conditional types, class constants such as `Foo::BAR_*`, unions, `$this`,
  also joined with spaces: `static | $this`, `\Closure(int) : string`), never
  its description; a colon that is not a callable's (`int: the value`) ends
  the type, and a bracket left open on the line (a multi-line shape) gives no
  type. In the name-first `@var $name Type`, the word after the name is a type
  only when `internal/language/php/tree_sitter_processor.go#readsAsDocType`
  accepts it (keyword or pseudo-type, class name, `?T`, type syntax);
  otherwise it is the description and the property gets no type.
  `internal/language/php/tree_sitter_processor.go#TreeSitterProcessor.normalizeArrayType`
  prints a whole `array<T>` or `list<T>` as `T[]`, putting a union,
  intersection, nullable or callable-with-return-type `T` in parentheses
  (`(string|int)[]`, `(?Foo)[]`, `(callable(): int)[]`); an associative
  `array<K, V>` stays as written.
- Dispatch: `internal/language/php/tree_sitter_processor.go#TreeSitterProcessor.processNode`
  handles the declaration node types and recurses into any other type. An
  `attribute_list` (`#[...]`) is held and attached to the next declaration as
  `Decorators`.

## Visibility

- Members without a modifier are `public`; `public`, `protected` and `private`
  map to themselves. Top-level functions, classes, interfaces, traits and enums
  are `public`.
- A class docblock can change the class's visibility
  (`internal/language/php/tree_sitter_processor.go#TreeSitterProcessor.parseDocblockTag`):
  `@internal` makes it `internal`, `@api` makes it `public`.
- Constructor property promotion (`__construct(private int $age)`) adds a field
  with the parameter's visibility
  (`internal/language/php/tree_sitter_processor.go#TreeSitterProcessor.processPromotedProperties`).
- Magic methods (`__call`, `__callStatic`, `__get`, `__set`, `__invoke`, ...)
  follow these rules like any other method; the formatter skips no method by
  name. Its one exception is a public `__construct` without parameters, which
  `internal/formatter/php_formatter.go#PHPFormatter.formatClass` does not print;
  a private or protected one prints when its visibility is shown.

## Methods and types

- Members are nested in their `DistilledClass` or `DistilledInterface`.
  `extends` goes to `Extends`, `implements` to `Implements`, `use Trait;`
  inside a class, trait or enum to `Mixins`; each `use` statement also goes
  to `Extensions.PHP.TraitUses` with the rules of its conflict-resolution
  block (`internal/language/php/tree_sitter_processor.go#TreeSitterProcessor.processTraitUse`),
  which the formatter prints as written on one line
  (`use A, B { greet as protected traitGreet; A::x insteadof B; }`).
- Class modifiers `abstract`, `final` and `readonly` are kept in source order
  and print in it.
- A trait is a `DistilledClass` with `Extensions.PHP.IsTrait`.
- An enum is a `DistilledClass` with the modifier `final` and
  `Extensions.PHP.IsEnum` (backing type in `EnumBackingType`); its header
  fills `Implements` and `Decorators` as a class's does. Its members are its
  children
  (`internal/language/php/tree_sitter_processor.go#TreeSitterProcessor.processEnumBody`):
  each `case` is a `static` `final` field with `Extensions.PHP.IsEnumCase` and
  the value as `DefaultValue`, constants and methods as in a class, and
  `use Trait;` goes to `Mixins`.
- Class, interface and enum constants are `static` `final` fields
  (`internal/language/php/tree_sitter_processor.go#TreeSitterProcessor.processConstant`)
  with the declaration's visibility (public without a modifier) and its
  `type` field (`const int X = 1;`), shared by every constant of
  `private const A = 1, B = 2;`. A constant declared `final` also gets
  `Extensions.PHP.FinalConstant` and prints `final public const X`.
- The class docblock is parsed into the class
  (`internal/language/php/tree_sitter_processor.go#TreeSitterProcessor.parseClassDocblock`):
  its text becomes `Description`; `@property`, `@property-read` and
  `@property-write` create virtual `public` fields with `Extensions.PHP`
  `Origin` `docblock`, `AccessMode` and `SourceAnnotation`; `@method` creates a
  virtual method (`static` when the tag says so); `@deprecated` fills
  `Deprecated`. When it holds such API tags, the whole docblock is also kept in
  `APIDocblock`, which the formatters print above the class. Without such
  tags it is also emitted as a `doc` comment node ahead of the class
  (`processClass`), so it prints under `--docstrings` like the docblocks of
  members. Docblocks of methods, properties and constants are comment nodes among
  the class children; `PHPFormatter.formatClass` prints them through
  `formatCommentedNodes`, so a docblock is dropped with a member it skips.
  `processPromotedProperties` puts the promoted fields ahead of the constructor's
  docblock.
  Interface methods and enum members get their docblocks the same way
  (`commentPrints` keeps a docblock only when the next declaration is of a
  kind the formatter prints in place: not a trait use, which prints above the
  members).

## IR specifics

- A namespace is not a `DistilledPackage`: `namespace X;` (or `namespace X {
  }`) is a `DistilledImport` with `ImportType` `namespace`, and the
  declarations of its body are its siblings. `--imports=0` removes it.
- A use statement is a `DistilledImport` per clause
  (`internal/language/php/tree_sitter_processor.go#TreeSitterProcessor.processUseDeclaration`):
  `ImportType` is `use`, `use function` or `use const` (in `use function
  A\b, A\c;` the grammar puts the keyword in the first clause's `type`
  field only, and it applies to every clause); `Module` is the name
  as written and the one symbol holds that name and the alias
  (`use A\B as C;`). A group `use A\{B, C as D};` is one import whose
  `Module` is the prefix with its trailing backslash (`A\`) and whose symbols
  are the members; a member with its own kind keeps it in the symbol name
  (`function f`). The text formatter prints all of them as written.
- Types are read as written from the grammar's `type` and `return_type`
  fields, whatever their kind (`never` is a `bottom_type`, `(A&B)|null` a
  `disjunctive_normal_form_type`). A `...$x` parameter sets `IsVariadic`, a
  `&$x` (also a promoted `private &$x`) sets `IsReference`, and `function
  &f()` sets `Extensions.PHP.ReturnsReference`
  (`internal/language/php/tree_sitter_processor.go#TreeSitterProcessor.processParameter`).
- `Implementation` is the function body with its braces (`{ return; }`).
- Comments: `/** */` has the legacy format `docblock`, which counts as doc
  (`internal/ir/comment.go#DistilledComment.IsDoc`); `/* */` is `block`, `//`
  and `#` are `line`.
- `Extensions.PHP` is used (traits, enums, docblock members).

## Unused files

None. When the tree-sitter parse fails, the processor returns the error; there
is no fallback that returns an empty file.

Also off the live path: `Processor.ProcessFile` in `processor.go` and
`TreeSitterProcessor.resolveTypeName` in `tree_sitter_processor.go`.

## Known gaps

See keys starting with `php/` in `internal/conformance/known_gaps_test.go`.
