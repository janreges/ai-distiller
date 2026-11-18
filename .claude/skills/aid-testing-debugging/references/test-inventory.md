# Test inventory

Every tracked test file, grouped by package, with what it asserts. Built from
`git ls-files '*_test.go'` and `mcp-npm/test/*.js` and from reading the files. What
no test covers is in SKILL.md section 8.

Unit tests below run on inline source or on a hand-built IR unless the line says
they read `testdata/`, the conformance fixtures or a built binary.

## Suites

| Package | Files | What it asserts |
|---|---|---|
| `internal/testrunner` | `integration_test.go` | `TestIntegration`: the built `aid`, run on every `testdata/<lang>/<scenario>/source.*` with the flags in each expected file name, prints exactly that file |
| | `runner_test.go` | discovery fails for a scenario without a source file or `expected/`, rejects malformed expected names; file name to flags |
| | `build_test.go` | `BuildBinary` builds outside the repo and honours `AID_TEST_BINARY`; a mismatch message carries the command and a diff |
| `internal/conformance` | `conformance_test.go`, `fixtures_test.go`, `known_gaps_test.go` | `TestConformance`: every capability check of every language on `internal/conformance/testdata/`, with `knownGaps`; `TestKnownGapsAreLive`: every gap key names a check |
| | `unhandled_test.go` | `TestNoUnhandledNodesInTestdata`: no text formatter drops a node kind of any `testdata/*/*/source.*` unless it is in `knownUnhandled`, and every listed pair is still dropped |
| | `cli_test.go` | CLI contract on the built binary: a path argument wins over piped stdin and an open pipe does not hang it; `-` and no argument read stdin; `--lang` aliases, unknown and undetected languages; TSX on stdin matches a `.tsx` file; `--stdout` and `-o` combinations and the default `.aid/` file; summary sizes and wording; structured formats leak no metadata; `-o` with `--ai-action` fails; `--exclude-items=internal` removes internal members and keeps private ones |
| | `summary_colour_test.go` | the summary on a stderr that is a pipe: one line, no ANSI colour code, with and without `NO_COLOR` |
| | `cli_colour_test.go` | with stdout and stderr pipes, with and without `NO_COLOR`: `--help`, `--help-extended`, `--cheat` and the `help` topics print no ANSI colour code, and an error line starts with a plain `Error: ` |
| | `multi_path_test.go` | several paths on the built binary: argument order, each file once (a file named twice or inside a named directory), each path printed as alone, paths relative to the common directory or absolute; one output file named `aid.<first>+<N-1>-more`, one summary; `-` with other paths, a `.git` path with another, `--ai-action` with several paths and a named file aid cannot distill fail; `--dependency-aware` from every path inside its own repository, a skipped import named once |
| | `notes_test.go` | the `Note:` lines on stderr: `--expand` patterns that matched nothing the output shows (every language's fixture, a directory run, stdin; a member or type hidden by visibility; interfaces, enums and type aliases count, and expanding them keeps a Java default or enum method's body); what `--dependency-aware` added (count, depth, size, the `--max-depth=1` advice); how many files of a run of several printed nothing and why, and no such note when one file was distilled |
| | `expand_test.go` | `--expand` of a type name on the built binary also keeps the bodies declared for the type outside it: Go methods by their receiver's base type (pointer and generic receivers, a file without the type; not a plain function returning it), Rust `impl Type` and `impl Trait for Type` blocks; no note for such a pattern |
| | `dependency_aware_test.go` | `--dependency-aware` on `internal/conformance/testdata/depaware/`: relative paths, bodies only with `--implementation=1`, `--max-depth`, a directory input; Go packages (same-package files, module and `replace` packages, no `_test.go` or `package main` generator), Rust modules, TypeScript and JavaScript imports (tsconfig `paths`, directory specifiers, nothing from strings or comments), PHP classes through PSR-4; the repository, project-root and input-directory boundaries; `--include`, `--exclude`, `.aidignore` and default-ignored directories on followed files; the note when nothing is followed and the skipped imports it names |
| | `confine_test.go` | `AID_CONFINE_ROOT` on the built binary: it must be an existing directory; a path argument outside it fails (`..`, file and directory symlinks; every one of several paths); a walk skips files whose real path is outside; unset it changes nothing; `.aid/` stays inside it; `--dependency-aware` follows nothing above it |
| | `go_formats_test.go` | the structured formats carry a Go struct tag as written, the `const ( ... )` group of a constant, and every name and value of a spec with several names |

The Go files `internal/conformance/testdata/depaware/go/shop/cmd/shop/main_test.go`
and `internal/conformance/testdata/depaware/go/shop/store/store_test.go` are
fixtures, not tests of aid: they prove that `--dependency-aware` never follows a `_test.go` file. Go
ignores `testdata/`, so `go test ./...` does not run them.

