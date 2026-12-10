package core

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// The forward references to a class in a cycle that the class arm exempts, each beside the near
// look-alike that still reports, which runs first so the quiet half is shown to be the rule's
// decision rather than a fixture the rule never sees.
func TestNoUseBeforeDefineExemptsAClassReadInAFunctionNothingCallsEarly(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name  string
		fires string
		quiet string
	}{
		// BaseSchema's optional(): the base class constructs a subclass that extends it, so the
		// subclass cannot move above the base. A call above the subclass can run optional() early.
		{"a base class method constructing a subclass that extends it", `
export abstract class Schema {
    optional(): Optional<this> {
        return new Optional(this);
    }
}
export const early = new (class extends Schema {})().optional();
export class Optional<Inner extends Schema> extends Schema {
    constructor(readonly inner: Inner) {
        super();
    }
}
`, `
export abstract class Schema {
    optional(): Optional<this> {
        return new Optional(this);
    }
}
export class Optional<Inner extends Schema> extends Schema {
    constructor(readonly inner: Inner) {
        super();
    }
}
`},
		// MindRuntimeSupervisor's start(): a function constructs a class whose constructor default
		// reaches back to it through an object literal's function. A call to start() above the class
		// throws.
		{"a function constructing a class that reaches back through an object literal", `
const pollInterval = 5 * 60_000;
export function start(): Supervisor {
    return new Supervisor();
}
start();
const acts = {
    restart: function(): Supervisor {
        return start();
    },
    pollInterval,
};
export class Supervisor {
    constructor(readonly supervisorActs: typeof acts = acts) {}
}
`, `
const pollInterval = 5 * 60_000;
export function start(): Supervisor {
    return new Supervisor();
}
const acts = {
    restart: function(): Supervisor {
        return start();
    },
    pollInterval,
};
export class Supervisor {
    constructor(readonly supervisorActs: typeof acts = acts) {}
}
`},
		// The class's own static initializer runs while it is in its temporal dead zone.
		{"the class's own static initializer calling the function", `
export function start(): Supervisor {
    return new Supervisor();
}
export class Supervisor {
    static instance = start();
    restart(): Supervisor {
        return start();
    }
}
`, `
export function start(): Supervisor {
    return new Supervisor();
}
export class Supervisor {
    static label = 'supervisor';
    restart(): Supervisor {
        return start();
    }
}
`},
		// A getter runs on a property read, with no call written.
		{"a getter read above the class", `
export function start(): Supervisor {
    return new Supervisor();
}
const holder = {
    get current(): Supervisor {
        return start();
    },
};
export const early = holder.current;
export class Supervisor {
    restart(): Supervisor {
        return start();
    }
}
`, `
export function start(): Supervisor {
    return new Supervisor();
}
const holder = {
    get current(): Supervisor {
        return start();
    },
};
export class Supervisor {
    restart(): Supervisor {
        return holder.current ?? start();
    }
}
`},
		// Not a function body: a static initializer reads the class as its own class is defined.
		{"a static initializer reading the class, not a function body", `
export class Schema {
    static wrapper = Optional;
    optional(): Optional {
        return new Optional();
    }
}
export class Optional extends Schema {}
`, `
export class Schema {
    static wrapper = 'optional';
    optional(): Optional {
        return new Optional();
    }
}
export class Optional extends Schema {}
`},
		// Not a function body: a computed method name is evaluated as the class is defined, though the
		// method's body is not, so only the name reports.
		{"a computed method name reading the class", `
export class Schema {
    [Optional as unknown as string](): Optional {
        return new Optional();
    }
}
export class Optional extends Schema {}
`, `
export class Schema {
    ['optional'](): Optional {
        return new Optional();
    }
}
export class Optional extends Schema {}
`},
		// A parameter's default is evaluated when the function is called, as its body is.
		{"a parameter default constructing the class", `
export function start(made: Supervisor = new Supervisor()): Supervisor {
    return made;
}
start();
export class Supervisor {
    restart(): Supervisor {
        return start();
    }
}
`, `
export function start(made: Supervisor = new Supervisor()): Supervisor {
    return made;
}
export class Supervisor {
    restart(): Supervisor {
        return start();
    }
}
`},
		// No cycle: moving the class up fixes it.
		{"a class read in a function with no cycle", `
export function start(): Supervisor {
    return new Supervisor();
}
export class Supervisor {}
`, `
export function start(): Supervisor {
    return new Supervisor();
}
export class Supervisor {
    restart(): Supervisor {
        return start();
    }
}
`},
		// A class expression bound to a const is a variable, judged as one.
		{"a class expression bound to a const", `
export function start(): unknown {
    return new Supervisor();
}
export const Supervisor = class {
    restart(): unknown {
        return start();
    }
};
`, `
export function start(): unknown {
    return new Supervisor();
}
export class Supervisor {
    restart(): unknown {
        return start();
    }
}
`},
		// A block inside a function body evaluates its statements the way a file does.
		{"the same cycle inside a function body", `
export function build(): unknown {
    function start(): Supervisor {
        return new Supervisor();
    }
    start();
    class Supervisor {
        restart(): Supervisor {
            return start();
        }
    }
    return Supervisor;
}
`, `
export function build(): unknown {
    function start(): Supervisor {
        return new Supervisor();
    }
    class Supervisor {
        restart(): Supervisor {
            return start();
        }
    }
    return Supervisor;
}
`},
		// A case clause can be entered by falling through an earlier clause, which can call start().
		{"the same cycle in a case clause rather than a block", `
export function build(kind: number): unknown {
    switch(kind) {
        case 1: {
            break;
        }
        default:
            function start(): Supervisor {
                return new Supervisor();
            }
            class Supervisor {
                restart(): Supervisor {
                    return start();
                }
            }
            return Supervisor;
    }
    return undefined;
}
`, `
export function build(kind: number): unknown {
    switch(kind) {
        case 1: {
            break;
        }
        default: {
            function start(): Supervisor {
                return new Supervisor();
            }
            class Supervisor {
                restart(): Supervisor {
                    return start();
                }
            }
            return Supervisor;
        }
    }
    return undefined;
}
`},
		// A namespace body runs where it is written.
		{"the same cycle inside a namespace", `
export namespace Runtime {
    export function start(): Supervisor {
        return new Supervisor();
    }
    start();
    export class Supervisor {
        restart(): Supervisor {
            return start();
        }
    }
}
`, `
export namespace Runtime {
    export function start(): Supervisor {
        return new Supervisor();
    }
    export class Supervisor {
        restart(): Supervisor {
            return start();
        }
    }
}
`},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(
				test,
				rule_testing.RunTyped(test, NoUseBeforeDefine, "fixture.ts", testCase.fires),
				"usedBeforeDefined",
			)
			rule_testing.ExpectClean(test, rule_testing.RunTyped(test, NoUseBeforeDefine, "quiet.ts", testCase.quiet))
		})
	}
}

