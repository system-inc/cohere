package guard

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/guard_overlay"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// guardOverlay is the overlay the guards here read the rule packages through: the file guard_overlay.Variable names, as
// file path to contents, or nil when it names none.
//
// The guards load the rule packages with internal/testing/go_types, which runs `go list` and then parses every file
// itself, from disk. `go test -overlay x.json` reaches neither: the flag builds the test binary and stops there, and
// nothing in the binary can see it (measured: no build setting records it, and the environment is untouched). So a
// guard run that way checked the working tree while the command line said it checked the overlay, and two wrong
// "dispatch green" claims went through on it. `steward test`, the road a test run takes, carries an -overlay on its
// command line in `GOFLAGS` for the build and names it in guard_overlay.Variable for the guards
// (command/steward/overlay.go); this hands its contents to the loader's own parser, which keeps the flag out of the go
// commands it runs, since go list only answers for the files the loader reads anyway and a runner of prebuilt tests
// refuses it. A run whose `GOFLAGS` names an overlay the variable doesn't is refused in TestMain
// (overlayNamedOnlyInGoFlags), so the spelling that can't reach the guards never fails quietly.
func guardOverlay(test *testing.T) map[string][]byte {
	test.Helper()
	return guardOverlayFrom(test, os.Getenv(guard_overlay.Variable))
}

// guardOverlayFrom is guardOverlay reading overlayFile in place of guard_overlay.Variable, so the tests that prove a
// named overlay is what the guards read can name one without test.Setenv, and run in parallel (#nxgt2ca).
func guardOverlayFrom(test *testing.T, overlayFile string) map[string][]byte {
	test.Helper()
	if overlayFile == "" {
		return nil
	}
	overlay, readOverlayError := readOverlay(overlayFile)
	if readOverlayError != nil {
		test.Fatalf("%s names the overlay %s, and the guards cannot read it: %v", guard_overlay.Variable, overlayFile,
			readOverlayError)
	}
	return overlay
}

// overlayNamedOnlyInGoFlags is the overlay goFlags, a run's `GOFLAGS`, names when overlay, what guard_overlay.Variable
// names, isn't it, or nothing: such a run built its test binary through an overlay its guards would never read.
func overlayNamedOnlyInGoFlags(goFlags string, overlay string) string {
	for _, flag := range strings.Fields(goFlags) {
		name, value, _ := strings.Cut(flag, "=")
		if (name == "-overlay" || name == "--overlay") && value != overlay {
			return value
		}
	}
	return ""
}

// readOverlay reads a `go build -overlay` file into file path to contents.
//
// Paths must be absolute. The go command resolves a relative one against its own working directory, and
// this binary runs in its package's directory and loads from the module root, so a relative path would
// name a different file at each layer. A deleted file ("" as its replacement) is refused too: the loader
// can replace a file's contents but has no way to say a file is absent, so the guard would read it.
func readOverlay(path string) (map[string][]byte, error) {
	if !filepath.IsAbs(path) {
		return nil, fmt.Errorf("the overlay path %s is relative; name it absolutely", path)
	}
	encoded, readError := os.ReadFile(path)
	if readError != nil {
		return nil, readError
	}
	var file struct {
		Replace map[string]string
	}
	if decodeError := json.Unmarshal(encoded, &file); decodeError != nil {
		return nil, fmt.Errorf("reading %s as an overlay: %w", path, decodeError)
	}
	overlay := map[string][]byte{}
	for target, replacement := range file.Replace {
		if !filepath.IsAbs(target) || (replacement != "" && !filepath.IsAbs(replacement)) {
			return nil, fmt.Errorf("the overlay entry %s -> %s is relative; name both absolutely", target, replacement)
		}
		if replacement == "" {
			return nil, fmt.Errorf(
				"the overlay deletes %s, which the loader cannot express, so the guard would still read it",
				target,
			)
		}
		contents, readError := os.ReadFile(replacement)
		if readError != nil {
			return nil, fmt.Errorf("reading the overlay's replacement for %s: %w", target, readError)
		}
		overlay[target] = contents
	}
	return overlay, nil
}

