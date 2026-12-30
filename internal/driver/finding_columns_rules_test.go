//go:build cohere_rules

package driver

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// TestAFindingsColumnIsTheOneTscPrints runs cohere over a line with accented letters, with emoji and with neither, and
// reads the column of a type error and of a rule's findings in every view. The columns are the ones tsc prints for the
// type error: it counts UTF-16 units, so an accented letter is one though it is two bytes, and an emoji is two though
// it is one character and four bytes. A message that quotes a column counts the same way.
func TestAFindingsColumnIsTheOneTscPrints(test *testing.T) {
	test.Parallel()
	rows := []struct {
		file       string
		before     string
		typeColumn int
	}{
		{"Plain.ts", "eeeee", 44},
		{"Accented.ts", "ééééé", 44},
		{"Emoji.ts", "😀😀😀😀😀", 49},
	}
	root := test.TempDir()
	tree := map[string]string{
		"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext",` +
			`"moduleResolution":"bundler"},"include":["source"]}`,
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"rules":{"no-debugger":"error","block-scoped-var":"error"}}`,
		),
		".gitignore": "node_modules/\n.cache/\n",
	}
	for _, row := range rows {
		tree["source/"+row.file] = "export const label = \"" + row.before + "\"; " +
			"export const cfgValue: number = \"x\"; debugger;\n" +
			"/* " + row.before + " */ if (label) { var inside = 1; }\nexport const outside = inside;\n"
	}
	writeTree(test, root, tree)
	plantClone(test, root)

	// Lint is held while a file has a type error, so each view is the types' run and then lint's own.
	view := func(arguments ...string) string {
		test.Helper()
		output := ""
		for _, phase := range []string{"--types", "--lint"} {
			printed, _ := runInProcess(test, root, nil,
				append([]string{"--no-fix", "--no-cache", phase}, arguments...)...)
			output += printed
		}
		return output
	}
	human, verbose, written := view(), view("--verbose"), view("--json")

	type findingPlace struct {
		file   string
		rule   string
		line   int
		column int
	}
	inJson := map[findingPlace]string{}
	for _, line := range strings.Split(strings.TrimSpace(written), "\n") {
		var record struct {
			Kind    string `json:"kind"`
			Path    string `json:"path"`
			Line    int    `json:"line"`
			Column  int    `json:"column"`
			Rule    string `json:"rule"`
			Message string `json:"message"`
		}
		if decodeError := json.Unmarshal([]byte(line), &record); decodeError != nil {
			test.Fatalf("%v in the line %q", decodeError, line)
		}
		if record.Kind == "finding" {
			inJson[findingPlace{filepath.Base(record.Path), record.Rule, record.Line, record.Column}] = record.Message
		}
	}

	for _, row := range rows {
		path := "source/" + row.file
		// The debugger statement stands 24 characters of plain ASCII after the name the type error is at.
		for rule, column := range map[string]int{"TS2322": row.typeColumn, "no-debugger": row.typeColumn + 24} {
			if _, isFound := inJson[findingPlace{row.file, rule, 1, column}]; !isFound {
				test.Errorf("--json has no %s at %s:1:%d:\n%s", rule, path, column, written)
			}
			if want := fmt.Sprintf("%s:1:%d error %s ", path, column, rule); !strings.Contains(human, want) {
				test.Errorf("the default view has no %q:\n%s", want, human)
			}
		}
		for _, want := range []string{
			fmt.Sprintf("%s:1:%d - error TS2322: ", path, row.typeColumn),
			fmt.Sprintf("%s:1:%d - ", path, row.typeColumn+24),
		} {
			if !strings.Contains(verbose, want) {
				test.Errorf("--verbose has no %q:\n%s", want, verbose)
			}
		}
		// The declaration the message names stands 14 columns nearer its line's start than the type error does.
		message := inJson[findingPlace{row.file, "block-scoped-var", 3, 24}]
		if want := fmt.Sprintf("on line 2 column %d,", row.typeColumn-14); !strings.Contains(message, want) {
			test.Errorf("%s: block-scoped-var's message has no %q: %q", path, want, message)
		}
	}
}
