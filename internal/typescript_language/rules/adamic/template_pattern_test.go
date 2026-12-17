package adamic

import (
	"strings"
	"testing"
)

// The templates the decider's rows judge against, as the checker splits each into its texts.
var (
	numberTemplate       = []string{"", ""}
	pairTemplate         = []string{"", "-", ""}
	barTemplate          = []string{"", "|", ""}
	versionTemplate      = []string{"v", ""}
	pixelTemplate        = []string{"", "px"}
	stampTemplate        = []string{"", "-", "-", " ", ":", ":", ""}
	digitTextTemplate    = []string{"", "x2"}
	sideBySideTemplate   = []string{"", "", ""}
	stampPatternFraction = `^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}(\.\d+)?$`
	// elevenOptionalDigits has 2^11 shapes, past patternShapeLimit.
	elevenOptionalDigits = "^" + strings.Repeat(`(?:\d)?`, 11) + "$"
)

// TestTemplatePatternProvesWhatTscReads: every string each pattern matches is one tsc takes as the template, so
// each decides clean. The edge strings beside them were probed against tsc 7.1.1: `007`, `-5`, `5.` and `.5` are
// `${number}`, and 308 digits are while 309 nines are Infinity.
func TestTemplatePatternProvesWhatTscReads(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		pattern string
		flags   string
		texts   []string
	}{
		"a timestamp with an optional fraction": {stampPatternFraction, "", stampTemplate},
		"a timestamp without one":               {`^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$`, "", stampTemplate},
		"leading zeros written out":             {`^007$`, "", numberTemplate},
		"leading zeros a count allows":          {`^\d{3}$`, "", numberTemplate},
		"a count up to the finite limit":        {`^\d{1,308}$`, "", numberTemplate},
		"a sign":                                {`^-?\d{1,3}$`, "", numberTemplate},
		"a plus sign":                           {`^\+\d{1,3}$`, "", numberTemplate},
		"a fraction":                            {`^\d{1,3}\.\d+$`, "", numberTemplate},
		"a point with no fraction":              {`^\d{1,3}\.$`, "", numberTemplate},
		"a fraction with no integer":            {`^\.\d+$`, "", numberTemplate},
		"a start text":                          {`^v\d{1,3}$`, "", versionTemplate},
		"an end text":                           {`^\d{1,4}px$`, "", pixelTemplate},
		"a pair":                                {`^\d{2}-\d{2}$`, "", pairTemplate},
		"an optional fraction before a text":    {`^\d{2}(\.\d+)?-\d{2}$`, "", pairTemplate},
		"an optional group of digits":           {`^(?:\d{2})?\d{2}$`, "", numberTemplate},
		"a digit class":                         {`^[0-9]{4}$`, "", numberTemplate},
		"a digit class of ranges and digits":    {`^[0-59\d]\d$`, "", numberTemplate},
		"under u":                               {`^\d{4}$`, "u", numberTemplate},
		"under v":                               {`^\d{4}$`, "v", numberTemplate},
		"an escaped slash in a start text":      {`^v\/\d{1,3}$`, "", []string{"v/", ""}},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			if reason := templatePatternRefusal(row.pattern, row.flags, row.texts); reason != "" {
				test.Errorf("refused /%s/%s: %s", row.pattern, row.flags, reason)
			}
		})
	}
}

