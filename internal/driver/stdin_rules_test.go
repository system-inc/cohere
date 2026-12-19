//go:build cohere_rules

package driver

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestStdinAnswersWhatTheGateWrites is the editor save's contract: for a buffer at a path, the stdin
// mode prints exactly what `cohere --fix --format` writes when the same text is on disk at that path,
// and writes nothing itself.
//
// The TypeScript buffer differs from the file on disk and carries a fixable finding the disk version
// does not have, so the answer has to come from a graph that holds the buffer: computed from the disk,
// the fix's offsets would land in the wrong text. The markdown buffer has no program behind it, which
// is the format-only path, and the one the gate itself used to bail on.
func TestStdinAnswersWhatTheGateWrites(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name     string
		buffer   string
		contains string
	}{
		{
			name:     "Producer.ts",
			buffer:   "export function value(): number {\n  const   first = 1\n  debugger;\n    return first }\n",
			contains: "const first = 1;\n",
		},
		{
			name:     "Notes.md",
			buffer:   "Title\n=====\n\n*  one\n*  two\n",
			contains: "- one\n- two\n",
		},
		{
			name:     "Module.mts",
			buffer:   moduleTypeScriptBuffer,
			contains: moduleTypeScriptFormatted,
		},
		{
			name:     "Common.cts",
			buffer:   moduleTypeScriptBuffer,
			contains: moduleTypeScriptFormatted,
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			fixScopeProject(test, root, map[string]string{
				"Notes.md":   "# Notes\n",
				"Module.mts": "export const module = 1;\n",
				"Common.cts": "export const common = 1;\n",
			})
			path := filepath.Join(root, testCase.name)
			onDisk := readForTest(test, path)

			arguments := []string{"--fix", "--format"}
			saved, stderr, code := runCohereWithStdin(test, inProcessRun{}, root, testCase.buffer,
				append(arguments, "--stdin-filepath", testCase.name)...)
			if code != 0 {
				test.Fatalf("exit %d:\n%s", code, stderr)
			}
			if after := readForTest(test, path); after != onDisk {
				test.Fatalf("the stdin mode wrote to disk:\n%s", after)
			}
			if !strings.Contains(saved, testCase.contains) || strings.Contains(saved, "debugger") {
				test.Fatalf("the buffer was not fixed and formatted, wanted %q in:\n%s", testCase.contains, saved)
			}

			writeTree(test, root, map[string]string{testCase.name: testCase.buffer})
			output, gateCode := runCohereInProcess(test, root, append(arguments, testCase.name)...)
			if gateCode != 0 {
				test.Fatalf("the gate exited %d:\n%s", gateCode, output)
			}
			if written := readForTest(test, path); written != saved {
				test.Fatalf("the save and the gate disagree\n--- gate\n%s--- save\n%s", written, saved)
			}
		})
	}
}
