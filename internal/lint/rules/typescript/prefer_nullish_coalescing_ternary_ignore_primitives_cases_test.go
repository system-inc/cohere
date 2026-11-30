package typescript

// preferNullishCoalescingTernaryIgnorePrimitivesCases are upstream's invalid[232] to [287], in upstream's order:
// truthiness ternaries on a primitive or a literal union, each with ignorePrimitives set for every primitive but
// the subject's own.
var preferNullishCoalescingTernaryIgnorePrimitivesCases = []preferNullishCoalescingReplayedCase{
	{
		name: "upstream invalid[232]",
		source: `
declare let x: string | undefined;
x ? x : y;
      `,
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":true}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:       "preferNullishOverTernary",
				line:     2,
				column:   1,
				reported: `x ? x : y`,
				suggested: `declare let x: string | undefined;
x ?? y;
`,
			},
		},
	},
	{
		name: "upstream invalid[233]",
		source: `
declare let x: number | undefined;
x ? x : y;
      `,
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"string\":true}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:       "preferNullishOverTernary",
				line:     2,
				column:   1,
				reported: `x ? x : y`,
				suggested: `declare let x: number | undefined;
x ?? y;
`,
			},
		},
	},
	{
		name: "upstream invalid[234]",
		source: `
declare let x: boolean | undefined;
x ? x : y;
      `,
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":true,\"number\":true,\"string\":true}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:       "preferNullishOverTernary",
				line:     2,
				column:   1,
				reported: `x ? x : y`,
				suggested: `declare let x: boolean | undefined;
x ?? y;
`,
			},
		},
	},
	{
		name: "upstream invalid[235]",
		source: `
declare let x: bigint | undefined;
x ? x : y;
      `,
		optionsJson: "{\"ignorePrimitives\":{\"boolean\":true,\"number\":true,\"string\":true}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:       "preferNullishOverTernary",
				line:     2,
				column:   1,
				reported: `x ? x : y`,
				suggested: `declare let x: bigint | undefined;
x ?? y;
`,
			},
		},
	},
	{
		name: "upstream invalid[241]",
		source: `
declare let x: '' | undefined;
x ? x : y;
      `,
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":true,\"string\":false}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:       "preferNullishOverTernary",
				line:     2,
				column:   1,
				reported: `x ? x : y`,
				suggested: `declare let x: '' | undefined;
x ?? y;
`,
			},
		},
	},
	{
		name:        "upstream invalid[242]",
		source:      "\ndeclare let x: `` | undefined;\nx ? x : y;\n      ",
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":true,\"string\":false}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:        "preferNullishOverTernary",
				line:      2,
				column:    1,
				reported:  `x ? x : y`,
				suggested: "declare let x: `` | undefined;\nx ?? y;\n",
			},
		},
	},
	{
		name: "upstream invalid[243]",
		source: `
declare let x: 0 | undefined;
x ? x : y;
      `,
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":false,\"string\":true}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:       "preferNullishOverTernary",
				line:     2,
				column:   1,
				reported: `x ? x : y`,
				suggested: `declare let x: 0 | undefined;
x ?? y;
`,
			},
		},
	},
	{
		name: "upstream invalid[244]",
		source: `
declare let x: 0n | undefined;
x ? x : y;
      `,
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":false,\"boolean\":true,\"number\":true,\"string\":true}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:       "preferNullishOverTernary",
				line:     2,
				column:   1,
				reported: `x ? x : y`,
				suggested: `declare let x: 0n | undefined;
x ?? y;
`,
			},
		},
	},
	{
		name: "upstream invalid[245]",
		source: `
declare let x: false | undefined;
x ? x : y;
      `,
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":false,\"number\":true,\"string\":true}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:       "preferNullishOverTernary",
				line:     2,
				column:   1,
				reported: `x ? x : y`,
				suggested: `declare let x: false | undefined;
x ?? y;
`,
			},
		},
	},
	{
		name: "upstream invalid[251]",
		source: `
declare let x: 'a' | undefined;
x ? x : y;
      `,
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":true,\"string\":false}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:       "preferNullishOverTernary",
				line:     2,
				column:   1,
				reported: `x ? x : y`,
				suggested: `declare let x: 'a' | undefined;
x ?? y;
`,
			},
		},
	},
	{
		name: "upstream invalid[252]",
		source: `
declare let x: 'a' | undefined;
!x ? y : x;
      `,
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":true,\"string\":false}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:       "preferNullishOverTernary",
				line:     2,
				column:   1,
				reported: `!x ? y : x`,
				suggested: `declare let x: 'a' | undefined;
x ?? y;
`,
			},
		},
	},
	{
		name:        "upstream invalid[253]",
		source:      "\ndeclare let x: `hello${'string'}` | undefined;\nx ? x : y;\n      ",
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":true,\"string\":false}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:        "preferNullishOverTernary",
				line:      2,
				column:    1,
				reported:  `x ? x : y`,
				suggested: "declare let x: `hello${'string'}` | undefined;\nx ?? y;\n",
			},
		},
	},
	{
		name:        "upstream invalid[254]",
		source:      "\ndeclare let x: `hello${'string'}` | undefined;\n!x ? y : x;\n      ",
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":true,\"string\":false}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:        "preferNullishOverTernary",
				line:      2,
				column:    1,
				reported:  `!x ? y : x`,
				suggested: "declare let x: `hello${'string'}` | undefined;\nx ?? y;\n",
			},
		},
	},
	{
		name: "upstream invalid[255]",
		source: `
declare let x: 1 | undefined;
x ? x : y;
      `,
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":false,\"string\":true}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:       "preferNullishOverTernary",
				line:     2,
				column:   1,
				reported: `x ? x : y`,
				suggested: `declare let x: 1 | undefined;
x ?? y;
`,
			},
		},
	},
	{
		name: "upstream invalid[256]",
		source: `
declare let x: 1 | undefined;
!x ? y : x;
      `,
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":false,\"string\":true}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:       "preferNullishOverTernary",
				line:     2,
				column:   1,
				reported: `!x ? y : x`,
				suggested: `declare let x: 1 | undefined;
x ?? y;
`,
			},
		},
	},
	{
		name: "upstream invalid[257]",
		source: `
declare let x: 1n | undefined;
x ? x : y;
      `,
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":false,\"boolean\":true,\"number\":true,\"string\":true}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:       "preferNullishOverTernary",
				line:     2,
				column:   1,
				reported: `x ? x : y`,
				suggested: `declare let x: 1n | undefined;
x ?? y;
`,
			},
		},
	},
	{
		name: "upstream invalid[258]",
		source: `
declare let x: 1n | undefined;
!x ? y : x;
      `,
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":false,\"boolean\":true,\"number\":true,\"string\":true}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:       "preferNullishOverTernary",
				line:     2,
				column:   1,
				reported: `!x ? y : x`,
				suggested: `declare let x: 1n | undefined;
x ?? y;
`,
			},
		},
	},
	{
		name: "upstream invalid[259]",
		source: `
declare let x: true | undefined;
x ? x : y;
      `,
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":false,\"number\":true,\"string\":true}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:       "preferNullishOverTernary",
				line:     2,
				column:   1,
				reported: `x ? x : y`,
				suggested: `declare let x: true | undefined;
x ?? y;
`,
			},
		},
	},
	{
		name: "upstream invalid[260]",
		source: `
declare let x: true | undefined;
!x ? y : x;
      `,
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":false,\"number\":true,\"string\":true}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:       "preferNullishOverTernary",
				line:     2,
				column:   1,
				reported: `!x ? y : x`,
				suggested: `declare let x: true | undefined;
x ?? y;
`,
			},
		},
	},
	{
		name: "upstream invalid[268]",
		source: `
declare let x: 'a' | 'b' | undefined;
x ? x : y;
      `,
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":true,\"string\":false}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:       "preferNullishOverTernary",
				line:     2,
				column:   1,
				reported: `x ? x : y`,
				suggested: `declare let x: 'a' | 'b' | undefined;
x ?? y;
`,
			},
		},
	},
	{
		name: "upstream invalid[269]",
		source: `
declare let x: 'a' | 'b' | undefined;
!x ? y : x;
      `,
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":true,\"string\":false}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:       "preferNullishOverTernary",
				line:     2,
				column:   1,
				reported: `!x ? y : x`,
				suggested: `declare let x: 'a' | 'b' | undefined;
x ?? y;
`,
			},
		},
	},
	{
		name:        "upstream invalid[270]",
		source:      "\ndeclare let x: 'a' | `b` | undefined;\nx ? x : y;\n      ",
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":true,\"string\":false}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:        "preferNullishOverTernary",
				line:      2,
				column:    1,
				reported:  `x ? x : y`,
				suggested: "declare let x: 'a' | `b` | undefined;\nx ?? y;\n",
			},
		},
	},
	{
		name:        "upstream invalid[271]",
		source:      "\ndeclare let x: 'a' | `b` | undefined;\n!x ? y : x;\n      ",
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":true,\"string\":false}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:        "preferNullishOverTernary",
				line:      2,
				column:    1,
				reported:  `!x ? y : x`,
				suggested: "declare let x: 'a' | `b` | undefined;\nx ?? y;\n",
			},
		},
	},
	{
		name: "upstream invalid[272]",
		source: `
declare let x: 0 | 1 | undefined;
x ? x : y;
      `,
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":false,\"string\":true}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:       "preferNullishOverTernary",
				line:     2,
				column:   1,
				reported: `x ? x : y`,
				suggested: `declare let x: 0 | 1 | undefined;
x ?? y;
`,
			},
		},
	},
	{
		name: "upstream invalid[273]",
		source: `
declare let x: 0 | 1 | undefined;
!x ? y : x;
      `,
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":false,\"string\":true}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:       "preferNullishOverTernary",
				line:     2,
				column:   1,
				reported: `!x ? y : x`,
				suggested: `declare let x: 0 | 1 | undefined;
x ?? y;
`,
			},
		},
	},
	{
		name: "upstream invalid[274]",
		source: `
declare let x: 1 | 2 | 3 | undefined;
x ? x : y;
      `,
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":false,\"string\":true}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:       "preferNullishOverTernary",
				line:     2,
				column:   1,
				reported: `x ? x : y`,
				suggested: `declare let x: 1 | 2 | 3 | undefined;
x ?? y;
`,
			},
		},
	},
	{
		name: "upstream invalid[275]",
		source: `
declare let x: 1 | 2 | 3 | undefined;
!x ? y : x;
      `,
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":false,\"string\":true}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:       "preferNullishOverTernary",
				line:     2,
				column:   1,
				reported: `!x ? y : x`,
				suggested: `declare let x: 1 | 2 | 3 | undefined;
x ?? y;
`,
			},
		},
	},
	{
		name: "upstream invalid[276]",
		source: `
declare let x: 0n | 1n | undefined;
x ? x : y;
      `,
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":false,\"boolean\":true,\"number\":true,\"string\":true}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:       "preferNullishOverTernary",
				line:     2,
				column:   1,
				reported: `x ? x : y`,
				suggested: `declare let x: 0n | 1n | undefined;
x ?? y;
`,
			},
		},
	},
	{
		name: "upstream invalid[277]",
		source: `
declare let x: 0n | 1n | undefined;
!x ? y : x;
      `,
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":false,\"boolean\":true,\"number\":true,\"string\":true}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:       "preferNullishOverTernary",
				line:     2,
				column:   1,
				reported: `!x ? y : x`,
				suggested: `declare let x: 0n | 1n | undefined;
x ?? y;
`,
			},
		},
	},
	{
		name: "upstream invalid[278]",
		source: `
declare let x: 1n | 2n | 3n | undefined;
x ? x : y;
      `,
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":false,\"boolean\":true,\"number\":true,\"string\":true}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:       "preferNullishOverTernary",
				line:     2,
				column:   1,
				reported: `x ? x : y`,
				suggested: `declare let x: 1n | 2n | 3n | undefined;
x ?? y;
`,
			},
		},
	},
	{
		name: "upstream invalid[279]",
		source: `
declare let x: 1n | 2n | 3n | undefined;
!x ? y : x;
      `,
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":false,\"boolean\":true,\"number\":true,\"string\":true}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:       "preferNullishOverTernary",
				line:     2,
				column:   1,
				reported: `!x ? y : x`,
				suggested: `declare let x: 1n | 2n | 3n | undefined;
x ?? y;
`,
			},
		},
	},
	{
		name: "upstream invalid[280]",
		source: `
declare let x: true | false | undefined;
x ? x : y;
      `,
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":false,\"number\":true,\"string\":true}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:       "preferNullishOverTernary",
				line:     2,
				column:   1,
				reported: `x ? x : y`,
				suggested: `declare let x: true | false | undefined;
x ?? y;
`,
			},
		},
	},
	{
		name: "upstream invalid[281]",
		source: `
declare let x: true | false | undefined;
!x ? y : x;
      `,
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":false,\"number\":true,\"string\":true}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:       "preferNullishOverTernary",
				line:     2,
				column:   1,
				reported: `!x ? y : x`,
				suggested: `declare let x: true | false | undefined;
x ?? y;
`,
			},
		},
	},
	{
		name: "upstream invalid[284]",
		source: `
declare let x: 0 | 1 | 0n | 1n | undefined;
x ? x : y;
      `,
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":false,\"boolean\":true,\"number\":false,\"string\":true}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:       "preferNullishOverTernary",
				line:     2,
				column:   1,
				reported: `x ? x : y`,
				suggested: `declare let x: 0 | 1 | 0n | 1n | undefined;
x ?? y;
`,
			},
		},
	},
	{
		name: "upstream invalid[285]",
		source: `
declare let x: 0 | 1 | 0n | 1n | undefined;
!x ? y : x;
      `,
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":false,\"boolean\":true,\"number\":false,\"string\":true}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:       "preferNullishOverTernary",
				line:     2,
				column:   1,
				reported: `!x ? y : x`,
				suggested: `declare let x: 0 | 1 | 0n | 1n | undefined;
x ?? y;
`,
			},
		},
	},
	{
		name: "upstream invalid[286]",
		source: `
declare let x: true | false | null | undefined;
x ? x : y;
      `,
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":false,\"number\":true,\"string\":true}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:       "preferNullishOverTernary",
				line:     2,
				column:   1,
				reported: `x ? x : y`,
				suggested: `declare let x: true | false | null | undefined;
x ?? y;
`,
			},
		},
	},
	{
		name: "upstream invalid[287]",
		source: `
declare let x: true | false | null | undefined;
!x ? y : x;
      `,
		optionsJson: "{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":false,\"number\":true,\"string\":true}}",
		findings: []preferNullishCoalescingReplayed{
			{
				id:       "preferNullishOverTernary",
				line:     2,
				column:   1,
				reported: `!x ? y : x`,
				suggested: `declare let x: true | false | null | undefined;
x ?? y;
`,
			},
		},
	},
}
