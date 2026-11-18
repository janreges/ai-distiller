package php

import (
	"context"
	"strings"
	"testing"

	"github.com/janreges/ai-distiller/internal/formatter"
	"github.com/janreges/ai-distiller/internal/ir"
	"github.com/janreges/ai-distiller/internal/processor"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_php "github.com/tree-sitter/tree-sitter-php/bindings/go"
)

func TestProcessorBasicClass(t *testing.T) {
	source := `<?php
namespace App\Models;

use App\Core\BaseModel;

class User extends BaseModel
{
    public const TYPE_USER = 'user';
    
    public string $name;
    protected string $email;
    private string $password;
    
    public function __construct(string $name, string $email)
    {
        $this->name = $name;
        $this->email = $email;
    }
    
    public function getName(): string
    {
        return $this->name;
    }
    
    protected function getEmail(): string
    {
        return $this->email;
    }
    
    private function validatePassword(string $password): bool
    {
        return strlen($password) >= 8;
    }
}`

	proc := NewProcessor()

	ctx := context.Background()
	file, err := proc.Process(ctx, strings.NewReader(source), "test.php")

	require.NoError(t, err)
	require.NotNil(t, file)

	// Check file metadata
	assert.Equal(t, "test.php", file.Path)
	assert.Equal(t, "php", file.Language)

	// Find the User class
	var userClass *ir.DistilledClass
	for _, child := range file.Children {
		if class, ok := child.(*ir.DistilledClass); ok {
			if class.Name == "User" {
				userClass = class
				break
			}
		}
	}

	require.NotNil(t, userClass, "User class not found")
}

func TestProcessorPHP8Features(t *testing.T) {
	source := `<?php
namespace App\Modern;

enum Status: string
{
    case PENDING = 'pending';
    case APPROVED = 'approved';
}

#[Route('/api/users')]
class UserController
{
    public function __construct(
        private readonly string $apiKey,
        public string|int $version = 1
    ) {}
    
    #[Route('/api/users/{id}', methods: ['GET'])]
    public function show(string|int $id): array
    {
        return ['id' => $id];
    }
}`

	proc := NewProcessor()

	ctx := context.Background()
	file, err := proc.Process(ctx, strings.NewReader(source), "modern.php")

	require.NoError(t, err)
	require.NotNil(t, file)

	// Should parse without errors
	assert.Empty(t, file.Errors)

	// Find UserController class
	var controller *ir.DistilledClass
	for _, child := range file.Children {
		if class, ok := child.(*ir.DistilledClass); ok && class.Name == "UserController" {
			controller = class
			break
		}
	}
	require.NotNil(t, controller, "UserController class not found")

	// Check class has attribute
	assert.NotEmpty(t, controller.Decorators, "UserController should have decorators")
	assert.Contains(t, controller.Decorators[0], "Route", "UserController should have Route attribute")

	// Check constructor property promotion
	fieldCount := 0
	var apiKeyField *ir.DistilledField
	for _, child := range controller.Children {
		if field, ok := child.(*ir.DistilledField); ok {
			fieldCount++
			if field.Name == "apiKey" {
				apiKeyField = field
			}
		}
	}
	assert.Equal(t, 2, fieldCount, "Expected 2 promoted properties")
	require.NotNil(t, apiKeyField, "apiKey field not found")
	assert.Equal(t, ir.VisibilityPrivate, apiKeyField.Visibility, "apiKey should be private")

	// Check for readonly modifier
	hasReadonly := false
	for _, mod := range apiKeyField.Modifiers {
		if mod == ir.ModifierReadonly {
			hasReadonly = true
			break
		}
	}
	assert.True(t, hasReadonly, "apiKey should have readonly modifier")

	// Check method with attribute
	var showMethod *ir.DistilledFunction
	for _, child := range controller.Children {
		if fn, ok := child.(*ir.DistilledFunction); ok && fn.Name == "show" {
			showMethod = fn
			break
		}
	}
	require.NotNil(t, showMethod, "show method not found")
	assert.NotEmpty(t, showMethod.Decorators, "show method should have decorators")

	// Check union type parameter
	assert.Len(t, showMethod.Parameters, 1, "show method should have 1 parameter")
	assert.Contains(t, showMethod.Parameters[0].Type.Name, "|", "Parameter should have union type")
}

