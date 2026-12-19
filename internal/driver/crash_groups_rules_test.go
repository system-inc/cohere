//go:build cohere_rules

package driver

import (
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// Not parallel: its subtests swap testInvocation's output and summary
func TestADefaultRunNamesEachCrashGroupedByCause(test *testing.T) {
	restorePackageStateAfter(test)
	for _, language := range crashLanguages {
		// Not parallel: it swaps testInvocation's output and summary
		test.Run(language.name+": one crash names its file and its cause", func(test *testing.T) {
			crash := runCrash{
				Path:     language.directory + "/Broken" + language.extension,
				Cause:    language.cause,
				Language: language.language,
			}
			output, _ := renderCrashesIn(test, outputHuman, language, []runCrash{crash})
			want := "  crashed: " + crash.Path + ": " + language.wantMessage + "\n"
			if strings.Count(output, want) != 1 {
				test.Errorf("the default view did not name the crash once as\n%s\nin:\n%s", want, output)
			}
			forbidLines(test, output, "files, each:", "cohere --verbose names them all")
		})

		// Not parallel: it swaps testInvocation's output and summary
		test.Run(language.name+
			": twelve of one cause name it once, five files, and count the rest", func(test *testing.T) {
			shared := crashedFilesOf(language, "F", 12, "index out of range")
			apart := runCrash{
				Path:     language.directory + "/Other" + language.extension,
				Cause:    "bad cast",
				Language: language.language,
			}
			output, _ := renderCrashesIn(test, outputHuman, language, append(append([]runCrash(nil), shared...), apart))

			sharedMessage := shared[0].message()
			block := "  crashed: 12 files, each: " + sharedMessage + "\n"
			for _, crash := range shared[:5] {
				block += "    " + crash.Path + "\n"
			}
			block += "    and 7 more; cohere --verbose names them all\n" +
				"  crashed: " + apart.Path + ": " + apart.message() + "\n"
			if !strings.Contains(output, block) {
				test.Errorf("the default view did not group the crashes as\n%s\nin:\n%s", block, output)
			}
			if count := strings.Count(output, sharedMessage); count != 1 {
				test.Errorf("the shared cause printed %d times, want once:\n%s", count, output)
			}
			for _, crash := range shared[5:] {
				forbidLines(test, output, crash.Path)
			}
			if language.name == "TypeScript" && output != block {
				// A TypeScript lint report prints nothing else in the default view, so the block is the whole of it.
				test.Errorf("the default view printed more than the crashes:\n%s", output)
			}
		})

		if !language.ruleCrashes {
			continue
		}
		// Not parallel: it swaps testInvocation's output and summary
		test.Run(language.name+
			": a rule's crash groups apart from the same panic losing a whole file", func(test *testing.T) {
			whole := crashedFilesOf(language, "W", 2, "nil pointer")
			ruled := []runCrash{
				{
					Path:  language.directory + "/R01" + language.extension,
					Rule:  "prefer-arrow-callback",
					Cause: "nil pointer",
				},
				{
					Path:  language.directory + "/R02" + language.extension,
					Rule:  "prefer-arrow-callback",
					Cause: "nil pointer",
				},
			}
			output, _ := renderCrashesIn(
				test,
				outputHuman,
				language,
				append(append([]runCrash(nil), whole...), ruled...),
			)
			requireLines(test, output,
				"  crashed: 2 files, each: "+whole[0].message()+"\n    "+whole[0].Path+"\n    "+whole[1].Path+"\n",
				"  crashed: 2 files, each: "+ruled[0].message()+"\n    "+ruled[0].Path+"\n    "+ruled[1].Path+"\n",
			)
			if !strings.Contains(ruled[0].message(), "cohere's rule prefer-arrow-callback crashed") {
				test.Errorf("a rule crash's cause does not name its rule: %s", ruled[0].message())
			}
			forbidLines(test, output, "more; cohere --verbose")
		})
	}
}

// Not parallel: its subtests swap testInvocation's output and summary
func TestJsonListsEveryCrashBesideTheCounts(test *testing.T) {
	restorePackageStateAfter(test)
	for _, language := range crashLanguages {
		// Not parallel: it swaps testInvocation's output and summary
		test.Run(language.name, func(test *testing.T) {
			crashes := append(
				crashedFilesOf(language, "F", 7, "index out of range"),
				crashedFilesOf(language, "G", 1, "bad cast")...,
			)
			if language.ruleCrashes {
				crashes = append(crashes, runCrash{
					Path:  language.directory + "/R01" + language.extension,
					Rule:  "prefer-arrow-callback",
					Cause: "nil pointer",
				})
			}
			output, summary := renderCrashesIn(test, outputJson, language, crashes)
			forbidLines(test, output, "crashed: ")

			encoded, encodeError := json.Marshal(summaryAsJson(summary))
			if encodeError != nil {
				test.Fatal(encodeError)
			}
			var decoded struct {
				Gaps struct {
					CrashedFiles int                 `json:"crashedFiles"`
					RuleCrashes  int                 `json:"ruleCrashes"`
					Crashes      []map[string]string `json:"crashes"`
				} `json:"gaps"`
			}
			if decodeError := json.Unmarshal(encoded, &decoded); decodeError != nil {
				test.Fatal(decodeError)
			}
			if len(decoded.Gaps.Crashes) != decoded.Gaps.CrashedFiles+decoded.Gaps.RuleCrashes {
				test.Errorf("--json lists %d crashes and counts %d crashed files and %d rule crashes:\n%s",
					len(decoded.Gaps.Crashes), decoded.Gaps.CrashedFiles, decoded.Gaps.RuleCrashes, encoded)
			}
			want := make([]map[string]string, 0, len(crashes))
			for _, crash := range crashes {
				entry := map[string]string{"path": crash.Path, "cause": crash.Cause}
				if crash.Rule != "" {
					entry["rule"] = crash.Rule
				}
				want = append(want, entry)
			}
			got := decoded.Gaps.Crashes
			sort.Slice(got, func(first, second int) bool { return got[first]["path"] < got[second]["path"] })
			if !reflect.DeepEqual(got, want) {
				test.Errorf("--json lists the crashes as %v, want %v:\n%s", got, want, encoded)
			}
		})
	}
}
