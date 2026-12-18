// Rows for FindCompilerBailouts: each kind of bailout with a twin upstream compiles.
//
// Every row was written for this file and run through babel-plugin-react-compiler 1.0.0 in infer mode,
// the options Next hands it, before its answer was pinned here: `bails` is the reason upstream logs for
// the function, and a row with none is one upstream compiles. The upstream fixture that is each kind's
// control is checked against the same function in react_conformance_score's bailout test.
//
// Two answers are this port's own rather than upstream's text. Upstream's skip message interpolates the
// directive node rather than its value and so reads `Skipped due to '[object Object]' directive.`; this
// names the directive. And a module-level directive logs nothing per function upstream, because every
// function still compiles and the module then declines to emit any of them; this reports the directive
// on each function, since none is compiled.
package high_level_intermediate_representation

import (
	"maps"
	"slices"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// compilerBailoutRow is one function and what upstream does with it.
type compilerBailoutRow struct {
	name string
	// file is the row's file name, `row.tsx` unless the row needs TypeScript's angle-bracket cast.
	file   string
	source string
	// bails is the reasons upstream gives up for, in any order. Empty means upstream compiles it, unless
	// otherCategory names the category of error it gives up for instead, which belongs to another rule.
	bails         []string
	otherCategory string
}

var compilerBailoutRows = []compilerBailoutRow{
	{
		name: "opt out use no memo",
		source: `export function Basket(props) {
  'use no memo';
  return <ul>{props.items.length}</ul>;
}
`,
		bails: []string{"Skipped due to 'use no memo' directive."},
	},
	{
		name: "opt out use no forget",
		source: `export function Basket(props) {
  'use no forget';
  return <ul>{props.items.length}</ul>;
}
`,
		bails: []string{"Skipped due to 'use no forget' directive."},
	},
	{
		name: "opt out module",
		source: `'use no memo';
export function Basket(props) {
  return <ul>{props.items.length}</ul>;
}
`,
		bails: []string{"Skipped due to 'use no memo' directive."},
	},
	{
		name: "quiet opt out in nested function",
		source: `export function Basket(props) {
  const total = () => {
    'use no memo';
    return props.items.length;
  };
  return <ul>{total()}</ul>;
}
`,
	},
	{
		name: "quiet opt out after statement",
		source: `export function Basket(props) {
  const count = props.items.length;
  'use no memo';
  return <ul>{count}</ul>;
}
`,
	},
	{
		name: "quiet use memo directive",
		source: `export function Basket(props) {
  'use memo';
  return <ul>{props.items.length}</ul>;
}
`,
	},
	{
		name: "suppression next line rules of hooks",
		source: `export function Basket(props) {
  // eslint-disable-next-line react-hooks/rules-of-hooks
  const count = props.items.length;
  return <ul>{count}</ul>;
}
`,
		bails: []string{eslintSuppressionReason},
	},
	{
		name: "suppression next line exhaustive deps",
		source: `export function Basket(props) {
  /* eslint-disable-next-line react-hooks/exhaustive-deps */
  const count = props.items.length;
  return <ul>{count}</ul>;
}
`,
		bails: []string{eslintSuppressionReason},
	},
	{
		name: "suppression block before",
		source: `/* eslint-disable react-hooks/rules-of-hooks */
export function Basket(props) {
  return <ul>{props.items.length}</ul>;
}
`,
		bails: []string{eslintSuppressionReason},
	},
	{
		name: "suppression block after with enable",
		source: `export function Basket(props) {
  return <ul>{props.items.length}</ul>;
}
/* eslint-disable react-hooks/exhaustive-deps */
export const shelf = 1;
/* eslint-enable react-hooks/exhaustive-deps */
`,
		bails: []string{eslintSuppressionReason},
	},
	{
		name: "suppression flow",
		source: `export function Basket(props) {
  // $FlowFixMe[react-rule-hook]
  const count = props.items.length;
  return <ul>{count}</ul>;
}
`,
		bails: []string{flowSuppressionReason},
	},
	{
		name: "quiet suppression above function",
		source: `// eslint-disable-next-line react-hooks/rules-of-hooks
export function Basket(props) {
  return <ul>{props.items.length}</ul>;
}
`,
	},
	{
		name: "quiet suppression disable line",
		source: `export function Basket(props) {
  const count = props.items.length; // eslint-disable-line react-hooks/exhaustive-deps
  return <ul>{count}</ul>;
}
`,
	},
	{
		name: "quiet suppression other rule",
		source: `export function Basket(props) {
  // eslint-disable-next-line no-console
  const count = props.items.length;
  return <ul>{count}</ul>;
}
`,
	},
	{
		name: "quiet suppression rule not first",
		source: `/* eslint-disable no-console, react-hooks/rules-of-hooks */
export function Basket(props) {
  return <ul>{props.items.length}</ul>;
}
`,
	},
	{
		name: "try with finally",
		source: `export function Receipt(props) {
  let total = 0;
  try {
    total = props.compute();
  } catch (error) {
    total = -1;
  } finally {
    props.log();
  }
  return <p>{total}</p>;
}
`,
		bails: []string{"(BuildHIR::lowerStatement) Handle TryStatement with a finalizer ('finally') clause"},
	},
	{
		name: "quiet try with catch",
		source: `export function Receipt(props) {
  let total = 0;
  try {
    total = props.compute();
  } catch (error) {
    total = -1;
  }
  return <p>{total}</p>;
}
`,
	},
	{
		name: "try without catch",
		source: `export function Receipt(props) {
  let total = 0;
  try {
    total = props.compute();
  } finally {
    props.log();
  }
  return <p>{total}</p>;
}
`,
		bails: []string{"(BuildHIR::lowerStatement) Handle TryStatement without a catch clause"},
	},
	{
		name: "throw in try",
		source: `export function Receipt(props) {
  let total = 0;
  try {
    if (!props.ready) {
      throw new Error('not ready');
    }
    total = props.compute();
  } catch (error) {
    total = -1;
  }
  return <p>{total}</p>;
}
`,
		bails: []string{"(BuildHIR::lowerStatement) Support ThrowStatement inside of try/catch"},
	},
	{
		name: "quiet throw in catch",
		source: `export function Receipt(props) {
  let total = 0;
  try {
    total = props.compute();
  } catch (error) {
    throw error;
  }
  return <p>{total}</p>;
}
`,
	},
	{
		name: "quiet throw in closure in try",
		source: `export function Receipt(props) {
  let total = 0;
  try {
    total = props.compute(() => {
      throw new Error('stop');
    });
  } catch (error) {
    total = -1;
  }
  return <p>{total}</p>;
}
`,
	},
	{
		name: "ternary in try",
		source: `export function Receipt(props) {
  let total = 0;
  try {
    total = props.discount ? props.compute() * 0.9 : props.compute();
  } catch (error) {
    total = -1;
  }
  return <p>{total}</p>;
}
`,
		bails: []string{
			"Support value blocks (conditional, logical, optional chaining, etc) within a " +
				"try/catch statement",
		},
	},
	{
		name: "logical in try",
		source: `export function Receipt(props) {
  let total = 0;
  try {
    total = props.compute() ?? 0;
  } catch (error) {
    total = -1;
  }
  return <p>{total}</p>;
}
`,
		bails: []string{
			"Support value blocks (conditional, logical, optional chaining, etc) within a " +
				"try/catch statement",
		},
	},
	{
		name: "for of in try",
		source: `export function Receipt(props) {
  let total = 0;
  try {
    for (const line of props.lines) {
      total += line.price;
    }
  } catch (error) {
    total = -1;
  }
  return <p>{total}</p>;
}
`,
		bails: []string{
			"Support value blocks (conditional, logical, optional chaining, etc) within a " +
				"try/catch statement",
		},
	},
	{
		name: "for in in try",
		source: `export function Receipt(props) {
  let total = 0;
  try {
    for (const key in props.prices) {
      total += props.prices[key];
    }
  } catch (error) {
    total = -1;
  }
  return <p>{total}</p>;
}
`,
		bails: []string{
			"Support value blocks (conditional, logical, optional chaining, etc) within a " +
				"try/catch statement",
		},
	},
	{
		name: "default in try",
		source: `export function Receipt(props) {
  let total = 0;
  try {
    const {tax = 0} = props.compute();
    total = tax;
  } catch (error) {
    total = -1;
  }
  return <p>{total}</p>;
}
`,
		bails: []string{"Unexpected terminal kind `goto` for ternary test block"},
	},
	{
		name: "optional call in try in closure",
		source: `export function Receipt(props) {
  const submit = async () => {
    try {
      await props.save();
      props.onSaved?.();
    } catch (error) {
      props.onError(error);
    }
  };
  return <button onClick={submit}>{props.label}</button>;
}
`,
		bails: []string{
			"Support value blocks (conditional, logical, optional chaining, etc) within a " +
				"try/catch statement",
		},
	},
	{
		name: "while in try in closure",
		source: `export function Receipt(props) {
  const drain = () => {
    let left = props.count;
    try {
      while (left > 0) {
        left -= 1;
      }
    } catch (error) {
      left = -1;
    }
    return left;
  };
  return <button onClick={drain}>{props.label}</button>;
}
`,
		bails: []string{
			"Support value blocks (conditional, logical, optional chaining, etc) within a " +
				"try/catch statement",
		},
	},
	{
		name: "default in try in closure",
		source: `export function Receipt(props) {
  const read = () => {
    let tax = 0;
    try {
      const {rate = 0} = props.compute();
      tax = rate;
    } catch (error) {
      tax = -1;
    }
    return tax;
  };
  return <button onClick={read}>{props.label}</button>;
}
`,
		bails: []string{
			"Support value blocks (conditional, logical, optional chaining, etc) within a " +
				"try/catch statement",
		},
	},
	{
		name: "optional call in try invariant",
		source: `export function Receipt(props) {
  try {
    props.onOpen?.();
  } catch (error) {
    props.onError(error);
  }
  return <p>{props.label}</p>;
}
`,
		otherCategory: "Invariant",
	},
	{
		name: "while in try invariant",
		source: `export function Receipt(props) {
  let left = 0;
  try {
    while (left < props.count) {
      left += 1;
    }
  } catch (error) {}
  return <p>{left}</p>;
}
`,
		otherCategory: "Invariant",
	},
	{
		name: "quiet ternary in catch",
		source: `export function Receipt(props) {
  let total = 0;
  try {
    total = props.compute();
  } catch (error) {
    total = props.fallback ? props.fallback : -1;
  }
  return <p>{total}</p>;
}
`,
	},
	{
		name: "quiet switch in try",
		source: `export function Receipt(props) {
  let total = 0;
  try {
    switch (props.kind) {
      case 'sale':
        total = props.compute();
    }
  } catch (error) {
    total = -1;
  }
  return <p>{total}</p>;
}
`,
	},
	{
		name: "quiet ternary after return in try",
		source: `export function Receipt(props) {
  let total = 0;
  try {
    return <p>{props.compute()}</p>;
    total = props.discount ? 1 : 2;
  } catch (error) {
    total = -1;
  }
  return <p>{total}</p>;
}
`,
	},
	{
		name: "two ternaries in logical test",
		source: `export function Badge(props) {
  const label = (props.urgent ? 'now' : '') + (props.late ? ' late' : '') || 'later';
  return <span>{label}</span>;
}
`,
		bails: []string{"Unexpected terminal kind `ternary` for logical test block"},
	},
	{
		name: "two optionals in ternary test",
		source: `export function Badge(props) {
  const label = props.task?.owner === props.viewer?.id ? 'mine' : 'theirs';
  return <span>{label}</span>;
}
`,
		bails: []string{"Unexpected terminal kind `optional` for ternary test block"},
	},
	{
		name: "two logicals in optional test",
		source: `export function Badge(props) {
  const label = props.pick(props.first ?? 0, props.second ?? 0)?.name;
  return <span>{label}</span>;
}
`,
		bails: []string{"Unexpected terminal kind `logical` for optional test block"},
	},
	{
		name: "quiet one ternary in logical test",
		source: `export function Badge(props) {
  const label = (props.urgent ? 'now' : '') || 'later';
  return <span>{label}</span>;
}
`,
	},
	{
		name: "quiet logical chain",
		source: `export function Badge(props) {
  const shown = props.visible && props.ready && props.label;
  return <span>{shown}</span>;
}
`,
	},
	{
		name: "quiet two optionals in if test",
		source: `export function Badge(props) {
  if (props.task?.owner === props.viewer?.id) {
    return <span>mine</span>;
  }
  return <span>theirs</span>;
}
`,
	},
	{
		name: "computed key as",
		source: `export function Legend(props) {
  const colors = {[props.kind as string]: props.color};
  return <i>{colors.a}</i>;
}
`,
		bails: []string{
			"(BuildHIR::lowerExpression) Expected Identifier, got TSAsExpression key in " +
				"ObjectExpression",
		},
	},
	{
		name: "computed key conditional",
		source: `export function Legend(props) {
  const colors = {[props.dark ? 'night' : 'day']: props.color};
  return <i>{colors.day}</i>;
}
`,
		bails: []string{
			"(BuildHIR::lowerExpression) Expected Identifier, got ConditionalExpression key " +
				"in ObjectExpression",
		},
	},
	{
		name: "computed key call",
		source: `export function Legend(props) {
  const colors = {[props.kind.toLowerCase()]: props.color};
  return <i>{colors.a}</i>;
}
`,
		bails: []string{
			"(BuildHIR::lowerExpression) Expected Identifier, got CallExpression key in " +
				"ObjectExpression",
		},
	},
	{
		name: "computed key number",
		source: `export function Legend(props) {
  const colors = {[0]: props.color};
  return <i>{colors[0]}</i>;
}
`,
		bails: []string{
			"(BuildHIR::lowerExpression) Expected Identifier, got NumericLiteral key in " +
				"ObjectExpression",
		},
	},
	{
		name: "computed key template",
		source: "export function Legend(props) {\n" +
			"  const colors = {[`${props.kind}-color`]: props.color};\n" +
			"  return <i>{colors.a}</i>;\n" +
			"}\n",
		bails: []string{
			"(BuildHIR::lowerExpression) Expected Identifier, got TemplateLiteral key in " +
				"ObjectExpression",
		},
	},
	{
		name: "quiet computed key identifier",
		source: `export function Legend(props) {
  const kind = props.kind;
  const colors = {[kind]: props.color};
  return <i>{colors.a}</i>;
}
`,
	},
	{
		name: "quiet computed key member",
		source: `export function Legend(props) {
  const colors = {[props.kind]: props.color};
  return <i>{colors.a}</i>;
}
`,
	},
	{
		name: "quiet computed key string",
		source: `export function Legend(props) {
  const colors = {['day']: props.color};
  return <i>{colors.day}</i>;
}
`,
	},
	{
		name: "computed key in pattern",
		source: `export function Legend(props) {
  const {[props.kind]: color} = props.palette;
  return <i>{color}</i>;
}
`,
		bails: []string{"(BuildHIR::lowerAssignment) Handle computed properties in ObjectPattern"},
	},
	{
		name: "computed key in assignment pattern",
		source: `export function Legend(props) {
  let color;
  ({[props.kind]: color} = props.palette);
  return <i>{color}</i>;
}
`,
		bails: []string{"(BuildHIR::lowerAssignment) Handle computed properties in ObjectPattern"},
	},
	{
		name: "quiet renamed key in pattern",
		source: `export function Legend(props) {
  const {night: color} = props.palette;
  return <i>{color}</i>;
}
`,
	},
	{
		name: "or assignment",
		source: `export function Note(props) {
  let text = props.text;
  text ||= 'empty';
  return <p>{text}</p>;
}
`,
		bails: []string{"(BuildHIR::lowerExpression) Handle ||= operators in AssignmentExpression"},
	},
	{
		name: "nullish assignment",
		source: `export function Note(props) {
  const draft = {...props.draft};
  draft.title ??= 'untitled';
  return <p>{draft.title}</p>;
}
`,
		bails: []string{"(BuildHIR::lowerExpression) Handle ??= operators in AssignmentExpression"},
	},
	{
		name: "and assignment",
		source: `export function Note(props) {
  let text = props.text;
  text &&= text.trim();
  return <p>{text}</p>;
}
`,
		bails: []string{"(BuildHIR::lowerExpression) Handle &&= operators in AssignmentExpression"},
	},
	{
		name: "quiet compound assignment",
		source: `export function Note(props) {
  let text = props.text;
  text += '!';
  return <p>{text}</p>;
}
`,
	},
	{
		name: "tagged template interpolation",
		source: "export function Note(props) {\n" +
			"  const text = props.format`Hello ${props.name}`;\n" +
			"  return <p>{text}</p>;\n" +
			"}\n",
		bails: []string{"(BuildHIR::lowerExpression) Handle tagged template with interpolations"},
	},
	{
		name: "tagged template cooked differs",
		source: "export function Note(props) {\n" +
			"  const text = String.raw`line\\n" +
			"break`;\n" +
			"  return <p>{text}{props.name}</p>;\n" +
			"}\n",
		bails: []string{
			"(BuildHIR::lowerExpression) Handle tagged template where cooked value is " +
				"different from raw value",
		},
	},
	{
		name:   "quiet tagged template plain",
		source: "export function Note(props) {\n  const text = props.format`Hello`;\n  return <p>{text}</p>;\n}\n",
	},
	{
		name: "quiet untagged template",
		source: "export function Note(props) {\n" +
			"  const text = `Hello ${props.name}`;\n" +
			"  return <p>{text}</p>;\n" +
			"}\n",
	},
	{
		name: "getter in object",
		source: `export function Shelf(props) {
  const shelf = {
    get count() {
      return props.items.length;
    },
  };
  return <p>{shelf.count}</p>;
}
`,
		bails: []string{"(BuildHIR::lowerExpression) Handle get functions in ObjectExpression"},
	},
	{
		name: "setter in object",
		source: `export function Shelf(props) {
  const shelf = {
    set count(value) {
      props.onCount(value);
    },
  };
  return <p>{String(shelf)}</p>;
}
`,
		bails: []string{"(BuildHIR::lowerExpression) Handle set functions in ObjectExpression"},
	},
	{
		name: "quiet method in object",
		source: `export function Shelf(props) {
  const shelf = {
    count() {
      return props.items.length;
    },
  };
  return <p>{shelf.count()}</p>;
}
`,
	},
	{
		name: "dynamic import",
		source: `export function Loader(props) {
  const load = () => import('./panel');
  return <button onClick={load}>{props.label}</button>;
}
`,
		bails: []string{"(BuildHIR::lowerExpression) Handle Import expressions"},
	},
	{
		name: "new target",
		source: `export function Loader(props) {
  const made = new.target;
  return <p>{String(made)}{props.label}</p>;
}
`,
		bails: []string{"(BuildHIR::lowerExpression) Handle MetaProperty expressions other than import.meta"},
	},
	{
		name: "quiet import meta",
		source: `export function Loader(props) {
  const where = import.meta.url;
  return <p>{where}{props.label}</p>;
}
`,
	},
	{
		name: "update captured variable",
		source: `export function Counter(props) {
  let clicks = 0;
  const read = () => clicks;
  clicks++;
  return <p onClick={read}>{props.label}</p>;
}
`,
		bails: []string{
			"(BuildHIR::lowerExpression) Handle UpdateExpression to variables captured within lambdas.",
		},
	},
	{
		name: "update in closure",
		source: `export function Counter(props) {
  let clicks = 0;
  const bump = () => {
    clicks++;
  };
  return <p onClick={bump}>{props.label}</p>;
}
`,
		bails: []string{
			"(BuildHIR::lowerExpression) Handle UpdateExpression to variables captured within lambdas.",
		},
	},
	{
		name: "update module variable",
		source: `let renders = 0;
export function Counter(props) {
  renders++;
  return <p>{props.label}{renders}</p>;
}
`,
		bails: []string{"(BuildHIR::lowerExpression) Support UpdateExpression where argument is a global"},
	},
	{
		name: "quiet update closure local",
		source: `export function Counter(props) {
  const count = () => {
    let seen = 0;
    seen++;
    return seen;
  };
  return <p onClick={count}>{props.label}</p>;
}
`,
	},
	{
		name: "quiet update local",
		source: `export function Counter(props) {
  let index = 0;
  index++;
  return <p>{props.label}{index}</p>;
}
`,
	},
	{
		name: "quiet update property",
		source: `export function Counter(props) {
  const tally = {value: 0};
  tally.value++;
  return <p>{props.label}{tally.value}</p>;
}
`,
	},
	{
		name: "var declaration",
		source: `export function Pager(props) {
  var page = props.page;
  return <p>{page}</p>;
}
`,
		bails: []string{"(BuildHIR::lowerStatement) Handle var kinds in VariableDeclaration"},
	},
	{
		name: "quiet var in for of head",
		source: `export function Pager(props) {
  const pages = [];
  for (var page of props.pages) {
    pages.push(page);
  }
  return <p>{pages.length}</p>;
}
`,
	},
	{
		name: "for without declaration",
		source: `export function Pager(props) {
  let page = 0;
  for (page = 1; page < props.count; page++) {}
  return <p>{page}</p>;
}
`,
		bails: []string{"(BuildHIR::lowerStatement) Handle non-variable initialization in ForStatement"},
	},
	{
		name: "for without test",
		source: `export function Pager(props) {
  let last = 0;
  for (let page = 0; ; page++) {
    last = page;
    if (page > props.count) break;
  }
  return <p>{last}</p>;
}
`,
		bails: []string{"(BuildHIR::lowerStatement) Handle empty test in ForStatement"},
	},
	{
		name: "quiet for loop",
		source: `export function Pager(props) {
  let last = 0;
  for (let page = 0; page < props.count; page++) {
    last = page;
  }
  return <p>{last}</p>;
}
`,
	},
	{
		name: "for await loop",
		source: `export function Pager(props) {
  const drain = async () => {
    for await (const page of props.stream) {
      props.onPage(page);
    }
  };
  return <button onClick={drain}>{props.label}</button>;
}
`,
		bails: []string{"(BuildHIR::lowerStatement) Handle for-await loops"},
	},
	{
		name: "for of property target",
		source: `export function Pager(props) {
  const cursor = {page: null};
  for (cursor.page of props.pages) {
    props.onPage(cursor.page);
  }
  return <p>{props.label}</p>;
}
`,
		bails: []string{"Support non-trivial for..of inits"},
	},
	{
		name: "for of nested pattern",
		source: `export function Pager(props) {
  const titles = [];
  for (const {meta: {title}} of props.pages) {
    titles.push(title);
  }
  return <p>{titles.length}</p>;
}
`,
		bails: []string{"Support non-trivial for..of inits"},
	},
	{
		name: "for of context variable",
		source: `export function Pager(props) {
  const handlers = [];
  for (let page of props.pages) {
    page = page ?? 0;
    handlers.push(() => props.onPage(page));
  }
  return <p>{handlers.length}</p>;
}
`,
		bails: []string{"Support non-trivial for..of inits"},
	},
	{
		name: "for in context variable",
		source: `export function Pager(props) {
  const handlers = [];
  for (let key in props.pages) {
    key = key + '!';
    handlers.push(() => props.onPage(key));
  }
  return <p>{handlers.length}</p>;
}
`,
		bails: []string{"Support non-trivial for..in inits"},
	},
	{
		name: "quiet for of flat pattern",
		source: `export function Pager(props) {
  const titles = [];
  for (const [title, count] of props.pages) {
    titles.push(title + count);
  }
  return <p>{titles.length}</p>;
}
`,
	},
	{
		name: "quiet for of captured constant",
		source: `export function Pager(props) {
  const handlers = [];
  for (const page of props.pages) {
    handlers.push(() => props.onPage(page));
  }
  return <p>{handlers.length}</p>;
}
`,
	},
	{
		name: "bigint literal",
		source: `export function Ledger(props) {
  const cents = 100n;
  return <p>{String(cents)}{props.label}</p>;
}
`,
		bails: []string{"(BuildHIR::lowerExpression) Handle BigIntLiteral expressions"},
	},
	{
		name: "this expression",
		source: `export function Ledger(props) {
  const owner = this;
  return <p>{String(owner)}{props.label}</p>;
}
`,
		bails: []string{"(BuildHIR::lowerExpression) Handle ThisExpression expressions"},
	},
	{
		name: "class expression",
		source: `export function Ledger(props) {
  const Entry = class {};
  return <p>{String(Entry)}{props.label}</p>;
}
`,
		bails: []string{"(BuildHIR::lowerExpression) Handle ClassExpression expressions"},
	},
	{
		name: "yield expression",
		source: `export function Ledger(props) {
  const pages = function* () {
    yield props.first;
  };
  return <p onClick={pages}>{props.label}</p>;
}
`,
		bails: []string{"(BuildHIR::lowerExpression) Handle YieldExpression expressions"},
	},
	{
		name: "type assertion",
		file: "row.ts",
		source: `import {useState} from 'react';
export function useLedger(props) {
  const [rows] = useState(0);
  const count = <number>props.count;
  return rows + count;
}
`,
		bails: []string{"(BuildHIR::lowerExpression) Handle TSTypeAssertion expressions"},
	},
	{
		name: "quiet as expression",
		file: "row.ts",
		source: `import {useState} from 'react';
export function useLedger(props) {
  const [rows] = useState(0);
  const count = props.count as number;
  return rows + count;
}
`,
	},
	{
		name: "this parameter",
		file: "row.ts",
		source: `import {useState} from 'react';
export function useLedger(props) {
  const [rows] = useState(0);
  const read = function (this: unknown) {
    return this;
  };
  return rows + props.count + String(read);
}
`,
		otherCategory: "UnsupportedSyntax",
	},
	{
		name: "default reads local",
		source: `export function Field(props) {
  const fallback = props.fallback;
  const {label = fallback.label} = props;
  return <label>{label}</label>;
}
`,
		bails: []string{
			"(BuildHIR::node.lowerReorderableExpression) Expression type `MemberExpression` " +
				"cannot be safely reordered",
		},
	},
	{
		name: "default new object",
		source: `export function Field({values = new Set()}) {
  return <label>{values.size}</label>;
}
`,
		bails: []string{
			"(BuildHIR::node.lowerReorderableExpression) Expression type `NewExpression` " +
				"cannot be safely reordered",
		},
	},
	{
		name:   "default template",
		source: "export function Field({label = `untitled`}) {\n  return <label>{label}</label>;\n}\n",
		bails: []string{
			"(BuildHIR::node.lowerReorderableExpression) Expression type `TemplateLiteral` " +
				"cannot be safely reordered",
		},
	},
	{
		name: "default arithmetic",
		source: `export function Field({width = 12 * 2}) {
  return <label>{width}</label>;
}
`,
		bails: []string{
			"(BuildHIR::node.lowerReorderableExpression) Expression type `BinaryExpression` " +
				"cannot be safely reordered",
		},
	},
	{
		name: "default arrow reading local",
		source: `export function Field(props) {
  const fallback = props.fallback;
  const {format = () => fallback} = props;
  return <label>{format()}</label>;
}
`,
		bails: []string{
			"(BuildHIR::node.lowerReorderableExpression) Expression type " +
				"`ArrowFunctionExpression` cannot be safely reordered",
		},
	},
	{
		name: "quiet default literal",
		source: `export function Field({label = 'untitled', width = -1, open = false}) {
  return <label>{label}{width}{String(open)}</label>;
}
`,
	},
	{
		name: "quiet default module member",
		source: `const Sizes = {small: 12};
export function Field({width = Sizes.small, onChange = () => {}}) {
  return <label onClick={onChange}>{width}</label>;
}
`,
	},
	{
		name: "case reads local member",
		source: `export function Field(props) {
  const kinds = {text: 'text'};
  switch (props.kind) {
    case kinds.text:
      return <input />;
  }
  return null;
}
`,
		bails: []string{
			"(BuildHIR::node.lowerReorderableExpression) Expression type `MemberExpression` " +
				"cannot be safely reordered",
		},
	},
	{
		name: "quiet case literal",
		source: `const Kinds = {text: 'text'};
export function Field(props) {
  switch (props.kind) {
    case 'number':
      return <input type="number" />;
    case Kinds.text:
      return <input />;
  }
  return null;
}
`,
	},
	{
		name: "non null assignment target",
		source: `export function Gauge(props) {
  const level = {current: null as number | null};
  level.current! = props.value;
  return <p>{level.current}</p>;
}
`,
		bails: []string{
			"[FindContextIdentifiers] Cannot handle Object destructuring assignment target " +
				"TSNonNullExpression",
		},
	},
	{
		name: "cast assignment target",
		source: `export function Gauge(props) {
  let level: unknown = 0;
  (level as number) = props.value;
  return <p>{String(level)}</p>;
}
`,
		bails: []string{
			"[FindContextIdentifiers] Cannot handle Object destructuring assignment target " +
				"TSAsExpression",
		},
	},
	{
		name: "object rest into property",
		source: `export function Gauge(props) {
  const holder = {rest: null};
  ({...holder.rest} = props);
  return <p>{String(holder.rest)}</p>;
}
`,
		bails: []string{"(BuildHIR::lowerAssignment) Handle MemberExpression rest element in ObjectPattern"},
	},
	{
		name: "quiet plain reassignment",
		source: `export function Gauge(props) {
  let level = 0;
  level = props.value;
  return <p>{level}</p>;
}
`,
	},
	{
		name: "function after return",
		source: `export function Menu(props) {
  return <nav>{entries()}</nav>;
  function entries() {
    return props.items.length;
  }
}
`,
		bails: []string{"Support functions with unreachable code that may contain hoisted declarations"},
	},
	{
		name: "closure after branching return",
		source: `export function Menu(props) {
  if (props.open) {
    return <nav />;
  } else {
    return <hr />;
  }
  if (props.items) {
    const entries = () => props.items.length;
  }
}
`,
		bails: []string{"Support functions with unreachable code that may contain hoisted declarations"},
	},
	{
		name: "unreachable function in closure",
		source: `export function Menu(props) {
  const entries = () => {
    return props.items.length;
    function unused() {}
  };
  return <nav>{entries()}</nav>;
}
`,
		bails: []string{"Support functions with unreachable code that may contain hoisted declarations"},
	},
	{
		name: "function in unreached catch",
		source: `export function Menu(props) {
  let size = 0;
  block: {
    try {
      break block;
    } catch (error) {
      const measure = () => props.items.length;
      size = measure();
    }
  }
  return <nav>{size}</nav>;
}
`,
		bails: []string{"Support functions with unreachable code that may contain hoisted declarations"},
	},
	{
		name: "quiet closure after branching return",
		source: `export function Menu(props) {
  if (props.open) {
    return <nav />;
  } else {
    return <hr />;
  }
  const entries = () => props.items.length;
}
`,
	},
	{
		name: "quiet method after return",
		source: `export function Menu(props) {
  return <nav />;
  const entries = {count() {
    return props.items.length;
  }};
}
`,
	},
	{
		name: "quiet closure after continue in do",
		source: `export function Menu(props) {
  do {
    if (props.skip) continue;
    return <nav />;
  } while (props.again);
  const entries = () => props.items.length;
  return <hr onClick={entries} />;
}
`,
	},
	{
		name: "local named fbt",
		source: `export function Caption(props) {
  const fbt = props.translate;
  return <p>{fbt(props.text)}</p>;
}
`,
		bails: []string{"Support local variables named `fbt`"},
	},
	{
		name: "duplicate fbt enum",
		source: `export function Caption(props) {
  return (
    <fbt desc="caption">
      <fbt:enum enum-range={['a', 'b']} value={props.first} />
      <fbt:enum enum-range={['c', 'd']} value={props.second} />
    </fbt>
  );
}
`,
		bails: []string{"Support duplicate fbt tags"},
	},
	{
		name: "quiet single fbt enum",
		source: `export function Caption(props) {
  return (
    <fbt desc="caption">
      <fbt:enum enum-range={['a', 'b']} value={props.first} />
    </fbt>
  );
}
`,
	},
	{
		name: "fragment attribute value",
		source: `export function Card(props) {
  return <props.Frame header=<>{props.title}</> />;
}
`,
		bails: []string{"(BuildHIR::lowerExpression) Handle JSXFragment attribute values in JSXElement"},
	},
	{
		name: "spread child",
		source: `export function Card(props) {
  return <div>{...props.children}</div>;
}
`,
		bails: []string{"(BuildHIR::lowerJsxElement) Unhandled JsxElement, got: JSXSpreadChild"},
	},
	{
		name: "quiet element attribute value",
		source: `export function Card(props) {
  return <props.Frame header=<b>{props.title}</b> />;
}
`,
	},
}

// compilerBailoutsOfRow runs the walk over the row's one outermost function through the cached entry a
// rule uses.
func compilerBailoutsOfRow(test *testing.T, row compilerBailoutRow) []CompilerBailout {
	test.Helper()
	file := row.file
	if file == "" {
		file = "row.tsx"
	}
	var bailouts []CompilerBailout
	visited := 0
	probe := rule.Rule[rule.NoOptions]{
		Name:             "compiler-bailouts-test-harness",
		NeedsTypeChecker: true,
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{
				ast.KindSourceFile: func(node *ast.Node) {
					if ruleContext.TypeChecker == nil {
						test.Fatal("the harness produced no type checker, so this row would prove nothing")
					}
					forEachFunctionLike(node, func(function *ast.Node) {
						visited++
						bailouts = CompilerBailoutsFor(ruleContext, function)
					})
				},
			}
		},
	}
	rule_testing.RunTyped(test, probe, file, row.source)
	if visited != 1 {
		test.Fatalf("the row holds %d outermost functions, want 1", visited)
	}
	return bailouts
}

