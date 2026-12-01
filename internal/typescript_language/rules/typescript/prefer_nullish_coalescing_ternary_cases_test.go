package typescript

// preferNullishCoalescingTernaryTestsOn is the options most of these cases run under.
const preferNullishCoalescingTernaryTestsOn = "{\"ignoreTernaryTests\":false}"

// preferNullishCoalescingTernaryRow is one ternary case reporting once, as preferNullishOverTernary.
func preferNullishCoalescingTernaryRow(
	name string,
	optionsJson string,
	source string,
	line int,
	column int,
	reported string,
	suggested string,
) preferNullishCoalescingReplayedCase {
	return preferNullishCoalescingReplayedCase{name: name, source: source, optionsJson: optionsJson,
		findings: []preferNullishCoalescingReplayed{{
			id:        "preferNullishOverTernary",
			line:      line,
			column:    column,
			reported:  reported,
			suggested: suggested,
		}}}
}

// preferNullishCoalescingTernaryCases are upstream's invalid cases that report from the ternary path, in
// upstream's order. invalid[8] to [95] compare their subject with null or undefined and declare nothing;
// from invalid[96] every source declares what it tests. The last three, invalid[342] to [344], come
// after the if-statement cases upstream.
//
// Each reports once, as preferNullishOverTernary, so a row is written as the arguments of
// preferNullishCoalescingTernaryRow: the case, its options, its source, then where the finding starts,
// the text it covers, and the whole file after its one suggestion.
var preferNullishCoalescingTernaryCases = []preferNullishCoalescingReplayedCase{
	preferNullishCoalescingTernaryRow("upstream invalid[8]", preferNullishCoalescingTernaryTestsOn,
		`x !== undefined && x !== null ? x : y;`,
		1, 1, `x !== undefined && x !== null ? x : y`,
		`x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[9]", preferNullishCoalescingTernaryTestsOn,
		`
x.z[1][this[this.o]]['3'][a.b.c] !== undefined &&
x.z[1][this[this.o]]['3'][a.b.c] !== null
  ? x.z[1][this[this.o]]['3'][a.b.c]
  : y;
      `,
		1, 1, `x.z[1][this[this.o]]['3'][a.b.c] !== undefined &&
x.z[1][this[this.o]]['3'][a.b.c] !== null
  ? x.z[1][this[this.o]]['3'][a.b.c]
  : y`,
		`x.z[1][this[this.o]]['3'][a.b.c] ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[10]", preferNullishCoalescingTernaryTestsOn,
		`x !== undefined && x !== null ? x : (z = y);`,
		1, 1, `x !== undefined && x !== null ? x : (z = y)`,
		`x ?? (z = y);
`),
	preferNullishCoalescingTernaryRow("upstream invalid[11]", preferNullishCoalescingTernaryTestsOn,
		`x !== null && x !== undefined ? x : y;`,
		1, 1, `x !== null && x !== undefined ? x : y`,
		`x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[12]", preferNullishCoalescingTernaryTestsOn,
		`
x.z[1][this[this.o]]['3'][a.b.c] !== null &&
x.z[1][this[this.o]]['3'][a.b.c] !== undefined
  ? x.z[1][this[this.o]]['3'][a.b.c]
  : y;
      `,
		1, 1, `x.z[1][this[this.o]]['3'][a.b.c] !== null &&
x.z[1][this[this.o]]['3'][a.b.c] !== undefined
  ? x.z[1][this[this.o]]['3'][a.b.c]
  : y`,
		`x.z[1][this[this.o]]['3'][a.b.c] ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[13]", preferNullishCoalescingTernaryTestsOn,
		`x !== null && x !== undefined ? x : (z = y);`,
		1, 1, `x !== null && x !== undefined ? x : (z = y)`,
		`x ?? (z = y);
`),
	preferNullishCoalescingTernaryRow("upstream invalid[14]", preferNullishCoalescingTernaryTestsOn,
		`x === undefined || x === null ? y : x;`,
		1, 1, `x === undefined || x === null ? y : x`,
		`x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[15]", preferNullishCoalescingTernaryTestsOn,
		`
x.z[1][this[this.o]]['3'][a.b.c] === undefined ||
x.z[1][this[this.o]]['3'][a.b.c] === null
  ? y
  : x.z[1][this[this.o]]['3'][a.b.c];
      `,
		1, 1, `x.z[1][this[this.o]]['3'][a.b.c] === undefined ||
x.z[1][this[this.o]]['3'][a.b.c] === null
  ? y
  : x.z[1][this[this.o]]['3'][a.b.c]`,
		`x.z[1][this[this.o]]['3'][a.b.c] ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[16]", preferNullishCoalescingTernaryTestsOn,
		`x === undefined || x === null ? (z = y) : x;`,
		1, 1, `x === undefined || x === null ? (z = y) : x`,
		`x ?? (z = y);
`),
	preferNullishCoalescingTernaryRow("upstream invalid[17]", preferNullishCoalescingTernaryTestsOn,
		`x === null || x === undefined ? y : x;`,
		1, 1, `x === null || x === undefined ? y : x`,
		`x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[18]", preferNullishCoalescingTernaryTestsOn,
		`
x.z[1][this[this.o]]['3'][a.b.c] === null ||
x.z[1][this[this.o]]['3'][a.b.c] === undefined
  ? y
  : x.z[1][this[this.o]]['3'][a.b.c];
      `,
		1, 1, `x.z[1][this[this.o]]['3'][a.b.c] === null ||
x.z[1][this[this.o]]['3'][a.b.c] === undefined
  ? y
  : x.z[1][this[this.o]]['3'][a.b.c]`,
		`x.z[1][this[this.o]]['3'][a.b.c] ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[19]", preferNullishCoalescingTernaryTestsOn,
		`x === null || x === undefined ? (z = y) : x;`,
		1, 1, `x === null || x === undefined ? (z = y) : x`,
		`x ?? (z = y);
`),
	preferNullishCoalescingTernaryRow("upstream invalid[20]", preferNullishCoalescingTernaryTestsOn,
		`undefined !== x && x !== null ? x : y;`,
		1, 1, `undefined !== x && x !== null ? x : y`,
		`x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[21]", preferNullishCoalescingTernaryTestsOn,
		`
undefined !== x.z[1][this[this.o]]['3'][a.b.c] &&
x.z[1][this[this.o]]['3'][a.b.c] !== null
  ? x.z[1][this[this.o]]['3'][a.b.c]
  : y;
      `,
		1, 1, `undefined !== x.z[1][this[this.o]]['3'][a.b.c] &&
x.z[1][this[this.o]]['3'][a.b.c] !== null
  ? x.z[1][this[this.o]]['3'][a.b.c]
  : y`,
		`x.z[1][this[this.o]]['3'][a.b.c] ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[22]", preferNullishCoalescingTernaryTestsOn,
		`undefined !== x && x !== null ? x : (z = y);`,
		1, 1, `undefined !== x && x !== null ? x : (z = y)`,
		`x ?? (z = y);
`),
	preferNullishCoalescingTernaryRow("upstream invalid[23]", preferNullishCoalescingTernaryTestsOn,
		`null !== x && x !== undefined ? x : y;`,
		1, 1, `null !== x && x !== undefined ? x : y`,
		`x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[24]", preferNullishCoalescingTernaryTestsOn,
		`
null !== x.z[1][this[this.o]]['3'][a.b.c] &&
x.z[1][this[this.o]]['3'][a.b.c] !== undefined
  ? x.z[1][this[this.o]]['3'][a.b.c]
  : y;
      `,
		1, 1, `null !== x.z[1][this[this.o]]['3'][a.b.c] &&
x.z[1][this[this.o]]['3'][a.b.c] !== undefined
  ? x.z[1][this[this.o]]['3'][a.b.c]
  : y`,
		`x.z[1][this[this.o]]['3'][a.b.c] ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[25]", preferNullishCoalescingTernaryTestsOn,
		`null !== x && x !== undefined ? x : (z = y);`,
		1, 1, `null !== x && x !== undefined ? x : (z = y)`,
		`x ?? (z = y);
`),
	preferNullishCoalescingTernaryRow("upstream invalid[26]", preferNullishCoalescingTernaryTestsOn,
		`undefined === x || x === null ? y : x;`,
		1, 1, `undefined === x || x === null ? y : x`,
		`x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[27]", preferNullishCoalescingTernaryTestsOn,
		`
undefined === x.z[1][this[this.o]]['3'][a.b.c] ||
x.z[1][this[this.o]]['3'][a.b.c] === null
  ? y
  : x.z[1][this[this.o]]['3'][a.b.c];
      `,
		1, 1, `undefined === x.z[1][this[this.o]]['3'][a.b.c] ||
x.z[1][this[this.o]]['3'][a.b.c] === null
  ? y
  : x.z[1][this[this.o]]['3'][a.b.c]`,
		`x.z[1][this[this.o]]['3'][a.b.c] ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[28]", preferNullishCoalescingTernaryTestsOn,
		`undefined === x || x === null ? (z = y) : x;`,
		1, 1, `undefined === x || x === null ? (z = y) : x`,
		`x ?? (z = y);
`),
	preferNullishCoalescingTernaryRow("upstream invalid[29]", preferNullishCoalescingTernaryTestsOn,
		`null === x || x === undefined ? y : x;`,
		1, 1, `null === x || x === undefined ? y : x`,
		`x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[30]", preferNullishCoalescingTernaryTestsOn,
		`
null === x.z[1][this[this.o]]['3'][a.b.c] ||
x.z[1][this[this.o]]['3'][a.b.c] === undefined
  ? y
  : x.z[1][this[this.o]]['3'][a.b.c];
      `,
		1, 1, `null === x.z[1][this[this.o]]['3'][a.b.c] ||
x.z[1][this[this.o]]['3'][a.b.c] === undefined
  ? y
  : x.z[1][this[this.o]]['3'][a.b.c]`,
		`x.z[1][this[this.o]]['3'][a.b.c] ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[31]", preferNullishCoalescingTernaryTestsOn,
		`null === x || x === undefined ? (z = y) : x;`,
		1, 1, `null === x || x === undefined ? (z = y) : x`,
		`x ?? (z = y);
`),
	preferNullishCoalescingTernaryRow("upstream invalid[32]", preferNullishCoalescingTernaryTestsOn,
		`x !== undefined && null !== x ? x : y;`,
		1, 1, `x !== undefined && null !== x ? x : y`,
		`x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[33]", preferNullishCoalescingTernaryTestsOn,
		`
x.z[1][this[this.o]]['3'][a.b.c] !== undefined &&
null !== x.z[1][this[this.o]]['3'][a.b.c]
  ? x.z[1][this[this.o]]['3'][a.b.c]
  : y;
      `,
		1, 1, `x.z[1][this[this.o]]['3'][a.b.c] !== undefined &&
null !== x.z[1][this[this.o]]['3'][a.b.c]
  ? x.z[1][this[this.o]]['3'][a.b.c]
  : y`,
		`x.z[1][this[this.o]]['3'][a.b.c] ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[34]", preferNullishCoalescingTernaryTestsOn,
		`x !== undefined && null !== x ? x : (z = y);`,
		1, 1, `x !== undefined && null !== x ? x : (z = y)`,
		`x ?? (z = y);
`),
	preferNullishCoalescingTernaryRow("upstream invalid[35]", preferNullishCoalescingTernaryTestsOn,
		`x !== null && undefined !== x ? x : y;`,
		1, 1, `x !== null && undefined !== x ? x : y`,
		`x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[36]", preferNullishCoalescingTernaryTestsOn,
		`
x.z[1][this[this.o]]['3'][a.b.c] !== null &&
undefined !== x.z[1][this[this.o]]['3'][a.b.c]
  ? x.z[1][this[this.o]]['3'][a.b.c]
  : y;
      `,
		1, 1, `x.z[1][this[this.o]]['3'][a.b.c] !== null &&
undefined !== x.z[1][this[this.o]]['3'][a.b.c]
  ? x.z[1][this[this.o]]['3'][a.b.c]
  : y`,
		`x.z[1][this[this.o]]['3'][a.b.c] ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[37]", preferNullishCoalescingTernaryTestsOn,
		`x !== null && undefined !== x ? x : (z = y);`,
		1, 1, `x !== null && undefined !== x ? x : (z = y)`,
		`x ?? (z = y);
`),
	preferNullishCoalescingTernaryRow("upstream invalid[38]", preferNullishCoalescingTernaryTestsOn,
		`x === undefined || null === x ? y : x;`,
		1, 1, `x === undefined || null === x ? y : x`,
		`x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[39]", preferNullishCoalescingTernaryTestsOn,
		`
x.z[1][this[this.o]]['3'][a.b.c] === undefined ||
null === x.z[1][this[this.o]]['3'][a.b.c]
  ? y
  : x.z[1][this[this.o]]['3'][a.b.c];
      `,
		1, 1, `x.z[1][this[this.o]]['3'][a.b.c] === undefined ||
null === x.z[1][this[this.o]]['3'][a.b.c]
  ? y
  : x.z[1][this[this.o]]['3'][a.b.c]`,
		`x.z[1][this[this.o]]['3'][a.b.c] ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[40]", preferNullishCoalescingTernaryTestsOn,
		`x === undefined || null === x ? (z = y) : x;`,
		1, 1, `x === undefined || null === x ? (z = y) : x`,
		`x ?? (z = y);
`),
	preferNullishCoalescingTernaryRow("upstream invalid[41]", preferNullishCoalescingTernaryTestsOn,
		`x === null || undefined === x ? y : x;`,
		1, 1, `x === null || undefined === x ? y : x`,
		`x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[42]", preferNullishCoalescingTernaryTestsOn,
		`
x.z[1][this[this.o]]['3'][a.b.c] === null ||
undefined === x.z[1][this[this.o]]['3'][a.b.c]
  ? y
  : x.z[1][this[this.o]]['3'][a.b.c];
      `,
		1, 1, `x.z[1][this[this.o]]['3'][a.b.c] === null ||
undefined === x.z[1][this[this.o]]['3'][a.b.c]
  ? y
  : x.z[1][this[this.o]]['3'][a.b.c]`,
		`x.z[1][this[this.o]]['3'][a.b.c] ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[43]", preferNullishCoalescingTernaryTestsOn,
		`x === null || undefined === x ? (z = y) : x;`,
		1, 1, `x === null || undefined === x ? (z = y) : x`,
		`x ?? (z = y);
`),
	preferNullishCoalescingTernaryRow("upstream invalid[44]", preferNullishCoalescingTernaryTestsOn,
		`undefined !== x && null !== x ? x : y;`,
		1, 1, `undefined !== x && null !== x ? x : y`,
		`x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[45]", preferNullishCoalescingTernaryTestsOn,
		`
undefined !== x.z[1][this[this.o]]['3'][a.b.c] &&
null !== x.z[1][this[this.o]]['3'][a.b.c]
  ? x.z[1][this[this.o]]['3'][a.b.c]
  : y;
      `,
		1, 1, `undefined !== x.z[1][this[this.o]]['3'][a.b.c] &&
null !== x.z[1][this[this.o]]['3'][a.b.c]
  ? x.z[1][this[this.o]]['3'][a.b.c]
  : y`,
		`x.z[1][this[this.o]]['3'][a.b.c] ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[46]", preferNullishCoalescingTernaryTestsOn,
		`undefined !== x && null !== x ? x : (z = y);`,
		1, 1, `undefined !== x && null !== x ? x : (z = y)`,
		`x ?? (z = y);
`),
	preferNullishCoalescingTernaryRow("upstream invalid[47]", preferNullishCoalescingTernaryTestsOn,
		`null !== x && undefined !== x ? x : y;`,
		1, 1, `null !== x && undefined !== x ? x : y`,
		`x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[48]", preferNullishCoalescingTernaryTestsOn,
		`
null !== x.z[1][this[this.o]]['3'][a.b.c] &&
undefined !== x.z[1][this[this.o]]['3'][a.b.c]
  ? x.z[1][this[this.o]]['3'][a.b.c]
  : y;
      `,
		1, 1, `null !== x.z[1][this[this.o]]['3'][a.b.c] &&
undefined !== x.z[1][this[this.o]]['3'][a.b.c]
  ? x.z[1][this[this.o]]['3'][a.b.c]
  : y`,
		`x.z[1][this[this.o]]['3'][a.b.c] ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[49]", preferNullishCoalescingTernaryTestsOn,
		`null !== x && undefined !== x ? x : (z = y);`,
		1, 1, `null !== x && undefined !== x ? x : (z = y)`,
		`x ?? (z = y);
`),
	preferNullishCoalescingTernaryRow("upstream invalid[50]", preferNullishCoalescingTernaryTestsOn,
		`undefined === x || null === x ? y : x;`,
		1, 1, `undefined === x || null === x ? y : x`,
		`x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[51]", preferNullishCoalescingTernaryTestsOn,
		`
undefined === x.z[1][this[this.o]]['3'][a.b.c] ||
null === x.z[1][this[this.o]]['3'][a.b.c]
  ? y
  : x.z[1][this[this.o]]['3'][a.b.c];
      `,
		1, 1, `undefined === x.z[1][this[this.o]]['3'][a.b.c] ||
null === x.z[1][this[this.o]]['3'][a.b.c]
  ? y
  : x.z[1][this[this.o]]['3'][a.b.c]`,
		`x.z[1][this[this.o]]['3'][a.b.c] ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[52]", preferNullishCoalescingTernaryTestsOn,
		`undefined === x || null === x ? (z = y) : x;`,
		1, 1, `undefined === x || null === x ? (z = y) : x`,
		`x ?? (z = y);
`),
	preferNullishCoalescingTernaryRow("upstream invalid[53]", preferNullishCoalescingTernaryTestsOn,
		`null === x || undefined === x ? y : x;`,
		1, 1, `null === x || undefined === x ? y : x`,
		`x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[54]", preferNullishCoalescingTernaryTestsOn,
		`
null === x.z[1][this[this.o]]['3'][a.b.c] ||
undefined === x.z[1][this[this.o]]['3'][a.b.c]
  ? y
  : x.z[1][this[this.o]]['3'][a.b.c];
      `,
		1, 1, `null === x.z[1][this[this.o]]['3'][a.b.c] ||
undefined === x.z[1][this[this.o]]['3'][a.b.c]
  ? y
  : x.z[1][this[this.o]]['3'][a.b.c]`,
		`x.z[1][this[this.o]]['3'][a.b.c] ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[55]", preferNullishCoalescingTernaryTestsOn,
		`null === x || undefined === x ? (z = y) : x;`,
		1, 1, `null === x || undefined === x ? (z = y) : x`,
		`x ?? (z = y);
`),
	preferNullishCoalescingTernaryRow("upstream invalid[56]", preferNullishCoalescingTernaryTestsOn,
		`x != undefined && x != null ? x : y;`,
		1, 1, `x != undefined && x != null ? x : y`,
		`x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[57]", preferNullishCoalescingTernaryTestsOn,
		`
x.z[1][this[this.o]]['3'][a.b.c] != undefined &&
x.z[1][this[this.o]]['3'][a.b.c] != null
  ? x.z[1][this[this.o]]['3'][a.b.c]
  : y;
      `,
		1, 1, `x.z[1][this[this.o]]['3'][a.b.c] != undefined &&
x.z[1][this[this.o]]['3'][a.b.c] != null
  ? x.z[1][this[this.o]]['3'][a.b.c]
  : y`,
		`x.z[1][this[this.o]]['3'][a.b.c] ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[58]", preferNullishCoalescingTernaryTestsOn,
		`x != undefined && x != null ? x : (z = y);`,
		1, 1, `x != undefined && x != null ? x : (z = y)`,
		`x ?? (z = y);
`),
	preferNullishCoalescingTernaryRow("upstream invalid[59]", preferNullishCoalescingTernaryTestsOn,
		`x == undefined || x == null ? y : x;`,
		1, 1, `x == undefined || x == null ? y : x`,
		`x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[60]", preferNullishCoalescingTernaryTestsOn,
		`
x.z[1][this[this.o]]['3'][a.b.c] == undefined ||
x.z[1][this[this.o]]['3'][a.b.c] == null
  ? y
  : x.z[1][this[this.o]]['3'][a.b.c];
      `,
		1, 1, `x.z[1][this[this.o]]['3'][a.b.c] == undefined ||
x.z[1][this[this.o]]['3'][a.b.c] == null
  ? y
  : x.z[1][this[this.o]]['3'][a.b.c]`,
		`x.z[1][this[this.o]]['3'][a.b.c] ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[61]", preferNullishCoalescingTernaryTestsOn,
		`x == undefined || x == null ? (z = y) : x;`,
		1, 1, `x == undefined || x == null ? (z = y) : x`,
		`x ?? (z = y);
`),
	preferNullishCoalescingTernaryRow("upstream invalid[62]", preferNullishCoalescingTernaryTestsOn,
		`x != undefined && x !== null ? x : y;`,
		1, 1, `x != undefined && x !== null ? x : y`,
		`x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[63]", preferNullishCoalescingTernaryTestsOn,
		`
x.z[1][this[this.o]]['3'][a.b.c] != undefined &&
x.z[1][this[this.o]]['3'][a.b.c] !== null
  ? x.z[1][this[this.o]]['3'][a.b.c]
  : y;
      `,
		1, 1, `x.z[1][this[this.o]]['3'][a.b.c] != undefined &&
x.z[1][this[this.o]]['3'][a.b.c] !== null
  ? x.z[1][this[this.o]]['3'][a.b.c]
  : y`,
		`x.z[1][this[this.o]]['3'][a.b.c] ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[64]", preferNullishCoalescingTernaryTestsOn,
		`x != undefined && x !== null ? x : (z = y);`,
		1, 1, `x != undefined && x !== null ? x : (z = y)`,
		`x ?? (z = y);
`),
	preferNullishCoalescingTernaryRow("upstream invalid[65]", preferNullishCoalescingTernaryTestsOn,
		`x == undefined || x === null ? y : x;`,
		1, 1, `x == undefined || x === null ? y : x`,
		`x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[66]", preferNullishCoalescingTernaryTestsOn,
		`
x.z[1][this[this.o]]['3'][a.b.c] == undefined ||
x.z[1][this[this.o]]['3'][a.b.c] === null
  ? y
  : x.z[1][this[this.o]]['3'][a.b.c];
      `,
		1, 1, `x.z[1][this[this.o]]['3'][a.b.c] == undefined ||
x.z[1][this[this.o]]['3'][a.b.c] === null
  ? y
  : x.z[1][this[this.o]]['3'][a.b.c]`,
		`x.z[1][this[this.o]]['3'][a.b.c] ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[67]", preferNullishCoalescingTernaryTestsOn,
		`x == undefined || x === null ? (z = y) : x;`,
		1, 1, `x == undefined || x === null ? (z = y) : x`,
		`x ?? (z = y);
`),
	preferNullishCoalescingTernaryRow("upstream invalid[68]", preferNullishCoalescingTernaryTestsOn,
		`x !== undefined && x != null ? x : y;`,
		1, 1, `x !== undefined && x != null ? x : y`,
		`x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[69]", preferNullishCoalescingTernaryTestsOn,
		`
x.z[1][this[this.o]]['3'][a.b.c] !== undefined &&
x.z[1][this[this.o]]['3'][a.b.c] != null
  ? x.z[1][this[this.o]]['3'][a.b.c]
  : y;
      `,
		1, 1, `x.z[1][this[this.o]]['3'][a.b.c] !== undefined &&
x.z[1][this[this.o]]['3'][a.b.c] != null
  ? x.z[1][this[this.o]]['3'][a.b.c]
  : y`,
		`x.z[1][this[this.o]]['3'][a.b.c] ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[70]", preferNullishCoalescingTernaryTestsOn,
		`x !== undefined && x != null ? x : (z = y);`,
		1, 1, `x !== undefined && x != null ? x : (z = y)`,
		`x ?? (z = y);
`),
	preferNullishCoalescingTernaryRow("upstream invalid[71]", preferNullishCoalescingTernaryTestsOn,
		`undefined != x ? x : y;`,
		1, 1, `undefined != x ? x : y`,
		`x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[72]", preferNullishCoalescingTernaryTestsOn,
		`
undefined != x.z[1][this[this.o]]['3'][a.b.c]
  ? x.z[1][this[this.o]]['3'][a.b.c]
  : y;
      `,
		1, 1, `undefined != x.z[1][this[this.o]]['3'][a.b.c]
  ? x.z[1][this[this.o]]['3'][a.b.c]
  : y`,
		`x.z[1][this[this.o]]['3'][a.b.c] ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[73]", preferNullishCoalescingTernaryTestsOn,
		`undefined != x ? x : (z = y);`,
		1, 1, `undefined != x ? x : (z = y)`,
		`x ?? (z = y);
`),
	preferNullishCoalescingTernaryRow("upstream invalid[74]", preferNullishCoalescingTernaryTestsOn,
		`null != x ? x : y;`,
		1, 1, `null != x ? x : y`,
		`x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[75]", preferNullishCoalescingTernaryTestsOn,
		`null != x.z[1][this[this.o]]['3'][a.b.c] ? x.z[1][this[this.o]]['3'][a.b.c] : y;`,
		1, 1, `null != x.z[1][this[this.o]]['3'][a.b.c] ? x.z[1][this[this.o]]['3'][a.b.c] : y`,
		`x.z[1][this[this.o]]['3'][a.b.c] ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[76]", preferNullishCoalescingTernaryTestsOn,
		`null != x ? x : (z = y);`,
		1, 1, `null != x ? x : (z = y)`,
		`x ?? (z = y);
`),
	preferNullishCoalescingTernaryRow("upstream invalid[77]", preferNullishCoalescingTernaryTestsOn,
		`undefined == x ? y : x;`,
		1, 1, `undefined == x ? y : x`,
		`x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[78]", preferNullishCoalescingTernaryTestsOn,
		`
undefined == x.z[1][this[this.o]]['3'][a.b.c]
  ? y
  : x.z[1][this[this.o]]['3'][a.b.c];
      `,
		1, 1, `undefined == x.z[1][this[this.o]]['3'][a.b.c]
  ? y
  : x.z[1][this[this.o]]['3'][a.b.c]`,
		`x.z[1][this[this.o]]['3'][a.b.c] ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[79]", preferNullishCoalescingTernaryTestsOn,
		`undefined == x ? (z = y) : x;`,
		1, 1, `undefined == x ? (z = y) : x`,
		`x ?? (z = y);
`),
	preferNullishCoalescingTernaryRow("upstream invalid[80]", preferNullishCoalescingTernaryTestsOn,
		`null == x ? y : x;`,
		1, 1, `null == x ? y : x`,
		`x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[81]", preferNullishCoalescingTernaryTestsOn,
		`null == x.z[1][this[this.o]]['3'][a.b.c] ? y : x.z[1][this[this.o]]['3'][a.b.c];`,
		1, 1, `null == x.z[1][this[this.o]]['3'][a.b.c] ? y : x.z[1][this[this.o]]['3'][a.b.c]`,
		`x.z[1][this[this.o]]['3'][a.b.c] ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[82]", preferNullishCoalescingTernaryTestsOn,
		`null == x ? (z = y) : x;`,
		1, 1, `null == x ? (z = y) : x`,
		`x ?? (z = y);
`),
	preferNullishCoalescingTernaryRow("upstream invalid[83]", preferNullishCoalescingTernaryTestsOn,
		`x != undefined ? x : y;`,
		1, 1, `x != undefined ? x : y`,
		`x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[84]", preferNullishCoalescingTernaryTestsOn,
		`
x.z[1][this[this.o]]['3'][a.b.c] != undefined
  ? x.z[1][this[this.o]]['3'][a.b.c]
  : y;
      `,
		1, 1, `x.z[1][this[this.o]]['3'][a.b.c] != undefined
  ? x.z[1][this[this.o]]['3'][a.b.c]
  : y`,
		`x.z[1][this[this.o]]['3'][a.b.c] ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[85]", preferNullishCoalescingTernaryTestsOn,
		`x != undefined ? x : (z = y);`,
		1, 1, `x != undefined ? x : (z = y)`,
		`x ?? (z = y);
`),
	preferNullishCoalescingTernaryRow("upstream invalid[86]", preferNullishCoalescingTernaryTestsOn,
		`x != null ? x : y;`,
		1, 1, `x != null ? x : y`,
		`x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[87]", preferNullishCoalescingTernaryTestsOn,
		`x.z[1][this[this.o]]['3'][a.b.c] != null ? x.z[1][this[this.o]]['3'][a.b.c] : y;`,
		1, 1, `x.z[1][this[this.o]]['3'][a.b.c] != null ? x.z[1][this[this.o]]['3'][a.b.c] : y`,
		`x.z[1][this[this.o]]['3'][a.b.c] ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[88]", preferNullishCoalescingTernaryTestsOn,
		`x != null ? x : (z = y);`,
		1, 1, `x != null ? x : (z = y)`,
		`x ?? (z = y);
`),
	preferNullishCoalescingTernaryRow("upstream invalid[89]", preferNullishCoalescingTernaryTestsOn,
		`x == undefined ? y : x;`,
		1, 1, `x == undefined ? y : x`,
		`x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[90]", preferNullishCoalescingTernaryTestsOn,
		`
x.z[1][this[this.o]]['3'][a.b.c] == undefined
  ? y
  : x.z[1][this[this.o]]['3'][a.b.c];
      `,
		1, 1, `x.z[1][this[this.o]]['3'][a.b.c] == undefined
  ? y
  : x.z[1][this[this.o]]['3'][a.b.c]`,
		`x.z[1][this[this.o]]['3'][a.b.c] ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[91]", preferNullishCoalescingTernaryTestsOn,
		`x == undefined ? (z = y) : x;`,
		1, 1, `x == undefined ? (z = y) : x`,
		`x ?? (z = y);
`),
	preferNullishCoalescingTernaryRow("upstream invalid[92]", preferNullishCoalescingTernaryTestsOn,
		`x == null ? y : x;`,
		1, 1, `x == null ? y : x`,
		`x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[93]", preferNullishCoalescingTernaryTestsOn,
		`x.z[1][this[this.o]]['3'][a.b.c] == null ? y : x.z[1][this[this.o]]['3'][a.b.c];`,
		1, 1, `x.z[1][this[this.o]]['3'][a.b.c] == null ? y : x.z[1][this[this.o]]['3'][a.b.c]`,
		`x.z[1][this[this.o]]['3'][a.b.c] ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[94]", preferNullishCoalescingTernaryTestsOn,
		`x == null ? (z = y) : x;`,
		1, 1, `x == null ? (z = y) : x`,
		`x ?? (z = y);
`),
	preferNullishCoalescingTernaryRow("upstream invalid[95]", preferNullishCoalescingTernaryTestsOn,
		`this != undefined ? this : y;`,
		1, 1, `this != undefined ? this : y`,
		`this ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[96]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: string | null | undefined;
x ? x : y;
      `,
		2, 1, `x ? x : y`,
		`declare let x: string | null | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[97]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: string | null | undefined;
!x ? y : x;
      `,
		2, 1, `!x ? y : x`,
		`declare let x: string | null | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[98]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: number | null | undefined;
x ? x : y;
      `,
		2, 1, `x ? x : y`,
		`declare let x: number | null | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[99]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: number | null | undefined;
!x ? y : x;
      `,
		2, 1, `!x ? y : x`,
		`declare let x: number | null | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[100]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: boolean | null | undefined;
x ? x : y;
      `,
		2, 1, `x ? x : y`,
		`declare let x: boolean | null | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[101]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: boolean | null | undefined;
!x ? y : x;
      `,
		2, 1, `!x ? y : x`,
		`declare let x: boolean | null | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[102]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: object | null | undefined;
x ? x : y;
      `,
		2, 1, `x ? x : y`,
		`declare let x: object | null | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[103]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: object | null | undefined;
!x ? y : x;
      `,
		2, 1, `!x ? y : x`,
		`declare let x: object | null | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[104]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n: string | null | undefined };
x.n ? x.n : y;
      `,
		2, 1, `x.n ? x.n : y`,
		`declare let x: { n: string | null | undefined };
x.n ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[105]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n: string | null | undefined };
!x.n ? y : x.n;
      `,
		2, 1, `!x.n ? y : x.n`,
		`declare let x: { n: string | null | undefined };
x.n ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[106]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n: number | null | undefined };
x.n ? x.n : y;
      `,
		2, 1, `x.n ? x.n : y`,
		`declare let x: { n: number | null | undefined };
x.n ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[107]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n: number | null | undefined };
!x.n ? y : x.n;
      `,
		2, 1, `!x.n ? y : x.n`,
		`declare let x: { n: number | null | undefined };
x.n ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[108]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n: boolean | null | undefined };
x.n ? x.n : y;
      `,
		2, 1, `x.n ? x.n : y`,
		`declare let x: { n: boolean | null | undefined };
x.n ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[109]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n: boolean | null | undefined };
!x.n ? y : x.n;
      `,
		2, 1, `!x.n ? y : x.n`,
		`declare let x: { n: boolean | null | undefined };
x.n ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[110]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n: object | null | undefined };
x.n ? x.n : y;
      `,
		2, 1, `x.n ? x.n : y`,
		`declare let x: { n: object | null | undefined };
x.n ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[111]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n: object | null | undefined };
!x.n ? y : x.n;
      `,
		2, 1, `!x.n ? y : x.n`,
		`declare let x: { n: object | null | undefined };
x.n ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[112]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string } };
x.n?.a ? x?.n?.a : y;
      `,
		2, 1, `x.n?.a ? x?.n?.a : y`,
		`declare let x: { n?: { a?: string } };
x.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[113]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string } };
x.n?.a ? x?.n.a : y;
      `,
		2, 1, `x.n?.a ? x?.n.a : y`,
		`declare let x: { n?: { a?: string } };
x.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[114]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string } };
x.n?.a ? x.n.a : y;
      `,
		2, 1, `x.n?.a ? x.n.a : y`,
		`declare let x: { n?: { a?: string } };
x.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[115]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string } };
x.n?.a !== undefined ? x?.n?.a : y;
      `,
		2, 1, `x.n?.a !== undefined ? x?.n?.a : y`,
		`declare let x: { n?: { a?: string } };
x.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[116]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string } };
x.n?.a !== undefined ? x?.n.a : y;
      `,
		2, 1, `x.n?.a !== undefined ? x?.n.a : y`,
		`declare let x: { n?: { a?: string } };
x.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[117]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string } };
x.n?.a !== undefined ? x.n.a : y;
      `,
		2, 1, `x.n?.a !== undefined ? x.n.a : y`,
		`declare let x: { n?: { a?: string } };
x.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[118]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string } };
x.n?.a != undefined ? x?.n?.a : y;
      `,
		2, 1, `x.n?.a != undefined ? x?.n?.a : y`,
		`declare let x: { n?: { a?: string } };
x.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[119]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string } };
x.n?.a != undefined ? x?.n.a : y;
      `,
		2, 1, `x.n?.a != undefined ? x?.n.a : y`,
		`declare let x: { n?: { a?: string } };
x.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[120]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string } };
x.n?.a != undefined ? x.n.a : y;
      `,
		2, 1, `x.n?.a != undefined ? x.n.a : y`,
		`declare let x: { n?: { a?: string } };
x.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[121]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string } };
x.n?.a != null ? x?.n?.a : y;
      `,
		2, 1, `x.n?.a != null ? x?.n?.a : y`,
		`declare let x: { n?: { a?: string } };
x.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[122]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string } };
x.n?.a != null ? x?.n.a : y;
      `,
		2, 1, `x.n?.a != null ? x?.n.a : y`,
		`declare let x: { n?: { a?: string } };
x.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[123]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string } };
x.n?.a != null ? x.n.a : y;
      `,
		2, 1, `x.n?.a != null ? x.n.a : y`,
		`declare let x: { n?: { a?: string } };
x.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[124]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string | null } };
x.n?.a !== undefined && x.n.a !== null ? x?.n?.a : y;
      `,
		2, 1, `x.n?.a !== undefined && x.n.a !== null ? x?.n?.a : y`,
		`declare let x: { n?: { a?: string | null } };
x.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[125]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string | null } };
x.n?.a !== undefined && x.n.a !== null ? x.n.a : y;
      `,
		2, 1, `x.n?.a !== undefined && x.n.a !== null ? x.n.a : y`,
		`declare let x: { n?: { a?: string | null } };
x.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[126]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string } };
x?.n?.a ? x?.n?.a : y;
      `,
		2, 1, `x?.n?.a ? x?.n?.a : y`,
		`declare let x: { n?: { a?: string } };
x?.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[127]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string } };
x?.n?.a ? x.n?.a : y;
      `,
		2, 1, `x?.n?.a ? x.n?.a : y`,
		`declare let x: { n?: { a?: string } };
x?.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[128]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string } };
x?.n?.a ? x?.n.a : y;
      `,
		2, 1, `x?.n?.a ? x?.n.a : y`,
		`declare let x: { n?: { a?: string } };
x?.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[129]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string } };
x?.n?.a ? x.n.a : y;
      `,
		2, 1, `x?.n?.a ? x.n.a : y`,
		`declare let x: { n?: { a?: string } };
x?.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[130]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string } };
x?.n?.a !== undefined ? x?.n?.a : y;
      `,
		2, 1, `x?.n?.a !== undefined ? x?.n?.a : y`,
		`declare let x: { n?: { a?: string } };
x?.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[131]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string } };
x?.n?.a !== undefined ? x.n?.a : y;
      `,
		2, 1, `x?.n?.a !== undefined ? x.n?.a : y`,
		`declare let x: { n?: { a?: string } };
x?.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[132]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string } };
x?.n?.a !== undefined ? x?.n.a : y;
      `,
		2, 1, `x?.n?.a !== undefined ? x?.n.a : y`,
		`declare let x: { n?: { a?: string } };
x?.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[133]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string } };
x?.n?.a !== undefined ? x.n.a : y;
      `,
		2, 1, `x?.n?.a !== undefined ? x.n.a : y`,
		`declare let x: { n?: { a?: string } };
x?.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[134]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string } };
x?.n?.a != undefined ? x?.n?.a : y;
      `,
		2, 1, `x?.n?.a != undefined ? x?.n?.a : y`,
		`declare let x: { n?: { a?: string } };
x?.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[135]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string } };
x?.n?.a != undefined ? x.n?.a : y;
      `,
		2, 1, `x?.n?.a != undefined ? x.n?.a : y`,
		`declare let x: { n?: { a?: string } };
x?.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[136]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string } };
x?.n?.a != undefined ? x?.n.a : y;
      `,
		2, 1, `x?.n?.a != undefined ? x?.n.a : y`,
		`declare let x: { n?: { a?: string } };
x?.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[137]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string } };
x?.n?.a != undefined ? x.n.a : y;
      `,
		2, 1, `x?.n?.a != undefined ? x.n.a : y`,
		`declare let x: { n?: { a?: string } };
x?.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[138]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string } };
x?.n?.a != null ? x?.n?.a : y;
      `,
		2, 1, `x?.n?.a != null ? x?.n?.a : y`,
		`declare let x: { n?: { a?: string } };
x?.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[139]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string } };
x?.n?.a != null ? x.n?.a : y;
      `,
		2, 1, `x?.n?.a != null ? x.n?.a : y`,
		`declare let x: { n?: { a?: string } };
x?.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[140]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string } };
x?.n?.a != null ? x?.n.a : y;
      `,
		2, 1, `x?.n?.a != null ? x?.n.a : y`,
		`declare let x: { n?: { a?: string } };
x?.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[141]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string } };
x?.n?.a != null ? x.n.a : y;
      `,
		2, 1, `x?.n?.a != null ? x.n.a : y`,
		`declare let x: { n?: { a?: string } };
x?.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[142]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string | null } };
x?.n?.a !== undefined && x.n.a !== null ? x?.n?.a : y;
      `,
		2, 1, `x?.n?.a !== undefined && x.n.a !== null ? x?.n?.a : y`,
		`declare let x: { n?: { a?: string | null } };
x?.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[143]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string | null } };
x?.n?.a !== undefined && x.n.a !== null ? x.n?.a : y;
      `,
		2, 1, `x?.n?.a !== undefined && x.n.a !== null ? x.n?.a : y`,
		`declare let x: { n?: { a?: string | null } };
x?.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[144]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string | null } };
x?.n?.a !== undefined && x.n.a !== null ? x?.n.a : y;
      `,
		2, 1, `x?.n?.a !== undefined && x.n.a !== null ? x?.n.a : y`,
		`declare let x: { n?: { a?: string | null } };
x?.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[145]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string | null } };
x?.n?.a !== undefined && x.n.a !== null ? x.n.a : y;
      `,
		2, 1, `x?.n?.a !== undefined && x.n.a !== null ? x.n.a : y`,
		`declare let x: { n?: { a?: string | null } };
x?.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[146]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string | null } };
x?.n?.a ? x?.n?.a : y;
      `,
		2, 1, `x?.n?.a ? x?.n?.a : y`,
		`declare let x: { n?: { a?: string | null } };
x?.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[147]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string | null } };
x?.n?.a ? x.n?.a : y;
      `,
		2, 1, `x?.n?.a ? x.n?.a : y`,
		`declare let x: { n?: { a?: string | null } };
x?.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[148]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string | null } };
x?.n?.a ? x?.n.a : y;
      `,
		2, 1, `x?.n?.a ? x?.n.a : y`,
		`declare let x: { n?: { a?: string | null } };
x?.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[149]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string | null } };
x?.n?.a ? x.n.a : y;
      `,
		2, 1, `x?.n?.a ? x.n.a : y`,
		`declare let x: { n?: { a?: string | null } };
x?.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[150]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string | null } };
x.n?.a ? x?.n?.a : y;
      `,
		2, 1, `x.n?.a ? x?.n?.a : y`,
		`declare let x: { n?: { a?: string | null } };
x.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[151]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string | null } };
x.n?.a ? x.n?.a : y;
      `,
		2, 1, `x.n?.a ? x.n?.a : y`,
		`declare let x: { n?: { a?: string | null } };
x.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[152]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string | null } };
x.n?.a ? x?.n.a : y;
      `,
		2, 1, `x.n?.a ? x?.n.a : y`,
		`declare let x: { n?: { a?: string | null } };
x.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[153]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string | null } };
x.n?.a ? x.n.a : y;
      `,
		2, 1, `x.n?.a ? x.n.a : y`,
		`declare let x: { n?: { a?: string | null } };
x.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[154]", preferNullishCoalescingTernaryTestsOn,
		`
declare let x: { n?: { a?: string | null } };
x.n?.a ? (x?.n).a : y;
      `,
		2, 1, `x.n?.a ? (x?.n).a : y`,
		`declare let x: { n?: { a?: string | null } };
x.n?.a ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[232]",
		"{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":true}}",
		`
declare let x: string | undefined;
x ? x : y;
      `,
		2, 1, `x ? x : y`,
		`declare let x: string | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[233]",
		"{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"string\":true}}",
		`