func TestProcessorNamespaceAndUse(t *testing.T) {
	source := `<?php
namespace App\Core\Services;

use App\Contracts\ServiceInterface;
use App\Traits\{Loggable, Cacheable};
use App\Events\UserCreated as UserCreatedEvent;
use function App\Helpers\sanitize_input;
use const App\Config\DEFAULT_TIMEOUT;

class UserService implements ServiceInterface
{
    use Loggable, Cacheable;
    
    public function createUser(): void
    {
        // Implementation
    }
}`

	proc := NewProcessor()

	ctx := context.Background()
	file, err := proc.Process(ctx, strings.NewReader(source), "namespace.php")

	require.NoError(t, err)
	require.NotNil(t, file)

	var imports []*ir.DistilledImport
	for _, child := range file.Children {
		if imp, ok := child.(*ir.DistilledImport); ok {
			imports = append(imports, imp)
		}
	}

	// One import per statement, as written: the group keeps its prefix as the
	// module and its members as symbols; an alias stays with its name.
	want := []ir.DistilledImport{
		{ImportType: "namespace", Module: `App\Core\Services`},
		{ImportType: "use", Module: `App\Contracts\ServiceInterface`, Symbols: []ir.ImportedSymbol{{Name: `App\Contracts\ServiceInterface`}}},
		{ImportType: "use", Module: `App\Traits\`, Symbols: []ir.ImportedSymbol{{Name: "Loggable"}, {Name: "Cacheable"}}},
		{ImportType: "use", Module: `App\Events\UserCreated`, Symbols: []ir.ImportedSymbol{{Name: `App\Events\UserCreated`, Alias: "UserCreatedEvent"}}},
		{ImportType: "use function", Module: `App\Helpers\sanitize_input`, Symbols: []ir.ImportedSymbol{{Name: `App\Helpers\sanitize_input`}}},
		{ImportType: "use const", Module: `App\Config\DEFAULT_TIMEOUT`, Symbols: []ir.ImportedSymbol{{Name: `App\Config\DEFAULT_TIMEOUT`}}},
	}
	require.Len(t, imports, len(want))
	for i, w := range want {
		assert.Equal(t, w.ImportType, imports[i].ImportType, "import %d", i)
		assert.Equal(t, w.Module, imports[i].Module, "import %d", i)
		if len(w.Symbols) > 0 {
			assert.Equal(t, w.Symbols, imports[i].Symbols, "import %d", i)
		}
	}
}

func TestPHP_UseStatementsPrintAsWritten(t *testing.T) {
	src := `<?php
namespace N;
use Foo\Bar as Baz;
use function Illuminate\Support\enum_value;
use function Foo\bar as baz2;
use const Foo\BAR;
use const Foo\QUX as QUUX;
use Foo\{A, B as C};
use function Foo\{f1, f2 as g2};
use Foo\{Sub\D, function h, const K};
use \Lead\Slash;
use X\Y, Z\W as V;
use function Foo\helper, Foo\second as secondFn;
use const A\B, A\C;
class Holder {}
`
	out := distillPHP(t, src, nil)
	for _, want := range []string{
		"use Foo\\Bar as Baz;\n",
		"use function Illuminate\\Support\\enum_value;\n",
		"use function Foo\\bar as baz2;\n",
		"use const Foo\\BAR;\n",
		"use const Foo\\QUX as QUUX;\n",
		"use Foo\\{A, B as C};\n",
		"use function Foo\\{f1, f2 as g2};\n",
		"use Foo\\{Sub\\D, function h, const K};\n",
		"use \\Lead\\Slash;\n",
		"use X\\Y;\nuse Z\\W as V;\n",
		// The keyword of a statement with several clauses applies to each.
		"use function Foo\\helper;\nuse function Foo\\second as secondFn;\n",
		"use const A\\B;\nuse const A\\C;\n",
	} {
		assert.Contains(t, out, want)
	}
	assert.NotContains(t, out, "use Foo\\second")
	assert.NotContains(t, out, "use A\\C")
}

func TestProcessorTraits(t *testing.T) {
	source := `<?php
trait Loggable
{
    public function log(string $message): void
    {
        error_log($message);
    }
}

trait Timestampable
{
    public DateTime $createdAt;
    public DateTime $updatedAt;
}

class User
{
    use Loggable, Timestampable;
    
    public string $name;
}`

	proc := NewProcessor()

	ctx := context.Background()
	file, err := proc.Process(ctx, strings.NewReader(source), "traits.php")

	require.NoError(t, err)
	require.NotNil(t, file)

	// Should have parsed traits and class
	assert.GreaterOrEqual(t, len(file.Children), 3, "Expected at least 3 top-level nodes")

	// Check for Timestampable trait
	var timestampableTrait *ir.DistilledClass
	for _, child := range file.Children {
		if class, ok := child.(*ir.DistilledClass); ok && class.Name == "Timestampable" {
			// Verify it's marked as a trait
			if class.Extensions != nil && class.Extensions.PHP != nil && class.Extensions.PHP.IsTrait {
				timestampableTrait = class
				break
			}
		}
	}
	assert.NotNil(t, timestampableTrait, "Timestampable trait not found or not marked as trait")

	// Check for User class with trait use comment
	var userClass *ir.DistilledClass
	for _, child := range file.Children {
		if class, ok := child.(*ir.DistilledClass); ok && class.Name == "User" {
			userClass = class
			break
		}
	}
	require.NotNil(t, userClass, "User class not found")

	// Check that User class uses traits
	assert.NotEmpty(t, userClass.Mixins, "User class should have mixins (traits)")
	assert.Len(t, userClass.Mixins, 2, "User class should use 2 traits")
	assert.Equal(t, "Loggable", userClass.Mixins[0].Name, "First trait should be Loggable")
	assert.Equal(t, "Timestampable", userClass.Mixins[1].Name, "Second trait should be Timestampable")
}

func TestProcessorInterfaces(t *testing.T) {
	source := `<?php
interface Jsonable
{
    public function toJson(): string;
}

interface Arrayable
{
    public function toArray(): array;
}

interface Serializable extends Jsonable, Arrayable
{
    public function serialize(): string;
}

class Model implements Serializable
{
    public function toJson(): string
    {
        return '{}';
    }
    
    public function toArray(): array
    {
        return [];
    }
    
    public function serialize(): string
    {
        return '';
    }
}`

	proc := NewProcessor()

	ctx := context.Background()
	file, err := proc.Process(ctx, strings.NewReader(source), "interfaces.php")

	require.NoError(t, err)
	require.NotNil(t, file)

	// Should have parsed interfaces and class
	assert.GreaterOrEqual(t, len(file.Children), 4, "Expected at least 4 top-level nodes")

	// Check that interfaces are properly parsed as DistilledInterface
	interfaceCount := 0
	var jsonable, arrayable, serializable *ir.DistilledInterface
	for _, child := range file.Children {
		if intf, ok := child.(*ir.DistilledInterface); ok {
			interfaceCount++
			switch intf.Name {
			case "Jsonable":
				jsonable = intf
			case "Arrayable":
				arrayable = intf
			case "Serializable":
				serializable = intf
			}
		}
	}

	assert.Equal(t, 3, interfaceCount, "Expected 3 interfaces")
	assert.NotNil(t, jsonable, "Jsonable interface not found")
	assert.NotNil(t, arrayable, "Arrayable interface not found")
	assert.NotNil(t, serializable, "Serializable interface not found")

	// Check that Serializable extends other interfaces
	assert.Equal(t, 2, len(serializable.Extends), "Serializable should extend 2 interfaces")
}

// distillPHP runs src through the processor and the text formatter with the
// CLI defaults (public members, no bodies, no comments, docstrings), changed
// by set when it is not nil.
func distillPHP(t *testing.T, src string, set func(*processor.ProcessOptions)) string {
	t.Helper()
	opts := processor.DefaultProcessOptions()
	opts.IncludePrivate = false
	opts.IncludeImplementation = false
	opts.IncludeComments = false
	if set != nil {
		set(&opts)
	}
	file, err := NewProcessor().ProcessWithOptions(context.Background(), strings.NewReader(src), "test.php", opts)
	require.NoError(t, err)
	var b strings.Builder
	require.NoError(t, formatter.NewLanguageAwareTextFormatter(formatter.Options{}).Format(&b, file))
	return b.String()
}

func TestPHP_MemberDocblocksPrintByDefault(t *testing.T) {
	src := `<?php
/** CLASS_DOC */
class Widget {
    /** PROP_DOC */
    public int $size = 1;

    /**
     * METHOD_DOC
     * second line
     */
    public function run(): void {}
}
`
	out := distillPHP(t, src, nil)
	for _, want := range []string{"CLASS_DOC", "PROP_DOC", "METHOD_DOC", "second line"} {
		assert.Contains(t, out, want)
	}
	assert.Less(t, strings.Index(out, "CLASS_DOC"), strings.Index(out, "class Widget"), "the class docblock precedes the class")
	assert.Less(t, strings.Index(out, "METHOD_DOC"), strings.Index(out, "run()"), "the method docblock precedes the method")

	off := distillPHP(t, src, func(o *processor.ProcessOptions) { o.IncludeDocstrings = false })
	for _, gone := range []string{"CLASS_DOC", "PROP_DOC", "METHOD_DOC"} {
		assert.NotContains(t, off, gone)
	}
}

func TestPHP_InterfaceAndEnumMemberDocblocksPrintByDefault(t *testing.T) {
	src := `<?php
/** IFACE_DOC */
interface Shape {
    /** IFACE_METHOD_DOC */
    public function area(): float;
}

/** ENUM_DOC */
enum Suit: string {
    /** ENUM_USE_DOC */
    use Labels;

    /** ENUM_CASE_DOC */
    case Hearts = 'H';

    /** ENUM_CONST_DOC */
    const DEFAULT = self::Hearts;

    /** ENUM_METHOD_DOC */
    public function label(): string { return 'x'; }
}
`
	out := distillPHP(t, src, nil)
	for _, want := range []string{"IFACE_DOC", "IFACE_METHOD_DOC", "ENUM_DOC", "ENUM_CASE_DOC", "ENUM_CONST_DOC", "ENUM_METHOD_DOC"} {
		assert.Contains(t, out, want)
	}
	assert.Less(t, strings.Index(out, "IFACE_METHOD_DOC"), strings.Index(out, "area()"))
	assert.Less(t, strings.Index(out, "ENUM_CASE_DOC"), strings.Index(out, "case Hearts"))
	assert.Less(t, strings.Index(out, "ENUM_CONST_DOC"), strings.Index(out, "const DEFAULT"))
	assert.Less(t, strings.Index(out, "ENUM_METHOD_DOC"), strings.Index(out, "label()"))
	// A trait use prints above the members, away from its place in the body.
	assert.NotContains(t, out, "ENUM_USE_DOC", "the doc of a member printed elsewhere must not move to the next one")

	off := distillPHP(t, src, func(o *processor.ProcessOptions) { o.IncludeDocstrings = false })
	assert.NotContains(t, off, "_DOC")
}

// An enum's members are its children in the IR, with or without a constant
// (a constant used to break the parse, a method was never read), and its
// header keeps attributes and implements.
func TestPHP_EnumMembersAreInsideTheEnum(t *testing.T) {
	src := `<?php
enum E: int { case A = 1; public function label(): string {} }

#[Marker]
enum Status: string implements HasName, \JsonSerializable {
    use Greets;
    case Active = 'active';
    const DEFAULT = self::Active;
    public function name(): string { return $this->value; }
    private function hidden(): void {}
}
`
	file, err := NewProcessor().ProcessWithOptions(context.Background(), strings.NewReader(src), "test.php", processor.DefaultProcessOptions())
	require.NoError(t, err)
	require.Len(t, file.Children, 2, "nothing of an enum may land at file level")

	members := func(c *ir.DistilledClass) []string {
		var names []string
		for _, child := range c.Children {
			switch n := child.(type) {
			case *ir.DistilledField:
				names = append(names, "field "+n.Name)
			case *ir.DistilledFunction:
				names = append(names, "function "+n.Name)
			}
		}
		return names
	}

	e := file.Children[0].(*ir.DistilledClass)
	assert.Equal(t, []string{"field A", "function label"}, members(e))

	status := file.Children[1].(*ir.DistilledClass)
	assert.Equal(t, []string{"field Active", "field DEFAULT", "function name", "function hidden"}, members(status))
	assert.Equal(t, []ir.TypeRef{{Name: "HasName"}, {Name: `\JsonSerializable`}}, status.Implements)
	assert.Equal(t, []ir.TypeRef{{Name: "Greets"}}, status.Mixins)
	assert.Equal(t, []string{"Marker"}, status.Decorators)
	assert.Equal(t, "string", status.Extensions.PHP.EnumBackingType)

	out := distillPHP(t, src, nil)
	assert.Contains(t, out, "enum E: int {\n    case A = 1;\n    public label(): string\n}\n")
	assert.Contains(t, out, "#[Marker]\nenum Status: string implements HasName, \\JsonSerializable {\n    use Greets;\n"+
		"    case Active = 'active';\n    public const DEFAULT = self::Active;\n    public name(): string\n}\n")
}

// Every parameter and return type form prints as written: variadics, by
// reference parameters and returns, `never`, DNF types and the rest.
func TestPHP_SignaturesPrintAsWritten(t *testing.T) {
	src := `<?php
class T {
    public (A&B)|null $dnfProp;
    public function a(): void {}
    public function b(): never { exit; }
    public function c(): static { return $this; }
    public function d(): ?self { return null; }
    public function e(): mixed { return 1; }
    public function f(): int|string|null { return 1; }
    public function g(): A&B { return $x; }
    public function h(): (A&B)|null { return null; }
    public function i(): ?\Foo\Bar { return null; }
    public function j(): false { return false; }
    public function &ref(array &$arr, &...$rest): array { return $arr; }
    public static function make(int ...$ids): static { return new static(); }
    public function opt(int &$x = 1, ?callable $cb = null, (A&B)|null $dnf = null, $untyped = 2) {}
    public function __construct(private int &$counter, public readonly (A&B)|C $both) {}
    /**
     * @param  string  ...$guards
     * @param  array<string, int>  &$map
     */
    public function guarded(array &$map, string ...$guards) {}
    /**
     * @param  mixed  ...$tags
     */
    public function tag($abstracts, $tags) {}
}
function &globalRef(): array { static $a = []; return $a; }
function helper(Status ...$s): never { exit; }
`
	out := distillPHP(t, src, func(o *processor.ProcessOptions) { o.IncludePrivate = true })
	for _, want := range []string{
		"    public (A&B)|null $dnfProp;\n",
		"    public a(): void\n",
		"    public b(): never\n",
		"    public c(): static\n",
		"    public d(): ?self\n",
		"    public e(): mixed\n",
		"    public f(): int|string|null\n",
		"    public g(): A&B\n",
		"    public h(): (A&B)|null\n",
		"    public i(): ?\\Foo\\Bar\n",
		"    public j(): false\n",
		"    public &ref(array &$arr, &...$rest): array\n",
		"    public static make(int ...$ids): static\n",
		"    public opt(int &$x = 1, ?callable $cb = null, (A&B)|null $dnf = null, $untyped = 2)\n",
		"    private int $counter;\n",
		"    public readonly (A&B)|C $both;\n",
		"    public __construct(int &$counter, (A&B)|C $both)\n",
		// A docblock type replaces the native one, without the `&` and `...`
		// that PHPDoc writes before the name.
		"    public guarded(array<string, int> &$map, string ...$guards)\n",
		// A docblock `...$x` makes a plain parameter variadic (func_get_args).
		"    public tag($abstracts, mixed ...$tags)\n",
		"&globalRef(): array\n",
		"helper(Status ...$s): never\n",
	} {
		assert.Contains(t, out, want)
	}

	// The IR carries the same facts, for every output format.
	file, err := NewProcessor().ProcessWithOptions(context.Background(), strings.NewReader(src), "test.php", processor.DefaultProcessOptions())
	require.NoError(t, err)
	var ref *ir.DistilledFunction
	for _, child := range file.Children {
		if c, ok := child.(*ir.DistilledClass); ok {
			for _, m := range c.Children {
				if fn, ok := m.(*ir.DistilledFunction); ok && fn.Name == "ref" {
					ref = fn
				}
			}
		}
	}
	require.NotNil(t, ref)
	require.Len(t, ref.Parameters, 2)
	assert.True(t, ref.Parameters[0].IsReference)
	assert.True(t, ref.Parameters[1].IsReference)
	assert.True(t, ref.Parameters[1].IsVariadic)
	require.NotNil(t, ref.Extensions)
	assert.True(t, ref.Extensions.PHP.ReturnsReference)
}

// tree-sitter-php v0.25.1 takes a class named like a cast type (Double,
// Integer, ...) before `::` in an argument list for a cast keyword: the
// attribute lost its argument and a class around such a call vanished. The
// grammar in go.mod must parse these, and print them as written.
func TestPHP_GrammarParsesCastNamedClasses(t *testing.T) {
	src := `<?php
namespace App;

use Types\Integer;

#[Cast(Integer::class)]
final class Dto {
    public function id(): int { return 1; }
}

class RoutingResponseFactoryTest extends TestCase
{
    public function testStreamDownload()
    {
        $factory = new ResponseFactory(Double::for(ViewFactory::class), Double::for(Redirector::class));
        $response = $factory->streamDownload(fn () => null, 'x');
        f(Boolean::from(1), Real::make(), Binary::of(), Object::new(), Int::max(), Float::min(), Bool::yes(), String::of(), Unset::it());
    }
}
`
	parser := sitter.NewParser()
	defer parser.Close()
	require.NoError(t, parser.SetLanguage(sitter.NewLanguage(tree_sitter_php.LanguagePHP())))
	tree := parser.Parse([]byte(src), nil)
	defer tree.Close()
	assert.False(t, tree.RootNode().HasError(), tree.RootNode().ToSexp())

	out := distillPHP(t, src, nil)
	assert.Contains(t, out, "#[Cast(Integer::class)]\nfinal class Dto {\n    public id(): int\n}\n")
	assert.Contains(t, out, "class RoutingResponseFactoryTest extends TestCase {\n    public testStreamDownload()\n}\n")
}

// A constant keeps its visibility, in a class and in an enum, so a private
// one is hidden by default; a typed constant (PHP 8.3+) keeps its type.
func TestPHP_ConstantsKeepVisibilityAndType(t *testing.T) {
	src := `<?php
class C {
    private const SECRET = 1;
    protected const PROT = 2;
    PUBLIC const PUB = 3;
    const PLAIN = 4;
    const int TYPED = 5;
    private const string|int UNION = 'a', OTHER = 'b';
}
enum E: string {
    case A = 'a';
    private const ENUM_SECRET = 'x';
    const D = self::A;
}
`
	out := distillPHP(t, src, nil)
	assert.Contains(t, out, "class C {\n    public const PUB = 3;\n    public const PLAIN = 4;\n    public const int TYPED = 5;\n}\n")
	assert.Contains(t, out, "enum E: string {\n    case A = 'a';\n    public const D = self::A;\n}\n")
	for _, hidden := range []string{"SECRET", "PROT", "UNION", "OTHER"} {
		assert.NotContains(t, out, hidden)
	}

	all := distillPHP(t, src, func(o *processor.ProcessOptions) {
		o.IncludePrivate = true
		o.IncludeProtected = true
	})
	for _, want := range []string{
		"    private const SECRET = 1;\n",
		"    protected const PROT = 2;\n",
		"    private const string|int UNION = 'a';\n",
		"    private const string|int OTHER = 'b';\n",
		"    private const ENUM_SECRET = 'x';\n",
	} {
		assert.Contains(t, all, want)
	}
}

// Magic methods print like any other method, by their visibility:
// __call and __callStatic are the dynamic API of macroable classes, facades
// and builders. Only a constructor without parameters is left out.
func TestPHP_MagicMethodsPrintByVisibility(t *testing.T) {
	src := `<?php
class C {
    public function __construct() {}
    public function __destruct() {}
    public function __get($k) {}
    public function __set(string $k, mixed $v): void {}
    public function __isset($k): bool {}
    public function __unset($k): void {}
    public function __call($m, $a) {}
    public static function __callStatic($m, $a) {}
    public function __toString(): string { return ""; }
    public function __invoke(int $x): int { return $x; }
    public function __serialize(): array { return []; }
    public function __unserialize(array $d): void {}
    public function __sleep(): array { return []; }
    public function __wakeup(): void {}
    public static function __set_state(array $p): object {}
    public function __debugInfo(): array { return []; }
    private function __clone() {}
}
`
	out := distillPHP(t, src, nil)
	assert.Contains(t, out, `class C {
    public __destruct()
    public __get($k)
    public __set(string $k, mixed $v): void
    public __isset($k): bool
    public __unset($k): void
    public __call($m, $a)
    public static __callStatic($m, $a)
    public __toString(): string
    public __invoke(int $x): int
    public __serialize(): array
    public __unserialize(array $d): void
    public __sleep(): array
    public __wakeup(): void
    public static __set_state(array $p): object
    public __debugInfo(): array
}
`)
	assert.NotContains(t, out, "__construct")
	assert.NotContains(t, out, "__clone")

	all := distillPHP(t, src, func(o *processor.ProcessOptions) { o.IncludePrivate = true })
	assert.Contains(t, all, "    private __clone()\n")
}

// Interface constants, class-level readonly, final constants and a trait use
// with a conflict-resolution block print as written.
func TestPHP_InterfaceConstantsReadonlyFinalAndTraitBlocks(t *testing.T) {
	src := `<?php
interface HasArea {
    /** UNIT_DOC */
    const UNIT = 'cm';
    public const int SCALE = 10;
    final public const PRECISION = 2;
    public function area(): float;
}
readonly final class P1 {}
final readonly class P2 {}
abstract readonly class P3 {}
readonly abstract class P4 {}
readonly class P5 {}
class Consts {
    final public const FIN = 5;
    public final const FIN2 = 6;
    final protected const FINP = 7;
    public const PLAIN = 8;
}
class UsesTraits {
    use A, B {
        greet as protected traitGreet;
        A::x
            insteadof B;
        B::x as bx;
    }
    use C, D;
}
trait Composed {
    use A { greet as public hello; }
    use E;
}
enum Status: string {
    use A, B { A::x insteadof B; }
    case On = 'on';
}
`
	out := distillPHP(t, src, nil)
	for _, want := range []string{
		"interface HasArea {\n    /** UNIT_DOC */\n    public const UNIT = 'cm';\n    public const int SCALE = 10;\n" +
			"    final public const PRECISION = 2;\n    public area(): float\n}\n",
		"readonly final class P1 {\n}\n",
		"final readonly class P2 {\n}\n",
		"abstract readonly class P3 {\n}\n",
		"readonly abstract class P4 {\n}\n",
		"readonly class P5 {\n}\n",
		"class Consts {\n    final public const FIN = 5;\n    final public const FIN2 = 6;\n    public const PLAIN = 8;\n}\n",
		"class UsesTraits {\n    use A, B { greet as protected traitGreet; A::x insteadof B; B::x as bx; }\n    use C;\n    use D;\n}\n",
		"trait Composed {\n    use A { greet as public hello; }\n    use E;\n}\n",
		"enum Status: string {\n    use A, B { A::x insteadof B; }\n    case On = 'on';\n}\n",
	} {
		assert.Contains(t, out, want)
	}
	assert.NotContains(t, out, "FINP")

	all := distillPHP(t, src, func(o *processor.ProcessOptions) { o.IncludePrivate = true })
	assert.Contains(t, all, "    final protected const FINP = 7;\n")

	// The IR keeps each trait in Mixins and the statements in TraitUses.
	file, err := NewProcessor().ProcessWithOptions(context.Background(), strings.NewReader(src), "test.php", processor.DefaultProcessOptions())
	require.NoError(t, err)
	var uses *ir.DistilledClass
	for _, n := range file.Children {
		if c, ok := n.(*ir.DistilledClass); ok && c.Name == "UsesTraits" {
			uses = c
		}
	}
	require.NotNil(t, uses)
	assert.Equal(t, []ir.TypeRef{{Name: "A"}, {Name: "B"}, {Name: "C"}, {Name: "D"}}, uses.Mixins)
	require.NotNil(t, uses.Extensions)
	assert.Equal(t, []ir.PHPTraitUse{
		{Traits: []string{"A", "B"}, Rules: []string{"greet as protected traitGreet", "A::x insteadof B", "B::x as bx"}},
		{Traits: []string{"C", "D"}},
	}, uses.Extensions.PHP.TraitUses)
}

// A @return, @param or @var tag gives the signature only its type; the
// description after it stays in the docblock. A shape that goes on over
// several lines gives no type, so the native one stays.
func TestPHP_DocblockTagsGiveOnlyTheirType(t *testing.T) {
	src := `<?php
class C {
    /** @var array<string, mixed> User preferences */
    public $preferences;

    /**
     * @param string $name Property name
     * @param callable(int $a): void $cb Called for each
     * @return mixed Property value
     */
    public function __get($name, callable $cb) {}

    /** @return \Illuminate\Routing\Route|$this The route */
    public function route() {}

    /**
     * @return array{
     *   id: int
     * }
     */
    public function shape(): array {}
}
`
	out := distillPHP(t, src, func(o *processor.ProcessOptions) { o.IncludeComments = false })
	for _, want := range []string{
		"    public array<string, mixed> $preferences;\n",
		"    public __get(string $name, callable(int $a): void $cb): mixed\n",
		"    public route(): \\Illuminate\\Routing\\Route|$this\n",
		"    public shape(): array\n",
	} {
		assert.Contains(t, out, want)
	}
}

// The name-first form of @var (`@var $legacy Foo`) gives the property the
// type after the name, never the name as its type. A @var with only a name
// gives no type; `@var $this` is the type `$this`. A word after the name that
// does not read as a type starts the description and gives no type.
func TestPHP_DocblockVarNameFirst(t *testing.T) {
	src := `<?php
class Docs {
    /** @var $legacy Foo */
    public $legacy;

    /** @var $other Foo|null The other one */
    public $other;

    /** @var $bare */
    public $bare;

    /** @var $this */
    public $self;

    /** @var $legacyDesc the legacy thing without a type */
    public $legacyDesc;

    /** @var $count int the count */
    public $count;

    /** @var $ids list<int> */
    public $ids;

    /** @var $czech číslo položky */
    public $czech;
}
`
	out := distillPHP(t, src, func(o *processor.ProcessOptions) { o.IncludeComments = false })
	for _, want := range []string{
		"    public Foo $legacy;\n",
		"    public Foo|null $other;\n",
		"    public $bare;\n",
		"    public $this $self;\n",
		"    public $legacyDesc;\n",
		"    public int $count;\n",
		"    public int[] $ids;\n",
		"    public $czech;\n",
	} {
		assert.Contains(t, out, want)
	}
}

// An array of callables with a return type prints with the element type in
// parentheses: `callable(): int[]` would read as "a callable that returns an
// array of int".
func TestPHP_DocblockArrayOfCallableIsGrouped(t *testing.T) {
	src := `<?php
class H {
    /** @var list<callable(): int> The handlers */
    public $handlers;

    /**
     * @param array<\Closure(int): string> $formatters The formatters
     * @return list<callable(int)>
     */
    public function format(array $formatters) {}

    /** @return list<self::LEVEL_*> */
    public function levels() {}
}
`
	out := distillPHP(t, src, func(o *processor.ProcessOptions) { o.IncludeComments = false })
	for _, want := range []string{
		"    public (callable(): int)[] $handlers;\n",
		"    public format((\\Closure(int): string)[] $formatters): callable(int)[]\n",
		"    public levels(): self::LEVEL_*[]\n",
	} {
		assert.Contains(t, out, want)
	}
}

// An array of a union, an intersection or a nullable type prints with the
// element type in parentheses: `string|int[]` would read as "a string or an
// array of int".
func TestPHP_DocblockArrayOfUnionIsGrouped(t *testing.T) {
	src := `<?php
class Q {
    /**
     * @param string|null $queue
     * @return list<string|int>
     */
    public function ids($queue = null) {}

    /** @param array<string|\Illuminate\Contracts\Database\Query\Expression> $columns The columns */
    public function columnize(array $columns): string {}

    /** @var list<?Foo> */
    public $maybe;

    /** @var array<A&B> */
    public $both;

    /** @var list<array<int|string>> */
    public $nested;
}
`
	out := distillPHP(t, src, func(o *processor.ProcessOptions) { o.IncludeComments = false })
	for _, want := range []string{
		"    public ids(string|null $queue = null): (string|int)[]\n",
		"    public columnize((string|\\Illuminate\\Contracts\\Database\\Query\\Expression)[] $columns): string\n",
		"    public (?Foo)[] $maybe;\n",
		"    public (A&B)[] $both;\n",
		"    public array<int|string>[] $nested;\n",
	} {
		assert.Contains(t, out, want)
	}
}

// `array< int >` written with spaces inside its brackets prints as `int[]`,
// like `array<int>`.
func TestPHP_DocblockSpacedArrayGeneric(t *testing.T) {
	src := `<?php
class S {
    /** @var array< int > */
    public $spaced;

    /** @return list< string > The names */
    public function names() {}

    /** @param array< string, int > $map The map */
    public function map($map) {}
}
`
	out := distillPHP(t, src, func(o *processor.ProcessOptions) { o.IncludeComments = false })
	for _, want := range []string{
		"    public int[] $spaced;\n",
		"    public names(): string[]\n",
		"    public map(array< string, int > $map)\n",
	} {
		assert.Contains(t, out, want)
	}
}

// A docblock type joined with spaces stays whole: `static | $this`, and a
// callable whose return type follows ` : `. A colon that does not give a
// callable its return type starts the description.
func TestPHP_DocblockSpacedJoinsStayInTheType(t *testing.T) {
	src := `<?php
class V {
    /** @return static | $this Fluent */
    public function a() {}

    /**
     * @param callable(int) : void $cb The callback
     * @return \Closure(int) : string
     */
    public function b(callable $cb) {}

    /** @return int: the value */
    public function c() {}

    /** @param \Psr\Log\LogLevel::* $level The level */
    public function d($level) {}
}
`
	out := distillPHP(t, src, func(o *processor.ProcessOptions) { o.IncludeComments = false })
	for _, want := range []string{
		"    public a(): static | $this\n",
		"    public b(callable(int) : void $cb): \\Closure(int) : string\n",
		"    public c(): int\n",
		"    public d(\\Psr\\Log\\LogLevel::* $level)\n",
	} {
		assert.Contains(t, out, want)
	}
}

// `array<T>` and `list<T>` print as `T[]` only when the generic is the whole
// type; in a union of generics each member prints as written (the `>` of the
// first member is not the end of the type).
func TestPHP_DocblockGenericUnionPrintsAsWritten(t *testing.T) {
	src := `<?php
class U {
    /**
     * @return array<int>|list<string> The values
     */
    public function a() {}

    /**
     * @param array<User>|Collection<User> $users The users
     */
    public function b($users) {}

    /** @var list<int>|array<string> the ids */
    public $ids;

    /** @return list<string> */
    public function c() {}

    /** @return array<int, array{a: int}> */
    public function d() {}
}
`
	out := distillPHP(t, src, func(o *processor.ProcessOptions) { o.IncludeComments = false })
	for _, want := range []string{
		"    public a(): array<int>|list<string>\n",
		"    public b(array<User>|Collection<User> $users)\n",
		"    public list<int>|array<string> $ids;\n",
		"    public c(): string[]\n",
		"    public d(): array<int, array{a: int}>\n",
	} {
		assert.Contains(t, out, want)
	}
}

// A private or protected constructor without parameters prints when its
// visibility is asked for: it tells the reader the class cannot be
// instantiated from outside. A public one without parameters never prints.
func TestPHP_NonPublicEmptyConstructorPrints(t *testing.T) {
	src := `<?php
final class Singleton {
    private function __construct() {}
    public static function instance(): self { return new self(); }
}
abstract class Base {
    protected function __construct() {}
}
class Open {
    public function __construct() {}
    public function run(): void {}
}
`
	out := distillPHP(t, src, nil)
	assert.Contains(t, out, "final class Singleton {\n    public static instance(): self\n}\n")
	assert.Contains(t, out, "abstract class Base {\n}\n")
	assert.NotContains(t, out, "__construct")

	all := distillPHP(t, src, func(o *processor.ProcessOptions) { o.IncludePrivate = true })
	assert.Contains(t, all, "final class Singleton {\n    private __construct()\n    public static instance(): self\n}\n")
	assert.Contains(t, all, "abstract class Base {\n    protected __construct()\n}\n")
	assert.Contains(t, all, "class Open {\n    public run(): void\n}\n")
}

// A top-level constant prints with its `;`, as a class constant does.
func TestPHP_TopLevelConstantEndsWithSemicolon(t *testing.T) {
	out := distillPHP(t, "<?php\nconst TOP = 1, NAME = 'n';\nclass C { const IN = 2; }\n", nil)
	assert.Contains(t, out, "const TOP = 1;\nconst NAME = 'n';\nclass C {\n    public const IN = 2;\n}\n")
}