// writeOverlay writes an overlay file replacing target with contents, and returns the overlay file's path.
func writeOverlay(test *testing.T, target string, contents string) string {
	test.Helper()
	directory := test.TempDir()
	replacement := filepath.Join(directory, filepath.Base(target))
	if writeError := os.WriteFile(replacement, []byte(contents), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	encoded, encodeError := json.Marshal(map[string]map[string]string{"Replace": {target: replacement}})
	if encodeError != nil {
		test.Fatal(encodeError)
	}
	overlayFile := filepath.Join(directory, "overlay.json")
	if writeError := os.WriteFile(overlayFile, encoded, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	return overlayFile
}

// overlayFixturePath is the absolute path of name in overlayFixtureTree, as the loader names its files, so an
// overlay entry for it replaces what the load reads.
func overlayFixturePath(test *testing.T, name string) string {
	test.Helper()
	path, absolutePathError := filepath.Abs(filepath.Join("testdata", "guard_overlay", name))
	if absolutePathError != nil {
		test.Fatal(absolutePathError)
	}
	return path
}

// The creating-getter guard reads the overlay its run names: a GetLocals call that exists only in the
// overlay is caught, and the working tree, which has none, is not what was read. The overlay plants into
// overlayFixtureTree, loaded as the guard loads the rule packages, so the probe pays for a load of a few files.
func TestTheCreatingGetterGuardReadsTheNamedOverlay(test *testing.T) {
	test.Parallel()

	path := overlayFixturePath(test, "locals.go")
	original, readError := os.ReadFile(path)
	if readError != nil {
		test.Fatal(readError)
	}
	planted := strings.Replace(string(original), "range node.Locals()", "range ast.GetLocals(node)", 1)
	if planted == string(original) {
		test.Fatal("the fixture no longer ranges over node.Locals(), so the plant missed; update the probe")
	}
	calls := creatingGetterCalls(test, lintPackages(
		test,
		overlayFixtureTree,
		guardOverlayFrom(test, writeOverlay(test, path, planted)),
	))
	if len(calls) != 1 || !strings.Contains(calls[0], "locals.go") || !strings.HasSuffix(calls[0], "GetLocals") {
		test.Fatalf("a GetLocals call that exists only in the named overlay was not caught: %v", calls)
	}
}

// The TypeReach guard reads the overlay its run names: a Shapes claim added only in the overlay, to a rule
// the scan finds reading an imported declaration's text, is caught. The rule is overlayFixtureTree's, loaded as the
// guard loads the rule packages, so the probe pays for a load of a few files.
func TestTheTypeReachGuardReadsTheNamedOverlay(test *testing.T) {
	test.Parallel()

	file := overlayFixturePath(test, "reads_imported_text.go")
	original, readError := os.ReadFile(file)
	if readError != nil {
		test.Fatal(readError)
	}
	planted, plantShapesClaimError := plantShapesClaim(original)
	if plantShapesClaimError != nil {
		test.Fatalf("%s: %v", file, plantShapesClaimError)
	}
	if string(planted) == string(original) {
		test.Fatalf("%s already claims Shapes on disk, so the overlay would plant nothing; update the fixture", file)
	}
	scan := scanTypeReach(test, overlayFixtureTree, lintPackages(
		test,
		overlayFixtureTree,
		guardOverlayFrom(test, writeOverlay(test, file, string(planted))),
	))
	target := "guard-overlay/reads-imported-text"
	caught := false
	for _, name := range scan.claims {
		caught = caught || (name == target && scan.mayReadImportedText[name])
	}
	if !caught {
		test.Fatalf("a Shapes claim on %s that exists only in the named overlay was not caught", target)
	}
}

// plantShapesClaim returns a rule file whose rule.Rule literal claims TypeReach Shapes: the literal's own
// TypeReach replaced, or one added before its first element. Found by parsing, not by matching text, so
// a column-aligned `Name:` or any other spelling of the literal is planted the same way, and spelled with
// the literal's own package qualifier.
func plantShapesClaim(source []byte) ([]byte, error) {
	file, parseFileError := parser.ParseFile(token.NewFileSet(), "", source, 0)
	if parseFileError != nil {
		return nil, parseFileError
	}
	var literal *ast.CompositeLit
	var qualifier string
	ast.Inspect(file, func(node ast.Node) bool {
		if literal != nil {
			return false
		}
		candidate, ok := node.(*ast.CompositeLit)
		if !ok {
			return true
		}
		selector, isRule := ruleLiteralSelector(candidate.Type)
		if !isRule {
			return true
		}
		if identifier, ok := selector.X.(*ast.Ident); ok && len(candidate.Elts) > 0 {
			literal, qualifier = candidate, identifier.Name
		}
		return false
	})
	if literal == nil {
		return nil, fmt.Errorf("no rule.Rule literal with elements")
	}
	// Offsets in a file parsed alone start at 1.
	offset := func(position token.Pos) int { return int(position) - 1 }
	claim := qualifier + ".TypeReachShapes"
	for _, element := range literal.Elts {
		pair, ok := element.(*ast.KeyValueExpr)
		if key, isIdentifier := pair.Key.(*ast.Ident); ok && isIdentifier && key.Name == "TypeReach" {
			return slices.Concat(
				source[:offset(pair.Value.Pos())],
				[]byte(claim),
				source[offset(pair.Value.End()):],
			), nil
		}
	}
	first := offset(literal.Elts[0].Pos())
	return slices.Concat(source[:first], []byte("TypeReach: "+claim+",\n"), source[first:]), nil
}

// The plant works on every rule there is, read back the way the scan reads a claim, so it plants into any
// rule a probe hands it, the fixture's above or one of cohere's.
func TestAShapesClaimPlantsIntoEveryRuleFile(test *testing.T) {
	test.Parallel()

	root, absolutePathError := filepath.Abs("../../..")
	if absolutePathError != nil {
		test.Fatal(absolutePathError)
	}
	files := goFilesBelow(test, filepath.Join(root, "internal/typescript_language/rules"), 1)
	planted := 0
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		original, readError := os.ReadFile(path)
		if readError != nil {
			test.Fatal(readError)
		}
		parsed, parseFileError := parser.ParseFile(token.NewFileSet(), path, original, 0)
		if parseFileError != nil {
			test.Fatal(parseFileError)
		}
		name := readRuleLiteral(parsed).name
		if name == "" {
			continue
		}
		result, plantShapesClaimError := plantShapesClaim(original)
		if plantShapesClaimError != nil {
			test.Errorf("%s: %v", path, plantShapesClaimError)
			continue
		}
		reparsed, parseFileError := parser.ParseFile(token.NewFileSet(), path, result, 0)
		if parseFileError != nil {
			test.Errorf("%s: the planted file does not parse: %v", path, parseFileError)
			continue
		}
		if read := readRuleLiteral(reparsed); read.name != name || !read.claimsShapes {
			test.Errorf(
				"%s: planted, the rule reads as %q claiming Shapes %v, want %q claiming it",
				path,
				read.name,
				read.claimsShapes,
				name,
			)
		}
		planted++
	}
	if planted < 100 {
		test.Fatalf("planted into %d rule files, too few to be every rule", planted)
	}
}

// reactPragmaOwnFileCall is the rule's own-file pragma call, matched whatever the rule names its context
// parameter, so a rename of that parameter never breaks the fixture below.
var reactPragmaOwnFileCall = regexp.MustCompile(`rule\.IsReactPragmaBinding\([A-Za-z_][A-Za-z0-9_]*\.SourceFile,`)

// A pragma reader may inspect the home file's declarations only when home is the rule's own file. Runtime
// identifier checks alone cannot establish that argument at a call site; the scan must check it too. The
// fixture's rule calls the reader as the React rules do and claims Shapes, so the scan admits it, and an
// overlay handing the reader an arbitrary home must turn it refused. That the React rules' own calls are
// admitted is the TypeReach guard's to say, since each of them claims Shapes too.
func TestPragmaReaderTrustRequiresTheRulesOwnSourceFile(test *testing.T) {
	test.Parallel()

	target := overlayFixturePath(test, "pragma_binding.go")
	original, readError := os.ReadFile(target)
	if readError != nil {
		test.Fatal(readError)
	}
	matches := reactPragmaOwnFileCall.FindAllString(string(original), -1)
	if len(matches) != 1 {
		test.Fatalf("fixture must replace exactly one pragma call, found %d", len(matches))
	}
	planted := map[string][]byte{target: []byte(
		strings.Replace(string(original), matches[0], "rule.IsReactPragmaBinding(ast.GetSourceFileOfNode(callee),", 1),
	)}
	name := "guard-overlay/pragma-binding"
	baseline := scanTypeReach(test, overlayFixtureTree, lintPackages(test, overlayFixtureTree, nil))
	if !slices.Contains(baseline.claims, name) {
		test.Fatalf("the scan found no Shapes claim on %s, so it proved nothing: %v", name, baseline.claims)
	}
	if baseline.mayReadImportedText[name] {
		test.Errorf("%s: own-file pragma call refused", name)
	}
	if !scanTypeReach(test, overlayFixtureTree,
		lintPackages(test, overlayFixtureTree, planted)).mayReadImportedText[name] {
		test.Errorf("%s: arbitrary-home pragma call trusted", name)
	}
}

// What the TypeReach scan refuses is what a rule judges by, wherever it sits: another file's text reached through
// functions that call each other is found whichever rule is read first, while text only a program fingerprint reads,
// another file's nodes, the judged file's own tags, and a rule that is only named are all admitted. Each overlay turns
// one admitted read into one of another file's text while judging, which must turn that rule refused.
func TestTheTypeReachScanReadsWhatARuleJudgesBy(test *testing.T) {
	test.Parallel()

	scan := scanTypeReach(test, overlayFixtureTree, lintPackages(test, overlayFixtureTree, nil))
	for name, want := range map[string]bool{
		"guard-overlay/calls-back-first":    true,
		"guard-overlay/calls-back-second":   true,
		"guard-overlay/reads-imported-text": true,
		"guard-overlay/fingerprints-text":   false,
		"guard-overlay/names-another-rule":  false,
		"guard-overlay/reads-own-tags":      false,
		"guard-overlay/reads-own-comments":  false,
		"guard-overlay/reads-every-file":    false,
	} {
		if got := scan.mayReadImportedText[name]; got != want {
			test.Errorf("%s may read imported text: %v, want %v (%s)", name, got, want, scan.reason[name])
		}
	}
	// The fixture's tree loads no other package, so what a rule here calls of package rule is a function it can't read.
	if scan.unread["guard-overlay/reads-every-file"] == "" {
		test.Error("a rule that calls a function the scan holds no body of was taken for one that reaches nothing")
	}
	if !scan.fingerprinted["guard-overlay/fingerprints-text"] || scan.fingerprinted["guard-overlay/calls-back-first"] {
		test.Error("the scan misread which rule has a program fingerprint")
	}

	const everyFile = "guard-overlay/reads-every-file"
	const everyFileRead = "if len(sourceFile.Statements.Nodes) == 0 {"
	for _, plant := range []struct{ rule, file, read, planted, imported string }{
		{"guard-overlay/fingerprints-text", "fingerprints_text.go", "if declaration.Body() != nil {",
			"if ast.GetSourceFileOfNode(declaration).Text() != \"\" {", ""},
		{"guard-overlay/reads-own-tags", "reads_own_tags.go", "doc_tags.InFile(ruleContext.SourceFile,",
			"doc_tags.InFile(ast.GetSourceFileOfNode(node),", ""},
		{"guard-overlay/reads-own-comments", "reads_own_comments.go", "HasCommentsInRange(ruleContext.SourceFile,",
			"HasCommentsInRange(ast.GetSourceFileOfNode(node),", ""},
		{"guard-overlay/reads-own-comments", "reads_own_comments.go", "len(comments.ForFile(ruleContext)) != 0",
			"len(comments.ForFile(rule.Context{SourceFile: ast.GetSourceFileOfNode(node)})) != 0", ""},
		{everyFile, "reads_every_file.go", everyFileRead, "if sourceFile.Text() == \"\" {", ""},
		{everyFile, "reads_every_file.go", everyFileRead, "if contents, _ := " +
			"ruleContext.Program.FileSystem().ReadFile(sourceFile.FileName()); contents == \"\" {", ""},
		{everyFile, "reads_every_file.go", everyFileRead,
			"if sourceFile != nil && ruleContext.Program.FileSystem().Stat(\"/Order.ts\").Size() == 0 {", ""},
		{everyFile, "reads_every_file.go", everyFileRead,
			"if contents, _ := os.ReadFile(sourceFile.FileName().AsString()); len(contents) == 0 {", "os"},
		{everyFile, "reads_every_file.go", everyFileRead, "if sourceFile.Hash == (ast.SourceFile{}).Hash {", ""},
		{everyFile, "reads_every_file.go", everyFileRead,
			"if (interface{ Text() string })(sourceFile).Text() == \"\" {", ""},
		{everyFile, "reads_every_file.go", everyFileRead,
			"if scanner.GetScannerForSourceFile(sourceFile, 0).Text() == \"\" {",
			"github.com/microsoft/TypeScript/tsc/shim/scanner"},
		{everyFile, "reads_every_file.go", everyFileRead,
			"if (struct{ *ast.SourceFile }{sourceFile}).Text() == \"\" {", ""},
		{everyFile, "reads_every_file.go", everyFileRead, "words := scanner.GetScannerForSourceFile(sourceFile, 0)\n" +
			"words.SetSkipTrivia(false)\nif words.TokenText() == \"\" {",
			"github.com/microsoft/TypeScript/tsc/shim/scanner"},
		{everyFile, "reads_every_file.go", everyFileRead, "if (genericReader[string]{}).isEmpty(sourceFile) {", ""},
		{everyFile, "reads_every_file.go", everyFileRead, "var reader emptinessReader = genericReader[string]{}\n" +
			"if reader.isEmpty(sourceFile) {", ""},
		// A context framed on another file reads it as the rule's own.
		{everyFile, "reads_every_file.go", everyFileRead, "framed := struct{ rule.Context }{ruleContext}\n" +
			"framed.SourceFile = sourceFile\nif framed.Context.SourceFile.Text() == \"\" {", ""},
		{everyFile, "reads_every_file.go", everyFileRead, "framed := ruleContext\nframed.SourceFile = sourceFile\n" +
			"if framed.SourceFile.Text() == \"\" {", ""},
		{everyFile, "reads_every_file.go", everyFileRead,
			"if (rule.Context{SourceFile: sourceFile}).SourceFile.Text() == \"\" {", ""},
	} {
		target := overlayFixturePath(test, plant.file)
		original, readError := os.ReadFile(target)
		if readError != nil {
			test.Fatal(readError)
		}
		planted := strings.Replace(string(original), plant.read, plant.planted, 1)
		if planted == string(original) {
			test.Fatalf("%s no longer holds %q, so the plant missed; update the probe", plant.file, plant.read)
		}
		if plant.imported != "" {
			planted = strings.Replace(planted, "import (\n", "import (\n\t\""+plant.imported+"\"\n", 1)
		}
		judging := scanTypeReach(test, overlayFixtureTree,
			lintPackages(test, overlayFixtureTree, map[string][]byte{target: []byte(planted)}))
		if !judging.mayReadImportedText[plant.rule] {
			test.Errorf("%s was admitted reading another file's text while judging, by %s", plant.rule, plant.planted)
		}
	}
}

// A rule on shapes may read a package.json while judging only when its program fingerprint reads it too, since nothing
// else in its key would move when the file does.
func TestAManifestARuleReadsIsInItsFingerprint(test *testing.T) {
	test.Parallel()
	const name = "guard-overlay/reads-manifest"
	const held = `rule.InstalledPackageVersion(program, "/node_modules/effect")`

	scan := scanTypeReach(test, overlayFixtureTree, lintPackages(test, overlayFixtureTree, nil))
	if !slices.Contains(scan.claims, name) || scan.mayReadImportedText[name] || scan.readsOutsideTheKey[name] != "" {
		test.Errorf("%s reads a manifest its fingerprint holds, and was refused: %q %q", name, scan.reason[name],
			scan.readsOutsideTheKey[name])
	}
	target := overlayFixturePath(test, "reads_manifest.go")
	original, readError := os.ReadFile(target)
	if readError != nil {
		test.Fatal(readError)
	}
	planted := strings.Replace(string(original), held, "program.GetCurrentDirectory()", 1)
	if planted == string(original) {
		test.Fatalf("the fixture no longer holds %q, so the plant missed; update the probe", held)
	}
	judging := scanTypeReach(test, overlayFixtureTree,
		lintPackages(test, overlayFixtureTree, map[string][]byte{target: []byte(planted)}))
	if judging.readsOutsideTheKey[name] == "" {
		test.Errorf("%s was admitted reading a manifest its fingerprint doesn't hold", name)
	}
}

// A claim to Shapes the scan can't read is one it would never judge, so each spelling of one is refused: a name or a
// TypeReach held in a constant, and a second rule in a file, which is judged for its first.
func TestTheTypeReachScanRefusesAClaimItCannotRead(test *testing.T) {
	test.Parallel()

	target := overlayFixturePath(test, "reads_every_file.go")
	original, readError := os.ReadFile(target)
	if readError != nil {
		test.Fatal(readError)
	}
	if unwritten := scanTypeReach(test, overlayFixtureTree,
		lintPackages(test, overlayFixtureTree, nil)).unwrittenClaims; len(unwritten) != 0 {
		test.Fatalf("the fixtures' own claims, all written out, were refused: %v", unwritten)
	}
	const name = "\"guard-overlay/reads-every-file\""
	const reach = "rule.TypeReachShapes"
	for _, plant := range []struct{ read, planted, added, want string }{
		{name, "everyFileName", "const everyFileName = " + name, "write the name out"},
		{reach, "everyFileReach", "const everyFileReach = " + reach, "so its claim is never judged"},
		{name, name, "var SecondRule = rule.Rule[rule.NoOptions]{\n\tName: \"guard-overlay/second\",\n\tTypeReach: " +
			reach + ",\n}", "give it a file of its own"},
	} {
		if strings.Count(string(original), plant.read) != 1 {
			test.Fatalf("reads_every_file.go no longer holds %s once, so the plant missed; update the probe",
				plant.read)
		}
		planted := strings.Replace(string(original), plant.read, plant.planted, 1) + "\n" + plant.added + "\n"
		unwritten := scanTypeReach(test, overlayFixtureTree, lintPackages(test, overlayFixtureTree,
			map[string][]byte{target: []byte(planted)})).unwrittenClaims
		if len(unwritten) != 1 || !strings.Contains(unwritten[0], plant.want) {
			test.Errorf("planted %s, the scan refused %v, want one refusal saying %q", plant.added, unwritten,
				plant.want)
		}
	}
}

// What a rule runs by is what it registers, so a claim set after its literal, or one the scan misread, is told apart
// from what the scan judged, both ways round.
func TestAClaimUnlikeTheRegistrysIsSaid(test *testing.T) {
	test.Parallel()

	entry := func(name string, reach rule.TypeReach, isFingerprinted bool) rule.Entry {
		return rule.Entry{Traits: rule.Traits{Name: name, TypeReach: reach, HasProgramFingerprint: isFingerprinted}}
	}
	scan := typeReachScan{claims: []string{"judged"}, fingerprinted: map[string]bool{"judged": true}}
	judged := entry("judged", rule.TypeReachShapes, true)
	if differences := claimsUnlikeTheRegistry(scan, []rule.Entry{
		judged, entry("on-contents", rule.TypeReachContents, false),
	}); len(differences) != 0 {
		test.Errorf("claims read as they are registered were told apart: %v", differences)
	}
	for _, unlike := range []struct {
		entries []rule.Entry
		want    string
	}{
		{[]rule.Entry{judged, entry("set-later", rule.TypeReachShapes, false)},
			"\"set-later\" is registered with TypeReach"},
		{[]rule.Entry{entry("judged", rule.TypeReachContents, true)}, "\"judged\" is registered with TypeReach"},
		{[]rule.Entry{entry("judged", rule.TypeReachShapes, false)},
			"\"judged\" is registered with a ProgramFingerprint"},
		{nil, "\"judged\" claims TypeReach Shapes and isn't registered"},
	} {
		differences := claimsUnlikeTheRegistry(scan, unlike.entries)
		if len(differences) != 1 || !strings.Contains(differences[0], unlike.want) {
			test.Errorf("told apart %v, want one difference saying %q", differences, unlike.want)
		}
	}
}

// A run whose `GOFLAGS` names an overlay guard_overlay.Variable doesn't is told so, in every spelling, since the seal
// drops `GOFLAGS` and the guards would check the working tree; one the variable names too, or a run with no overlay,
// isn't.
func TestAnOverlayNamedOnlyInGoFlagsIsFound(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		goFlags string
		overlay string
		want    string
	}{
		{"-overlay=/tmp/x.json", "", "/tmp/x.json"},
		{"-trimpath --overlay=/tmp/x.json", "", "/tmp/x.json"},
		{"-overlay=/tmp/x.json", "/tmp/y.json", "/tmp/x.json"},
		{"-overlay=/tmp/x.json", "/tmp/x.json", ""},
		{"-trimpath -buildvcs=false", "", ""},
		{"", "/tmp/x.json", ""},
	} {
		if got := overlayNamedOnlyInGoFlags(testCase.goFlags, testCase.overlay); got != testCase.want {
			test.Errorf("GOFLAGS %q with %s=%q: found %q, want %q", testCase.goFlags, guard_overlay.Variable,
				testCase.overlay, got, testCase.want)
		}
	}
}