declare let x: number | undefined;
x ? x : y;
      `,
		2, 1, `x ? x : y`,
		`declare let x: number | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[234]",
		"{\"ignorePrimitives\":{\"bigint\":true,\"number\":true,\"string\":true}}",
		`
declare let x: boolean | undefined;
x ? x : y;
      `,
		2, 1, `x ? x : y`,
		`declare let x: boolean | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[235]",
		"{\"ignorePrimitives\":{\"boolean\":true,\"number\":true,\"string\":true}}",
		`
declare let x: bigint | undefined;
x ? x : y;
      `,
		2, 1, `x ? x : y`,
		`declare let x: bigint | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[241]",
		"{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":true,\"string\":false}}",
		`
declare let x: '' | undefined;
x ? x : y;
      `,
		2, 1, `x ? x : y`,
		`declare let x: '' | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[242]",
		"{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":true,\"string\":false}}",
		"\ndeclare let x: `` | undefined;\nx ? x : y;\n      ",
		2, 1, `x ? x : y`,
		"declare let x: `` | undefined;\nx ?? y;\n"),
	preferNullishCoalescingTernaryRow("upstream invalid[243]",
		"{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":false,\"string\":true}}",
		`
declare let x: 0 | undefined;
x ? x : y;
      `,
		2, 1, `x ? x : y`,
		`declare let x: 0 | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[244]",
		"{\"ignorePrimitives\":{\"bigint\":false,\"boolean\":true,\"number\":true,\"string\":true}}",
		`
declare let x: 0n | undefined;
x ? x : y;
      `,
		2, 1, `x ? x : y`,
		`declare let x: 0n | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[245]",
		"{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":false,\"number\":true,\"string\":true}}",
		`
