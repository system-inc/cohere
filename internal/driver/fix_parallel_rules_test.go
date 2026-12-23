//go:build cohere_rules

package driver

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// Files whose fixes take several passes come out the same settled one at a time and eight at once, in what the run says
// and in every byte it writes. One string joined with `+` sits inside another, so their two fixes overlap and the inner
// one waits for a second pass: each file asks its rules again, which is what runs side by side here. Under -race it is
// the race test of that.
//
// Not parallel: it sets the package-level parallelFormatWorkers, which the fix phase reads
func TestFixesOfSeveralPassesAreTheSameOnOneWorkerAndEight(test *testing.T) {
	files := map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(
			"{ \"extends\": \"./NexusCohere.jsonc\", \"rules\": { " +
				"\"object-shorthand\": \"error\", \"prefer-template\": \"error\" }, " +
				"\"overrides\": [{ \"files\": [\"loose/**\"], \"rules\": { \"object-shorthand\": [\"error\", \"never\"] } }] }\n",
		),
		"NexusCohere.jsonc": "{ \"format\": { \"ignore\": [] } }\n",
	}
	for index := range 40 {
		contents := fmt.Sprintf("export function probe%d(given: number) {\n  const kept = given + %d;\n"+
			"  return   { kept: kept, said: 'at ' + (kept > 2 ? 'past ' + kept : '') + '!' };\n}\n",
			index, index)
		files[fmt.Sprintf("source/Probe%02d.ts", index)] = contents
		files[fmt.Sprintf("loose/Probe%02d.ts", index)] = contents
	}
	for _, write := range []bool{false, true} {
		one, oneDisk := fixTreeOn(test, files, 1, write)
		eight, eightDisk := fixTreeOn(test, files, 8, write)
		if one != eight {
			test.Errorf("write=%v: eight at once reported differently:\n--- one\n%s\n--- eight\n%s", write, one, eight)
		}
		for name := range files {
			if oneDisk[name] != eightDisk[name] {
				test.Errorf("write=%v: %s differs on disk:\n--- one\n%s--- eight\n%s", write, name, oneDisk[name],
					eightDisk[name])
			}
		}
		if !write {
			continue
		}
		// The controls: a second pass ran, and each folder's files were judged by its own options.
		strict, loose := eightDisk["source/Probe07.ts"], eightDisk["loose/Probe07.ts"]
		if !strings.Contains(strict, "`past ${kept}`") || !strings.Contains(strict, "`at ${") {
			test.Errorf("the fixes of a second pass never landed, so nothing asked its rules again:\n%s", strict)
		}
		if strings.Contains(strict, "kept: kept") || !strings.Contains(loose, "kept: kept") {
			test.Errorf("the two folders' options were not each kept:\n--- source\n%s--- loose\n%s", strict, loose)
		}
	}
}

// A speculative format result stands only where the parallel pass after the walk would have computed the
// same one (#679s763): for a file the walk proposed nothing for, and for the bytes the walk read. A result
// computed from other bytes than the program holds, a file edited between the two reads, is discarded, and so
// is one for a file with a proposal; the file then takes the path it always took.
func TestASpeculativeFormatResultStandsOnlyForTheWalksBytes(test *testing.T) {
	test.Parallel()
	graph, directory := buildNarrowFixtureGraph(test, map[string]string{"A.ts": "export const a = 1;\n"})
	fileName := filepath.Join(directory, "A.ts")
	speculation := func(read string) *formatSpeculation {
		done := make(chan struct{})
		close(done)
		return &formatSpeculation{
			done: done,
			attempts: map[string]formatAttempt{
				fileName: {result: edit.FileResult{FileName: fileName, Text: read}},
			},
			read: map[string]string{fileName: read},
		}
	}

	if _, kept := speculation("export const a = 1;\n").keepable(nil, graph)[fileName]; !kept {
		test.Fatal("a result computed from the walk's own bytes was discarded, so nothing below is about the bytes")
	}
	if _, kept := speculation("export const a = 2;\n").keepable(nil, graph)[fileName]; kept {
		test.Error("a result computed from other bytes than the walk read was kept")
	}
	proposals := map[string][]edit.Proposal{fileName: {{RuleName: "no-debugger"}}}
	if _, kept := speculation("export const a = 1;\n").keepable(proposals, graph)[fileName]; kept {
		test.Error("a result for a file the walk proposed a fix for was kept")
	}
}
