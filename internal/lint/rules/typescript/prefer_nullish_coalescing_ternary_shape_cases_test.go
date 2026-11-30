package typescript

// preferNullishCoalescingTernaryShapeCases are upstream's invalid[303] to [344], in upstream's order: Boolean
// coercion, a fallback that is a call, an unknown subject, element access and a nested ternary. Each source declares
// what it tests. The last three, invalid[342] to [344], come after the if-statement cases upstream.
var preferNullishCoalescingTernaryShapeCases = []preferNullishCoalescingReplayedCase{
	{name: "upstream invalid[303]", source: `
let a: string | true | undefined;
let b: string | boolean | undefined;

const x = Boolean(a ? a : b);
      `, optionsJson: "{\"ignoreBooleanCoercion\":true}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     4,
			column:   19,
			reported: `a ? a : b`,
			suggested: `let a: string | true | undefined;
let b: string | boolean | undefined;

const x = Boolean(a ?? b);
`,
		},
	}},
	{name: "upstream invalid[304]", source: `
let a: string | boolean | undefined;
let b: string | boolean | undefined;

const test = Boolean(!a ? b : a);
      `, optionsJson: "{\"ignoreBooleanCoercion\":true}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     4,
			column:   22,
			reported: `!a ? b : a`,
			suggested: `let a: string | boolean | undefined;
let b: string | boolean | undefined;

const test = Boolean(a ?? b);
`,
		},
	}},
	{name: "upstream invalid[308]", source: `
interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBox: Box | undefined;

defaultBox ? defaultBox : getFallbackBox();
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     7,
			column:   1,
			reported: `defaultBox ? defaultBox : getFallbackBox()`,
			suggested: `interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBox: Box | undefined;

defaultBox ?? getFallbackBox();
`,
		},
	}},
	{name: "upstream invalid[309]", source: `
interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBoxOptional: { a?: { b?: Box | undefined } };

defaultBoxOptional.a?.b != null ? defaultBoxOptional.a?.b : getFallbackBox();
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     7,
			column:   1,
			reported: `defaultBoxOptional.a?.b != null ? defaultBoxOptional.a?.b : getFallbackBox()`,
			suggested: `interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBoxOptional: { a?: { b?: Box | undefined } };

defaultBoxOptional.a?.b ?? getFallbackBox();
`,
		},
	}},
	{name: "upstream invalid[312]", source: `
interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBoxOptional: { a?: { b?: Box | undefined } };

defaultBoxOptional.a?.b != null ? defaultBoxOptional.a.b : getFallbackBox();
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     7,
			column:   1,
			reported: `defaultBoxOptional.a?.b != null ? defaultBoxOptional.a.b : getFallbackBox()`,
			suggested: `interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBoxOptional: { a?: { b?: Box | undefined } };

defaultBoxOptional.a?.b ?? getFallbackBox();
`,
		},
	}},
	{name: "upstream invalid[313]", source: `
interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBoxOptional: { a?: { b?: Box | undefined } };

defaultBoxOptional.a?.b ? defaultBoxOptional.a?.b : getFallbackBox();
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     7,
			column:   1,
			reported: `defaultBoxOptional.a?.b ? defaultBoxOptional.a?.b : getFallbackBox()`,
			suggested: `interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBoxOptional: { a?: { b?: Box | undefined } };

defaultBoxOptional.a?.b ?? getFallbackBox();
`,
		},
	}},
	{name: "upstream invalid[314]", source: `
interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBoxOptional: { a?: { b?: Box | undefined } };

defaultBoxOptional.a?.b ? defaultBoxOptional.a.b : getFallbackBox();
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     7,
			column:   1,
			reported: `defaultBoxOptional.a?.b ? defaultBoxOptional.a.b : getFallbackBox()`,
			suggested: `interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBoxOptional: { a?: { b?: Box | undefined } };

defaultBoxOptional.a?.b ?? getFallbackBox();
`,
		},
	}},
	{name: "upstream invalid[315]", source: `
interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBoxOptional: { a?: { b?: Box | undefined } };

defaultBoxOptional.a?.b !== undefined
  ? defaultBoxOptional.a?.b
  : getFallbackBox();
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{id: "preferNullishOverTernary", line: 7, column: 1, reported: `defaultBoxOptional.a?.b !== undefined
  ? defaultBoxOptional.a?.b
  : getFallbackBox()`, suggested: `interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBoxOptional: { a?: { b?: Box | undefined } };

defaultBoxOptional.a?.b ?? getFallbackBox();
`},
	}},
	{name: "upstream invalid[316]", source: `
interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBoxOptional: { a?: { b?: Box | undefined } };

defaultBoxOptional.a?.b !== undefined
  ? defaultBoxOptional.a.b
  : getFallbackBox();
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{id: "preferNullishOverTernary", line: 7, column: 1, reported: `defaultBoxOptional.a?.b !== undefined
  ? defaultBoxOptional.a.b
  : getFallbackBox()`, suggested: `interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBoxOptional: { a?: { b?: Box | undefined } };

defaultBoxOptional.a?.b ?? getFallbackBox();
`},
	}},
	{name: "upstream invalid[317]", source: `
interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBoxOptional: { a?: { b?: Box | undefined } };

defaultBoxOptional.a?.b !== undefined && defaultBoxOptional.a?.b !== null
  ? defaultBoxOptional.a?.b
  : getFallbackBox();
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:     "preferNullishOverTernary",
			line:   7,
			column: 1,
			reported: `defaultBoxOptional.a?.b !== undefined && defaultBoxOptional.a?.b !== null
  ? defaultBoxOptional.a?.b
  : getFallbackBox()`,
			suggested: `interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBoxOptional: { a?: { b?: Box | undefined } };

defaultBoxOptional.a?.b ?? getFallbackBox();
`,
		},
	}},
	{name: "upstream invalid[318]", source: `
interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBoxOptional: { a?: { b?: Box | undefined } };

defaultBoxOptional.a?.b !== undefined && defaultBoxOptional.a?.b !== null
  ? defaultBoxOptional.a.b
  : getFallbackBox();
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:     "preferNullishOverTernary",
			line:   7,
			column: 1,
			reported: `defaultBoxOptional.a?.b !== undefined && defaultBoxOptional.a?.b !== null
  ? defaultBoxOptional.a.b
  : getFallbackBox()`,
			suggested: `interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBoxOptional: { a?: { b?: Box | undefined } };

defaultBoxOptional.a?.b ?? getFallbackBox();
`,
		},
	}},
	{name: "upstream invalid[319]", source: `
declare let x: unknown;
declare let y: number;
!x ? y : x;
      `, optionsJson: "", findings: []preferNullishCoalescingReplayed{
		{id: "preferNullishOverTernary", line: 3, column: 1, reported: `!x ? y : x`, suggested: `declare let x: unknown;
declare let y: number;
x ?? y;
`},
	}},
	{name: "upstream invalid[320]", source: `
declare let x: unknown;
declare let y: number;
x ? x : y;
      `, optionsJson: "", findings: []preferNullishCoalescingReplayed{
		{id: "preferNullishOverTernary", line: 3, column: 1, reported: `x ? x : y`, suggested: `declare let x: unknown;
declare let y: number;
x ?? y;
`},
	}},
	{name: "upstream invalid[321]", source: `
declare let x: { n: unknown };
!x.n ? y : x.n;
      `, optionsJson: "", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `!x.n ? y : x.n`,
			suggested: `declare let x: { n: unknown };
x.n ?? y;
`,
		},
	}},
	{name: "upstream invalid[322]", source: `
declare let x: { a: string } | null;

x?.['a'] != null ? x['a'] : 'foo';
      `, optionsJson: "", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     3,
			column:   1,
			reported: `x?.['a'] != null ? x['a'] : 'foo'`,
			suggested: `declare let x: { a: string } | null;

x?.['a'] ?? 'foo';
`,
		},
	}},
	{name: "upstream invalid[323]", source: `
declare let x: { a: string } | null;

x?.['a'] != null ? x.a : 'foo';
      `, optionsJson: "", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     3,
			column:   1,
			reported: `x?.['a'] != null ? x.a : 'foo'`,
			suggested: `declare let x: { a: string } | null;

x?.['a'] ?? 'foo';
`,
		},
	}},
	{name: "upstream invalid[324]", source: `
declare let x: { a: string } | null;

x?.a != null ? x['a'] : 'foo';
      `, optionsJson: "", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     3,
			column:   1,
			reported: `x?.a != null ? x['a'] : 'foo'`,
			suggested: `declare let x: { a: string } | null;

x?.a ?? 'foo';
`,
		},
	}},
	{name: "upstream invalid[325]", source: `
const a = 'b';
declare let x: { a: string; b: string } | null;

x?.[a] != null ? x[a] : 'foo';
      `, optionsJson: "", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     4,
			column:   1,
			reported: `x?.[a] != null ? x[a] : 'foo'`,
			suggested: `const a = 'b';
declare let x: { a: string; b: string } | null;

x?.[a] ?? 'foo';
`,
		},
	}},
	{name: "upstream invalid[342]", source: `
let a: string | undefined;
let b: { message: string } | undefined;

const foo = a ? a : b ? 1 : 2;
      `, optionsJson: "", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     4,
			column:   13,
			reported: `a ? a : b ? 1 : 2`,
			suggested: `let a: string | undefined;
let b: { message: string } | undefined;

const foo = a ?? (b ? 1 : 2);
`,
		},
	}},
	{name: "upstream invalid[343]", source: `
let a: string | undefined;
let b: { message: string } | undefined;

const foo = a ? a : (b ? 1 : 2);
      `, optionsJson: "", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     4,
			column:   13,
			reported: `a ? a : (b ? 1 : 2)`,
			suggested: `let a: string | undefined;
let b: { message: string } | undefined;

const foo = a ?? (b ? 1 : 2);
`,
		},
	}},
	{name: "upstream invalid[344]", source: `
declare const c: string | null;
c !== null ? c : c ? 1 : 2;
      `, optionsJson: "", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `c !== null ? c : c ? 1 : 2`,
			suggested: `declare const c: string | null;
c ?? (c ? 1 : 2);
`,
		},
	}},
}