// What a block may evaluate above the class and still leave the read waiting, and what ends the
// exemption, each written into the same cycle in place of the marker.
func TestNoUseBeforeDefineClassArmReadsWhatRunsAboveTheClass(test *testing.T) {
	test.Parallel()

	const cycle = `
export function start(): Supervisor {
    return new Supervisor();
}
declare function decorate(target: unknown): void;
declare const record: { value: number };
let assigned: unknown;
ABOVE
export class Supervisor {
    restart(): Supervisor {
        return start();
    }
}
`
	quiet := []struct {
		name  string
		above string
	}{
		{"nothing", ``},
		{"imports and re-exports", `
import type { Kind } from './kind';
export { start as begin };
export type { Kind };`},
		{"types", "interface Shape { size: number }\ntype Size = Shape['size'];"},
		{"an ambient declaration", `
declare const ambient: number;
declare namespace Ambient { const value: number; }`},
		{"a function declaration that calls", "function helper(): Supervisor { return start(); }"},
		{"a literal constant", "const limit = 5 * 60_000 + -1;\nconst flags = ~0;\nconst label = 'a' + 'b';"},
		{"literals of every kind", "const values = [1, 2n, 'text', `plain`, /pattern/, true, false, null, , ];"},
		{"a name, a type assertion and a void", `
const holder = globalThis as typeof globalThis & { extra?: number };
const other = (holder satisfies object)!;
const nothing = void 0;
const kind = typeof holder;
const cast = <object>other;`},
		{"truthiness, identity and choice", `
const either = !start || start === start || start !== null;
const chosen = either ? start : null ?? start;
const sequence = (0, start);`},
		{"an assignment to a name", "assigned = start;"},
		{"an object literal of functions", `
const acts = {
    run: function(): Supervisor { return start(); },
    start,
    method(): Supervisor { return start(); },
    get current(): Supervisor { return start(); },
    ['key']: () => start(),
};`},
		{"a class that calls only from its methods", `
class Other {
    static limit = 1;
    static { const inner = 2; }
    value = start();
    method(): Supervisor { return start(); }
}`},
		{"a class expression extending a name", "class Base {}\nconst Derived = class extends Base {};"},
		{"an enum of literals", "enum Color { Red = 1, Green = 'green', Blue }"},
		{"a namespace of declarations", `
namespace Inner {
    export const value = 1;
    export function helper(): Supervisor { return start(); }
}
namespace Outer.Nested { export const value = 2; }`},
		{"an expression statement and an empty one", "'use strict';;"},
	}
	for _, testCase := range quiet {
		test.Run("quiet with "+testCase.name, func(test *testing.T) {
			test.Parallel()
			source := strings.Replace(cycle, "ABOVE", testCase.above, 1)
			rule_testing.ExpectClean(test, rule_testing.RunTyped(test, NoUseBeforeDefine, "fixture.ts", source))
		})
	}

	fires := []struct {
		name  string
		above string
	}{
		{"a call", "start();"},
		{"a call to something else", "const larger = Math.max(1, 2);"},
		{"an import call", "const loaded = import('./kind');"},
		{"a new", "const table = new Map<string, number>();"},
		{"a tagged template", "const raw = String.raw`text`;"},
		{"an await", "await 0;"},
		{"a property read", "const value = record.value;"},
		{"an element read", "const value = record['value'];"},
		{"a property write", "record.value = 1;"},
		{"a destructuring declaration", "const { value } = record;"},
		{"an object spread", "const copy = { ...record };"},
		{"an array spread", "const copy = [...[1]];"},
		{"a template with a substitution", "const text = `${start}`;"},
		{"arithmetic on a name", "const sum = assigned + 1;"},
		{"a loose comparison on a name", "const same = assigned == 1;"},
		{"a negated name", "const negative = -assigned;"},
		{"an increment", "let count = 0;\ncount++;"},
		{"a compound assignment", "let count = 0;\ncount += 1;"},
		{"an instanceof", "const isSupervisor = assigned instanceof Object;"},
		{"a delete", "delete (assigned as { value?: number }).value;"},
		{"a decorated class", "@decorate class Other {}"},
		{"a decorated member", "class Other { @decorate method(): void {} }"},
		{"a decorated parameter", "class Other { method(@decorate value: number): number { return value; } }"},
		{"a class extending a call", "const Derived = class extends (decorate as () => ObjectConstructor)() {};"},
		{"a computed member name that calls", "class Other { [String(1)](): void {} }"},
		{"a static initializer that calls", "class Other { static made = start(); }"},
		{"a static block that calls", "class Other { static { start(); } }"},
		{"an enum member that calls", "enum Size { Large = Math.max(1, 2) }"},
		{"a namespace that calls", "namespace Inner { start(); }"},
		{"an if", "if(assigned) {}"},
		{"an export default that calls", "export default start();"},
	}
	for _, testCase := range fires {
		test.Run("fires with "+testCase.name, func(test *testing.T) {
			test.Parallel()
			source := strings.Replace(cycle, "ABOVE", testCase.above, 1)
			rule_testing.ExpectFindings(
				test,
				rule_testing.RunTyped(test, NoUseBeforeDefine, "fixture.ts", source),
				"usedBeforeDefined",
			)
		})
	}
}
