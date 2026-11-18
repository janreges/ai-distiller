# JavaScript Language Support

AI Distiller provides comprehensive support for JavaScript (ES2015+) and JSX, extracting the essential structure of your code while maintaining type information from JSDoc comments.

## Main Constructs

JavaScript is a dynamically-typed language with several key constructs:

- **Functions** - Regular functions, arrow functions, async functions, generators
- **Classes** - ES6 classes with constructors, methods, and static members
- **Objects** - Object literals with properties and methods
- **Modules** - ES6 imports/exports and CommonJS module.exports
- **Variables** - const, let, var declarations

## Primary Goal of Text Format

The text format aims to provide AI systems with a complete understanding of available functions, classes, and their signatures. With the default flags (public members only, no comments, no implementation) the output focuses on:

- Public API surface (exported functions, classes, methods)
- Function and method signatures with parameter names
- Constants and class fields with their value when it is short, joined on one line when it spans lines only by layout and fits, else an object literal's shape (`{ title: 'Home', get: (url) => ..., home: {...} }`) or a placeholder of its kind (`[...]`, `createStore(...)`)
- Module imports and exports

This gives AI systems enough context to understand what functionality is available and how to use it, without overwhelming them with implementation details.

## Important Features

### Type Information from JSDoc

While JavaScript is dynamically typed, AI Distiller extracts type information from JSDoc comments:

```javascript
/**
 * @param {string} name - User name
 * @param {number} age - User age
 * @returns {User} The created user
 */
function createUser(name, age) { ... }

/**
 * @param {Object} options - Configuration options
 * @param {boolean} [options.cache=true] - Enable caching
 * @returns {Promise<Data>} The fetched data
 */
async function fetchData(options) { ... }
```

This appears in the distilled output with type annotations (the JSDoc block itself is printed above the function, `--docstrings=0` removes it):
- `function createUser(name: string, age: number) -> User`
- `async function fetchData(options: Object) -> Promise<Data>`

A type is read whole, nested braces and spaces included, also when it goes on over lines: `@type {WeakMap<object, Set<Function>>}` gives `const listeners: WeakMap<object, Set<Function>>`, and `@param {number} [timeout=5000]` types the optional parameter `timeout`. A `{` that never closes leaves only its own tag untyped: the next line that starts with `@` is the next tag. A `@typedef` declares a type name and does not type the declaration after it.

### Function Parameter Extraction

The parser extracts the parameters of functions, arrow functions and class methods, including:
- Parameter names and types from JSDoc
- Default parameter values (`a = 1`)
- Rest parameters (`...args`)
- Destructured parameters (shown as patterns); one with a default value is dropped (`function d({p} = {}, z = 1)` prints as `function d(z = 1)`)

### Modern JavaScript Support

The parser supports modern JavaScript features including:
- ES6+ syntax (arrow functions, destructuring, template literals)
- Async/await and Promises
- Generators and iterators (marked with `*` prefix)
- ES6 modules and dynamic imports
- JSX syntax for React components
- Getters and setters in objects and classes
- Static class members and private fields (`#private`)
- Spread syntax in object literals (`...object`)

### Constant Values