// TestTemplatePatternRefusesWhatItCanNotProve: each pattern either matches a string tsc doesn't take as the
// template, or holds what the decider doesn't model, and the refusal names which. The strings named were probed
// against tsc 7.1.1: `-1-2` and `1234` aren't `${number}-${number}`, nor is `12-34-56`, and 309 nines aren't
// `${number}`.
func TestTemplatePatternRefusesWhatItCanNotProve(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		pattern string
		flags   string
		texts   []string
		says    string
	}{
		"the flag g":          {`^\d{4}$`, "g", numberTemplate, "the flag `g` makes `test` stateful"},
		"the flag y":          {`^\d{4}$`, "y", numberTemplate, "the flag `y` makes `test` stateful"},
		"the flag m":          {`^\d{4}$`, "m", numberTemplate, "the flag `m` lets `^` and `$` meet"},
		"the flag i":          {`^\d{4}$`, "i", numberTemplate, "the flag `i` is one the decider doesn't"},
		"the flag u beside g": {`^\d{4}$`, "ug", numberTemplate, "the flag `g`"},
		"an unanchored start": {`\d{4}$`, "", numberTemplate, "isn't anchored at its start"},
		"an unanchored end":   {`^\d{4}`, "", numberTemplate, "isn't anchored at its end"},
		"an escaped end":      {`^\d{4}\$`, "", numberTemplate, "isn't anchored at its end"},
		"an alternation":      {`^(\d{4}|\d{2})$`, "", numberTemplate, "an alternation"},
		// `^\d{2}` or `\d{2}$`, so `12abc` passes, though read as text the pattern is the template's shape.
		"an alternation at the top":     {`^\d{2}|\d{2}$`, "", barTemplate, "an alternation"},
		"a lookahead":                   {`^(?=\d)\d{2}$`, "", numberTemplate, "a lookaround"},
		"a backreference":               {`^(\d)\1$`, "", numberTemplate, "a backreference"},
		"a dot":                         {`^\d.\d$`, "", numberTemplate, "`.`"},
		"a word class for a number":     {`^\w+$`, "", numberTemplate, "the escape `\\w`"},
		"a negated digit escape":        {`^\D$`, "", numberTemplate, "the escape `\\D`"},
		"a letter class":                {`^[a-z]$`, "", numberTemplate, "more than digits"},
		"a negated class":               {`^[^0-9]$`, "", numberTemplate, "a negated character class"},
		"a lazy count":                  {`^\d+?$`, "", numberTemplate, "a lazy count"},
		"a counted literal":             {`^\d-+\d$`, "", pairTemplate, "repeats a literal character"},
		"a counted group":               {`^(\d{2})+$`, "", numberTemplate, "repeats a group"},
		"a character outside ASCII":     {"^\\d{2}\u00e9$", "", numberTemplate, "outside printable ASCII"},
		"a plus count past the limit":   {`^\d+$`, "", numberTemplate, "more than 308 digits"},
		"a count past the limit":        {`^\d{1,309}$`, "", numberTemplate, "more than 308 digits"},
		"a sign before a pair":          {`^-?\d{1,3}-\d{1,3}$`, "", pairTemplate, "`${number}` placeholder empty"},
		"an optional delimiter":         {`^\d{2}-?\d{2}$`, "", pairTemplate, "lack the template's text '-'"},
		"an optional group before one":  {`^\d{2}(-\d{2})?-\d{2}$`, "", pairTemplate, "text other than digits"},
		"a delimiter for a number":      {`^\d{2}:\d{2}$`, "", numberTemplate, "text other than digits"},
		"a hexadecimal tsc reads":       {`^0x\d{2}$`, "", numberTemplate, "text other than digits"},
		"no start text":                 {`^\d{3}$`, "", versionTemplate, "without the template's start text 'v'"},
		"no end text":                   {`^\d{3}$`, "", pixelTemplate, "end without the template's end text 'px'"},
		"a start and end that overlap":  {`^px$`, "", []string{"px", "x"}, "end without the template's end text 'x'"},
		"an empty match":                {`^$`, "", numberTemplate, "leave a `${number}` placeholder empty"},
		"a run that may be empty":       {`^\d*$`, "", numberTemplate, "leave a `${number}` placeholder empty"},
		"a template text with a digit":  {`^\d{2}x2$`, "", digitTextTemplate, "holds a digit"},
		"placeholders side by side":     {`^\d{2}$`, "", sideBySideTemplate, "side by side"},
		"an unclosed group":             {`^(\d{2}$`, "", numberTemplate, "a group with no `)`"},
		"an unclosed class":             {`^[0-9$`, "", numberTemplate, "a character class with no `]`"},
		"an empty class":                {`^[]$`, "", numberTemplate, "an empty character class"},
		"a brace that isn't a count":    {`^\d{a}$`, "", numberTemplate, "a `{` that isn't a count"},
		"a count out of order":          {`^\d{3,1}$`, "", numberTemplate, "out of order"},
		"a count too large":             {`^\d{1,200000}$`, "", numberTemplate, "too large to decide"},
		"a quantifier with no atom":     {`^+\d$`, "", numberTemplate, "a `+` the decider doesn't read"},
		"a stray parenthesis":           {`^\d)$`, "", numberTemplate, "a `)` with no group"},
		"too many shapes to decide":     {elevenOptionalDigits, "", numberTemplate, "more than 1024 shapes"},
		"a timestamp without its bound": {`^\d+-\d+-\d+ \d+:\d+:\d+(\.\d+)?$`, "", stampTemplate, "308 digits"},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			reason := templatePatternRefusal(row.pattern, row.flags, row.texts)
			if !strings.Contains(reason, row.says) {
				test.Errorf("/%s/%s refused with %q, want it to say %q", row.pattern, row.flags, reason, row.says)
			}
		})
	}
}
