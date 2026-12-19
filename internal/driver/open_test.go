//go:build unix

package driver

import (
	"bufio"
	"bytes"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
)

// The collector's mixed stream includes both phases even though a single TypeScript project
// currently gates lint behind types. The injected launcher also proves no editor runs on emptiness.
func TestOpenReport(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		name        string
		paths       []string
		checked     bool
		launchError error
		wantPaths   []string
		wantOutput  string
	}{
		{
			"mixed order and duplicates",
			[]string{"types.ts", "lint.ts", "types.ts", "other.ts", "lint.ts", ""},
			true,
			nil,
			[]string{"types.ts", "lint.ts", "other.ts"},
			"",
		},
		{"none", nil, true, nil, nil, "No findings.\n"},
		{"unchecked", nil, false, nil, nil, ""},
		{"global finding", []string{""}, true, nil, nil, ""},
		{
			"editor failure",
			[]string{"types.ts"},
			true,
			errors.New("planted failure"),
			[]string{"types.ts"},
			"cohere: Could not open editor: planted failure.\n",
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			ownInvocation := isolatedInvocation()
			report := &openReport{Checked: testCase.checked}
			for _, path := range testCase.paths {
				report.add(ownInvocation.workingDirectory, path)
			}
			var output bytes.Buffer
			var opened []string
			calls := 0
			stream := bufio.NewWriter(&output)
			report.open(
				stream,
				func(paths []string) error { calls++; opened = append(opened, paths...); return testCase.launchError },
			)
			flushStream(test, stream)
			var want []string
			for _, path := range testCase.wantPaths {
				absolute, absolutePathError := filepath.Abs(path)
				if absolutePathError != nil {
					test.Fatal(absolutePathError)
				}
				want = append(want, absolute)
			}
			wantCalls := 0
			if len(want) > 0 {
				wantCalls = 1
			}
			if !reflect.DeepEqual(opened, want) || calls != wantCalls || output.String() != testCase.wantOutput {
				test.Fatalf(
					"opened %v in %d calls, output %q; want %v in %d calls, output %q",
					opened,
					calls,
					output.String(),
					want,
					wantCalls,
					testCase.wantOutput,
				)
			}
		})
	}
}

func TestOpenSwiftArguments(test *testing.T) {
	test.Parallel()
	location := projectLocation{Root: "/work/project"}
	baseline, mode, contractArgumentsError := contractArguments(
		swiftLanguage,
		swiftFlags,
		location,
		map[string]bool{},
		func(string) string { return "true" },
		nil,
	)
	if contractArgumentsError != nil {
		test.Fatal(contractArgumentsError)
	}
	arguments, openMode, contractArgumentsError := contractArguments(
		swiftLanguage,
		swiftFlags,
		location,
		map[string]bool{"open": true},
		func(string) string { return "true" },
		nil,
	)
	if contractArgumentsError != nil || mode != openMode || !reflect.DeepEqual(arguments, baseline) {
		test.Fatalf(
			"--open must be handled by the Go driver: %v, %v, %v",
			arguments,
			openMode,
			contractArgumentsError,
		)
	}
}
