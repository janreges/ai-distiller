import { sep } from "path";
import ConfDefault, { confNamed as ConfAlias } from "./conf-mod";
import type { ConfOnlyType } from "./conf-types";
import * as confNs from "./conf-ns";
import { confGone as ConfGoneAlias } from "./conf-gone";
import ConfAliasUsed = confNs.ConfInner;
import ConfAliasGone = confNs.ConfUnused;
import type { $ConfDollar } from "./conf-dollar";
import { confObs$ } from "./conf-obs";
import { ConfAbove } from "./conf-above";
import * as confGeo from "./conf-geo";
import ConfPoly = confGeo.ConfPoly;
export import confReq = require("conf-req");

// CONF_LINE_COMMENT

/** CONF_DOC_COMMENT */
export class ConfWidget {
    confField: number = 1;
    #confSecret = 1;

    confPublic(): string {
        const a = "CONF_BODY_A";
        return a;
    }

    /** CONF_PRIVATE_DOC */
    private confPrivate(): string {
        return sep;
    }

    #confHashMethod() { return 1; }

    confOther(): string {
        const b = "CONF_BODY_B";
        return b;
    }
}

export function confTopLevel(n: number): number { return n; }

export function confImports(a: ConfDefault, b: ConfAlias, c: confNs.T): ConfOnlyType { return a; }

export const confConst: number = 1;

export const confArrow = (n: number) => n;

export function confIsNum(x: unknown): x is number { return true; }

export type ConfId = string;

export enum ConfColor { ConfRed, ConfGreen = "green" }

export enum ConfFlags { ConfNone = 0, ConfShift = 1 << 2, ConfNeg = -1 }

export namespace ConfSpace {
    export function confInSpace(): number { return 1; }
}
declare module "conf-ambient" {
    export function confAmbient(): void;
    function confAmbientImplicit(): void;
}
declare namespace ConfDeclared {
    function confDeclaredFn(): void;
}
declare global {
    interface ConfWindow { confApp: string }
}

export * from "./conf-all";
export * as confAllNs from "./conf-all-ns";
export { confPicked, confOrig as ConfRenamed } from "./conf-picked";
export type { ConfReType } from "./conf-retype";
const confListed = 2;
export { confListed };
export default confListed;

export interface ConfBased extends ConfGenericBase<string>, confNs.ConfQualified<number> {}
export class ConfDerived extends confNs.ConfBaseClass<{ id: number }> implements ConfBased {}

export function confParams({ confA, confB = 1 }: ConfOpts, [confX]: [number], confOpt?: string, confDef: number = 0, ...confRest: string[]): void {}
export class ConfProps {
    constructor(readonly confRo: number, private confHid: string) {}
}
export class ConfAccessors<T extends object = {}> {
    get confSize(): number { return 0; }
    set confSize(v: number) {}
    async *confIter(): AsyncGenerator<T> {}
}
export function* confGen(): Generator<number> {}
export const confWrapped = confWrap<string>((confP: string) => {
    return "CONF_WRAPPED_BODY";
});
export const confGeneric = async <T,>(confV: T): Promise<T> => confV;
export const confTypedArrow: ConfHandler = (confReq) => confReq;
export function confMultiType(confM: {
    confK: string;
}): void {}
export function confTmplDefault(confT = `conf
line`): void {}
enum ConfListedEnum { ConfL }
export { ConfListedEnum };
export let confLetArrow = (confL: number) => confL;
export var confVarValue = 3;
export interface ConfMarkers {
    readonly confRoId: string;
    confOptEmail?: string;
    [confKey: string]: unknown;
    confOptRun?(confA: number): void;
}
export class ConfMarked {
    [confK: string]: any;
    confOptName?: string;
}
export const confAliased: ConfAliasUsed = 1;
export const confCtor = confMake("ConfCtor", (confInst) => {}, {
    confCheck(...confChecks) { return 1; },
    confClone(confDef, confParams) { return 2; },
    confRegister(confReg, confMeta) { return 3; },
});
export function confDollar(x: $ConfDollar): typeof confObs$ { return confObs$; }
export function confAbove(x: ConfAbove, p: ConfPoly): void {}
export namespace ConfLate {
    import ConfLateAlias = confNs.ConfLateInner;
    export const confLate: ConfLateAlias = 1;
    // A template literal's content: not an import, and not indented.
    export const confSnippet = `
import { confGone } from "./conf-gone";

  confKept
`;
}
export const confPolicies = {
    confCanEdit: (confU: string) => true,
};
// Only a line break separates these statements (ASI): a body that spans
// lines is never joined.
export const confCounter = {
    confInc() {
        this.confN++
        this.confSave()
    },
};
export const confOnce = (() => {
    confA()
    confB()
})();
export const {
    confDestA,
    confDestB,
} = confMakePair();
const { confDestHidden } = confMakePair();
export const confApi = {
    confKind: "rest" as const,
    confRetries: 3,
    confNote: "a note longer than thirty characters",
    confGet: (confUrl: string) =>
        confAgent.get(`/conf/api/root/${confUrl}`).use(confPlugin).then(confBody),
    confPut: (confUrl: string, confData: unknown) =>
        confAgent.put(`/conf/api/root/${confUrl}`, confData).use(confPlugin).then(confBody),
    confSave(confUser: string): void {
        confAgent.save(confUser);
    },
    confPaths: { confHome: "/", confLogin: "/login" },
};
export const confHandlers = [
    confHttp.get("/conf/with/a/path/long/enough/to/pass/the/value/cap/once/joined", confHandler),
];
export const confRoles = {
    confAdmin: "admin", // a comment is not layout
} as const;
export const confStore = confConfigure({
    confReducer: confRoot,
});
export class ConfFields {
    confOnEvent = (confEvent: string): void => {
        confLogEvent(confEvent);
    };
    static confDefaults = {
        confA: 1,
    };
    confTable = [
        "conf-an-entry-long-enough-to-pass-the-value-cap-of-eighty-characters-on-its-own",
    ];
}
export as namespace ConfLib;
export = {
    confExportEqA: 'aaaaaaaaaaaaaaaaaaaa',
    confExportEqB: 'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',
    confExportEqC: [1, 2, 3, 4, 5, 6, 7, 8, 9, 10],
};