A variable's value prints as written when it is on one line and at most 80
characters long. A value written over several lines prints joined on one line
when its line breaks are only layout and the joined value fits 80 characters;
when it does not fit, the bodies of the functions in it written over several
lines are left out, then all of them. A left-out body of an arrow function or
function expression reads `{...}` after its arrow or parameters
(`setToken: _token => {...}`, `(() => {...})()`, `function () {...}`; an
expression body reads `...`), a method keeps its signature (`getData(id)`).
A body in braces that spans lines is always left out (`{ get value() }`,
`onClick: () => {...}`), and a class body that spans lines reads `{...}`:
only a line break may separate their statements, and joining them would
change what they say (`return` followed by a line break returns nothing). An
arrow function whose body is an expression has no statements and joins over
several lines (`(Story) => (<Router><Story /></Router>)`); JSX text that spans
lines joins by JSX's own rule, which keeps its meaning: the whitespace next
to its line breaks goes and its lines are joined by one space
(`<p>\n  No items\n</p>` reads `<p>No items</p>`). A joined value never holds
a line break. An object literal
that still does not fit, or that holds a comment or a string or template
spanning lines, prints its shape: its members in source order, each value
left out by its kind. A function keeps its signature with the body left out
(`del: url => ...`, `save: (user) => {...}`, `current()`), a short scalar
prints as written (`title: 'Bulletproof React'`, `strict: true`): a string,
a template literal without a substitution, a number, `true`, `false`,
`null`, `undefined`, a name or a plain member chain (`process.env.NODE_ENV`),
also followed by `as const` or `as T`, on one line and at most 30 characters
long. A nested object reads `{...}`, an array `[...]`, a call
`configureStore(...)`, any other value `...`; a shorthand member and a short
spread print as written, a longer spread by its kind (`...defaults.base`,
`...makeDefaults(...)`, `...[...]`, any other expression `...(...)`), and
`as const` or `satisfies T` stays. The shape is at most 400 characters long,
an `as const` or `satisfies T` after it included: the members that would
make it longer read a final `...`. An object literal
in which no member has a name, and any other value, prints a placeholder of
its kind, so the reader still sees that the variable has a value and what it
is. `--implementation=1` prints the whole value. A class field follows the
same rule, and a field that holds a function prints its signature with the
body in braces read `{...}`. TypeScript uses the same rule.

```javascript
const RETRIES = 3;
const limits = { min: 1, max: 10 };
const routes = [
  '/home',
  '/login',
];
const api = {
  name: 'MyAPI',
  getData(id) { return fetch(`/api/${id}`); },
  setToken: _token => { token = _token; },
};
const requests = {
  get: url =>
    superagent.get(`${API_ROOT}${url}`).use(tokenPlugin).then(responseBody),
  put: (url, body) =>
    superagent.put(`${API_ROOT}${url}`, body).use(tokenPlugin).then(responseBody),
};
const metadata = {
  title: 'Bulletproof React',
  description: 'Showcasing Best Practices For Building React Applications',
};
const menu = [
  { path: '/home', title: 'Home', icon: 'house' },
  { path: '/login', title: 'Log in', icon: 'key' },
];
const store = configureStore({
  reducer: rootReducer, // all slices
});
const cache = new Map([
  ['alpha', 1], ['beta', 2], ['gamma', 3], ['delta', 4], ['epsilon', 5], ['zeta', 6],
]);
class Session {
  static defaults = {
    ttl: 3600,
  };
  onExpire = (reason) => {
    logout(reason);
  };
}
```

Distills to (with `--internal=1`, as nothing here is exported):

```
const RETRIES = 3
const limits = { min: 1, max: 10 }
const routes = ['/home', '/login']
const api = { name: 'MyAPI', getData(id), setToken: _token => {...} }
const requests = { get: url => ..., put: (url, body) => ... }
const metadata = { title: 'Bulletproof React', description: ... }
const menu = [...]
const store = configureStore(...)
const cache = new Map(...)

class Session {
    static defaults = { ttl: 3600 }
    onExpire = (reason) => {...}
}
```

