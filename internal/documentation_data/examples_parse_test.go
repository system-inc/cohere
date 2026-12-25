package documentation_data

import (
	"testing"

	"github.com/system-inc/cohere/internal/documentation_data/capture"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// firingExamplesThatCannotParse is each rule whose firing example is code TypeScript's own parser refuses, with why no
// case of it could parse.
var firingExamplesThatCannotParse = map[string]string{
	"no-nonoctal-decimal-escape": "`\\8` and `\\9` in a string are what it reports, and TypeScript refuses both",
	"no-octal":                   "an octal literal such as `0755` is what it reports, and TypeScript refuses it",
	"no-octal-escape":            "an octal escape such as `\\1` is what it reports, and TypeScript refuses it",
}

// TestEveryCommittedExampleParses: a rule's page never shows code that doesn't parse, but for the rules whose subject
// is code that can't.
func TestEveryCommittedExampleParses(test *testing.T) {
	test.Parallel()
	committed, readError := ReadCommittedExamples(moduleRoot)
	if readError != nil {
		test.Fatal(readError)
	}
	parses := func(example *Example) bool {
		return rule_testing.ParsesAsShown(example.File, example.Source) &&
			rule_testing.ParsesAsShown(example.File, example.FixedSource)
	}
	const remedy = "Give the rule's tests a case that parses and run the generator with -capture"
	firing, clean := 0, 0
	for name, examples := range committed {
		if examples.Clean != nil {
			clean++
			if !parses(examples.Clean) {
				test.Errorf("%s: the clean example doesn't parse: %q. %s.", name, examples.Clean.Source, remedy)
			}
		}
		if examples.Firing == nil {
			continue
		}
		firing++
		reason, listed := firingExamplesThatCannotParse[name]
		switch parsed := parses(examples.Firing); {
		case !parsed && !listed:
			test.Errorf("%s: the firing example doesn't parse: %q. %s, or list it in firingExamplesThatCannotParse "+
				"if none could.", name, examples.Firing.Source, remedy)
		case parsed && listed:
			test.Errorf("%s: the firing example parses, so firingExamplesThatCannotParse is wrong that %s",
				name, reason)
		}
	}
	// With nothing read, nothing above could fail.
	if firing == 0 || clean == 0 {
		test.Fatalf("read %d firing and %d clean examples under %s", firing, clean, moduleRoot)
	}
	for name := range firingExamplesThatCannotParse {
		if committed[name].Firing == nil {
			test.Errorf("%s is in firingExamplesThatCannotParse and has no firing example", name)
		}
	}
}

// TestPickExamplesShowsCodeThatParses: a test of half-written code is often the shortest a rule has, and it is shown
// only when no case of its kind parses.
func TestPickExamplesShowsCodeThatParses(test *testing.T) {
	test.Parallel()
	half := capture.Record{Source: "a(", Unparsed: true}
	for _, row := range []struct {
		name  string
		cases []capture.Record
		want  string
	}{
		{"a longer case that parses", []capture.Record{half, {Source: "a(b, c);"}}, "a(b, c);"},
		{
			"one that parses beside other files, before one alone that doesn't",
			[]capture.Record{half, {Source: "a(b);", OtherFiles: 3}},
			"a(b);",
		},
		{
			"the shortest of those that parse",
			[]capture.Record{{Source: "a(b, c);"}, half, {Source: "a(b);"}},
			"a(b);",
		},
		{
			"the shortest where none parses",
			[]capture.Record{{Source: "a(b, c", Unparsed: true}, half},
			"a(",
		},
		{
			"one alone where none parses",
			[]capture.Record{{Source: "(", Unparsed: true, OtherFiles: 1}, half},
			"a(",
		},
	} {
		for _, outcome := range []string{capture.OutcomeFindings, capture.OutcomeFixed, capture.OutcomeClean} {
			records := make([]capture.Record, 0, len(row.cases))
			for _, record := range row.cases {
				record.Rule, record.File, record.Outcome = "r", "a.ts", outcome
				records = append(records, record)
			}
			for _, ordered := range everyOrder(records) {
				picked, _ := PickExamples(ordered)
				shown := picked["r"].Firing
				if outcome == capture.OutcomeClean {
					shown = picked["r"].Clean
				}
				if shown == nil || shown.Source != row.want {
					test.Errorf("%s, %s: shown %+v, want %q", row.name, outcome, shown, row.want)
				}
			}
		}
	}
}