declare let x: false | undefined;
x ? x : y;
      `,
		2, 1, `x ? x : y`,
		`declare let x: false | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[251]",
		"{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":true,\"string\":false}}",
		`
declare let x: 'a' | undefined;
x ? x : y;
      `,
		2, 1, `x ? x : y`,
		`declare let x: 'a' | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[252]",
		"{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":true,\"string\":false}}",
		`
declare let x: 'a' | undefined;
!x ? y : x;
      `,
		2, 1, `!x ? y : x`,
		`declare let x: 'a' | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[253]",
		"{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":true,\"string\":false}}",
		"\ndeclare let x: `hello${'string'}` | undefined;\nx ? x : y;\n      ",
		2, 1, `x ? x : y`,
		"declare let x: `hello${'string'}` | undefined;\nx ?? y;\n"),
	preferNullishCoalescingTernaryRow("upstream invalid[254]",
		"{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":true,\"string\":false}}",
		"\ndeclare let x: `hello${'string'}` | undefined;\n!x ? y : x;\n      ",
		2, 1, `!x ? y : x`,
		"declare let x: `hello${'string'}` | undefined;\nx ?? y;\n"),
	preferNullishCoalescingTernaryRow("upstream invalid[255]",
		"{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":false,\"string\":true}}",
		`
declare let x: 1 | undefined;
x ? x : y;
      `,
		2, 1, `x ? x : y`,
		`declare let x: 1 | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[256]",
		"{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":false,\"string\":true}}",
		`
declare let x: 1 | undefined;
!x ? y : x;
      `,
		2, 1, `!x ? y : x`,
		`declare let x: 1 | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[257]",
		"{\"ignorePrimitives\":{\"bigint\":false,\"boolean\":true,\"number\":true,\"string\":true}}",
		`
declare let x: 1n | undefined;
x ? x : y;
      `,
		2, 1, `x ? x : y`,
		`declare let x: 1n | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[258]",
		"{\"ignorePrimitives\":{\"bigint\":false,\"boolean\":true,\"number\":true,\"string\":true}}",
		`
declare let x: 1n | undefined;
!x ? y : x;
      `,
		2, 1, `!x ? y : x`,
		`declare let x: 1n | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[259]",
		"{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":false,\"number\":true,\"string\":true}}",
		`
declare let x: true | undefined;
x ? x : y;
      `,
		2, 1, `x ? x : y`,
		`declare let x: true | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[260]",
		"{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":false,\"number\":true,\"string\":true}}",
		`
declare let x: true | undefined;
!x ? y : x;
      `,
		2, 1, `!x ? y : x`,
		`declare let x: true | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[268]",
		"{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":true,\"string\":false}}",
		`
declare let x: 'a' | 'b' | undefined;
x ? x : y;
      `,
		2, 1, `x ? x : y`,
		`declare let x: 'a' | 'b' | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[269]",
		"{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":true,\"string\":false}}",
		`
declare let x: 'a' | 'b' | undefined;
!x ? y : x;
      `,
		2, 1, `!x ? y : x`,
		`declare let x: 'a' | 'b' | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[270]",
		"{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":true,\"string\":false}}",
		"\ndeclare let x: 'a' | `b` | undefined;\nx ? x : y;\n      ",
		2, 1, `x ? x : y`,
		"declare let x: 'a' | `b` | undefined;\nx ?? y;\n"),
	preferNullishCoalescingTernaryRow("upstream invalid[271]",
		"{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":true,\"string\":false}}",
		"\ndeclare let x: 'a' | `b` | undefined;\n!x ? y : x;\n      ",
		2, 1, `!x ? y : x`,
		"declare let x: 'a' | `b` | undefined;\nx ?? y;\n"),
	preferNullishCoalescingTernaryRow("upstream invalid[272]",
		"{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":false,\"string\":true}}",
		`
declare let x: 0 | 1 | undefined;
x ? x : y;
      `,
		2, 1, `x ? x : y`,
		`declare let x: 0 | 1 | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[273]",
		"{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":false,\"string\":true}}",
		`
declare let x: 0 | 1 | undefined;
!x ? y : x;
      `,
		2, 1, `!x ? y : x`,
		`declare let x: 0 | 1 | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[274]",
		"{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":false,\"string\":true}}",
		`
declare let x: 1 | 2 | 3 | undefined;
x ? x : y;
      `,
		2, 1, `x ? x : y`,
		`declare let x: 1 | 2 | 3 | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[275]",
		"{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":true,\"number\":false,\"string\":true}}",
		`
declare let x: 1 | 2 | 3 | undefined;
!x ? y : x;
      `,
		2, 1, `!x ? y : x`,
		`declare let x: 1 | 2 | 3 | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[276]",
		"{\"ignorePrimitives\":{\"bigint\":false,\"boolean\":true,\"number\":true,\"string\":true}}",
		`
declare let x: 0n | 1n | undefined;
x ? x : y;
      `,
		2, 1, `x ? x : y`,
		`declare let x: 0n | 1n | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[277]",
		"{\"ignorePrimitives\":{\"bigint\":false,\"boolean\":true,\"number\":true,\"string\":true}}",
		`
declare let x: 0n | 1n | undefined;
!x ? y : x;
      `,
		2, 1, `!x ? y : x`,
		`declare let x: 0n | 1n | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[278]",
		"{\"ignorePrimitives\":{\"bigint\":false,\"boolean\":true,\"number\":true,\"string\":true}}",
		`
declare let x: 1n | 2n | 3n | undefined;
x ? x : y;
      `,
		2, 1, `x ? x : y`,
		`declare let x: 1n | 2n | 3n | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[279]",
		"{\"ignorePrimitives\":{\"bigint\":false,\"boolean\":true,\"number\":true,\"string\":true}}",
		`
declare let x: 1n | 2n | 3n | undefined;
!x ? y : x;
      `,
		2, 1, `!x ? y : x`,
		`declare let x: 1n | 2n | 3n | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[280]",
		"{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":false,\"number\":true,\"string\":true}}",
		`
declare let x: true | false | undefined;
x ? x : y;
      `,
		2, 1, `x ? x : y`,
		`declare let x: true | false | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[281]",
		"{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":false,\"number\":true,\"string\":true}}",
		`
declare let x: true | false | undefined;
!x ? y : x;
      `,
		2, 1, `!x ? y : x`,
		`declare let x: true | false | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[284]",
		"{\"ignorePrimitives\":{\"bigint\":false,\"boolean\":true,\"number\":false,\"string\":true}}",
		`
declare let x: 0 | 1 | 0n | 1n | undefined;
x ? x : y;
      `,
		2, 1, `x ? x : y`,
		`declare let x: 0 | 1 | 0n | 1n | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[285]",
		"{\"ignorePrimitives\":{\"bigint\":false,\"boolean\":true,\"number\":false,\"string\":true}}",
		`
declare let x: 0 | 1 | 0n | 1n | undefined;
!x ? y : x;
      `,
		2, 1, `!x ? y : x`,
		`declare let x: 0 | 1 | 0n | 1n | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[286]",
		"{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":false,\"number\":true,\"string\":true}}",
		`
declare let x: true | false | null | undefined;
x ? x : y;
      `,
		2, 1, `x ? x : y`,
		`declare let x: true | false | null | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[287]",
		"{\"ignorePrimitives\":{\"bigint\":true,\"boolean\":false,\"number\":true,\"string\":true}}",
		`
declare let x: true | false | null | undefined;
!x ? y : x;
      `,
		2, 1, `!x ? y : x`,
		`declare let x: true | false | null | undefined;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[303]", "{\"ignoreBooleanCoercion\":true}",
		`
let a: string | true | undefined;
let b: string | boolean | undefined;

const x = Boolean(a ? a : b);
      `,
		4, 19, `a ? a : b`,
		`let a: string | true | undefined;
let b: string | boolean | undefined;

const x = Boolean(a ?? b);
`),
	preferNullishCoalescingTernaryRow("upstream invalid[304]", "{\"ignoreBooleanCoercion\":true}",
		`
let a: string | boolean | undefined;
let b: string | boolean | undefined;

const test = Boolean(!a ? b : a);
      `,
		4, 22, `!a ? b : a`,
		`let a: string | boolean | undefined;
let b: string | boolean | undefined;

const test = Boolean(a ?? b);
`),
	preferNullishCoalescingTernaryRow("upstream invalid[308]", preferNullishCoalescingTernaryTestsOn,
		`
interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBox: Box | undefined;

defaultBox ? defaultBox : getFallbackBox();
      `,
		7, 1, `defaultBox ? defaultBox : getFallbackBox()`,
		`interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBox: Box | undefined;

defaultBox ?? getFallbackBox();
`),
	preferNullishCoalescingTernaryRow("upstream invalid[309]", preferNullishCoalescingTernaryTestsOn,
		`
interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBoxOptional: { a?: { b?: Box | undefined } };

defaultBoxOptional.a?.b != null ? defaultBoxOptional.a?.b : getFallbackBox();
      `,
		7, 1, `defaultBoxOptional.a?.b != null ? defaultBoxOptional.a?.b : getFallbackBox()`,
		`interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBoxOptional: { a?: { b?: Box | undefined } };

defaultBoxOptional.a?.b ?? getFallbackBox();
`),
	preferNullishCoalescingTernaryRow("upstream invalid[312]", preferNullishCoalescingTernaryTestsOn,
		`
interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBoxOptional: { a?: { b?: Box | undefined } };

defaultBoxOptional.a?.b != null ? defaultBoxOptional.a.b : getFallbackBox();
      `,
		7, 1, `defaultBoxOptional.a?.b != null ? defaultBoxOptional.a.b : getFallbackBox()`,
		`interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBoxOptional: { a?: { b?: Box | undefined } };

defaultBoxOptional.a?.b ?? getFallbackBox();
`),
	preferNullishCoalescingTernaryRow("upstream invalid[313]", preferNullishCoalescingTernaryTestsOn,
		`
interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBoxOptional: { a?: { b?: Box | undefined } };

defaultBoxOptional.a?.b ? defaultBoxOptional.a?.b : getFallbackBox();
      `,
		7, 1, `defaultBoxOptional.a?.b ? defaultBoxOptional.a?.b : getFallbackBox()`,
		`interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBoxOptional: { a?: { b?: Box | undefined } };

defaultBoxOptional.a?.b ?? getFallbackBox();
`),
	preferNullishCoalescingTernaryRow("upstream invalid[314]", preferNullishCoalescingTernaryTestsOn,
		`
interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBoxOptional: { a?: { b?: Box | undefined } };

defaultBoxOptional.a?.b ? defaultBoxOptional.a.b : getFallbackBox();
      `,
		7, 1, `defaultBoxOptional.a?.b ? defaultBoxOptional.a.b : getFallbackBox()`,
		`interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBoxOptional: { a?: { b?: Box | undefined } };

defaultBoxOptional.a?.b ?? getFallbackBox();
`),
	preferNullishCoalescingTernaryRow("upstream invalid[315]", preferNullishCoalescingTernaryTestsOn,
		`
interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBoxOptional: { a?: { b?: Box | undefined } };

defaultBoxOptional.a?.b !== undefined
  ? defaultBoxOptional.a?.b
  : getFallbackBox();
      `,
		7, 1, `defaultBoxOptional.a?.b !== undefined
  ? defaultBoxOptional.a?.b
  : getFallbackBox()`,
		`interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBoxOptional: { a?: { b?: Box | undefined } };

defaultBoxOptional.a?.b ?? getFallbackBox();
`),
	preferNullishCoalescingTernaryRow("upstream invalid[316]", preferNullishCoalescingTernaryTestsOn,
		`
interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBoxOptional: { a?: { b?: Box | undefined } };

defaultBoxOptional.a?.b !== undefined
  ? defaultBoxOptional.a.b
  : getFallbackBox();
      `,
		7, 1, `defaultBoxOptional.a?.b !== undefined
  ? defaultBoxOptional.a.b
  : getFallbackBox()`,
		`interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBoxOptional: { a?: { b?: Box | undefined } };

defaultBoxOptional.a?.b ?? getFallbackBox();
`),
	preferNullishCoalescingTernaryRow("upstream invalid[317]", preferNullishCoalescingTernaryTestsOn,
		`
interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBoxOptional: { a?: { b?: Box | undefined } };

defaultBoxOptional.a?.b !== undefined && defaultBoxOptional.a?.b !== null
  ? defaultBoxOptional.a?.b
  : getFallbackBox();
      `,
		7, 1, `defaultBoxOptional.a?.b !== undefined && defaultBoxOptional.a?.b !== null
  ? defaultBoxOptional.a?.b
  : getFallbackBox()`,
		`interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBoxOptional: { a?: { b?: Box | undefined } };

defaultBoxOptional.a?.b ?? getFallbackBox();
`),
	preferNullishCoalescingTernaryRow("upstream invalid[318]", preferNullishCoalescingTernaryTestsOn,
		`
interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBoxOptional: { a?: { b?: Box | undefined } };

defaultBoxOptional.a?.b !== undefined && defaultBoxOptional.a?.b !== null
  ? defaultBoxOptional.a.b
  : getFallbackBox();
      `,
		7, 1, `defaultBoxOptional.a?.b !== undefined && defaultBoxOptional.a?.b !== null
  ? defaultBoxOptional.a.b
  : getFallbackBox()`,
		`interface Box {
  value: string;
}
declare function getFallbackBox(): Box;
declare const defaultBoxOptional: { a?: { b?: Box | undefined } };

defaultBoxOptional.a?.b ?? getFallbackBox();
`),
	preferNullishCoalescingTernaryRow("upstream invalid[319]", "",
		`
declare let x: unknown;
declare let y: number;
!x ? y : x;
      `,
		3, 1, `!x ? y : x`,
		`declare let x: unknown;
declare let y: number;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[320]", "",
		`
declare let x: unknown;
declare let y: number;
x ? x : y;
      `,
		3, 1, `x ? x : y`,
		`declare let x: unknown;
declare let y: number;
x ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[321]", "",
		`
declare let x: { n: unknown };
!x.n ? y : x.n;
      `,
		2, 1, `!x.n ? y : x.n`,
		`declare let x: { n: unknown };
x.n ?? y;
`),
	preferNullishCoalescingTernaryRow("upstream invalid[322]", "",
		`
declare let x: { a: string } | null;

x?.['a'] != null ? x['a'] : 'foo';
      `,
		3, 1, `x?.['a'] != null ? x['a'] : 'foo'`,
		`declare let x: { a: string } | null;

x?.['a'] ?? 'foo';
`),
	preferNullishCoalescingTernaryRow("upstream invalid[323]", "",
		`
declare let x: { a: string } | null;

x?.['a'] != null ? x.a : 'foo';
      `,
		3, 1, `x?.['a'] != null ? x.a : 'foo'`,
		`declare let x: { a: string } | null;

x?.['a'] ?? 'foo';
`),
	preferNullishCoalescingTernaryRow("upstream invalid[324]", "",
		`
declare let x: { a: string } | null;

x?.a != null ? x['a'] : 'foo';
      `,
		3, 1, `x?.a != null ? x['a'] : 'foo'`,
		`declare let x: { a: string } | null;

x?.a ?? 'foo';
`),
	preferNullishCoalescingTernaryRow("upstream invalid[325]", "",
		`
const a = 'b';
declare let x: { a: string; b: string } | null;

x?.[a] != null ? x[a] : 'foo';
      `,
		4, 1, `x?.[a] != null ? x[a] : 'foo'`,
		`const a = 'b';
declare let x: { a: string; b: string } | null;

x?.[a] ?? 'foo';
`),
	preferNullishCoalescingTernaryRow("upstream invalid[342]", "",
		`
let a: string | undefined;
let b: { message: string } | undefined;

const foo = a ? a : b ? 1 : 2;
      `,
		4, 13, `a ? a : b ? 1 : 2`,
		`let a: string | undefined;
let b: { message: string } | undefined;

const foo = a ?? (b ? 1 : 2);
`),
	preferNullishCoalescingTernaryRow("upstream invalid[343]", "",
		`
let a: string | undefined;
let b: { message: string } | undefined;

const foo = a ? a : (b ? 1 : 2);
      `,
		4, 13, `a ? a : (b ? 1 : 2)`,
		`let a: string | undefined;
let b: { message: string } | undefined;

const foo = a ?? (b ? 1 : 2);
`),
	preferNullishCoalescingTernaryRow("upstream invalid[344]", "",
		`
declare const c: string | null;
c !== null ? c : c ? 1 : 2;
      `,
		2, 1, `c !== null ? c : c ? 1 : 2`,
		`declare const c: string | null;
c ?? (c ? 1 : 2);
`),
}
