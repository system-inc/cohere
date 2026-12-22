//go:build cohere_rules

package driver

import (
	"bufio"
	"bytes"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/contract"
)

func TestJsonLines(test *testing.T) {
	test.Parallel()
	ownInvocation := isolatedInvocation()
	var out bytes.Buffer
	stream := bufio.NewWriter(&out)
	finding := runFinding{
		Path:      "/repo/a.ts",
		Line:      3,
		Column:    7,
		Severity:  "error",
		Rule:      "prefer-const",
		MessageId: "useConst",
		Message:   "Use const.",
	}
	writeJsonLine(ownInvocation, stream, findingAsJson(finding, nil))
	writeJsonLine(ownInvocation, stream, findingAsJson(finding, []findingSuggestion{
		{MessageId: "useIt", Message: "Use it.", Edits: []contract.Edit{{Start: 0, End: 3, Text: "const"}}},
		// Go's and Swift's have no message id.
		{Message: "Remove it.", Edits: []contract.Edit{{Start: 4, End: 9}}},
	}))
	for _, line := range changedFilesAsJson([]changedFile{
		{Path: "b.ts", Fixed: true, Formatted: true, FixedBy: map[string]int{"prefer-const": 2, "object-shorthand": 1}},
	}) {
		writeJsonLine(ownInvocation, stream, line)
	}
	flushStream(test, stream)
	want := `{"kind":"finding","path":"/repo/a.ts","line":3,"column":7,"severity":"error","rule":"prefer-const","messageId":"useConst","message":"Use const.","suggestions":[]}
{"kind":"finding","path":"/repo/a.ts","line":3,"column":7,"severity":"error","rule":"prefer-const","messageId":"useConst","message":"Use const.","suggestions":[{"messageId":"useIt","message":"Use it.","edits":[{"start":0,"end":3,"text":"const"}]},{"message":"Remove it.","edits":[{"start":4,"end":9,"text":""}]}]}
{"kind":"fixed","path":"b.ts","rules":["object-shorthand","prefer-const"]}
{"kind":"formatted","path":"b.ts"}
`
	if out.String() != want {
		test.Errorf("lines:\n got\n%s want\n%s", out.String(), want)
	}
}
