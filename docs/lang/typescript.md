# TypeScript Language Support

AI Distiller provides comprehensive support for TypeScript codebases using the [tree-sitter-typescript](https://github.com/tree-sitter/tree-sitter-typescript) parser, with full support for modern TypeScript features including generics, decorators, and advanced type system constructs.

## Overview

TypeScript support in AI Distiller is designed to capture the rich type information and structural patterns that make TypeScript powerful. The distilled output preserves type safety contracts, generic constraints, and architectural relationships while minimizing token count for efficient AI processing.

## Supported TypeScript Constructs

### Core Language Features

| Construct | Support Level | Notes |
|-----------|--------------|-------|
| **Classes** | ✅ Full | Including abstract classes, inheritance, generics; every `extends` and `implements` base as written (`React.Component<Props>`, `ns.Base<string>`) |
| **Interfaces** | ✅ Full | With extends (as written, `extends Base<string>, ns.Other`) and generics; members as written: `property readonly id: string`, `property email?: string`, `method run?(): void`, index signatures `property [key: string]: unknown` |
| **Functions** | ✅ Full | Regular, async, arrow functions, overloads (every signature is printed) |
| **Methods** | ✅ Full | Public, private, protected, abstract, static; accessors (`get size(): number`, `set size(v: number)`), generators (`async *iter()`, `function* gen()`); a quoted, computed or numeric name as written (`[Symbol.iterator](): Iterator<number>`) |
| **Type System** | ✅ Full | Union, intersection, conditional, mapped types |
| **Generics** | ✅ Full | With constraints, defaults, inference |
| **Type Aliases** | ✅ Full | Including complex utility types |
| **Imports/Exports** | ✅ Full | Imports as written (`import D, { A, B as C } from './m'`, `import type`, `import * as ns`); re-exports and export lists (`export * from './a'`, `export { x as y } from './c'`, `export { q }`, `export default Inner`); `export` and `export default` on declarations; import aliases (`import G = ns.H`, `export import G = ns.H`), `import x = require('m')`, `export import x = require('m')` and `export as namespace Lib` |
| **Enums** | ✅ Full | Members with their initialisers; `const enum` prints as `enum` |
| **Decorators** | ⚠️ Partial | Method decorators are printed with their arguments; class and property decorators are dropped |
| **Namespaces** | ✅ Full | `namespace X {}`, `declare module "x" {}` and `declare global {}` with their members, and `export` and `declare` before them as written |
| **Parameters** | ✅ Full | As written: destructuring patterns (`{ a, b = 1 }: P`), rest (`...rest: U[]`), optional (`c?: string`), defaults (`d: number = 0`), `this: K` |
| **Parameter Properties** | ✅ Full | Constructor shorthand syntax becomes fields with their visibility, `readonly` and `?`; the field does not repeat the parameter's default |

### Visibility Rules

TypeScript visibility in AI Distiller follows the language's access modifiers:
- **Public**: Default visibility or explicit `public` keyword, exported declarations
- **Private**: `private` keyword, `#` private fields and methods (the `#` stays in the name), or underscore-prefixed non-exported functions and variables
- **Protected**: `protected` keyword
- **Internal**: Non-exported top-level declarations (module-private), shown with `--internal=1`

The default output therefore shows exported declarations only. A file whose classes and functions are not exported prints nothing without `--internal=1`; the examples below that have no `export` use that flag. In an ambient declaration (`declare namespace`, `declare module "x"`, `declare global`) every member is public.

## Key Features

### 1. **Advanced Generic Type Preservation**

AI Distiller captures complex generic constraints and relationships:

```typescript
// Input
class EventEmitter<TEventMap extends object> {
  emit<K extends keyof TEventMap>(
    event: K, 
    payload: TEventMap[K]
  ): void { /* ... */ }
}

type Predicate<T> = T extends (...args: any[]) => infer R ? R : never;
```

```
# Output (--internal=1)
class EventEmitter<TEventMap extends object> {
    public emit<K extends keyof TEventMap>(event: K, payload: TEventMap[K]): void
}
type Predicate<T> = T extends (...args: any[]) => infer R ? R : never
```

### 2. **Interface and Type Relationships**

Inheritance and implementation contracts are preserved:

```typescript
// Input
interface INotifiable<P> {
  handleNotification(payload: P): void;
}

abstract class BaseService {
  abstract process<T extends {id: string}>(item: T): Promise<boolean>;
}

class EmailService extends BaseService implements INotifiable<EmailPayload> {
  // Implementation
}
```

```
# Output (--internal=1)
interface INotifiable<P> {
    method handleNotification(payload: P): void
}

abstract class BaseService {
    public abstract process<T extends {id: string}>(item: T): Promise<boolean>
}

class EmailService extends BaseService implements INotifiable<EmailPayload> {
}
```

### 3. **Parameter Properties**

TypeScript's constructor shorthand becomes fields with the parameter's visibility:

```typescript
// Input
class UserModel {
  constructor(
    public readonly id: number,
    private email: string,
    protected lastLogin?: Date
  ) {}
}
```

```
# Output (--internal=1 --private=1 --protected=1)
class UserModel {
    public readonly id: number
    private email: string
    protected lastLogin?: Date
    public constructor(id: number, email: string, lastLogin?: Date)
}
```

## Output Formats

### Text Format (Recommended for AI)

AI Distiller uses a TypeScript-specific formatter that keeps TypeScript syntax: `export` on top-level declarations, the access keyword on class members, `property` and `method` on interface members, and `: Type` return types. With `--implementation=1`, bodies are printed in braces:

<details open>
<summary>Example: Complex TypeScript Class</summary>
<blockquote>

<details>
<summary>Input: `plugin-manager.ts`</summary>
<blockquote>

```typescript
export interface IPlugin {
  name: string;
  execute(data: any): void;
}

export class PluginManager {
  private plugins: Map<string, IPlugin> = new Map();

  constructor(private settings: PluginSettings = {}) {}

  @LogExecution
  public registerPlugin(plugin: IPlugin): void {
    if (this.plugins.has(plugin.name)) {
      throw new Error(`Plugin "${plugin.name}" already registered`);
    }
    this.plugins.set(plugin.name, plugin);
  }

  public async runAll(data: any): Promise<void> {
    for (const plugin of this.plugins.values()) {
      await plugin.execute(data);
    }
  }
}
```

</blockquote>
</details>

<details>
<summary>Output: Default (`aid plugin-manager.ts`)</summary>
<blockquote>

```
<file path="plugin-manager.ts">

export interface IPlugin {
    property name: string
    method execute(data: any): void
}

export class PluginManager {
    public constructor(settings: PluginSettings)
    @LogExecution
    public registerPlugin(plugin: IPlugin): void
    public async runAll(data: any): Promise<void>
}
</file>
```

</blockquote>
</details>

<details>
<summary>Output: `--private=1 --protected=1 --internal=1`</summary>
<blockquote>

```
<file path="plugin-manager.ts">

export interface IPlugin {
    property name: string
    method execute(data: any): void
}

export class PluginManager {
    private plugins: Map<string, IPlugin> = new Map()
    private settings: PluginSettings
    public constructor(settings: PluginSettings)
    @LogExecution
    public registerPlugin(plugin: IPlugin): void
    public async runAll(data: any): Promise<void>
}
</file>
```

</blockquote>
</details>

<details>
<summary>Output: `--implementation=1`</summary>
<blockquote>

```
<file path="plugin-manager.ts">

export interface IPlugin {
    property name: string
    method execute(data: any): void
}

export class PluginManager {
    public constructor(settings: PluginSettings) {}
    @LogExecution
    public registerPlugin(plugin: IPlugin): void {
        if (this.plugins.has(plugin.name)) {
          throw new Error(`Plugin "${plugin.name}" already registered`);
        }
        this.plugins.set(plugin.name, plugin);
    }
    public async runAll(data: any): Promise<void> {
        for (const plugin of this.plugins.values()) {
          await plugin.execute(data);
        }
    }
}
</file>
```

</blockquote>
</details>

</blockquote>
</details>

### Markdown Format

The markdown format (`--format md`) wraps the text output of each file in a fenced code block under a heading with the file path:

````markdown
### plugin-manager.ts

```typescript

export interface IPlugin {
    property name: string
    method execute(data: any): void
}

export class PluginManager {
    public constructor(settings: PluginSettings)
    @LogExecution
    public registerPlugin(plugin: IPlugin): void
    public async runAll(data: any): Promise<void>
}
```
````

## Advanced TypeScript Features

### Conditional Types and Type Inference

```typescript
type ChangeEvent<T extends string> = `${T}Changed`;
type Payload<T> = T extends (payload: infer P) => void ? P : never;

type ListenerMap<TEventMap extends object> = {
  [K in keyof TEventMap as ChangeEvent<K & string>]: (payload: TEventMap[K]) => void;
};
```

AI Distiller preserves these complex type manipulations verbatim, maintaining the full expressiveness of TypeScript's type system.

### Mapped Types and Index Signatures

```typescript
type PluginSettings = {
  [K in 'timeout' | 'retries']?: K extends 'timeout' ? number : number;
};

interface StringIndex {
  [key: string]: any;
  length: number;  // Named property
}
```

A type alias prints its type as written; interface and class members keep their index signatures, `readonly` and `?`:

```
# Output (--internal=1)
interface StringIndex {
    property [key: string]: any
    property length: number
}
```

## Integration with AI Workflows

### Optimizing for Context Windows

TypeScript code often includes extensive type definitions. Use the filtering flags strategically:

```bash
# For implementation analysis - keep bodies, remove docs
aid src/ --implementation=1 --docstrings=0

# For API understanding - exported signatures only (the defaults)
aid src/

# For architecture overview - include module-internal declarations too
aid src/ --internal=1
```

### Framework-Specific Patterns

AI Distiller recognizes common TypeScript framework patterns:

- **Angular**: Components, services, method decorators (class and property decorators are dropped)
- **React**: Function components, hooks, props interfaces
- **Node.js**: Express middleware, async handlers
- **NestJS**: Controllers, providers, modules

## Known Limitations

1. **Decorators**: Class decorators (`@Component({...})`) and property decorators (`@Input()`) are dropped; method decorators are printed with their arguments
2. **Triple-slash Directives**: Reference comments are ignored
3. **Generic arrow functions**: The trailing comma of `<T,>` is not kept (`export const fn = <T>(x: T): T`)
4. **`const enum`**: Printed as a plain `enum`
5. **`const` type parameters**: The `const` of `<const T>` is dropped (`<T>`)

## Best Practices

### 1. Type-First Development

AI Distiller works best with well-typed TypeScript:

```typescript
// ✅ Good - Explicit types preserved
function process(data: UserData[]): ProcessedResult {
  return data.map(transform);
}

// ❌ Avoid - Type information lost
function process(data) {
  return data.map(transform);
}
```

### 2. Interface Segregation

Smaller, focused interfaces distill better:

```typescript
// ✅ Good - Clear, focused interfaces
interface Readable {
  read(): Buffer;
}

interface Writable {
  write(data: Buffer): void;
}

// ❌ Avoid - Large, monolithic interfaces
interface Stream {
  read(): Buffer;
  write(data: Buffer): void;
  // ... 20 more methods
}
```

### 3. Consistent Visibility

Use TypeScript's visibility modifiers consistently for better distillation:

```typescript
class Service {
  public api(): void {}      // Explicitly public
  protected hook(): void {}  // For extension points
  private helper(): void {}  // Internal only
}
```

## Known Issues & Recent Fixes

### Recently Fixed (2025-06-15)

1. **Export modifiers missing** (✅ Fixed)
   - **Issue**: Export keywords were not captured for classes, interfaces, and functions
   - **Fix**: Added ModifierExport throughout the IR pipeline
   - **Impact**: Export information now properly preserved in output

2. **Class syntax error** (✅ Fixed)
   - **Issue**: Classes were formatted with `:` instead of `{` in text output
   - **Fix**: Updated TypeScript formatter to use proper brace syntax
   - **Impact**: Valid TypeScript-like syntax in output

3. **Return type arrow syntax** (✅ Fixed)
   - **Issue**: Return types used `->` instead of TypeScript's `:`
   - **Fix**: Updated formatter to use TypeScript-style colon syntax
   - **Impact**: More familiar syntax for TypeScript developers

4. **Underscore-prefixed members** (✅ Fixed)
   - **Issue**: Functions like `_normalizeString` appeared in default output
   - **Fix**: Added convention-based private detection for underscore prefix
   - **Impact**: Better alignment with JavaScript/TypeScript conventions

5. **Top-level function visibility** (✅ Fixed)
   - **Issue**: Top-level functions showed "public" prefix incorrectly
   - **Fix**: Updated formatter to omit visibility for top-level declarations
   - **Impact**: Cleaner, more idiomatic output

### Recently Fixed (hardening)

1. **Enums** (✅ Fixed): enums were missing from the text output; they print with one member per line and their initialisers (`A = -1`, `B = 1 << 2`)
2. **Namespaces and ambient modules** (✅ Fixed): `namespace X {}` and `declare module "x" {}` print with their members
3. **Return and constant types** (✅ Fixed): top-level functions keep their return type, type guards (`x is number`, `asserts x is string`) are kept, constants keep their type and a short initialiser
4. **`#private` members** (✅ Fixed): keep their `#name` and are private
5. **Function bodies** (✅ Fixed): `--implementation=1` prints the real body instead of a placeholder
6. **Comments and JSDoc** (✅ Fixed): JSDoc blocks print by default (`--docstrings=0` removes them), `//` and `/* */` comments with `--comments=1`
7. **Exported type aliases** (✅ Fixed): keep their `export` keyword

### Recently Fixed (after v1.5.0)

1. **Imports** (✅ Fixed): printed as written (`import D, { A, B as C } from './m'`, `import * as ns`, `import type`) instead of a bare `import './m'`
2. **Re-exports and default exports** (✅ Fixed): `export * from`, `export { x as y } from`, `export { q }`, `export default Inner` and `export = X` print, so a barrel file is no longer empty; `export default function main()` keeps its `default`
3. **Generic and qualified bases** (✅ Fixed): `interface A extends B<string>`, `class X extends React.Component<P>` and `extends ns.Base<T>` lost their base
4. **Parameters** (✅ Fixed): destructured parameters (`{ a }: P`, `[x, y]: T`) and rest parameters were dropped, defaults and the `?` of optional parameters were not shown, and parameter properties lost `readonly`
5. **Accessors, generators, generic defaults** (✅ Fixed): `get size()` and `set size(v)` printed as two plain `size` methods, the `*` of generators was lost and `function* gen()` was missing, and a type parameter's default (`<T extends object = {}>`) was dropped
6. **Arrow-function and wrapped constants** (✅ Fixed): `export const handler = async <T>(req: Request): Response => ...` printed as `export const handler(req: Request): Response`, without `=`, `async` and the type parameters; it prints `export const handler = async <T>(req: Request): Response`. A constant initialised with a call that takes a function printed bare (`export const Button`) or with its body; it prints `export const Button = forwardRef<HTMLButtonElement, ButtonProps>(({ variant = "a", ...props }, ref) => {...})` and the whole initializer with `--implementation=1`. A typed arrow constant keeps its type: `const Inner: React.FC<P> = ({ a }) => {...}`
7. **`let` and `var`** (✅ Fixed): a `let` or `var` initialised with an arrow function printed as `function f(a: number)` and a `var` as `let`; every variable prints with its keyword as written (`let f = (a: number)`, `var v = 3`)
8. **Optional, readonly and index-signature members** (✅ Fixed): the `?` of optional properties and methods and the `readonly` of interface members were dropped (`email?: string` printed as `property email: string`), and index signatures were not printed; they print as written: `property readonly id: string`, `property email?: string`, `method run?(a: number): void`, `property [key: string]: unknown`, and in a class `public name?: string`, `public [key: string]: any`
9. **Import aliases and `export as namespace`** (✅ Fixed): `import G = ns.H`, `export import G = ns.H` and a UMD module's `export as namespace Lib` were dropped; they print as written, and the unused-import filter removes an import alias whose name the output never uses, like any other import
10. **React import in `.tsx` files** (✅ Fixed): the unused-import filter dropped `import React from 'react'` from a component file, because the distilled text never names `React`; the classic JSX transform needs it, so a `.tsx` file (or one whose source has JSX) keeps the import that binds `React`
11. **Used imports removed by the filter** (✅ Fixed): an import whose names start or end with `$` (`import type { $ZodType }`, `import { obs$ }`) was always removed, and so was every import used only above a later import-looking line (an `import G = ns.H` in a namespace, an import in a `declare module`, a `require(...)` in a printed body) or between two imports. The filter now looks in every line outside the imports, matches a name as a whole identifier with `$` in it, and keeps the namespace an import alias names (`import * as Geometry` for `import Polygon = Geometry.Polygon`)
12. **`--expand` on accessors and generators** (✅ Fixed): `--expand size` no longer matched `get size()` and `set size(v)`, nor `--expand items` the generator `*items()`, once they printed with their keyword and star; they match by their bare name again (the JavaScript processor names them the same way)
13. **`export import fs = require('fs')`** (✅ Fixed): printed `export import fs = require`, with the module `require` in jsonl; it prints as written, with the module `fs`
14. **Long object arguments in wrapper constants** (✅ Fixed): a constant initialised with a call that takes a function printed every method of an object literal argument, up to 1,320 characters on one line in zod (`core.$constructor<ZodType>("ZodType", (inst, def), { check(...chks), with(...chks), ... })`); an object literal argument longer than 80 characters prints as `{...}`, and the function arguments keep their signatures (`core.$constructor<ZodType>("ZodType", (inst, def) => {...}, {...})`)
15. **Multi-line literals in signatures** (✅ Fixed): a template literal or a string continued over lines, in a parameter default, a wrapper call or the value of `export default`, printed over several lines and broke the one-line declaration; in a signature it prints as its quotes around three dots (``export function e(t = `...`): void``), and an `export default` or `export =` value without a function that holds one prints a placeholder (item 16). JSX text that spans lines joins by JSX's own rule (`export const Empty = () => (<p>No items</p>)`), so a signature or a value never holds a line break. A function in parentheses or with `as T`, `satisfies T` or `!` prints its signature with the wrapper (`export const getServerSideProps = (async ({ query, req }) => {...}) satisfies GetServerSideProps<DiscussionPageProps>`)
16. **Long and multi-line constants and default exports** (✅ Fixed): a constant whose initializer was over 80 characters or spanned lines printed as a bare name (`export const POLICIES`), also with `--implementation=1`, and an `export default` or `export =` value without a function in that case was left out, so the reader could not tell that the value or the default export existed. A value that is short and on one line prints as written. One that spans lines only by layout prints joined on one line when that fits 80 characters (`export default { Articles, Auth, setToken: _token => {...} }`: the bodies of the functions in it are left out when it does not fit with them, a left-out body of an arrow function or function expression reading `{...}` after its arrow or parameters; a body in braces that spans lines is always left out, as only a line break may separate its statements: `{ get value() }`, `onClick: () => {...}`, `class {...}`, while an arrow function whose body is an expression joins over several lines; a trailing comma goes, but not one after a hole: `[1,,]` holds two elements); a comment, or a string or template spanning lines, is not layout. An object literal prints its shape (item 22); anything else prints a placeholder of its kind: `export const handlers = [...]`, `export const store = configureStore(...)`, `export const schema = z.object(...).strict()`, `export const cache = new Map(...)`, else `...`. `--implementation=1` prints the whole initializer or value, and jsonl, json-structured and xml carry it as `implementation`
17. **`export namespace` and `declare global`** (✅ Fixed): `export namespace NS {}` printed as `namespace NS {`, without `export`, and `declare namespace X {}` without `declare`; `declare global { interface Window { app: App } }` was dropped. A namespace prints the keywords written before it (`export namespace NS {`, `declare namespace X {`, `export declare namespace X {`), `declare global {` prints as a block with its members, and jsonl, json-structured and xml carry the keywords as the package's `modifiers`
18. **Class field initializers** (✅ Fixed): a class field whose value was a function printed its whole body in default mode (`public addIssue = (sub: ZodIssue) => {` and its body: 37 fields and 260 lines in zod), and a value over several lines printed whole, misindented. A field follows the rule of a constant: a function, or a call that takes one, prints its signature, a function keeping its arrow or keyword and its body in braces reading `{...}` (`public addIssue = (sub: ZodIssue) => {...}`, `handle = debounce((e) => {...}, 300)`), any other value as written, joined or as a placeholder (`static defaults = { ttl: 3600 }`, `table = [...]`), and `--implementation=1` prints the whole initializer indented under the field
19. **Class field names** (✅ Fixed): a quoted, computed or numeric field name was left out (`class Q { 'quoted-key' = 4 }` printed `public  = 4`), and a field whose initializer is a name printed under that name (`static create = createZodEnum` printed `static createZodEnum = createZodEnum`). The name prints as written: `public 'quoted-key' = 4`, `public [computed] = 5`, `public 123 = 6`; a computed name written over lines joins on one line (`public [Symbol.for("k")] = 9`).
20. **Template literal content with `--implementation=1`** (✅ Fixed): the unused-import filter deleted a line of a printed template literal that looked like an unused import (``export const snippet = `\nimport React from 'react'\n` `` lost the line), and in a namespace the content of a template literal was indented by four spaces and its blank lines dropped. Only the lines printed as imports are imports to the filter. A string or template literal that is the whole value prints as written, in a namespace too. Inside other code (a tagged template such as ``sql`...` ``, a template in a function body) a line of its content at column 0 and a blank line stay as written, in a namespace too, while an indented line moves with the code around it: re-indented under the declaration, and by four more spaces in a namespace.
21. **Destructuring declarations** (✅ Fixed): a variable declared with a destructuring pattern printed an empty name (`export const  = configureAuth(authConfig)`), or the value's identifier when it had one (`const obj = obj` for `const { a } = obj`); it prints the pattern as written, on one line, as JavaScript does (`export const { useUser, useLogin } = configureAuth(authConfig)`, `export const [a, b] = pair()`), and the structured formats name it by its pattern. One without `export` is internal, unless an export list names a name it binds (`const { q } = o; export { q }`). The unused-import filter reads the names a destructured `require` binds (a default value, `a: b` binding `b`, nesting, a rest element, an array pattern) and keeps one whose pattern it cannot read; a `require` with a type (`const x: Foo = require('m')`) binds `x`. Both were deleted although the output used them
22. **Object literals over the cap** (✅ Fixed): an object literal that did not fit 80 characters, as written or joined, printed `{...}`, so the member list of an API or service object was lost (`export const api = {...}`, `export const paths = {...} as const`). It prints its shape: its members in source order, each value left out by its kind; a function keeps its signature with the body left out (`del: (url: string) => ...`, `save: (user) => {...}`, `get<T>(url: string, options?: RequestOptions): Promise<T>`), a short scalar prints as written (a string, a template literal without a substitution, a number, `true`, `false`, `null`, `undefined`, a name or a plain member chain, also followed by `as const` or `as T`, on one line and at most 30 characters long, `internal/language/esutil/esutil.go#MaxScalarLen`: `export const metadata = { title: 'Bulletproof React', description: ... }`, `schemaType: "z.object" as const`), a nested object reads `{...}`, an array `[...]`, a call `configureStore(...)`, any other value `...`, a shorthand member and a short spread print as written, and `as const` or `satisfies T` stays (`export const paths = { home: {...}, auth: {...}, app: {...} } as const`). The shape is at most 400 characters long (`internal/language/esutil/esutil.go#MaxShapeLen`): the members that would make it longer read a final `...`; an `as const` or `satisfies T` after it counts toward the 400. A spread that does not fit as written reads by its kind (`...defaults.base`, `...makeDefaults(...)`, `...[...]`, any other expression `...(...)`). `{...}` remains for a literal in which no member has a name. The same holds for class fields and `export default`/`export =`; `--implementation=1` prints the whole value
23. **Quoted, computed and numeric member names** (✅ Fixed): a method, accessor, abstract method or interface member (a property or method signature) with such a name printed an empty name (`public ()`, `public get ()`, `property : string`, `method (): Iterator<number>`). The name prints as written, on one line, as a field's does (item 19): `public [Symbol.iterator](): Iterator<number>`, `public get [k](): number`, `protected abstract 'q'(): void`, `property 'quoted-key': string`, `property 123: boolean`, `method 42(): void`; a computed name written over lines joins (`[Symbol.asyncIterator]()`), and jsonl, json-structured and xml carry the name as written. `--expand` matches such a name by the text inside its brackets or quotes as well (`--expand Symbol.iterator` expands `[Symbol.iterator]()`, `--expand quoted-key` expands `'quoted-key'()`), since a glob reads `[` as the start of a character class

### Current Limitations

See Known Limitations above.

## Performance Characteristics

TypeScript parsing performance with tree-sitter:

| Codebase Size | Parse Time | Memory Usage |
|--------------|------------|--------------|
| Small (< 1MB) | < 100ms | ~10MB |
| Medium (1-10MB) | < 500ms | ~50MB |
| Large (10-50MB) | < 2s | ~200MB |
| Huge (> 50MB) | < 5s | ~500MB |

## Contributing

TypeScript support is actively maintained. Key areas for contribution:

1. **Decorator Support**: Class and property decorators in `internal/language/typescript/ast_parser.go`
2. **Performance**: Optimize tree-sitter grammar loading

See [CONTRIBUTING.md](../../CONTRIBUTING.md) for development setup.