package adamic_project_test

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/modules/adamic_project"
)

// Each mutant below must make a test fail:
//
//	sameOptionValue accepting any value: TestParseRefusesWhatAProjectMayNotSay
//	sameOptionValue comparing strings with case: TestParseReadsAProject
//	withoutJsoncSyntax reading // inside a string as a comment: TestParseReadsAProject
//	the default include given when files is set: TestParseReadsAProject
//	CompilerOptions handing out the table itself: TestCompilerOptionsAreTheFixedTableForTheHost
//	TsconfigJson writing sourceExtensions inside compilerOptions: TestTsconfigJsonIsTheProjectAsTypeScriptReadsIt

// Parse reads each thing a project may say, and gives what it leaves out its default.
func TestParseReadsAProject(test *testing.T) {
	test.Parallel()
	for name, testCase := range map[string]struct {
		contents string
		want     adamic_project.Project
	}{
		"a bare include": {
			contents: `{ "include": ["**/*.a"] }`,
			want:     adamic_project.Project{Include: []string{"**/*.a"}, Host: adamic_project.HostStandalone},
		},
		"no keys": {
			contents: `{}`,
			want:     adamic_project.Project{Include: []string{"**/*.a"}, Host: adamic_project.HostStandalone},
		},
		"files with no include": {
			contents: `{"files": ["main.a"]}`,
			want:     adamic_project.Project{Files: []string{"main.a"}, Host: adamic_project.HostStandalone},
		},
		"comments, trailing commas and comment marks inside strings": {
			contents: "// The project.\r\n{\n" +
				"\t\"include\": [\"source/**/*.a\", \"http://a//b.a\", /* a second\n line */ \"a\\\"//b\",],\n" +
				"\t\"exclude\": [\"a/*b*/c\", \"d,]\"], // after\n" +
				"\t\"host\": \"node\",\n" +
				"}\n",
			want: adamic_project.Project{
				Include: []string{"source/**/*.a", "http://a//b.a", "a\"//b"},
				Exclude: []string{"a/*b*/c", "d,]"},
				Host:    adamic_project.HostNode,
			},
		},
		"a fixed option at its fixed value": {
			contents: `{"compilerOptions": {"strict": true}}`,
			want:     adamic_project.Project{Include: []string{"**/*.a"}, Host: adamic_project.HostStandalone},
		},
		"fixed strings in another case": {
			contents: `{"compilerOptions": {"module": "ESNext", "lib": ["ES2024"], "target": "ES2024"}}`,
			want:     adamic_project.Project{Include: []string{"**/*.a"}, Host: adamic_project.HostStandalone},
		},
		"node types under host node": {
			contents: `{"host": "node", "compilerOptions": {"types": ["node"]}}`,
			want:     adamic_project.Project{Include: []string{"**/*.a"}, Host: adamic_project.HostNode},
		},
	} {
		project, parseError := adamic_project.Parse([]byte(testCase.contents))
		if parseError != nil || !reflect.DeepEqual(project, testCase.want) {
			test.Errorf("%s: read as %+v (%v), want %+v", name, project, parseError, testCase.want)
		}
	}
}

