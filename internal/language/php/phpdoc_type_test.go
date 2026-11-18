package php

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// phpDocType reads only the type of a @param, @return or @var tag; the
// description after it never becomes part of the type.
func TestPhpDocType(t *testing.T) {
	for _, tc := range []struct {
		text, typ, rest string
		ok              bool
	}{
		{"mixed Property value", "mixed", "Property value", true},
		{"string The user's email", "string", "The user's email", true},
		{"array<string, mixed> User preferences", "array<string, mixed>", "User preferences", true},
		{"array{id: int, name: string} The row", "array{id: int, name: string}", "The row", true},
		{"int|string|null The id", "int|string|null", "The id", true},
		{"int | string The id", "int | string", "The id", true},
		{"A&B both", "A&B", "both", true},
		{"?Foo maybe", "?Foo", "maybe", true},
		{"static", "static", "", true},
		{"$this The builder", "$this", "The builder", true},
		{"\\Illuminate\\Routing\\Route|$this", "\\Illuminate\\Routing\\Route|$this", "", true},
		{"static|$this|null The result", "static|$this|null", "The result", true},
		{"Foo|$thisValue", "Foo|", "$thisValue", true},
		{"static | $this Fluent", "static | $this", "Fluent", true},
		{"static |$this", "static |$this", "", true},
		{"callable(int, string): bool The check", "callable(int, string): bool", "The check", true},
		{"\\Closure(int) : string", "\\Closure(int) : string", "", true},
		{"callable(int) : void $cb The callback", "callable(int) : void", "$cb The callback", true},
		{"callable(int) :void $cb", "callable(int) :void", "$cb", true},
		{"int: the value", "int", ": the value", true},
		{"\\Psr\\Log\\LogLevel::* $level", "\\Psr\\Log\\LogLevel::*", "$level", true},
		{"self::PRIORITY_* The priority", "self::PRIORITY_*", "The priority", true},
		{"\\Closure(TArgs): TValue $value", "\\Closure(TArgs): TValue", "$value", true},
		{"callable(int $a): void $cb Callback", "callable(int $a): void", "$cb Callback", true},
		{"($step is 0 ? never : static<int, int>)", "($step is 0 ? never : static<int, int>)", "", true},
		{"'a'|'b c' A literal", "'a'|'b c'", "A literal", true},
		{"string $name The name", "string", "$name The name", true},
		{"string  ...$guards", "string", "...$guards", true},
		{"array &$map", "array", "&$map", true},
		{"int&...$rest", "int", "&...$rest", true},
		{"iterable<TValue>  ...$arrays", "iterable<TValue>", "...$arrays", true},
		{"array{", "", "array{", false},
	} {
		typ, rest, ok := phpDocType(tc.text)
		assert.Equal(t, tc.typ, typ, tc.text)
		assert.Equal(t, tc.rest, rest, tc.text)
		assert.Equal(t, tc.ok, ok, tc.text)
	}
}

// `array<T>` and `list<T>` print as `T[]`; a union, an intersection or a
// nullable T is put in parentheses so that `[]` applies to all of it.
func TestNormalizeArrayType(t *testing.T) {
	p := &TreeSitterProcessor{}
	for _, tc := range []struct{ in, want string }{
		{"list<string>", "string[]"},
		{"array< int >", "int[]"},
		{"list<string|int>", "(string|int)[]"},
		{"array<string|\\Illuminate\\Contracts\\Database\\Query\\Expression>", "(string|\\Illuminate\\Contracts\\Database\\Query\\Expression)[]"},
		{"array<A&B>", "(A&B)[]"},
		{"list<?Foo>", "(?Foo)[]"},
		{"list<string | int>", "(string | int)[]"},
		{"list<array<int|string>>", "array<int|string>[]"},
		{"list<(A|B)>", "(A|B)[]"},
		{"list<'a|b'>", "'a|b'[]"},
		{"array<string, int|null>", "array<string, int|null>"},
		{"array<int>|list<string>", "array<int>|list<string>"},
		{"Collection<int|string>", "Collection<int|string>"},
		{"list<callable(): int>", "(callable(): int)[]"},
		{"array<\\Closure(int): string>", "(\\Closure(int): string)[]"},
		{"list<callable(int) : void>", "(callable(int) : void)[]"},
		{"list<Closure(): array{a: int}>", "(Closure(): array{a: int})[]"},
		{"list<callable(int)>", "callable(int)[]"},
		{"list<array<callable(): int>>", "array<callable(): int>[]"},
		{"list<self::FOO_*>", "self::FOO_*[]"},
		{"list<\\Psr\\Log\\LogLevel::*>", "\\Psr\\Log\\LogLevel::*[]"},
		{"list<'a:b'>", "'a:b'[]"},
	} {
		assert.Equal(t, tc.want, p.normalizeArrayType(tc.in), tc.in)
	}
}

// After a name-first `@var $name`, the next word is a type only when it
// reads as one; otherwise it starts the description.
func TestReadsAsDocType(t *testing.T) {
	for _, tc := range []struct {
		word string
		want bool
	}{
		{"int", true},
		{"string", true},
		{"array", true},
		{"non-empty-string", true},
		{"class-string", true},
		{"class-string<Foo>", true},
		{"list<int>", true},
		{"Foo", true},
		{"\\Foo\\Bar", true},
		{"?Foo", true},
		{"$this", true},
		{"stdClass", true},
		{"self::FOO_*", true},
		{"foo|bar", true},
		{"A&B", true},
		{"foo[]", true},
		{"foo<int>", true},
		{"shape{a: int}", true},
		{"callable(int): void", true},
		{"the", false},
		{"číslo", false},
		{"éclair", false},
		{"(see", false},
		{"'literal'", false},
		{"", false},
	} {
		assert.Equal(t, tc.want, readsAsDocType(tc.word), tc.word)
	}
}
