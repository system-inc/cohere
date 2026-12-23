package guard

import (
	"fmt"
	"go/types"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/go_types"
)

// keptPartsMethods answers for each method of rule.KeptParts, which the walk implements in a package the scan doesn't
// load: what it hands back, and why a rule on shapes may ask it. A part is made of bytes by functions the scan reads
// where the rule hands them over, and it counts only while everything its file's types can depend on holds by shape.
var keptPartsMethods = map[string]string{
	"Moved": "files of the project, so asking it is reaching other files (otherFileProgramMethods), and what a rule " +
		"then reads of one is a read the scan follows",
	"Part": "the rule's own bytes, kept under a key that holds the file it is for and all that file's types can " +
		"depend on, by shape",
	"Outside": "the rule's own bytes, kept under a key that holds every file outside the project, and all that one " +
		"can depend on",
	"Index":       "the rule's own value, made by a function the scan reads where the rule hands it over",
	"Keep":        "nothing",
	"Refuse":      "nothing",
	"KeepOutside": "nothing",
	"WhenJudged":  "nothing",
}

// keptPartsMethodOf is the name of the method of rule.KeptParts object is, "" for anything else.
func keptPartsMethodOf(object types.Object) string {
	method, isFunction := object.(*types.Func)
	if !isFunction || method.Signature().Recv() == nil {
		return ""
	}
	named, isNamed := types.Unalias(method.Signature().Recv().Type()).(*types.Named)
	if !isNamed || named.Obj().Name() != "KeptParts" || !isRulePackage(named.Obj().Pkg()) {
		return ""
	}
	return method.Name()
}

// keptPartsUnanswered says each method of rule.KeptParts answers doesn't answer for, each answer that names no method,
// and each one no rule asked.
func keptPartsUnanswered(methods []string, answers map[string]string, asked map[string]bool) []string {
	var said []string
	for _, method := range methods {
		if answers[method] == "" {
			said = append(said, fmt.Sprintf("rule.KeptParts.%s has no answer in keptPartsMethods; say what it hands "+
				"back, and why a rule on shapes may ask it", method))
		}
	}
	for _, method := range slices.Sorted(maps.Keys(answers)) {
		switch {
		case !slices.Contains(methods, method):
			said = append(said, fmt.Sprintf("keptPartsMethods answers for %s, which rule.KeptParts doesn't have; take "+
				"it out", method))
		case !asked[method]:
			said = append(said, fmt.Sprintf("keptPartsMethods answers for %s, and no rule asks it; take it out",
				method))
		}
	}
	return said
}

// requireKeptPartsAnswers requires an answer for every method of the rule.KeptParts among loaded, and a rule asking
// every method answered for.
func requireKeptPartsAnswers(test *testing.T, loaded []*go_types.Package, asked map[string]bool) {
	test.Helper()
	var methods []string
	for _, loadedPackage := range loaded {
		if loadedPackage.Types == nil || !isRulePackage(loadedPackage.Types) {
			continue
		}
		if declared := loadedPackage.Types.Scope().Lookup("KeptParts"); declared != nil {
			if kept, isInterface := declared.Type().Underlying().(*types.Interface); isInterface {
				for method := range kept.Methods() {
					methods = append(methods, method.Name())
				}
			}
		}
	}
	if len(methods) == 0 {
		test.Fatal("the rule package declares no interface KeptParts with a method, so no answer was held to one")
	}
	for _, said := range keptPartsUnanswered(methods, keptPartsMethods, asked) {
		test.Error(said)
	}
}

// TestEveryMethodOfKeptPartsIsAnsweredFor: a method with no answer, an answer for a method there isn't, and an answer
// no rule needs are each said, and a table that fits is not.
func TestEveryMethodOfKeptPartsIsAnsweredFor(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		methods []string
		answers map[string]string
		want    string
	}{
		"every method answered and asked": {
			methods: []string{"Keep", "Part"}, answers: map[string]string{"Keep": "nothing", "Part": "bytes"},
		},
		"a new method": {
			methods: []string{"Keep", "Part", "Text"}, answers: map[string]string{"Keep": "nothing", "Part": "bytes"},
			want: "rule.KeptParts.Text has no answer",
		},
		"a method taken away": {
			methods: []string{"Keep"}, answers: map[string]string{"Keep": "nothing", "Part": "bytes"},
			want: "answers for Part, which rule.KeptParts doesn't have",
		},
		"a method no rule asks": {
			methods: []string{"Keep", "Refuse"}, answers: map[string]string{"Keep": "nothing", "Refuse": "nothing"},
			want: "answers for Refuse, and no rule asks it",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			said := keptPartsUnanswered(row.methods, row.answers, map[string]bool{"Keep": true, "Part": true})
			if row.want == "" && len(said) != 0 || row.want != "" && (len(said) != 1 ||
				!strings.Contains(said[0], row.want)) {
				test.Errorf("said %q, want one that says %q, or none for \"\"", said, row.want)
			}
		})
	}
}

