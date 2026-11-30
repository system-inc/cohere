package typescript

// preferNullishCoalescingTernaryDeclaredCases are upstream's invalid[96] to [154], the ternary path's cases after
// the comparisons, in upstream's order: truthiness and nullish tests on a name, a member and an optional chain,
// each under ignoreTernaryTests false. Each source declares what it tests.
var preferNullishCoalescingTernaryDeclaredCases = []preferNullishCoalescingReplayedCase{
	{name: "upstream invalid[96]", source: `
declare let x: string | null | undefined;
x ? x : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x ? x : y`,
			suggested: `declare let x: string | null | undefined;
x ?? y;
`,
		},
	}},
	{name: "upstream invalid[97]", source: `
declare let x: string | null | undefined;
!x ? y : x;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `!x ? y : x`,
			suggested: `declare let x: string | null | undefined;
x ?? y;
`,
		},
	}},
	{name: "upstream invalid[98]", source: `
declare let x: number | null | undefined;
x ? x : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x ? x : y`,
			suggested: `declare let x: number | null | undefined;
x ?? y;
`,
		},
	}},
	{name: "upstream invalid[99]", source: `
declare let x: number | null | undefined;
!x ? y : x;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `!x ? y : x`,
			suggested: `declare let x: number | null | undefined;
x ?? y;
`,
		},
	}},
	{name: "upstream invalid[100]", source: `
declare let x: boolean | null | undefined;
x ? x : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x ? x : y`,
			suggested: `declare let x: boolean | null | undefined;
x ?? y;
`,
		},
	}},
	{name: "upstream invalid[101]", source: `
declare let x: boolean | null | undefined;
!x ? y : x;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `!x ? y : x`,
			suggested: `declare let x: boolean | null | undefined;
x ?? y;
`,
		},
	}},
	{name: "upstream invalid[102]", source: `
declare let x: object | null | undefined;
x ? x : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x ? x : y`,
			suggested: `declare let x: object | null | undefined;
x ?? y;
`,
		},
	}},
	{name: "upstream invalid[103]", source: `
declare let x: object | null | undefined;
!x ? y : x;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `!x ? y : x`,
			suggested: `declare let x: object | null | undefined;
x ?? y;
`,
		},
	}},
	{name: "upstream invalid[104]", source: `
declare let x: { n: string | null | undefined };
x.n ? x.n : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x.n ? x.n : y`,
			suggested: `declare let x: { n: string | null | undefined };
x.n ?? y;
`,
		},
	}},
	{name: "upstream invalid[105]", source: `
declare let x: { n: string | null | undefined };
!x.n ? y : x.n;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `!x.n ? y : x.n`,
			suggested: `declare let x: { n: string | null | undefined };
x.n ?? y;
`,
		},
	}},
	{name: "upstream invalid[106]", source: `
declare let x: { n: number | null | undefined };
x.n ? x.n : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x.n ? x.n : y`,
			suggested: `declare let x: { n: number | null | undefined };
x.n ?? y;
`,
		},
	}},
	{name: "upstream invalid[107]", source: `
declare let x: { n: number | null | undefined };
!x.n ? y : x.n;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `!x.n ? y : x.n`,
			suggested: `declare let x: { n: number | null | undefined };
x.n ?? y;
`,
		},
	}},
	{name: "upstream invalid[108]", source: `
declare let x: { n: boolean | null | undefined };
x.n ? x.n : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x.n ? x.n : y`,
			suggested: `declare let x: { n: boolean | null | undefined };
x.n ?? y;
`,
		},
	}},
	{name: "upstream invalid[109]", source: `
declare let x: { n: boolean | null | undefined };
!x.n ? y : x.n;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `!x.n ? y : x.n`,
			suggested: `declare let x: { n: boolean | null | undefined };
x.n ?? y;
`,
		},
	}},
	{name: "upstream invalid[110]", source: `
declare let x: { n: object | null | undefined };
x.n ? x.n : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x.n ? x.n : y`,
			suggested: `declare let x: { n: object | null | undefined };
x.n ?? y;
`,
		},
	}},
	{name: "upstream invalid[111]", source: `
declare let x: { n: object | null | undefined };
!x.n ? y : x.n;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `!x.n ? y : x.n`,
			suggested: `declare let x: { n: object | null | undefined };
x.n ?? y;
`,
		},
	}},
	{name: "upstream invalid[112]", source: `
declare let x: { n?: { a?: string } };
x.n?.a ? x?.n?.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x.n?.a ? x?.n?.a : y`,
			suggested: `declare let x: { n?: { a?: string } };
x.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[113]", source: `
declare let x: { n?: { a?: string } };
x.n?.a ? x?.n.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x.n?.a ? x?.n.a : y`,
			suggested: `declare let x: { n?: { a?: string } };
x.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[114]", source: `
declare let x: { n?: { a?: string } };
x.n?.a ? x.n.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x.n?.a ? x.n.a : y`,
			suggested: `declare let x: { n?: { a?: string } };
x.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[115]", source: `
declare let x: { n?: { a?: string } };
x.n?.a !== undefined ? x?.n?.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x.n?.a !== undefined ? x?.n?.a : y`,
			suggested: `declare let x: { n?: { a?: string } };
x.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[116]", source: `
declare let x: { n?: { a?: string } };
x.n?.a !== undefined ? x?.n.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x.n?.a !== undefined ? x?.n.a : y`,
			suggested: `declare let x: { n?: { a?: string } };
x.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[117]", source: `
declare let x: { n?: { a?: string } };
x.n?.a !== undefined ? x.n.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x.n?.a !== undefined ? x.n.a : y`,
			suggested: `declare let x: { n?: { a?: string } };
x.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[118]", source: `
declare let x: { n?: { a?: string } };
x.n?.a != undefined ? x?.n?.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x.n?.a != undefined ? x?.n?.a : y`,
			suggested: `declare let x: { n?: { a?: string } };
x.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[119]", source: `
declare let x: { n?: { a?: string } };
x.n?.a != undefined ? x?.n.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x.n?.a != undefined ? x?.n.a : y`,
			suggested: `declare let x: { n?: { a?: string } };
x.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[120]", source: `
declare let x: { n?: { a?: string } };
x.n?.a != undefined ? x.n.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x.n?.a != undefined ? x.n.a : y`,
			suggested: `declare let x: { n?: { a?: string } };
x.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[121]", source: `
declare let x: { n?: { a?: string } };
x.n?.a != null ? x?.n?.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x.n?.a != null ? x?.n?.a : y`,
			suggested: `declare let x: { n?: { a?: string } };
x.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[122]", source: `
declare let x: { n?: { a?: string } };
x.n?.a != null ? x?.n.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x.n?.a != null ? x?.n.a : y`,
			suggested: `declare let x: { n?: { a?: string } };
x.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[123]", source: `
declare let x: { n?: { a?: string } };
x.n?.a != null ? x.n.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x.n?.a != null ? x.n.a : y`,
			suggested: `declare let x: { n?: { a?: string } };
x.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[124]", source: `
declare let x: { n?: { a?: string | null } };
x.n?.a !== undefined && x.n.a !== null ? x?.n?.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x.n?.a !== undefined && x.n.a !== null ? x?.n?.a : y`,
			suggested: `declare let x: { n?: { a?: string | null } };
x.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[125]", source: `
declare let x: { n?: { a?: string | null } };
x.n?.a !== undefined && x.n.a !== null ? x.n.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x.n?.a !== undefined && x.n.a !== null ? x.n.a : y`,
			suggested: `declare let x: { n?: { a?: string | null } };
x.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[126]", source: `
declare let x: { n?: { a?: string } };
x?.n?.a ? x?.n?.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x?.n?.a ? x?.n?.a : y`,
			suggested: `declare let x: { n?: { a?: string } };
x?.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[127]", source: `
declare let x: { n?: { a?: string } };
x?.n?.a ? x.n?.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x?.n?.a ? x.n?.a : y`,
			suggested: `declare let x: { n?: { a?: string } };
x?.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[128]", source: `
declare let x: { n?: { a?: string } };
x?.n?.a ? x?.n.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x?.n?.a ? x?.n.a : y`,
			suggested: `declare let x: { n?: { a?: string } };
x?.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[129]", source: `
declare let x: { n?: { a?: string } };
x?.n?.a ? x.n.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x?.n?.a ? x.n.a : y`,
			suggested: `declare let x: { n?: { a?: string } };
x?.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[130]", source: `
declare let x: { n?: { a?: string } };
x?.n?.a !== undefined ? x?.n?.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x?.n?.a !== undefined ? x?.n?.a : y`,
			suggested: `declare let x: { n?: { a?: string } };
x?.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[131]", source: `
declare let x: { n?: { a?: string } };
x?.n?.a !== undefined ? x.n?.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x?.n?.a !== undefined ? x.n?.a : y`,
			suggested: `declare let x: { n?: { a?: string } };
x?.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[132]", source: `
declare let x: { n?: { a?: string } };
x?.n?.a !== undefined ? x?.n.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x?.n?.a !== undefined ? x?.n.a : y`,
			suggested: `declare let x: { n?: { a?: string } };
x?.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[133]", source: `
declare let x: { n?: { a?: string } };
x?.n?.a !== undefined ? x.n.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x?.n?.a !== undefined ? x.n.a : y`,
			suggested: `declare let x: { n?: { a?: string } };
x?.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[134]", source: `
declare let x: { n?: { a?: string } };
x?.n?.a != undefined ? x?.n?.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x?.n?.a != undefined ? x?.n?.a : y`,
			suggested: `declare let x: { n?: { a?: string } };
x?.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[135]", source: `
declare let x: { n?: { a?: string } };
x?.n?.a != undefined ? x.n?.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x?.n?.a != undefined ? x.n?.a : y`,
			suggested: `declare let x: { n?: { a?: string } };
x?.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[136]", source: `
declare let x: { n?: { a?: string } };
x?.n?.a != undefined ? x?.n.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x?.n?.a != undefined ? x?.n.a : y`,
			suggested: `declare let x: { n?: { a?: string } };
x?.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[137]", source: `
declare let x: { n?: { a?: string } };
x?.n?.a != undefined ? x.n.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x?.n?.a != undefined ? x.n.a : y`,
			suggested: `declare let x: { n?: { a?: string } };
x?.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[138]", source: `
declare let x: { n?: { a?: string } };
x?.n?.a != null ? x?.n?.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x?.n?.a != null ? x?.n?.a : y`,
			suggested: `declare let x: { n?: { a?: string } };
x?.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[139]", source: `
declare let x: { n?: { a?: string } };
x?.n?.a != null ? x.n?.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x?.n?.a != null ? x.n?.a : y`,
			suggested: `declare let x: { n?: { a?: string } };
x?.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[140]", source: `
declare let x: { n?: { a?: string } };
x?.n?.a != null ? x?.n.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x?.n?.a != null ? x?.n.a : y`,
			suggested: `declare let x: { n?: { a?: string } };
x?.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[141]", source: `
declare let x: { n?: { a?: string } };
x?.n?.a != null ? x.n.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x?.n?.a != null ? x.n.a : y`,
			suggested: `declare let x: { n?: { a?: string } };
x?.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[142]", source: `
declare let x: { n?: { a?: string | null } };
x?.n?.a !== undefined && x.n.a !== null ? x?.n?.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x?.n?.a !== undefined && x.n.a !== null ? x?.n?.a : y`,
			suggested: `declare let x: { n?: { a?: string | null } };
x?.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[143]", source: `
declare let x: { n?: { a?: string | null } };
x?.n?.a !== undefined && x.n.a !== null ? x.n?.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x?.n?.a !== undefined && x.n.a !== null ? x.n?.a : y`,
			suggested: `declare let x: { n?: { a?: string | null } };
x?.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[144]", source: `
declare let x: { n?: { a?: string | null } };
x?.n?.a !== undefined && x.n.a !== null ? x?.n.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x?.n?.a !== undefined && x.n.a !== null ? x?.n.a : y`,
			suggested: `declare let x: { n?: { a?: string | null } };
x?.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[145]", source: `
declare let x: { n?: { a?: string | null } };
x?.n?.a !== undefined && x.n.a !== null ? x.n.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x?.n?.a !== undefined && x.n.a !== null ? x.n.a : y`,
			suggested: `declare let x: { n?: { a?: string | null } };
x?.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[146]", source: `
declare let x: { n?: { a?: string | null } };
x?.n?.a ? x?.n?.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x?.n?.a ? x?.n?.a : y`,
			suggested: `declare let x: { n?: { a?: string | null } };
x?.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[147]", source: `
declare let x: { n?: { a?: string | null } };
x?.n?.a ? x.n?.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x?.n?.a ? x.n?.a : y`,
			suggested: `declare let x: { n?: { a?: string | null } };
x?.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[148]", source: `
declare let x: { n?: { a?: string | null } };
x?.n?.a ? x?.n.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x?.n?.a ? x?.n.a : y`,
			suggested: `declare let x: { n?: { a?: string | null } };
x?.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[149]", source: `
declare let x: { n?: { a?: string | null } };
x?.n?.a ? x.n.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x?.n?.a ? x.n.a : y`,
			suggested: `declare let x: { n?: { a?: string | null } };
x?.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[150]", source: `
declare let x: { n?: { a?: string | null } };
x.n?.a ? x?.n?.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x.n?.a ? x?.n?.a : y`,
			suggested: `declare let x: { n?: { a?: string | null } };
x.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[151]", source: `
declare let x: { n?: { a?: string | null } };
x.n?.a ? x.n?.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x.n?.a ? x.n?.a : y`,
			suggested: `declare let x: { n?: { a?: string | null } };
x.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[152]", source: `
declare let x: { n?: { a?: string | null } };
x.n?.a ? x?.n.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x.n?.a ? x?.n.a : y`,
			suggested: `declare let x: { n?: { a?: string | null } };
x.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[153]", source: `
declare let x: { n?: { a?: string | null } };
x.n?.a ? x.n.a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x.n?.a ? x.n.a : y`,
			suggested: `declare let x: { n?: { a?: string | null } };
x.n?.a ?? y;
`,
		},
	}},
	{name: "upstream invalid[154]", source: `
declare let x: { n?: { a?: string | null } };
x.n?.a ? (x?.n).a : y;
      `, optionsJson: "{\"ignoreTernaryTests\":false}", findings: []preferNullishCoalescingReplayed{
		{
			id:       "preferNullishOverTernary",
			line:     2,
			column:   1,
			reported: `x.n?.a ? (x?.n).a : y`,
			suggested: `declare let x: { n?: { a?: string | null } };
x.n?.a ?? y;
`,
		},
	}},
}
