import { sep } from "node:path";
import ConfReact, { confHook as confUseHook } from "conf-react";
import React from "react";

// CONF_LINE_COMMENT

/** CONF_DOC_COMMENT */
export class ConfWidget {
    confPublic() {
        const a = "CONF_BODY_A";
        return a;
    }

    /** CONF_PRIVATE_DOC */
    #confPrivate() {
        return sep;
    }

    _confUnderscore() {
        return 1;
    }

    #confHashMethod() {
        return 1;
    }

    confOther() {
        const b = "CONF_BODY_B";
        return b;
    }
}

const confArrow = (a) => a + 1;

export function confWithHook(hook = confUseHook) {
    return ConfReact.createElement(hook);
}

export * from "./conf-all";
export { confPicked as ConfRenamed } from "./conf-picked";
export { confArrow };
export default ConfWidget;
export async function* confGen(n) {}
export const confExported = 3;
export const confWrapped = confWrap((confP) => {
    return "CONF_WRAPPED_BODY";
});
export const confAsyncArrow = async (confU) => confU;
export let confLetArrow = (confL) => confL;
export var confVarValue = 3;
export const confFnExpr = function (confQ) {};
export const confGenExpr = function* () {};
export class ConfGenerators {
    *confGenMethod() {}
    async *confAsyncGenMethod() {}
}
/** @type {Map<string, Set<number>>} */
export const confTypedMap = new Map();
/**
 * @param {Object confBroken - the brace never closes
 * @param {string} confFine
 * @returns {number}
 */
export function confJsdocOpen(confBroken, confFine) { return 1; }
export function ConfJsxView() {
    return <div className="conf" />;
}
export const confShape = { confA: 1, confB: "x" };
export const confJsMap = {
    confKey: 1, // a comment is not layout
    confRun(confArg) { return confArg; },
};
export const confJsJoined = {
    confA: 1,
    confB: "x",
};
// Only a line break separates these statements and fields (ASI): a body
// that spans lines is never joined.
export const confJsGetter = {
    get confValue() {
        return
            this.confV
    },
};
export const ConfJsKlass = class {
    confA = 1
    confB = 2
};
// A function value keeps its arrow, its body in braces read {...}; an
// expression body joins.
export const confJsHandlers = {
    confClick: () => {
        confDo()
        confLog()
    },
    confView: (confS) => (
        confWrap(confS)
    ),
};
export const {
    confDestA,
    confDestB,
} = confMakePair();
export const confJsApi = {
    confKind: "rest",
    confRetries: 3,
    confNote: "a note longer than thirty characters",
    confGet: confUrl =>
        confAgent.get(`/conf/api/root/${confUrl}`).use(confPlugin).then(confBody),
    confPut: (confUrl, confData) =>
        confAgent.put(`/conf/api/root/${confUrl}`, confData).use(confPlugin).then(confBody),
    confSave(confUser) {
        confAgent.save(confUser);
    },
    confPaths: { confHome: "/", confLogin: "/login" },
};
export class ConfFields {
    confOnEvent = (confEvent) => {
        confLogEvent(confEvent);
    };
    static confDefaults = {
        confA: 1,
    };
}
