package typescript_timing_project

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/system-inc/cohere/internal/text_rules/file_name_words"
)

// pinnedDigest is the project's digest, which every landing's record of its TypeScript times names. A change to the
// project starts those times over, since two landings compare only over the same project, so it is always on purpose:
// whoever makes one writes the new digest here.
const pinnedDigest = "67e28cbd4b0e78c2709139843511114135823167"

// madeOnce is the project's files, made once for every test that only reads them.
var madeOnce = sync.OnceValues(Files)

// projectFiles is the project's files, failing the test when they can't be made. They are every test's, to be read and
// never written.
func projectFiles(test *testing.T) []File {
	test.Helper()
	files, filesError := madeOnce()
	if filesError != nil {
		test.Fatal(filesError)
	}
	return files
}

// The project is the same bytes each time it is made, and the bytes its pinned digest names.
func TestTheProjectIsTheSameBytesEveryTime(test *testing.T) {
	test.Parallel()
	again, againError := Files()
	if againError != nil {
		test.Fatal(againError)
	}
	first, second := Digest(projectFiles(test)), Digest(again)
	if first != second {
		test.Errorf("two makings of the project have the digests %s and %s", first, second)
	}
	if first != pinnedDigest {
		test.Errorf("the project's digest is %s, and pinnedDigest says %s: if the project was meant to change, write "+
			"the new digest there, and the next landing's TypeScript times compare with none before it", first,
			pinnedDigest)
	}
}

// The digest tells apart two projects that differ in a path, in a byte, or only in where one part ends and the next
// begins.
func TestTheDigestNamesPathsAndContents(test *testing.T) {
	test.Parallel()
	digests := map[string]string{}
	for name, files := range map[string][]File{
		"a file":              {{Path: "a.ts", Contents: []byte("bc")}},
		"another path":        {{Path: "b.ts", Contents: []byte("bc")}},
		"another byte":        {{Path: "a.ts", Contents: []byte("bd")}},
		"a path that ends on": {{Path: "a.tsb", Contents: []byte("c")}},
		"two files":           {{Path: "a.ts", Contents: []byte("b")}, {Path: "c", Contents: nil}},
	} {
		digest := Digest(files)
		if !regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(digest) {
			test.Errorf("%s: the digest %q is not 40 hexadecimal digits", name, digest)
		}
		if other, found := digests[digest]; found {
			test.Errorf("%s and %s have one digest, %s", name, other, digest)
		}
		digests[digest] = name
	}
}

// Every file is named once, on a disk that tells no capital from a small letter too, and in the order of its path.
func TestEveryFileIsNamedOnce(test *testing.T) {
	test.Parallel()
	seen := map[string]string{}
	var paths []string
	for _, file := range projectFiles(test) {
		if other, found := seen[strings.ToLower(file.Path)]; found {
			test.Errorf("the project names %s and %s, one file on a Mac's disk", other, file.Path)
		}
		seen[strings.ToLower(file.Path)] = file.Path
		paths = append(paths, file.Path)
	}
	if !slices.IsSorted(paths) {
		test.Error("the files aren't in the order of their paths")
	}
}

// Most files import the hub, so an edit to it is the edit that reaches the most.
func TestMostFilesImportTheHub(test *testing.T) {
	test.Parallel()
	files := projectFiles(test)
	specifier := "'@project/" + strings.TrimSuffix(HubPath, path.Ext(HubPath)) + "'"
	importing, hubs := 0, 0
	for _, file := range files {
		if strings.Contains(string(file.Contents), specifier) {
			importing++
		}
		if file.Path == HubPath {
			hubs++
		}
	}
	if hubs != 1 {
		test.Fatalf("the project holds the hub, %s, %d times", HubPath, hubs)
	}
	if importing*2 <= len(files) {
		test.Errorf("%d of the project's %d files import the hub, want most", importing, len(files))
	}
}