// Parse refuses what a project may not say, with a message that names it.
func TestParseRefusesWhatAProjectMayNotSay(test *testing.T) {
	test.Parallel()
	for name, testCase := range map[string]struct {
		contents string
		want     string
	}{
		"extends": {
			contents: `{"extends": "../tsconfig.json", "include": ["**/*.a"]}`,
			want: "Adamic.jsonc: extends is not a key of an Adamic project; " +
				"it may set include, exclude, files, host and compilerOptions",
		},
		"references": {
			contents: `{"references": []}`,
			want: "Adamic.jsonc: references is not a key of an Adamic project; " +
				"it may set include, exclude, files, host and compilerOptions",
		},
		"an unknown key": {
			contents: `{"compileOptions": {}}`,
			want: "Adamic.jsonc: compileOptions is not a key of an Adamic project; " +
				"it may set include, exclude, files, host and compilerOptions",
		},
		"strict false": {
			contents: `{"compilerOptions": {"strict": false}}`,
			want:     "Adamic.jsonc: strict is fixed by the language at true; remove it",
		},
		"a string at another value": {
			contents: `{"compilerOptions": {"target": "es5"}}`,
			want:     `Adamic.jsonc: target is fixed by the language at "es2024"; remove it`,
		},
		"a value of another type": {
			contents: `{"compilerOptions": {"strict": "true"}}`,
			want:     "Adamic.jsonc: strict is fixed by the language at true; remove it",
		},
		"node types under host standalone": {
			contents: `{"compilerOptions": {"types": ["node"]}}`,
			want:     "Adamic.jsonc: types is fixed by the language at []; remove it",
		},
		"an unknown option": {
			contents: `{"compilerOptions": {"allowArbitraryExtensions": true}}`,
			want:     "Adamic.jsonc: allowArbitraryExtensions is not an Adamic option; the language fixes every compiler option",
		},
		"several wrong options, the first in sorted order": {
			contents: `{"compilerOptions": {"target": "es5", "strict": false, "outDir": "build", "noEmit": false}}`,
			want:     "Adamic.jsonc: noEmit is fixed by the language at true; remove it",
		},
		"a bad host": {
			contents: `{"host": "browser"}`,
			want:     `Adamic.jsonc: host "browser" is not a host; it may be "standalone" or "node"`,
		},
		"a key set twice": {
			contents: `{"include": ["a.a"], "include": ["b.a"]}`,
			want:     "Adamic.jsonc: the project sets include twice",
		},
		"an option set twice": {
			contents: `{"compilerOptions": {"strict": true, "strict": true}}`,
			want:     "Adamic.jsonc: compilerOptions sets strict twice",
		},
		"compilerOptions that are not an object": {
			contents: `{"compilerOptions": []}`,
			want:     "Adamic.jsonc: compilerOptions is not an object",
		},
		"a project that is not an object": {
			contents: `["**/*.a"]`,
			want:     "Adamic.jsonc: the project is not an object",
		},
		"an empty file": {
			contents: "// nothing\n",
			want:     "Adamic.jsonc: the project is empty",
		},
		"a second value": {
			contents: `{} {}`,
			want:     "Adamic.jsonc: the project is followed by more than white space",
		},
		"malformed json": {
			contents: `{"include": [}`,
			want:     "Adamic.jsonc: invalid character '}' looking for beginning of value",
		},
		"a comma with no value before it": {
			contents: `{"include": [,]}`,
			want:     "Adamic.jsonc: invalid character ',' looking for beginning of value",
		},
		"a block comment never closed": {
			contents: `{"include": [] /* `,
			want:     "Adamic.jsonc: a /* comment is never closed",
		},
		"a list of another type": {
			contents: `{"include": [1]}`,
			want:     "Adamic.jsonc: include: json: cannot unmarshal number into .0 of type string",
		},
	} {
		project, parseError := adamic_project.Parse([]byte(testCase.contents))
		if parseError == nil {
			test.Errorf("%s: read as %+v, want %q", name, project, testCase.want)
			continue
		}
		if parseError.Error() != testCase.want {
			test.Errorf("%s: refused as %q, want %q", name, parseError, testCase.want)
		}
	}
}

// CompilerOptions are the fixed table for the project's host, and a copy of it. The two hosts' tables
// differ only in types.
func TestCompilerOptionsAreTheFixedTableForTheHost(test *testing.T) {
	test.Parallel()
	standalone := adamic_project.Project{Host: adamic_project.HostStandalone}.CompilerOptions()
	node := adamic_project.Project{Host: adamic_project.HostNode}.CompilerOptions()
	if !reflect.DeepEqual(standalone["types"], []any{}) || !reflect.DeepEqual(node["types"], []any{"node"}) {
		test.Errorf("the types are %v under standalone and %v under node", standalone["types"], node["types"])
	}
	if standalone["strict"] != true || standalone["erasableSyntaxOnly"] != false || standalone["module"] != "esnext" {
		test.Errorf("the standalone options are %v", standalone)
	}
	delete(standalone, "types")
	delete(node, "types")
	if !reflect.DeepEqual(standalone, node) {
		test.Errorf("beside types, standalone's options are %v and node's %v", standalone, node)
	}
	// A caller changing what it was handed changes nothing in the table.
	options := adamic_project.Project{Host: adamic_project.HostStandalone}.CompilerOptions()
	options["strict"] = false
	if lib, isArray := options["lib"].([]any); isArray && len(lib) > 0 {
		lib[0] = "es5"
	}
	if fixed := adamic_project.FixedCompilerOptions[adamic_project.HostStandalone]; fixed["strict"] != true ||
		!reflect.DeepEqual(fixed["lib"], []any{"es2024"}) {
		test.Errorf("changing the options handed out changed the table to %v", fixed)
	}
}