func TestCompilerBailouts(test *testing.T) {
	test.Parallel()
	for _, row := range compilerBailoutRows {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			bailouts := compilerBailoutsOfRow(test, row)
			reasons := make([]string, 0, len(bailouts))
			for _, bailout := range bailouts {
				reasons = append(reasons, bailout.Reason)
				if want := categoryOfReason(bailout.Reason); bailout.Category != want {
					test.Errorf("%q has category %s, want %s", bailout.Reason, bailout.Category, want)
				}
				if bailout.Range.Pos() >= bailout.Range.End() {
					test.Errorf("%q points at an empty range %v", bailout.Reason, bailout.Range)
				}
			}
			slices.Sort(reasons)
			want := slices.Clone(row.bails)
			slices.Sort(want)
			if !slices.Equal(reasons, want) {
				test.Errorf("reasons\n  got  %q\n  want %q", reasons, want)
			}
		})
	}
}

// suppressionAcrossFunctionsRows are files of two functions, where a suppression's place decides which of them
// it reaches. Each was run through 1.0.0 too: bails names, per function, whether upstream gives it the
// Suppression.
var suppressionAcrossFunctionsRows = []struct {
	name   string
	source string
	bails  map[string]bool
}{
	{
		// A next-line disable is its own end, so it reaches only a function holding it: one after a
		// function's end leaves that function alone.
		name: "a next-line disable inside the second function",
		source: `export function Header(props) {
  return <h1>{props.title}</h1>;
}

export function Footer(props) {
  // eslint-disable-next-line react-hooks/exhaustive-deps
  const year = props.year;
  return <p>{year}</p>;
}
`,
		bails: map[string]bool{"Header": false, "Footer": true},
	},
	{
		// A block disable never closes upstream, so one after the first function still reaches it.
		name: "a block disable after the first function",
		source: `export function Header(props) {
  return <h1>{props.title}</h1>;
}

/* eslint-disable react-hooks/exhaustive-deps */
export function Footer(props) {
  const year = props.year;
  return <p>{year}</p>;
}
`,
		bails: map[string]bool{"Header": true, "Footer": true},
	},
}

