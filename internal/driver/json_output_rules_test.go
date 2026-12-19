//go:build cohere_rules

package driver

import (
	"bufio"
	"bytes"
	"testing"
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
	writeJsonLine(ownInvocation, stream, findingAsJson(finding))
	for _, line := range changedFilesAsJson([]changedFile{
		{Path: "b.ts", Fixed: true, Formatted: true, FixedBy: map[string]int{"prefer-const": 2, "object-shorthand": 1}},
	}) {
		writeJsonLine(ownInvocation, stream, line)
	}
	flushStream(test, stream)
	want := `{"kind":"finding","path":"/repo/a.ts","line":3,"column":7,"severity":"error","rule":"prefer-const","messageId":"useConst","message":"Use const."}
{"kind":"fixed","path":"b.ts","rules":["object-shorthand","prefer-const"]}
{"kind":"formatted","path":"b.ts"}
`
	if out.String() != want {
		test.Errorf("lines:\n got\n%s want\n%s", out.String(), want)
	}
}
