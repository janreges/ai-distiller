<?php

namespace Conf;

use DateTimeImmutable;
use Conf\Base\ConfBase as ConfAliasBase;
use Conf\Contracts\{ConfShown as ConfAliasShown, ConfUnusedMember};
use function Conf\Helpers\conf_helper, Conf\Helpers\conf_other as confOtherFn;
use const Conf\Helpers\CONF_LIMIT, Conf\Helpers\CONF_MAX;
use Conf\Types\Integer;

// CONF_LINE_COMMENT

/** CONF_DOC_COMMENT */
class ConfWidget extends ConfAliasBase implements ConfAliasShown {
    use ConfTrait;

    public int $confField = 1;

    private const CONF_SECRET = 1;
    const int CONF_TYPED = 2;

    public function confPublic(): string {
        $a = "CONF_BODY_A";
        return $a;
    }

    /** CONF_PRIVATE_DOC */
    private function confPrivate(): string {
        return (new DateTimeImmutable())->format("Y");
    }

    public function confOther(): string {
        $b = "CONF_BODY_B";
        return $b;
    }

    public function confCall(): int {
        return conf_helper(CONF_LIMIT) + confOtherFn(CONF_MAX);
    }

    public static function confMake(int ...$confIds): static {
        return new static();
    }

    public function &confRef(array &$confArr): array {
        return $confArr;
    }

    public function confNever(): never {
        exit;
    }

    /** @var array<int, string> Conf names in order */
    public $confNames = [];

    /** @var $confLegacy ConfLegacy The legacy conf */
    public $confLegacy;

    /** @var $confLegacyDesc the legacy conf without a type */
    public $confLegacyDesc;

    /** @var array< int > Conf ids, spaced */
    public $confSpacedIds;

    /** @var list<string|int> Conf keys of either kind */
    public $confMixedKeys;

    /** @var list<callable(): int> Conf handlers */
    public $confHandlers;

    /**
     * @param array<string, int> $confMap The conf map
     * @return string The conf description
     */
    public function confDescribed(array $confMap): string {
        return '';
    }

    /** @return array<int>|list<string> The conf values */
    public function confUnion() {
        return [];
    }

    /**
     * @param callable(int) : void $confCb The conf callback
     * @return static | $this The conf itself
     */
    public function confSpaced(callable $confCb) {
        return $this;
    }

    public function __call($confMethod, $confArgs) {
        return null;
    }

    public static function __callStatic($confMethod, $confArgs) {
        return null;
    }

    public function __get($confKey) {
        return null;
    }
}

const CONF_TOP = 1, CONF_TOP_NAME = 'top';

function conf_dnf((ConfA&ConfB)|null $confDnf): (ConfA&ConfB)|null {
    return $confDnf;
}

#[ConfMarker]
enum ConfStatus: string implements ConfAliasShown {
    use ConfTrait;

    case ConfActive = 'active';

    const CONF_DEFAULT = self::ConfActive;
    private const CONF_ENUM_SECRET = 'x';

    public function confLabel(): string {
        return 'a';
    }
}

enum ConfPure {
    case ConfOne;

    public function confPure(): int {
        return 1;
    }
}

#[ConfCast(Integer::class)]
final class ConfDto {
    public function confCast(): int {
        return conf_helper(Double::for(1), Integer::class);
    }
}

interface ConfShape {
    const CONF_UNIT = 'cm';
    public function confArea(): float;
}

readonly final class ConfPoint {
    final public const CONF_FINAL = 1;
}

class ConfTraitUser {
    use ConfTraitA, ConfTraitB {
        confGreet as protected confTraitGreet;
        ConfTraitA::confX insteadof ConfTraitB;
    }
}

final class ConfSingleton {
    private function __construct() {}

    public static function confInstance(): self {
        return new self();
    }
}

class ConfOpen {
    public function __construct() {}

    public function confOpen(): void {}
}