func TestCompilerBailoutsSuppressionAcrossFunctions(test *testing.T) {
	test.Parallel()
	for _, row := range suppressionAcrossFunctionsRows {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			bailed := map[string]bool{}
			probe := rule.Rule[rule.NoOptions]{
				Name:             "compiler-bailouts-suppression-harness",
				NeedsTypeChecker: true,
				Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
					return rule.Listeners{
						ast.KindSourceFile: func(node *ast.Node) {
							forEachFunctionLike(node, func(function *ast.Node) {
								bailouts := CompilerBailoutsFor(ruleContext, function)
								bailed[functionName(function)] = len(bailouts) > 0
								for _, bailout := range bailouts {
									if bailout.Category != CompilerBailoutCategorySuppression {
										test.Errorf("%s: %q is not a suppression",
											functionName(function), bailout.Reason)
									}
								}
							})
						},
					}
				},
			}
			rule_testing.RunTyped(test, probe, "row.tsx", row.source)
			if !maps.Equal(bailed, row.bails) {
				test.Errorf("bailed %v, want %v", bailed, row.bails)
			}
		})
	}
}

// categoryOfReason is the category upstream files a reason under.
func categoryOfReason(reason string) CompilerBailoutCategory {
	switch {
	case reason == eslintSuppressionReason || reason == flowSuppressionReason:
		return CompilerBailoutCategorySuppression
	case len(reason) > len("Skipped due to") && reason[:len("Skipped due to")] == "Skipped due to":
		return CompilerBailoutCategoryOptOut
	}
	return CompilerBailoutCategoryTodo
}

// TestCompilerBailoutRowsCoverEveryFixedReason fails when a reason the walk can raise has no row, so a
// condition cannot be ported without the row that proves it.
func TestCompilerBailoutRowsCoverEveryFixedReason(test *testing.T) {
	test.Parallel()
	covered := map[string]bool{}
	for _, row := range compilerBailoutRows {
		for _, reason := range row.bails {
			covered[reason] = true
		}
	}
	for _, reason := range []string{
		todoThrowInTry, todoTryWithoutCatch, todoTryWithFinally, todoForWithoutVariable, todoForWithoutTest,
		todoForAwait, todoFunctionScoped, todoTaggedInterpolation, todoTaggedCooked, todoUpdateCaptured,
		todoUpdateGlobal,
		todoMetaProperty, todoComputedInPattern, todoFbtLocal, todoFbtDuplicate, todoUnreachableFunction,
		todoValueBlockInTry, todoDefaultInTry, todoForOfInit, todoForInInit, eslintSuppressionReason,
		flowSuppressionReason,
	} {
		if !covered[reason] {
			test.Errorf("no row raises %q", reason)
		}
	}
}
