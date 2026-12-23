package adamic

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// ordinaryFile is one file of a `=== name` archive.
type ordinaryFile struct{ name, text string }

// ordinaryFiles reads an archive of testdata/zz_ordinary, in the order it is written.
func ordinaryFiles(test *testing.T, archive string) []ordinaryFile {
	test.Helper()
	contents, readError := os.ReadFile(filepath.Join("testdata", "zz_ordinary", archive))
	if readError != nil {
		test.Fatal(readError)
	}
	var files []ordinaryFile
	for line := range strings.Lines(string(contents)) {
		if name, isName := strings.CutPrefix(line, "=== "); isName {
			files = append(files, ordinaryFile{name: strings.TrimSpace(name)})
		} else if len(files) != 0 {
			files[len(files)-1].text += line
		}
	}
	return files
}

// ordinaryGuards is every rule an adamic rule asks about at an error everywhere, as the public sets have them.
func ordinaryGuards() rule_testing.Guards {
	guards := rule_testing.Guards{}
	for _, name := range []string{
		"@typescript-eslint/no-unsafe-return", NoOptionalWidening.Name, NoHiddenKeyWrite.Name, InvariantMutable.Name,
		NominalClass.Name, SingleSpread.Name, NoTypePredicate.Name, NoIndexedAccessWrite.Name,
	} {
		guards[name] = rule_testing.GuardOnEverywhere
	}
	return guards
}

// ordinaryRun logs what one rule says of one program, and is how many findings it makes.
type ordinaryRun func(test *testing.T, files map[string]string, subject string) int

// ordinaryRunOf is the run of one rule, with no options.
func ordinaryRunOf[Options any](subject rule.Rule[Options]) ordinaryRun {
	return func(test *testing.T, files map[string]string, under string) int {
		test.Helper()
		result := rule_testing.RunTypedFilesGuarded(test, subject, files, under, rule.Given[Options]{}, ordinaryGuards())
		text := rule_testing.FixtureText(files[under])
		for _, diagnostic := range result.Diagnostics {
			line := strings.Count(text[:diagnostic.Range.Pos()], "\n") + 1
			test.Logf("SAYS\t%s\t%s\t%d\t%s\t%s\t%s", under, strings.TrimPrefix(subject.Name, "adamic/"), line,
				diagnostic.Message.Id,
				strings.Join(strings.Fields(text[diagnostic.Range.Pos():diagnostic.Range.End()]), " "),
				diagnostic.Message.Description)
		}
		return len(result.Diagnostics)
	}
}

// ordinaryControl must report by no-optional-widening at its third line and by invariant-mutable at its sixth, and
// throws in Node by either.
var ordinaryControl = ordinaryFile{name: "00-control.ts", text: `const labelled = { x: 1, y: 'text' };
const narrow: { x: number } = labelled;
const seen: { x: number; y?: number } = narrow;
console.log((seen.y ?? 0).toFixed());
const names: string[] = ['a'];
const mixed: (string | number)[] = names;
mixed.push(1);
console.log(names.map((name) => name.toUpperCase()));
`}

// runOrdinary runs a rule over the control and every program.
func runOrdinary(test *testing.T, run ordinaryRun, isControlled bool) {
	test.Helper()
	runArchive(test, run, isControlled, "programs.txtar")
}

// runArchive runs a rule over the control and every program of one archive.
func runArchive(test *testing.T, run ordinaryRun, isControlled bool, archive string) {
	test.Helper()
	support := map[string]string{}
	for _, file := range ordinaryFiles(test, "support.txtar") {
		support[file.name] = file.text
	}
	if os.Getenv("ZZ_EXACT_OPTIONAL") != "" {
		support["tsconfig.json"] = strings.Replace(support["tsconfig.json"], `"strict": true,`,
			`"strict": true, "exactOptionalPropertyTypes": true,`, 1)
	}
	for _, program := range append([]ordinaryFile{ordinaryControl}, ordinaryFiles(test, archive)...) {
		files := withOrdinary(support, program)
		count := run(test, files, program.name)
		test.Logf("COUNT\t%s\t%d", program.name, count)
		if isControlled && program.name == ordinaryControl.name && count == 0 {
			test.Error("the control reported nothing")
		}
	}
}

// withOrdinary is support with one program beside it.
func withOrdinary(support map[string]string, program ordinaryFile) map[string]string {
	files := map[string]string{program.name: program.text}
	for name, text := range support {
		files[name] = text
	}
	return files
}

// ordinaryRuns is every adamic rule of the public sets.
var ordinaryRuns = []struct {
	name string
	run  ordinaryRun
}{
	{InvariantMutable.Name, ordinaryRunOf(InvariantMutable)},
	{NoAmbientDeclarations.Name, ordinaryRunOf(NoAmbientDeclarations)},
	{NoCrossEnumNarrowing.Name, ordinaryRunOf(NoCrossEnumNarrowing)},
	{NoDefiniteAssignment.Name, ordinaryRunOf(NoDefiniteAssignment)},
	{NoHiddenKeyWrite.Name, ordinaryRunOf(NoHiddenKeyWrite)},
	{NoIndexedAccessWrite.Name, ordinaryRunOf(NoIndexedAccessWrite)},
	{NoInstanceofRedefinition.Name, ordinaryRunOf(NoInstanceofRedefinition)},
	{NoMarkConstruction.Name, ordinaryRunOf(NoMarkConstruction)},
	{NoOptionalWidening.Name, ordinaryRunOf(NoOptionalWidening)},
	{NoPrivateStateClone.Name, ordinaryRunOf(NoPrivateStateClone)},
	{NoPrototypeMemberCopy.Name, ordinaryRunOf(NoPrototypeMemberCopy)},
	{NoTypePredicate.Name, ordinaryRunOf(NoTypePredicate)},
	{NoUncheckedCast.Name, ordinaryRunOf(NoUncheckedCast)},
	{NoValueClassKey.Name, ordinaryRunOf(NoValueClassKey)},
	{NoVoidWidening.Name, ordinaryRunOf(NoVoidWidening)},
	{NominalClass.Name, ordinaryRunOf(NominalClass)},
	{SingleSpread.Name, ordinaryRunOf(SingleSpread)},
	{UnionWrite.Name, ordinaryRunOf(UnionWrite)},
}

