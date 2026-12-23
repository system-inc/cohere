package go_language

import (
	"path/filepath"
	"slices"
	"testing"
)

// A repeated struct tag whose two fields are embedded from one package points, in each build, at the file that build
// compiles: windows is told of the field in f_windows.go, where it stands on another line, whether its build restores
// packages from the host's run or judges every one itself (#ep64eg1). The path in the message is relative to that
// package's directory, not the finding's, so only the rule says which file it is.
func TestARepeatedTagPointsAtTheFileItsBuildCompiles(test *testing.T) {
	test.Parallel()
	said := map[bool][]string{}
	for _, isRestoring := range []bool{false, true} {
		root := test.TempDir()
		writeFixtureFiles(test, root, map[string]string{
			"go.mod":             "module example.com/repeated\n\ngo 1.27\n",
			"field/f_windows.go": "package field\n\n// A holds x.\ntype A struct {\n\tX int `json:\"x\"`\n}\n",
			"field/f_others.go": "//go:build !windows\n\npackage field\n\n// A holds x, and sits lower here.\n" +
				"type A struct {\n\tX int `json:\"x\"`\n}\n",
			"field/both.go": "package field\n\n// B holds x too.\ntype B struct {\n\tY int `json:\"x\"`\n}\n",
			"holder/holder.go": "package holder\n\nimport \"example.com/repeated/field\"\n\n" +
				"// Holder embeds both.\ntype Holder struct {\n\tfield.A\n\tfield.B\n}\n",
		})
		pipeline, _ := runOverConfigured(test, root, exitFindings,
			func(pipeline *pipeline) { pipeline.keepsHostRestoreOff = !isRestoring }, "--no-fix", "--no-cache")
		for _, finding := range windowsRun(test, pipeline).result.Findings {
			if finding.Rule == "cohere-go/structtag" && filepath.Base(finding.File) == "holder.go" {
				said[isRestoring] = append(said[isRestoring], finding.Message)
			}
		}
	}
	want := []string{`struct field Y repeats json tag "x" also at f_windows.go:5`}
	if !slices.Equal(said[false], want) || !slices.Equal(said[true], want) {
		test.Errorf("windows is told %q judging for itself and %q restoring from the host, want %q both times",
			said[false], said[true], want)
	}
}