A call keeps its callee when that is short (`z.object(...).strict()` for a
chain), a tagged template reads `` styled.div`...` ``, a short `as const` or
`satisfies T` stays (`{...} as const`), and any other long value reads `...`.
A value that holds a function prints its signature instead (see "Wrapped
components and callbacks" below): a function in it keeps its arrow or
`function` keyword and its body in braces reads `{...}`
(`debounce((e) => {...}, 300)`). An arrow function that is itself the value
of a variable prints as a function instead (see "Arrow functions assigned to
a variable" below).

## What Works Well

### Fully Supported Features
- ✅ **Function signatures** with all parameters and default values
- ✅ **Return types** from JSDoc `@returns` annotations
- ✅ **Async/generator detection** with proper prefixes for functions and class methods
- ✅ **Constant values** as written when short and on one line, joined on one line when they span lines only by layout and fit 80 characters, else, for an object literal with named members, its shape (`{ title: 'Home', del: url => ..., current(), home: {...} }`, a short scalar as written, at most 400 characters, then `...`), or a placeholder of their kind (`{...}`, `[...]`, `configureStore(...)`); a class field follows the same rule, and one that holds a function prints its signature with the body in braces read `{...}` (`onExpire = (reason) => {...}`); an object literal no longer prints its keys alone (`{ a, b }`, which in JavaScript means `{ a: a, b: b }`)
- ✅ **ES6 classes** with constructors, methods, getters/setters
- ✅ **Exported declarations** are printed with their `export` or `export default` keyword, as in TypeScript (`export const createClient = (apiKey)`, `export default class {` for an anonymous class); a class prints with braces, as in TypeScript (`class App extends React.Component {` ... `}`); `module.exports = ...` is shown only with `--comments=1`
- ✅ **React import kept for JSX** - the unused-import filter keeps the import that binds `React` (`import React from 'react'`, `import * as React from 'react'`) in a file with JSX and in any `.jsx` file: the classic JSX transform compiles `<div />` to `React.createElement('div')`, although the distilled text never names `React`
- ✅ **Unused-import filter** keeps an import whose name the printed text uses anywhere in the file, also below a later `require(...)` in a printed body; names with `$` (`import $ from 'jquery'`, `obs$`) match as whole names; only the lines printed as imports (and `const x = require('m')`) are imports to it, so a line of a template literal that looks like an import stays; a destructured `require` binds the names its pattern binds (`const { readFile = null, ...fsRest } = require('fs')` binds `readFile` and `fsRest`, `const { a: { deep } } = require('m')` binds `deep`, `const [first] = require('m')` binds `first`), and one whose pattern the filter cannot read stays
- ✅ **Re-exports and export lists** print as written: `export * from './a'`, `export { x, y as z } from './c'`, `export { q }`, `export default Inner`; an `export default` value without a function that does not fit 80 characters, as written or joined, prints an object literal's shape (`export default { name: 'app', routes: [...] }`) or a placeholder of its kind (`export default defineConfig(...)`), and the whole value with `--implementation=1`
- ✅ **Generator functions** print `function* name()` (`async function* name()`), generator methods `*name()` (`async *name()`, `static *name()`)
- ✅ **JSDoc type extraction** for parameters, return values and variables (`@type`)
- ✅ **Private members** detection: `#private` names, and class members whose name starts with `_` unless their JSDoc says `@public`
- ✅ **Class member names** print as written: fields `'quoted-key' = 4`, `[computed] = 5`, `123 = 6`, methods and accessors `[Symbol.iterator]()`, `get [k]()`, `'quoted-key'()`, `7()` (a computed method name printed in two pairs of brackets, `[[Symbol.iterator]]()`, and a quoted or numeric one was empty); a computed name written over lines joins on one line (`[Symbol.for("k")] = 9`), as does a parameter or its default (`m(a = [1,,])`; a comma after a hole stays). `--expand` matches a computed or quoted name by the text inside its brackets or quotes as well (`--expand Symbol.iterator` expands `[Symbol.iterator]()`), since a glob reads `[` as the start of a character class
- ✅ **JSDoc blocks** printed by default above the declaration they document; `//` and `/* */` comments with `--comments=1`

### Partially Supported Features
- ⚠️ **Complex destructuring** - Shown as patterns, not fully expanded: a destructuring declaration prints its pattern as written, on one line (`const { a, b: c = 1 } = obj`, `const [x, y] = pair()`), as a destructured parameter does
- ✅ **Arrow functions assigned to a variable** - printed with their keyword and parameters (`const createClient = (apiKey)`, `const quickGet = async (endpoint)`, `let f = (a)`); `=> body` only with `--implementation=1`
- ✅ **Variables** print with the keyword they were declared with: `const`, `let` or `var`
- ✅ **Function expressions assigned to a variable** - printed as function expressions (`const fe = function (a)`, `const ge = function* ()`, `const af = async function (x)`); the function's own name (`function named(x)`) is not printed
- ✅ **Wrapped components and callbacks** - a constant initialised with a call that takes a function prints the call with each function's signature, its body in braces read `{...}` (`{}` when empty) and an expression body kept while the call fits 80 characters, else `...` (`useStore((s) => s.a)`): `export const Button = forwardRef(({ variant = "a", ...props }, ref) => {...})`, `export const List = memo(function List({ items }) {...})`, `export const onScroll = debounce((e) => {...}, 300)`; an object literal argument longer than 80 characters prints as `{...}` (`core.$constructor("ZodType", (inst, def) => {...}, {...})`) and a template literal that spans lines as `` `...` ``; the whole initializer with `--implementation=1`
- ⚠️ **Top-level visibility** - JavaScript has no visibility keyword for top-level declarations, so non-exported functions and constants are printed too

### Known Limitations

#### Limited Recursive Parsing
The parser uses a shallow parsing approach for performance:
- IIFE (Immediately Invoked Function Expressions) internals are not analyzed
- The methods of an object literal are not printed on their own: a short literal prints as written, a longer one as `{...}`

#### Dynamic Patterns
JavaScript's dynamic nature means some patterns cannot be statically analyzed:
- Dynamic property access: `obj[variable]`
- Runtime module loading: `require(moduleName)`
- eval() and Function constructor usage
- Computed property names: a class member's prints as written (`[Symbol.iterator]()`, `[KEY] = 1`), its expression is not evaluated

## Real Examples

<details open><summary>Basic Function and Class</summary><blockquote>
  <details><summary>basic.js - source code</summary><blockquote>
    
```javascript
/**
 * @param {string} message - The greeting message
 * @returns {string} Formatted greeting
 */
function greet(message) {
    return `Hello, ${message}!`;
}

class User {
    constructor(name, email) {
        this.name = name;
        this.email = email;
        this._id = Math.random();
    }
    
    getName() {
        return this.name;
    }
    
    async sendEmail(subject, body) {
        console.log(`Sending email to ${this.email}`);
        // Implementation here
    }
}

module.exports = { greet, User };
```
    
  </blockquote></details>
  <details open><summary>Default compact AI-friendly version (`default output (public only, no implementation)`)</summary><blockquote>
    
```
<file path="basic.js">
/**
 * @param {string} message - The greeting message
 * @returns {string} Formatted greeting
 */
function greet(message: string) -> string

class User {
    constructor(name, email)
    getName()
    async sendEmail(subject, body)
}
</file>
```
    
  </blockquote></details>
  <details><summary>Full version (`--public=1 --protected=1 --internal=1 --private=1 --implementation=1`)</summary><blockquote>
    
```
<file path="basic.js">
/**
 * @param {string} message - The greeting message
 * @returns {string} Formatted greeting
 */
function greet(message: string) -> string {
    return `Hello, ${message}!`;
}

class User {
    constructor(name, email) {
        this.name = name;
        this.email = email;
        this._id = Math.random();
    }
    getName() {
        return this.name;
    }
    async sendEmail(subject, body) {
        console.log(`Sending email to ${this.email}`);
        // Implementation here
    }
}
</file>
```
    
  </blockquote></details>
</blockquote></details>

<details><summary>React Component with Hooks</summary><blockquote>
  <details><summary>UserList.jsx - source code</summary><blockquote>
    
```javascript
import React, { useState, useEffect } from 'react';
import PropTypes from 'prop-types';

/**
 * Custom hook for fetching users
 * @returns {Array} List of users
 */
const useUsers = () => {
    const [users, setUsers] = useState([]);
    
    useEffect(() => {
        fetch('/api/users')
            .then(res => res.json())
            .then(data => setUsers(data));
    }, []);
    
    return users;
};

/**
 * User list component
 * @param {Object} props - Component props
 * @param {string} props.title - List title
 * @param {Function} props.onUserClick - Click handler
 */
function UserList({ title, onUserClick }) {
    const users = useUsers();
    
    return (
        <div className="user-list">
            <h2>{title}</h2>
            <ul>
                {users.map(user => (
                    <li key={user.id} onClick={() => onUserClick(user)}>
                        {user.name}
                    </li>
                ))}
            </ul>
        </div>
    );
}

UserList.propTypes = {
    title: PropTypes.string.isRequired,
    onUserClick: PropTypes.func
};

export default UserList;
```
    
  </blockquote></details>
  <details open><summary>Default compact AI-friendly version (`default output (public only, no implementation)`)</summary><blockquote>
    
```
<file path="UserList.jsx">
import React, { useState, useEffect } from 'react'
/**
 * Custom hook for fetching users
 * @returns {Array} List of users
 */
const useUsers = ()
/**
 * User list component
 * @param {Object} props - Component props
 * @param {string} props.title - List title
 * @param {Function} props.onUserClick - Click handler
 */
function UserList({ title, onUserClick })
export default UserList
</file>
```
    
  </blockquote></details>
</blockquote></details>

<details><summary>Complex Module with Mixed Patterns</summary><blockquote>
  <details><summary>api-client.js - source code</summary><blockquote>
    
```javascript
import axios from 'axios';

const API_BASE = 'https://api.example.com';

// Private helper
function buildUrl(endpoint) {
    return `${API_BASE}${endpoint}`;
}

/**
 * API client with authentication
 */
class ApiClient {
    constructor(apiKey) {
        this.apiKey = apiKey;
        this.axios = axios.create({
            headers: { 'X-API-Key': apiKey }
        });
    }
    
    async get(endpoint) {
        const response = await this.axios.get(buildUrl(endpoint));
        return response.data;
    }
    
    async post(endpoint, data) {
        const response = await this.axios.post(buildUrl(endpoint), data);
        return response.data;
    }
}

// Factory function
export const createClient = (apiKey) => new ApiClient(apiKey);

// Convenience methods
export const quickGet = async (endpoint) => {
    const client = new ApiClient(process.env.API_KEY);
    return client.get(endpoint);
};

export default ApiClient;
```
    
  </blockquote></details>
  <details open><summary>Default compact AI-friendly version (`default output (public only, no implementation)`)</summary><blockquote>
    
```
<file path="api-client.js">
const API_BASE = 'https://api.example.com'
function buildUrl(endpoint)
/** API client with authentication */
class ApiClient {
    constructor(apiKey)
    async get(endpoint)
    async post(endpoint, data)
}
export const createClient = (apiKey)
export const quickGet = async (endpoint)
export default ApiClient
</file>
```
    
  </blockquote></details>
</blockquote></details>

<details><summary>Advanced Features Example</summary><blockquote>
  <details><summary>advanced-features.js - source code</summary><blockquote>
    
```javascript
// Object with spread syntax and methods
const baseApi = {
    timeout: 5000,
    retry: 3
};

const dataService = {
    ...baseApi,
    cache: new Map(),
    
    async getData(id, options = {}) {
        // Implementation
        return { id, ...options };
    },
    
    *generateBatch(count = 10) {
        for (let i = 0; i < count; i++) {
            yield { id: i, data: `item-${i}` };
        }
    },
    
    get cacheSize() {
        return this.cache.size;
    },
    
    set maxCacheSize(value) {
        this._maxCache = value;
    }
};

// Class with private fields
class SecureStore {
    #encryptionKey;
    #data = new Map();
    
    constructor(key) {
        this.#encryptionKey = key;
    }
    
    async store(key, value) {
        const encrypted = await this.#encrypt(value);
        this.#data.set(key, encrypted);
    }
    
    async #encrypt(data) {
        // Private method
        return btoa(JSON.stringify(data));
    }
}

/**
 * @param {string[]} items - Array of items
 * @param {Function} callback - Processing callback
 * @returns {Promise<void>}
 */
async function processItems(items, callback) {
    for (const item of items) {
        await callback(item);
    }
}
```
    
  </blockquote></details>
  <details open><summary>Default compact AI-friendly version (`default output (public only, no implementation)`)</summary><blockquote>
    
```
<file path="advanced-features.js">
const baseApi = { timeout: 5000, retry: 3 }
const dataService = { ...baseApi, cache: new Map(), async getData(id, options = {}), *generateBatch(count = 10), get cacheSize(), set maxCacheSize(value) }

class SecureStore {
    constructor(key)
    async store(key, value)
}
/**
 * @param {string[]} items - Array of items
 * @param {Function} callback - Processing callback
 * @returns {Promise<void>}
 */
async function processItems(items: string[], callback: Function) -> Promise<void>
</file>
```
    
  </blockquote></details>
</blockquote></details>

## Usage Tips

1. **Use JSDoc comments** for type information - this greatly improves the AI's understanding of your code
2. **Export your public API** explicitly - use named exports or module.exports
3. **Prefer ES6 modules** over CommonJS for better analysis
4. **Use meaningful names** - since implementations can be stripped, good naming is crucial

## Command Examples

```bash
# Analyze a single JavaScript file
aid app.js

# Analyze a React project, showing only public APIs (the defaults)
aid src/ --include "*.js,*.jsx"

# Generate JSON output for tooling integration
aid src/ --format json-structured --output structure.json

# Focus on TypeScript files only
aid src/ --include "*.ts" --exclude "*.test.ts"
```