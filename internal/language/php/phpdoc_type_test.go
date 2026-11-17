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