## Parsers (`internal/language`)

| Package | Files | What it asserts |
|---|---|---|
| `internal/language` | `detector_test.go`, `names_test.go` | stdin language detection, on every conformance fixture and on look-alike snippets (generics, enums, JavaScript vs TypeScript or Kotlin, PHP without `<?php`); every `--lang` alias resolves to a registered processor |
| | `runtime_edge_test.go` | inputs that stress the tree-sitter runtime (empty, 4 KB of random bytes, a string literal of invalid UTF-8, a generated 2 MB file), through the ten tree-sitter processors in parallel: nothing panics, and the 2 MB file is distilled |
| `internal/language/commentutil` | `commentutil_test.go` | stripping of C-style, JS and Doxygen comment delimiters; which doc comments describe the whole file; how comments attach to statements |
| `internal/language/esutil` | `esutil_test.go` | the JavaScript and TypeScript helpers on parsed trees: signatures (JSX text joined by JSX's rule, a function in a wrapper), a constant's value (joined in linear time, bodies that span lines left out, a comma after an array hole kept, the cap in characters, an object literal's shape, the short scalars and spreads it keeps and its bound, a wrapper after it included), a name joined on one line, JSX detection, declaration modifiers, the names a destructuring pattern binds, whether a call takes a function, export forms, local names |
| `internal/language/cpp` | `processor_test.go` | basic and complex declarations; out-of-class definitions (qualified name, visibility); comments, Doxygen and trailing member docs; `friend`; docs inside preprocessor and `extern "C"` blocks; file doc |
| `internal/language/csharp` | `processor_test.go` | basic, modern and complex features; nullable types; visibility from modifiers including `protected internal`; comments, also inside bodies |
| `internal/language/golang` | `ast_parser_test.go`, `comprehensive_test.go` | function bodies are kept verbatim; a method's `DeclaredFor` is its receiver's base type; `TestGoConstructs` formats `testdata/go/01_basic` in-process and compares with three of its snapshots |
| | `processor_test.go` | `--private=1` shows unexported names; a `const` group with hidden specs; a spec with several names hides the removed ones and keeps its comments |
| `internal/language/java` | `processor_comprehensive_test.go` | `TestJavaConstructs` does the same for `testdata/java/01_basic`; parser features; Javadoc and comment placement, `///` docs, initializers |
| `internal/language/javascript` | `processor_test.go` | `_` and `#` members are private, generators, imports, arrow bodies, class field names and initializers, quoted, computed and numeric method names, destructuring declarations, comments, JSDoc tags, file doc |
| `internal/language/kotlin` | `processor_test.go` | basic, advanced and complex features; visibility; function bodies; comments around headers, in interfaces and objects, not taken from bodies |
| `internal/language/php` | `processor_test.go`, `processor_comprehensive_test.go` | classes, PHP 8 features, namespaces and `use`, traits, interfaces; five constructs from basic to attributes |
| | `phpdoc_type_test.go` | only the type of a `@param`, `@return` or `@var` tag is read, never the description after it |
| `internal/language/python` | `processor_test.go` | processing options, annotated class attributes, docstrings as doc comments and their placement, decorators, comments and docstrings leaving with removed members |
| | `processor_fuzz_test.go` | `FuzzProcess`, seeded from `testdata/python/*/source.py`; without `-fuzz` it runs the seeds only |
| | `processor_bench_test.go` | benchmarks; they run only with `-bench` |
| `internal/language/ruby` | `processor_test.go` | `require`, `attr_*`, `include`, keyword calls, visibility sections, singleton methods, comment and doc-comment rules, shebang |
| `internal/language/rust` | `processor_test.go` | items and visibility; body boundaries (braces on their own line, in literals, one-line bodies); trait impl methods are public; an impl block's `DeclaredFor` is its self type's name; enums with discriminants and payloads; inner docs; docs of hidden items; multi-line signatures and `where` clauses, impl generics, trait `async`/`unsafe` members, `use` trees, comment lines, docs of skipped statements and above attributes, error recovery, 200 nested modules, CRLF and Unicode, items inside bodies, items inside macro calls (offsets, `cfg_if!` blocks, errors inside items, items named across an error, bodies that do not parse, bodies that do not start like items, the parse budget, no function body at item level, depth limit), trailing comments; tuple-struct fields, inline modules, unions, `extern` blocks, `macro_rules!`, `extern crate`, `pub use`, trait consts, supertraits, `where` on headers, trait-impl associated items, function qualifiers, `unsafe impl`/`trait`/`extern`, `static mut`, `pub(in path)`, `pub(self)`, 2015 `crate`, field and variant docs, attributes as decorators |
| `internal/language/swift` | `line_parser_test.go` | the line parser: body extraction (multi-line and one-line bodies, braces inside string literals), property defaults without the `=`, the `struct` modifier, code after a block comment on the same line; through the processor and the text formatter: ordinary comments print only with `--comments` and doc comments by default, an empty block comment prints nothing, an extension header names its conformance once |
| `internal/language/tsparse` | `tsparse_test.go` | a parse with a context that can or cannot be cancelled gives the same tree; a context done before or during the parse returns its error without a crash, and the parser parses the next text afresh; `ParseBudget` stops at its budget with `ErrBudget`, leaves the parser reusable and, within the budget, gives the tree `Parse` gives |
| `internal/language/typescript` | `ast_parser_test.go` | namespaces, ambient modules, return types and type guards, const types, `#private` fields and methods, class field names and initializers, quoted, computed and numeric method and interface member names, destructuring declarations, arrow bodies, enum initialisers, comment and doc placement |

## Stripper, formatters, CLI

| Package | Files | What it asserts |
|---|---|---|
| `internal/stripper` | `stripper_test.go` | removal by visibility and of bodies; `--expand` on functions, classes, structs, interfaces, enums, qualified names, accessors, generators and computed or quoted member names, and methods declared outside their type (`DeclaredFor`); `--public=0`; a doc comment leaves with the declaration it documents and other comments stay; no node field is lost |
| | `expand_tracker_test.go` | the `--expand` tracker, shared by strippers running at the same time: every pattern that matched a kept function, class, interface, enum or type alias is recorded; one naming a symbol the visibility options remove, or a class `--public=0` empties, is not; a nil tracker matched nothing |
| `internal/formatter` | `<lang>_formatter_test.go` (all twelve languages) | the text rendering of bodies, comments, shebangs, enums, namespaces, visibility markers and type headers (Swift `struct` and `extension`; Rust modules, tuple structs, unions, `extern` blocks, `macro_rules!`, `where` and supertraits, partly through the real Rust processor and stripper) |
| | `es_module_test.go` | JavaScript and TypeScript import and export lines (`import type`, `export default`), variable and export initialisers, and the same in every structured format |
| | `es_distill_test.go` | JavaScript and TypeScript through the real processor and stripper: the import filter keeps used imports; `export import ... = require()`; an unclosed JSDoc brace; placeholders for long constants, exports and object arguments, multi-line literals on one line, class field values and names, joined values that keep statement boundaries and a function's arrow, signatures that keep it too, destructuring declarations and destructured requires the filter keeps, object literal shapes, their short scalars, spreads and bound, JSX text and parameter defaults on one line, no line break in any value, name or parameter the default mode prints (over the snapshot sources and the conformance samples), a function in a wrapper, the cap in characters, template content that is no import and does not move in a namespace, no blank line opening a file; `--expand` on getters, setters and generators; quoted, computed and numeric member names in the text, with `--expand` and visibility, and in the structured formats; namespace `export`/`declare` and `declare global` |
| | `body_test.go`, `comment_test.go`, `visibility_test.go` | shared body dedent and rendering, C-style comment writing, visibility prefixes |
| | `text_escape_test.go` | the `<file path="...">` attribute escapes `"`, `<`, `>` and `&`, and the escape round-trips |
| | `markdown_test.go`, `jsonl_test.go`, `json_structured_test.go`, `xml_test.go`, `registry_test.go` | each non-text format on hand-built IR; the format registry |
| `internal/cli` | `root_test.go` | output file names; flag parsing and its mapping to processing options (include and exclude lists, fields and methods, `--public=0`); the `-v` count |
| | `flags_doc_test.go` | every flag appears in the extended help and in `docs/user/COMMAND-LINE-OPTIONS.md`; help texts name only real flags; the doc lists every AI action; `--include-only` recipes keep members; redirect examples carry `--stdout` |

## Other Go packages

| Package | Files | What it asserts |
|---|---|---|
| `internal/processor` | `interface_test.go`, `registry_test.go`, `raw_processor_test.go`, `walk_test.go`, `exclude_test.go`, `aidignore_test.go`, `metadata_test.go` | default options; the processor registry; raw mode's text/binary decision; the worker count changes neither the files nor their order (walks `testdata/python`); include/exclude patterns below the walk root; `.aidignore`; the recorded source size |
| | `paths_test.go` | `BaseDir` of several paths; `ProcessPaths` distils a file named twice, or inside a directory named before it, once; `ProcessWithDependencies` on paths in two repositories names a skipped import once and does not list one the other repository followed |
| | `dependency_test.go` | the import extractors and resolvers of `--dependency-aware`: Rust `use` trees, PHP imported classes, Go import paths in any layout, JavaScript and TypeScript specifiers from the tree (none from comments or strings), JSONC in `tsconfig.json`, tsconfig `paths` matching, the follow scope's path helpers |
| `internal/ignore` | `ignore_test.go`, `bin_obj_test.go` | `.aidignore` pattern matching, nested ignore files, comments and blank lines, `bin`/`obj` patterns with and without a slash |
| `internal/importfilter` | `filter_test.go`, `comprehensive_test.go` | the unused-import filter on Python, JavaScript and Go cases and on the samples in `test-data/import-filtering/`: a removed import no longer appears; JavaScript takes only the lines marked as imports for imports, reads the names a (destructured or typed) require binds and keeps one it cannot read, and a blank line left below `<file>` goes; Go takes no word of a comment for a use |
| | `php_filter_test.go` | the PHP filter on what the PHP text formatter prints: an unused top-level `use` goes, an alias counts by the name the code uses, a name used only in `implements` stays, a trait `use` inside a class is no import |
| `internal/ir` | `types_test.go`, `visitor_test.go`, `comment_test.go` | node types and their JSON, visitors and walker; parsers use the comment-format constants (a scan of `internal/language`) |
| `internal/project` | `root_test.go` | project root detection and the `.aid/` directory |
| | `confine_test.go` | `ConfineRoot` and `InConfineRoot`: unset, no root and every path allowed; a symlinked value is resolved and a symlink inside or out of it is judged by its target; a value that is not a directory is an error that names the variable and allows nothing |
| `internal/semantic` | `typescript_analyzer_test.go` | the TypeScript analyzer on inline source |
| `internal/summary` | `dashboard_formatter_test.go`, `sparkline_formatter_test.go`, `ticker_formatter_test.go`, `printed_test.go`, `colour_test.go` | the summary styles; printed output is not offered for loading; no colour codes outside a terminal or with `NO_COLOR` |
| `internal/aiactions` | `source_files_test.go` | which source files an AI action collects |
| `cmd/ast-dump` | `main_test.go` | the tree-sitter dump of each tree-sitter language; Go and Swift are refused (build tag `cgo`) |

`docs/internal/proof-of-concepts/` holds two more test files
(`docs/internal/proof-of-concepts/cgo/internal/parser/parser_test.go`,
`docs/internal/proof-of-concepts/wasm/internal/parser/wasm_parser_test.go`),
but each sits in its own Go module, so `go list ./...` and the full suite do
not include them.

## Outside `go test`

| Location | Run by | What it asserts |
|---|---|---|
| `mcp-npm/test/run-aid.test.js` | `npm test` | the process runner: output, exit codes, timeout, output cap, missing binary, the serial queue (children are `node -e` scripts) |
| `mcp-npm/test/tool-text.test.js` | `npm test` | texts the MCP tools return: saved paths, truncation notice, spawn failures, removed parameters; aid's stderr before the output and its error without the CLI usage block, also on the error the real binary in the package's `bin/aid` prints (skipped without one, like `mcp-npm/test/distill-output.test.js`) |
| `mcp-npm/test/tool-schemas.test.js` | `npm test` | the tool input schemas, through a real SDK client connected to the server in memory: every advertised schema has `additionalProperties: false`, an unknown or mistyped key fails with a `-32602` error that names it, a tool without parameters takes a call without arguments |
| `mcp-npm/test/list-files.test.js` | `npm test` | the file listing tool: missing path, file instead of directory, unreadable subdirectories, the cap |
| `mcp-npm/test/confine.test.js` | `npm test` | path confinement to `AID_ROOT` on a real fixture with symlinks out of it, also through every tool's path parameter; `AID_CONFINE_ROOT` in a child's environment |
| `mcp-npm/test/protocol-version.test.js` | `npm test` | `get_capabilities` reports the protocol version negotiated in `initialize` |
| `mcp-npm/test/distill-output.test.js` | `npm test` | the `distill_*` descriptions in `tools/list`; with a real binary in the package's `bin/aid` (skipped without one; the CI `mcp` job builds it and sets `AID_MCP_REQUIRE_BINARY=1`, which fails them instead of skipping): at most the summary line and aid's `Note:` lines before the first block, no colour codes, aid's error as a tool error of a distill tool and an AI-action tool |
| `mcp-npm/test/postinstall.test.js` | `npm test` | postinstall helpers: platform mapping and unsupported platforms, asset names, versions, checksum lookup and verification, download errors |
| `scripts/tests/install_sh_test.sh`, `scripts/tests/check_skill_anchors_test.sh`, `scripts/tests/readme_links_test.sh` | CI job `checks` | the installer's version resolution; the skill anchor check; the relative links in `README.md` and `CONTRIBUTING.md` point at existing paths |