// No two modules are copies of one another: with each one's own names taken out of its files, no two are the same.
func TestNoModuleIsACopyOfAnother(test *testing.T) {
	test.Parallel()
	contents := map[string]string{}
	for _, file := range projectFiles(test) {
		contents[file.Path] = string(file.Contents)
	}
	seen := map[string]string{}
	for _, each := range modules() {
		var whole strings.Builder
		for _, file := range moduleFiles {
			fileName := file.before + each.Name + file.after + path.Ext(file.template)
			whole.WriteString(contents[path.Join("source", file.folder, each.Area, fileName)])
		}
		plain := strings.NewReplacer(each.Name, "Name", each.Variable, "name", each.Phrase, "phrase", each.Area,
			"area").Replace(whole.String())
		if plain == "" {
			test.Fatalf("no file of %s was found", each.Name)
		}
		if other, found := seen[plain]; found {
			test.Errorf("%s is %s under another name", each.Name, other)
		}
		seen[plain] = each.Name
	}
}

// No two modules have one name, since a file imports another's exports by name alone. The modules a module holds are all
// of a lower index, so the imports make no circle, and exactly plantedCount modules hold the function a run finds
// something in.
func TestTheModulesAreLayersAndAFewArePlanted(test *testing.T) {
	test.Parallel()
	planted := 0
	named := map[string]int{}
	for _, each := range modules() {
		if other, found := named[each.Name]; found {
			test.Errorf("modules %d and %d are both named %s", other, each.Index, each.Name)
		}
		named[each.Name] = each.Index
		if each.Planted {
			planted++
		}
		for _, parent := range each.Parents {
			if parent.Index >= each.Index {
				test.Errorf("%s, module %d, holds %s, module %d, so their imports may make a circle", each.Name,
					each.Index, parent.Name, parent.Index)
			}
		}
	}
	if planted != plantedCount {
		test.Errorf("%d modules hold the planted function, want %d", planted, plantedCount)
	}
}

// A run over the project stays in cohere's own process, where a Mac counts its instructions. cohere checks a project in
// a child when discovery finds several, or a folder or file name that is a finding of the root's own: a folder whose
// name abbreviates a word, or a file of a `tests` folder not in PascalCase.
func TestNothingInTheProjectMovesARunToAChild(test *testing.T) {
	test.Parallel()
	noRuleNames := file_name_words.NewRuleNames(nil)
	markers := 0
	for _, file := range projectFiles(test) {
		segments := strings.Split(file.Path, "/")
		switch segments[len(segments)-1] {
		case "tsconfig.json", "Package.swift", "go.mod", "go.work":
			markers++
		}
		parent := ""
		for _, folder := range segments[:len(segments)-1] {
			if finding, found := file_name_words.FolderAbbreviated(parent, folder, noRuleNames); found {
				test.Errorf("%s sits in the folder %s, which abbreviates %v", file.Path, folder,
					finding.Entry.Expansions)
			}
			if folder == "tests" {
				test.Errorf("%s sits in a tests folder, whose files' names the root judges", file.Path)
			}
			parent = folder
		}
	}
	if markers != 1 {
		test.Errorf("the project holds %d files that each make a project, want its one tsconfig.json", markers)
	}
}

// Writing lays the files byte for byte in a directory it makes, says the project's digest, and refuses a directory that
// holds something already, leaving it as it was.
func TestWriteLaysTheProjectInAnEmptyDirectoryAlone(test *testing.T) {
	test.Parallel()
	directory := filepath.Join(test.TempDir(), "project")
	digest, writeError := Write(directory)
	if writeError != nil {
		test.Fatal(writeError)
	}
	files := projectFiles(test)
	if want := Digest(files); digest != want {
		test.Errorf("writing said the digest %s, want %s", digest, want)
	}
	for _, file := range files {
		written, readError := os.ReadFile(filepath.Join(directory, filepath.FromSlash(file.Path)))
		if readError != nil {
			test.Fatal(readError)
		}
		if string(written) != string(file.Contents) {
			test.Fatalf("%s was written with other bytes than its own", file.Path)
		}
	}

	held := test.TempDir()
	if keepError := os.WriteFile(filepath.Join(held, "Kept.ts"), []byte("kept\n"), 0o644); keepError != nil {
		test.Fatal(keepError)
	}
	if _, refusal := Write(held); refusal == nil || !strings.Contains(refusal.Error(), "Kept.ts") {
		test.Errorf("writing into a directory that holds Kept.ts said %v, want a refusal naming it", refusal)
	}
	entries, listError := os.ReadDir(held)
	if listError != nil {
		test.Fatal(listError)
	}
	if len(entries) != 1 {
		test.Errorf("a refused writing left %d entries in the directory, want the 1 it held", len(entries))
	}
}