// TsconfigJson is valid JSON carrying the fixed options for the host, sourceExtensions beside them rather
// than inside, and the project's lists, with exclude and files left out when empty. It is read back member
// by member, so a key written where it doesn't belong is a key the test finds.
func TestTsconfigJsonIsTheProjectAsTypeScriptReadsIt(test *testing.T) {
	test.Parallel()
	project := adamic_project.Project{
		Include: []string{"source/**/*.a"},
		Exclude: []string{"source/generated"},
		Host:    adamic_project.HostNode,
	}
	contents := project.TsconfigJson()
	tsconfig := readTsconfig(test, contents)
	if got, want := slices.Sorted(maps.Keys(tsconfig)), []string{
		"compilerOptions",
		"exclude",
		"include",
		"sourceExtensions",
	}; !slices.Equal(got, want) {
		test.Errorf("the tsconfig.json sets %q, want %q", got, want)
	}
	compilerOptions, marshalError := json.Marshal(project.CompilerOptions())
	if marshalError != nil {
		test.Fatal(marshalError)
	}
	var written bytes.Buffer
	if compactError := json.Compact(&written, tsconfig["compilerOptions"]); compactError != nil ||
		!bytes.Equal(written.Bytes(), compilerOptions) {
		test.Errorf("the compiler options are %s (%v), want %s", written.Bytes(), compactError, compilerOptions)
	}
	if !strings.Contains(string(compilerOptions), `"types":["node"]`) {
		test.Errorf("under host node the compiler options are %s", compilerOptions)
	}
	for key, want := range map[string][]string{
		"sourceExtensions": {".a"},
		"include":          {"source/**/*.a"},
		"exclude":          {"source/generated"},
	} {
		var list []string
		if unmarshalError := json.Unmarshal(tsconfig[key], &list); unmarshalError != nil || !slices.Equal(list, want) {
			test.Errorf("%s is %s (%v), want %q", key, tsconfig[key], unmarshalError, want)
		}
	}
	if !bytes.Equal(project.TsconfigJson(), contents) {
		test.Errorf("the same project wrote another tsconfig.json:\n%s", project.TsconfigJson())
	}
	if !strings.HasPrefix(string(contents), "{\n\t\"compilerOptions\": {\n\t\t\"allowImportingTsExtensions\": true,") ||
		!strings.HasSuffix(string(contents), "\t\"sourceExtensions\": [\n\t\t\".a\"\n\t]\n}\n") {
		test.Errorf("the keys are not in sorted order:\n%s", contents)
	}
	// A project of files alone writes an empty include rather than null, and no exclude.
	filesAlone := readTsconfig(
		test,
		adamic_project.Project{Files: []string{"main.a"}, Host: adamic_project.HostStandalone}.TsconfigJson(),
	)
	if got, want := slices.Sorted(maps.Keys(filesAlone)), []string{
		"compilerOptions",
		"files",
		"include",
		"sourceExtensions",
	}; !slices.Equal(got, want) {
		test.Errorf("a project of files alone sets %q, want %q", got, want)
	}
	if include := string(filesAlone["include"]); include != "[]" {
		test.Errorf("a project of files alone writes an include of %s", include)
	}
}

// readTsconfig reads a tsconfig.json's members, each left as the JSON it was written as.
func readTsconfig(test *testing.T, contents []byte) map[string]json.RawMessage {
	test.Helper()
	var tsconfig map[string]json.RawMessage
	if unmarshalError := json.Unmarshal(contents, &tsconfig); unmarshalError != nil {
		test.Fatalf("the tsconfig.json %s doesn't read: %v", contents, unmarshalError)
	}
	return tsconfig
}

// Read reads the project file in a directory, and a directory without one is an error naming the path.
func TestReadReadsTheFileInADirectory(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	if writeError := os.WriteFile(
		filepath.Join(directory, adamic_project.FileName),
		[]byte("{\n\t// Node's.\n\t\"host\": \"node\",\n}\n"),
		0o644,
	); writeError != nil {
		test.Fatal(writeError)
	}
	project, readError := adamic_project.Read(directory)
	if want := (adamic_project.Project{Include: []string{"**/*.a"}, Host: adamic_project.HostNode}); readError != nil ||
		!reflect.DeepEqual(project, want) {
		test.Errorf("read as %+v (%v), want %+v", project, readError, want)
	}
	missing := filepath.Join(test.TempDir(), "missing")
	if project, readError := adamic_project.Read(missing); readError == nil ||
		!strings.Contains(readError.Error(), filepath.Join(missing, adamic_project.FileName)) {
		test.Errorf("a missing file read as %+v (%v)", project, readError)
	}
}