// TestAPartMadeOfAnotherFilesTextIsRefused: a part counts while shapes hold, and no shape holds a file's text. The
// fixture's rule keeps how many statements each moved file has and is admitted, and one that keeps such a file's text,
// or gives it as a question, the outside's part or a joined index, is refused. So is one whose AnswerKept reads it,
// which runs outside Run and is followed as part of the rule's literal.
//
// Two rows are admitted for what the scan says it can't see: the judged file's own text, since it leaves a rule's own
// file out of every question, and the nodes of a file other than the one the part is kept for.
func TestAPartMadeOfAnotherFilesTextIsRefused(test *testing.T) {
	test.Parallel()

	const name = "guard-overlay/keeps-parts"
	const read = "part := []byte(strconv.Itoa(len(sourceFile.Statements.Nodes)))"
	const answer = "AnswerKept: func(_ rule.Context, _ rule.Given[rule.NoOptions], asked []byte) " +
		"([sha256.Size]byte, bool) {"
	target := overlayFixturePath(test, "keeps_parts.go")
	original, readError := os.ReadFile(target)
	if readError != nil {
		test.Fatal(readError)
	}
	// Each row puts planted where the fixture holds replaced.
	for row, plant := range map[string]struct{ replaced, planted, want string }{
		"how many statements a file has": {replaced: read, planted: read},
		"a file's text": {
			replaced: read, planted: "part := []byte(strconv.Quote(sourceFile.Text()))", want: "text: ",
		},
		"a file's text, as a question": {
			replaced: read,
			planted: read + "\nkept.WhenJudged(ruleContext.SourceFile, func() ([]byte, [sha256.Size]byte) {\n" +
				"\treturn []byte(sourceFile.Text()), [sha256.Size]byte{1}\n})",
			want: "text: ",
		},
		"a file's text, in the outside's part": {
			replaced: read, planted: read + "\nkept.KeepOutside([]byte(sourceFile.Text()))", want: "text: ",
		},
		"a file's text, in the joined index": {
			replaced: read,
			planted: read + "\nkept.Index(func() rule.KeptIndex {\n" +
				"\ttype joined struct {\n\t\trule.KeptIndex\n\t\ttext string\n\t}\n" +
				"\treturn joined{text: sourceFile.Text()}\n})",
			want: "text: ",
		},
		"a file's text, read by AnswerKept": {
			replaced: answer,
			planted: strings.Replace(answer, "_ rule.Context", "ruleContext rule.Context", 1) +
				"\nfor _, sourceFile := range ruleContext.KeptParts.Moved() {\n" +
				"\tasked = append(asked, sourceFile.Text()...)\n}",
			want: "text: ",
		},
		"the judged file's own text, which the scan can't tell": {
			replaced: read, planted: "part := []byte(strconv.Quote(ruleContext.SourceFile.Text()))",
		},
		"another file's nodes, which the scan can't tell": {
			replaced: read, planted: "part := []byte(strconv.Itoa(len(kept.Moved()[0].Statements.Nodes)))",
		},
	} {
		test.Run(row, func(test *testing.T) {
			test.Parallel()
			if strings.Count(string(original), plant.replaced) != 1 {
				test.Fatalf("the fixture no longer holds %q once, so no plant would land; update the probe",
					plant.replaced)
			}
			scan := scanTypeReach(test, overlayFixtureTree, lintPackages(test, overlayFixtureTree, map[string][]byte{
				target: []byte(strings.Replace(string(original), plant.replaced, plant.planted, 1)),
			}))
			if !slices.Contains(scan.claims, name) {
				test.Fatalf("the scan found no Shapes claim on %s, so it judged nothing: %v", name, scan.claims)
			}
			said := refusals(scan, name)
			if plant.want == "" && said != "" || !strings.Contains(said, plant.want) {
				test.Errorf("the scan says:\n%s\nwant a refusal that says %q, or none for \"\"", said, plant.want)
			}
		})
	}
}