// TestZzOrdinaryEveryRule is every adamic rule over the forty as they stand.
func TestZzOrdinaryEveryRule(test *testing.T) {
	for _, each := range ordinaryRuns {
		test.Run(each.name, func(test *testing.T) { runOrdinary(test, each.run, each.name == NoOptionalWidening.Name) })
	}
}

// TestZzOrdinaryAdviceFollowed is every adamic rule over the programs no-optional-widening reports, each with its
// advice followed.
func TestZzOrdinaryAdviceFollowed(test *testing.T) {
	for _, each := range ordinaryRuns {
		test.Run(each.name, func(test *testing.T) {
			runArchive(test, each.run, each.name == NoOptionalWidening.Name, "no_optional_widening_followed.txtar")
		})
	}
}

// TestZzOrdinaryArchive is every adamic rule over the archive ZZ_ARCHIVE names.
func TestZzOrdinaryArchive(test *testing.T) {
	archive := os.Getenv("ZZ_ARCHIVE")
	if archive == "" {
		test.Skip("name an archive of testdata/zz_ordinary in ZZ_ARCHIVE")
	}
	for _, each := range ordinaryRuns {
		test.Run(each.name, func(test *testing.T) {
			runArchive(test, each.run, each.name == NoOptionalWidening.Name || each.name == InvariantMutable.Name, archive)
		})
	}
}

// folderFiles is every file below directory whose name ends as one of endings, by its path under prefix.
func folderFiles(test *testing.T, directory string, prefix string, endings ...string) map[string]string {
	test.Helper()
	files := map[string]string{}
	walkError := filepath.WalkDir(directory, func(path string, entry os.DirEntry, pathError error) error {
		if pathError != nil || entry.IsDir() {
			return pathError
		}
		for _, ending := range endings {
			if strings.HasSuffix(path, ending) {
				contents, readError := os.ReadFile(path)
				if readError != nil {
					return readError
				}
				relative, relativeError := filepath.Rel(directory, path)
				files[prefix+filepath.ToSlash(relative)] = string(contents)
				return relativeError
			}
		}
		return nil
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	return files
}

// TestZzOrdinaryFolder is every adamic rule but the copy rule over the programs of the folder ZZ_FOLDER names, with the
// declarations below ZZ_TYPES as their `node_modules/@types`, and over one control for each rule, which must report.
func TestZzOrdinaryFolder(test *testing.T) {
	folder, types := os.Getenv("ZZ_FOLDER"), os.Getenv("ZZ_TYPES")
	if folder == "" || types == "" {
		test.Skip("name a folder of programs in ZZ_FOLDER and one of declarations in ZZ_TYPES")
	}
	support := folderFiles(test, types, "node_modules/", ".d.ts", "package.json")
	support["tsconfig.json"] = strings.NewReplacer(`"types": []`, `"types": ["node"]`,
		`"noUncheckedIndexedAccess": true,`, "").Replace(ordinaryFiles(test, "support.txtar")[0].text)
	if os.Getenv("ZZ_EXACT_OPTIONAL") != "" {
		support["tsconfig.json"] = strings.Replace(support["tsconfig.json"], `"strict": true,`,
			`"strict": true, "exactOptionalPropertyTypes": true,`, 1)
	}
	if os.Getenv("ZZ_UNCHECKED_INDEX") != "" {
		support["tsconfig.json"] = strings.Replace(support["tsconfig.json"], `"strict": true,`,
			`"strict": true, "noUncheckedIndexedAccess": true,`, 1)
	}
	for _, control := range ordinaryFiles(test, "controls.txtar") {
		ruleName := "adamic/" + strings.TrimSuffix(control.name, ".ts")
		for _, each := range ordinaryRuns {
			if each.name == ruleName {
				count := each.run(test, withOrdinary(support, control), control.name)
				test.Logf("CONTROL\t%s\t%d", ruleName, count)
				if count == 0 {
					test.Errorf("the control for %s reported nothing", ruleName)
				}
			}
		}
	}
	names := []string{}
	programs := folderFiles(test, folder, "", ".ts", ".tsx")
	for name := range programs {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		files := withOrdinary(support, ordinaryFile{name: name, text: programs[name]})
		for _, each := range ordinaryRuns {
			if each.name != NoPrototypeMemberCopy.Name {
				each.run(test, files, name)
			}
		}
		test.Logf("RAN\t%s", name)
	}
}

// TestZzOrdinaryOptionalWideningAround is what the rule says of the control's hole where it goes round another way.
func TestZzOrdinaryOptionalWideningAround(test *testing.T) {
	for _, each := range ordinaryRuns {
		test.Run(each.name, func(test *testing.T) {
			runArchive(test, each.run, each.name == NoOptionalWidening.Name, "no_optional_widening_around.txtar")
		})
	}
}

// TestZzOrdinaryOptionalWidening is no-optional-widening over the forty.
func TestZzOrdinaryOptionalWidening(test *testing.T) {
	runOrdinary(test, ordinaryRunOf(NoOptionalWidening), true)
}
