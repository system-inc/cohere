package guard

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// A rule declares exactly what it reads through ctx.Program, and this is what makes that structural
// rather than remembered.
//
// The findings cache decides from the declaration (rule.ProgramReads) whether a rule's findings can be
// replayed and on what key: compiler options and the default library are in the key already, this
// file's module resolution is in the type fingerprint, and anything else keeps the rule out of the
// cache (#b8k3bp6). An undeclared read serves a stale result when what it read changes: zero findings,
// forever, indistinguishable from a clean tree. An overdeclared read keeps a rule out of the cache it
// could have joined. So both directions fail here.
//
// ctx.Program refuses an undeclared read at runtime too, but only on the paths a run happens to take.
// This reads each rule file's syntax, so it covers every path:
//
//   - every method a rule calls on its context's Program, through any chain (`state.ctx.Program`);
//   - every function a rule hands its Program to, by what that function reads, followed through the
//     helpers in the rule packages and in `checking` to a fixed point;
//   - a Program handed to a function this cannot see is refused, since its reads cannot be counted.
//
// Text was what this checked until #ym4v8bc found two holes in it, both in the Tailwind rules. A
// helper that reads the program through a rule.Context hides the read from its callers, so a file that
// reads the program through a context and defines no rule still fails here: such a helper takes a
// rule.Program, and every call site then names ctx.Program. And a declaration in a comment is not a
// declaration: only a ProgramReads key in a composite literal counts.
func TestRulesDeclareExactlyWhatTheyReadOfTheProgram(test *testing.T) {
	test.Parallel()

	ruleFiles := ruleSourceFiles(test)
	if len(ruleFiles) == 0 {
		// A check that found nothing to check passes for the wrong reason, which is the same shape
		// as the defect it guards against.
		test.Fatal("found no rule source files, so this test proved nothing")
	}
	readPaths := append(append(append(append([]string{}, ruleFiles...), checkingSourceFiles(test)...),
		ruleInterfaceSourceFiles(test)...), compilationSourceFiles(test)...)
	helpers := programHelperReads(test, readPaths)
	unmodeledHelpers := unmodeledHelperReads(test, readPaths)
	contextFields := contextFieldsByDirectory(test, ruleFiles)

	sawProgramReader := false
	for _, path := range ruleFiles {
		facts := readProgramFacts(test, path, helpers, contextFields[filepath.Dir(path)])
		if !facts.readsProgram && !facts.readsThroughContext {
			continue
		}
		sawProgramReader = true

		if !facts.definesRule {
			test.Errorf("%s reads the program through a rule.Context and defines no rule, so the rules "+
				"calling it read the program without naming it and nothing makes them declare it. "+
				"Take a rule.Program instead, so each call site names ctx.Program", path)
			continue
		}
		for _, unseen := range facts.unseenCallees {
			test.Errorf("%s hands its Program to %s, which this cannot read, so its reads cannot be counted",
				path, unseen)
		}
		var unmodeled programRead
		if facts.locationKey != "" {
			unmodeled = readProgramFacts(test, path, unmodeledHelpers[facts.locationKey],
				contextFields[filepath.Dir(path)]).reads
		}
		if missing := undeclaredReads(facts, unmodeled); missing != 0 {
			test.Errorf("%s reads %s through ctx.Program and does not declare it (declares %s), so a findings "+
				"cache would replay its findings after what it read had changed", path, missing, facts.declared)
		}
		// Only where the file names ctx.Program and keeps its context to itself. A file that hands its context to a
		// helper may read more through it, as the rule package's helpers that take a context do
		// (rule.MergesWithLibrary), which this does not follow, so what it declares beyond what this counts is not
		// shown to be unread.
		if extra := facts.declared &^ facts.reads; facts.readsProgram && !facts.handsContextOn && extra != 0 {
			test.Errorf("%s declares %s and reads none of it, which keeps it out of a cache it could join; "+
				"declare %s", path, extra, facts.reads)
		}
	}

	if !sawProgramReader {
		// Dozens of rules read the program today. Zero would mean the search is looking in the wrong
		// place rather than that the tree got cleaner.
		test.Fatal("no rule source reads ctx.Program, which is implausible: this check is " +
			"looking at the wrong files")
	}
}

// programRead mirrors rule.ProgramRead. This package reads rule sources as syntax and does not link
// the rules, so it names the kinds the way the sources spell them.
type programRead uint8

const (
	readsCompilerOptions programRead = 1 << iota
	readsDefaultLibrary
	readsModuleResolution
	readsOtherFiles
	readsDesignSystem
	readsFileLocation
)

// The check sees code and not text, and counts reads by kind, in every direction it could be wrong.
//
// Each source is a shape this guard could misjudge, written to a file and read the way the guard
// reads the tree, so the guard is shown able to fail rather than only shown passing.
func TestReadProgramFactsSeesCodeNotComments(test *testing.T) {
	test.Parallel()

	helpers := map[string]programRead{"type_checking.IsPromiseLike": readsCompilerOptions | readsDefaultLibrary,
		"probe.fingerprint": readsCompilerOptions, "rule.ProjectRoot": readsCompilerOptions}
	testCases := []struct {
		name   string
		source string
		// sibling is another file of the probe's package, when the shape spans two.
		sibling string
		want    programFacts
	}{
		{
			// The shape DesignSystemForProgram had: a helper reading the program for its callers.
			name: "a helper reading the program through a context",
			source: `package probe
func helper(ctx rule.Context) bool { return ctx.Program.Options() != nil }`,
			want: programFacts{readsProgram: true, reads: readsCompilerOptions},
		},
		{
			name: "a declaration in a comment",
			source: `package probe
// Every caller must declare ` + "`ProgramReads: rule.ReadsOtherFiles`" + `.
var Probe = rule.Rule[rule.NoOptions]{Run: func(ctx rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners { _ = ctx.Program.SourceFiles(); return nil }}`,
			want: programFacts{readsProgram: true, definesRule: true, reads: readsOtherFiles},
		},
		{
			name: "a read in a comment only",
			source: `package probe
// This rule never touches ctx.Program.
var Probe = rule.Rule[rule.NoOptions]{Run: func(ctx rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners { return nil }}`,
			want: programFacts{definesRule: true},
		},
		{
			// A context under another name, and reached through a struct, is still the context.
			name: "a context under another name, through a chain",
			source: `package probe
var Probe = rule.Rule[rule.NoOptions]{ProgramReads: rule.ReadsModuleResolution, Run: func(c rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners { _ = state{c}.c.Program.ResolveModule(nil, nil); return nil }}`,
			want: programFacts{
				readsProgram: true,
				definesRule:  true,
				reads:        readsModuleResolution,
				declared:     readsModuleResolution,
			},
		},
		{
			// A helper reading the program through a field declared in another file of its package, the
			// shape a walker split from its rule has: the field's type says it is the context, whatever
			// it is called.
			name: "a context field declared in another file of the package",
			source: `package probe
func (walker probeWalker) helper() bool { return walker.ruleContext.Program.Options() != nil }`,
			sibling: `package probe
type probeWalker struct { ruleContext rule.Context }`,
			want: programFacts{readsProgram: true, reads: readsCompilerOptions},
		},
		{
			// The same name on a field of another type is not the context.
			name: "a field of another type under a context's name",
			source: `package probe
func (walker probeWalker) helper() bool { return walker.ruleContext.Program.Options() != nil }`,
			sibling: `package probe
type probeWalker struct { ruleContext probeState }`,
			want: programFacts{},
		},
		{
			// A read through a helper counts as the helper's reads.
			name: "a read through a helper",
			source: `package probe
var Probe = rule.Rule[rule.NoOptions]{ProgramReads: rule.ReadsCompilerOptions, Run: func(ctx rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners { _ = type_checking.IsPromiseLike(ctx.Program, nil, nil); return nil }}`,
			want: programFacts{
				readsProgram: true,
				definesRule:  true,
				reads:        readsCompilerOptions | readsDefaultLibrary,
				declared:     readsCompilerOptions,
			},
		},
		{
			// The walk calls a rule's ProgramFingerprint with the rule's own view of the program, so its
			// reads count as the rule's.
			name: "a read through the program fingerprint",
			source: `package probe
var Probe = rule.Rule[rule.NoOptions]{ProgramReads: rule.ReadsCompilerOptions, ProgramFingerprint: fingerprint, Run: func(ctx rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners { return nil }}`,
			want: programFacts{
				readsProgram: true,
				definesRule:  true,
				reads:        readsCompilerOptions,
				declared:     readsCompilerOptions,
			},
		},
		{
			// A fingerprint that keys where the project sits whenever the verdict reads it stands in for
			// ReadsFileLocation (#5esed6j).
			name: "a location the program fingerprint keys",
			source: `package probe
func fingerprint(program rule.Program, options rule.Given[rule.NoOptions]) [32]byte { return sha256.Sum256([]byte(next_configuration.ReactCompilerLocation(program))) }
var Probe = rule.Rule[rule.NoOptions]{ProgramReads: rule.ReadsCompilerOptions, ProgramFingerprint: fingerprint, Run: func(ctx rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners { return nil }}`,
			want: programFacts{
				readsProgram: true,
				definesRule:  true,
				reads:        readsCompilerOptions,
				declared:     readsCompilerOptions,
				locationKey:  "next_configuration.ReactCompilerLocation",
			},
		},
		{
			name: "a program fingerprint this cannot see",
			source: `package probe
var Probe = rule.Rule[rule.NoOptions]{ProgramFingerprint: elsewhere, Run: func(ctx rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners { return nil }}`,
			want: programFacts{readsProgram: true, definesRule: true, unseenCallees: []string{"probe.elsewhere"}},
		},
		{
			// FilePathFromRoot measures the file from rule.ProjectRoot, a read of the compiler options the rule
			// declares though it never names ctx.Program (#cqzwpnc).
			name: "a path from the root through the context",
			source: `package probe
var Probe = rule.Rule[rule.NoOptions]{Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners { _ = state{ruleContext}.ruleContext.FilePathFromRoot(); return nil }}`,
			want: programFacts{readsThroughContext: true, definesRule: true, reads: readsCompilerOptions},
		},
		{
			name: "the project root through the context",
			source: `package probe
var Probe = rule.Rule[rule.NoOptions]{ProgramReads: rule.ReadsCompilerOptions, Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners { _ = rule.RelativePathFromRoot(ruleContext.ProjectRoot(), "/a.ts"); return nil }}`,
			want: programFacts{
				readsThroughContext: true,
				definesRule:         true,
				reads:               readsCompilerOptions,
				declared:            readsCompilerOptions,
			},
		},
		{
			name: "a path from the root a helper measures",
			source: `package probe
var Probe = rule.Rule[rule.NoOptions]{ProgramReads: rule.ReadsCompilerOptions, Run: func(ctx rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners { _ = rule.PathFromRoot(rule.ProjectRoot(ctx.Program), "/a.ts"); return nil }}`,
			want: programFacts{
				readsProgram: true,
				definesRule:  true,
				reads:        readsCompilerOptions,
				declared:     readsCompilerOptions,
			},
		},
		{
			// Another type's method of the same name reads nothing of the program.
			name: "a method of the same name on something else",
			source: `package probe
var Probe = rule.Rule[rule.NoOptions]{Run: func(ctx rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners { _ = walker.FilePathFromRoot(); return nil }}`,
			want: programFacts{definesRule: true},
		},
		{
			// A context handed to a helper may read more of the program for the rule than this counts, so a
			// declaration beyond what it counts is not called unread.
			name: "a context handed to a helper",
			source: `package probe
var Probe = rule.Rule[rule.NoOptions]{ProgramReads: rule.ReadsDefaultLibrary | rule.ReadsModuleResolution, Run: func(ctx rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners { _ = ctx.Program.IsSourceFileFromExternalLibrary(nil) || rule.MergesWithLibrary(ctx, nil); return nil }}`,
			want: programFacts{
				readsProgram:   true,
				definesRule:    true,
				reads:          readsModuleResolution,
				declared:       readsDefaultLibrary | readsModuleResolution,
				handsContextOn: true,
			},
		},
		{
			name: "a Program handed to a function this cannot see",
			source: `package probe
var Probe = rule.Rule[rule.NoOptions]{Run: func(ctx rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners { somewhere.Else(ctx.Program); return nil }}`,
			want: programFacts{readsProgram: true, definesRule: true, unseenCallees: []string{"somewhere.Else"}},
		},
	}
	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()

			directory := test.TempDir()
			path := filepath.Join(directory, "probe.go")
			if writeError := os.WriteFile(path, []byte(testCase.source), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
			paths := []string{path}
			if testCase.sibling != "" {
				siblingPath := filepath.Join(directory, "sibling.go")
				if writeError := os.WriteFile(siblingPath, []byte(testCase.sibling), 0o644); writeError != nil {
					test.Fatal(writeError)
				}
				paths = append(paths, siblingPath)
			}
			got := readProgramFacts(test, path, helpers, contextFieldsByDirectory(test, paths)[directory])
			if got.readsProgram != testCase.want.readsProgram ||
				got.readsThroughContext != testCase.want.readsThroughContext ||
				got.definesRule != testCase.want.definesRule ||
				got.reads != testCase.want.reads || got.declared != testCase.want.declared ||
				got.handsContextOn != testCase.want.handsContextOn ||
				got.locationKey != testCase.want.locationKey ||
				strings.Join(got.unseenCallees, ",") != strings.Join(testCase.want.unseenCallees, ",") {
				test.Errorf("got %+v, want %+v", got, testCase.want)
			}
		})
	}
}

// A location key excuses a rule only for the readers it models: a rule keying next_configuration.ReactCompilerLocation
// reads next_configuration.ReactCompilerFor without declaring ReadsFileLocation, and still has to declare it for any
// other reader of a file's absolute name it reaches, which the key holds nothing of (#5esed6j).
func TestALocationKeyExcusesOnlyTheReadersItModels(test *testing.T) {
	test.Parallel()

	helpers := map[string]programRead{
		"next_configuration.ReactCompilerFor":      readsFileLocation,
		"next_configuration.ReactCompilerLocation": readsOtherFiles,
		"probe.locate": readsFileLocation,
	}
	unmodeled := map[string]programRead{
		"next_configuration.ReactCompilerFor":      0,
		"next_configuration.ReactCompilerLocation": readsOtherFiles,
		"probe.locate": readsFileLocation,
	}
	prefix := `package probe
func fingerprint(program rule.Program, options rule.Given[rule.NoOptions]) [32]byte { return sha256.Sum256([]byte(next_configuration.ReactCompilerLocation(program))) }
var Probe = rule.Rule[rule.NoOptions]{ProgramReads: rule.ReadsOtherFiles, ProgramFingerprint: fingerprint, Run: func(ctx rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners { `
	for _, testCase := range []struct {
		name string
		run  string
		want programRead
	}{
		{"the modeled reader alone", "_ = next_configuration.ReactCompilerFor(ctx.Program, nil)", 0},
		{
			"another reader beside it",
			"_ = next_configuration.ReactCompilerFor(ctx.Program, nil); _ = locate(ctx.Program)",
			readsFileLocation,
		},
	} {
		path := filepath.Join(test.TempDir(), "probe.go")
		writeError := os.WriteFile(path, []byte(prefix+testCase.run+"; return nil }}"), 0o644)
		if writeError != nil {
			test.Fatal(writeError)
		}
		facts := readProgramFacts(test, path, helpers, nil)
		if facts.locationKey != "next_configuration.ReactCompilerLocation" {
			test.Fatalf("%s: the fingerprint's key read as %q", testCase.name, facts.locationKey)
		}
		missing := undeclaredReads(facts, readProgramFacts(test, path, unmodeled, nil).reads)
		if missing != testCase.want {
			test.Errorf("%s: undeclared %s, want %s", testCase.name, missing, testCase.want)
		}
	}
}

func (reads programRead) String() string {
	names := []string{}
	for read, name := range map[programRead]string{
		readsCompilerOptions:  "ReadsCompilerOptions",
		readsDefaultLibrary:   "ReadsDefaultLibrary",
		readsModuleResolution: "ReadsModuleResolution",
		readsOtherFiles:       "ReadsOtherFiles",
		readsDesignSystem:     "ReadsDesignSystem",
		readsFileLocation:     "ReadsFileLocation",
	} {
		if reads&read != 0 {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		return "nothing"
	}
	return strings.Join(names, " | ")
}

// programReadsByConstant is each declaration constant as a source spells it.
var programReadsByConstant = map[string]programRead{
	"ReadsCompilerOptions":  readsCompilerOptions,
	"ReadsDefaultLibrary":   readsDefaultLibrary,
	"ReadsModuleResolution": readsModuleResolution,
	"ReadsOtherFiles":       readsOtherFiles,
	"ReadsDesignSystem":     readsDesignSystem,
	"ReadsFileLocation":     readsFileLocation,
}

// programReadsByMethod is what each rule.Program method reads, keyed by the name the method itself
// gives, so the compiler holds every key to the interface and a rename of a method carries its key.
// TestProgramReadsNameEveryProgramMethod holds the table to the interface's whole method set; a
// method missing from it anyway is refused as unseen rather than counted as reading nothing.
var programReadsByMethod = map[string]programRead{
	programMethodName(rule.Program.Options):                         readsCompilerOptions,
	programMethodName(rule.Program.GetCurrentDirectory):             readsCompilerOptions,
	programMethodName(rule.Program.UseCaseSensitiveFileNames):       readsCompilerOptions,
	programMethodName(rule.Program.TestsRoutes):                     readsCompilerOptions,
	programMethodName(rule.Program.IsSourceFileDefaultLibrary):      readsDefaultLibrary,
	programMethodName(rule.Program.DefaultLibraryPath):              readsDefaultLibrary,
	programMethodName(rule.Program.ResolveModule):                   readsModuleResolution,
	programMethodName(rule.Program.ResolveModuleNameInPlaceOf):      readsOtherFiles,
	programMethodName(rule.Program.FileResolutions):                 readsModuleResolution | readsOtherFiles,
	programMethodName(rule.Program.Augmentations):                   readsOtherFiles,
	programMethodName(rule.Program.FileShape):                       readsOtherFiles,
	programMethodName(rule.Program.IsSourceFileFromExternalLibrary): readsModuleResolution,
	programMethodName(rule.Program.GetSourceFileForResolvedModule):  readsOtherFiles,
	programMethodName(rule.Program.SourceFiles):                     readsOtherFiles,
	programMethodName(rule.Program.GetSourceFile):                   readsOtherFiles,
	programMethodName(rule.Program.FileSystem):                      readsOtherFiles,
	programMethodName(rule.Program.DesignSystemFileSystem):          readsDesignSystem,
	programMethodName(rule.Program.Identity):                        0,
}

// fileLocationReaders are the helpers whose verdict matches a file's absolute name, which no method of the Program
// says, so every rule reaching one through the helpers it hands its Program to declares ReadsFileLocation (#cqzwpnc).
// next_configuration.ReactCompilerFor matches the reactCompiler plugin's `sources`, which a config builds from its own
// directory, against the file's absolute name, as Next does.
var fileLocationReaders = map[string]programRead{
	"next_configuration.ReactCompilerFor": readsFileLocation,
}

// locationKeys are the helpers whose answer a rule folds into its ProgramFingerprint to key its findings on where
// the project sits exactly when its verdict reads it, each with the functions whose absolute-name reads that answer
// models: next_configuration.ReactCompilerLocation is the project root when ReactCompilerFor's matches of the plugin's
// `sources` and `node_modules` turn on it, and its own scan of the files. A rule whose fingerprint calls one needs no
// ReadsFileLocation for those functions, which would key every file on the root and walk a copied project again
// (#5esed6j), and still needs it for any other location read it reaches, here and in the absolute-name scan. The call
// is read in the fingerprint's own body, in the rule's file.
var locationKeys = map[string][]string{
	"next_configuration.ReactCompilerLocation": {
		"next_configuration.ReactCompilerFor",
		"next_configuration.ReactCompilerLocation",
	},
}

// unmodeledHelperReads is, for each location key, programHelperReads with the key's modeled readers taking no
// location, so a rule keying one is held to every location read it makes beyond them.
func unmodeledHelperReads(test *testing.T, paths []string) map[string]map[string]programRead {
	test.Helper()
	unmodeled := map[string]map[string]programRead{}
	for key, modeled := range locationKeys {
		unmodeled[key] = programHelperReadsWith(test, paths, locationReadersWithout(modeled))
	}
	return unmodeled
}

// locationReadersWithout is fileLocationReaders without the readers modeled, for a rule whose location key models
// them.
func locationReadersWithout(modeled []string) map[string]programRead {
	readers := map[string]programRead{}
	for name, read := range fileLocationReaders {
		if !slices.Contains(modeled, name) {
			readers[name] = read
		}
	}
	return readers
}

// contextProgramReads is what each rule.Context method that reads the program reads of it, by name: a rule calling
// one reads the program as surely as a rule calling ctx.Program, without naming ctx.Program. FilePathFromRoot and
// ProjectRoot read rule.ProjectRoot, the tsconfig's path and the run's directory.
var contextProgramReads = map[string]programRead{
	programMethodName(rule.Context.FilePathFromRoot): readsCompilerOptions,
	programMethodName(rule.Context.ProjectRoot):      readsCompilerOptions,
}

// programMethodName is the name of the rule.Program or rule.Context method a method expression names, as the
// compiler spells the function: the method's name after the last dot.
func programMethodName[Method any](method Method) string {
	function := runtime.FuncForPC(reflect.ValueOf(method).Pointer()).Name()
	return function[strings.LastIndex(function, ".")+1:]
}

// The table names every method of rule.Program, read from the interface's type, so a method added to
// the interface without a line here fails by name, here, rather than as unseen in whichever rule calls
// it first. A key is a method expression, so it can name nothing else, and a method keyed twice leaves
// another missing.
func TestProgramReadsNameEveryProgramMethod(test *testing.T) {
	test.Parallel()

	programType := reflect.TypeFor[rule.Program]()
	for index := range programType.NumMethod() {
		if _, named := programReadsByMethod[programType.Method(index).Name]; !named {
			test.Errorf("rule.Program.%s is missing from programReadsByMethod, so a rule calling it is "+
				"refused as reading what this cannot count", programType.Method(index).Name)
		}
	}
}

// programFacts is what one rule file does with the program, read from its syntax.
type programFacts struct {
	// readsProgram is a `.Program` selector on a rule.Context, under any name and through any chain.
	readsProgram bool
	// readsThroughContext is a call of a rule.Context method that reads the program (contextProgramReads).
	readsThroughContext bool
	// definesRule is a rule.Rule composite literal.
	definesRule bool
	// reads is what the file reads through its context's Program, directly and through helpers.
	reads programRead
	// declared is the file's ProgramReads key.
	declared programRead
	// unseenCallees are functions handed the Program whose reads this cannot count.
	unseenCallees []string
	// handsContextOn is a call handed the rule.Context itself, which may read the program for the rule in ways this
	// does not follow.
	handsContextOn bool
	// locationKey is the locationKeys helper the file's ProgramFingerprint calls, if any: it holds where the project
	// sits whenever the helper's modeled readers read it, so the rule needs no ReadsFileLocation for those.
	locationKey string
}

// programUse is one place a Program value is used: a method called on it, or a function it is passed
// to, named `package.Function` in the caller's terms.
type programUse struct {
	methods []string
	callees []string
}

// usesOf collects how the Program values isProgram picks out are used inside node.
func usesOf(node ast.Node, packageName string, isProgram func(ast.Expr) bool) programUse {
	uses := programUse{}
	ast.Inspect(node, func(inner ast.Node) bool {
		call, isCall := inner.(*ast.CallExpr)
		if !isCall {
			return true
		}
		if selector, isSelector := call.Fun.(*ast.SelectorExpr); isSelector && isProgram(selector.X) {
			uses.methods = append(uses.methods, selector.Sel.Name)
		}
		for _, argument := range call.Args {
			if !isProgram(argument) {
				continue
			}
			switch callee := call.Fun.(type) {
			case *ast.Ident:
				uses.callees = append(uses.callees, packageName+"."+callee.Name)
			case *ast.SelectorExpr:
				if qualifier, isIdentifier := callee.X.(*ast.Ident); isIdentifier {
					uses.callees = append(uses.callees, qualifier.Name+"."+callee.Sel.Name)
				} else {
					uses.callees = append(uses.callees, "(method)."+callee.Sel.Name)
				}
			default:
				uses.callees = append(uses.callees, "(an expression)")
			}
		}
		return true
	})
	return uses
}

// programHelperReads is what every function taking a rule.Program reads of it, followed through the
// functions it hands the Program on to, to a fixed point. Keyed `package.Function`.
func programHelperReads(test *testing.T, paths []string) map[string]programRead {
	test.Helper()
	return programHelperReadsWith(test, paths, fileLocationReaders)
}

// programHelperReadsWith is programHelperReads with locationReaders standing for fileLocationReaders.
func programHelperReadsWith(
	test *testing.T,
	paths []string,
	locationReaders map[string]programRead,
) map[string]programRead {
	test.Helper()
	uses := map[string]programUse{}
	for _, path := range paths {
		file, parseFileError := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if parseFileError != nil {
			test.Fatalf("parsing %s: %v", path, parseFileError)
		}
		for _, declaration := range file.Decls {
			function, isFunction := declaration.(*ast.FuncDecl)
			if !isFunction || function.Body == nil || function.Recv != nil {
				continue
			}
			names := map[string]bool{}
			for _, field := range function.Type.Params.List {
				// Inside the rule package itself the type is spelled bare (rule.FingerprintPath).
				bare, isBare := field.Type.(*ast.Ident)
				if isRuleSelector(field.Type, "Program") ||
					(file.Name.Name == "rule" && isBare && bare.Name == "Program") {
					for _, name := range field.Names {
						names[name.Name] = true
					}
				}
			}
			if len(names) == 0 {
				continue
			}
			isProgram := func(expression ast.Expr) bool {
				identifier, isIdentifier := expression.(*ast.Ident)
				return isIdentifier && names[identifier.Name]
			}
			uses[file.Name.Name+"."+function.Name.Name] = usesOf(function.Body, file.Name.Name, isProgram)
		}
	}

	reads := map[string]programRead{}
	for changed := true; changed; {
		changed = false
		for name, use := range uses {
			total := reads[name] | locationReaders[name]
			for _, method := range use.methods {
				total |= programReadsByMethod[method]
			}
			for _, callee := range use.callees {
				total |= reads[callee]
			}
			if total != reads[name] {
				reads[name] = total
				changed = true
			}
		}
	}
	for name := range uses {
		if _, present := reads[name]; !present {
			reads[name] = 0
		}
	}
	return reads
}

// contextFieldsByDirectory is, for each directory of paths, the name of every struct field of type
// rule.Context its files declare. A directory is a package, so a walker's field declared beside its
// rule is the context in every file of the package that reads it.
func contextFieldsByDirectory(test *testing.T, paths []string) map[string]map[string]bool {
	test.Helper()

	fields := map[string]map[string]bool{}
	for _, path := range paths {
		file, parseFileError := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if parseFileError != nil {
			test.Fatalf("parsing %s: %v", path, parseFileError)
		}
		directory := filepath.Dir(path)
		ast.Inspect(file, func(node ast.Node) bool {
			structType, isStruct := node.(*ast.StructType)
			if !isStruct {
				return true
			}
			for _, field := range structType.Fields.List {
				if !isRuleSelector(field.Type, "Context") {
					continue
				}
				if fields[directory] == nil {
					fields[directory] = map[string]bool{}
				}
				for _, name := range field.Names {
					fields[directory][name.Name] = true
				}
			}
			return true
		})
	}
	return fields
}

// readProgramFacts parses one file and reports what it does with the program.
//
// A context is known by its type: the names of the file's rule.Context parameters, and contextFields,
// the rule.Context fields its package declares in any file, so `walker.ruleContext.Program` in a helper
// file is caught as a parameter's is. ctx and context are added for the rare function literal whose
// parameter types are elided.
func readProgramFacts(
	test *testing.T,
	path string,
	helpers map[string]programRead,
	contextFields map[string]bool,
) programFacts {
	test.Helper()

	file, parseFileError := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if parseFileError != nil {
		test.Fatalf("parsing %s: %v", path, parseFileError)
	}

	contextNames := map[string]bool{"ctx": true, "context": true}
	for name := range contextFields {
		contextNames[name] = true
	}
	ast.Inspect(file, func(node ast.Node) bool {
		if function, isFunction := node.(*ast.FuncType); isFunction && function.Params != nil {
			for _, field := range function.Params.List {
				if isRuleSelector(field.Type, "Context") {
					for _, name := range field.Names {
						contextNames[name.Name] = true
					}
				}
			}
		}
		return true
	})

	// isContext is a context, by a name or as the last link of a chain (`state.ctx`).
	isContext := func(expression ast.Expr) bool {
		switch receiver := expression.(type) {
		case *ast.Ident:
			return contextNames[receiver.Name]
		case *ast.SelectorExpr:
			return contextNames[receiver.Sel.Name]
		}
		return false
	}
	// isContextProgram is `<context>.Program`.
	isContextProgram := func(expression ast.Expr) bool {
		selector, isSelector := expression.(*ast.SelectorExpr)
		return isSelector && selector.Sel.Name == "Program" && isContext(selector.X)
	}

	facts := programFacts{}
	// The function a rule names as its ProgramFingerprint, which the walk calls with the rule's own view of
	// the program, so what it reads is the rule's to declare as much as anything Run reads.
	var fingerprint string
	ast.Inspect(file, func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.SelectorExpr:
			if isContextProgram(typed) {
				facts.readsProgram = true
			}
		case *ast.KeyValueExpr:
			if key, isIdentifier := typed.Key.(*ast.Ident); isIdentifier && key.Name == "ProgramFingerprint" {
				if function, isNamed := typed.Value.(*ast.Ident); isNamed {
					fingerprint = function.Name
				} else {
					facts.unseenCallees = append(
						facts.unseenCallees,
						"a ProgramFingerprint that is not a named function",
					)
				}
				facts.readsProgram = true
			}
			if key, isIdentifier := typed.Key.(*ast.Ident); isIdentifier && key.Name == "ProgramReads" {
				ast.Inspect(typed.Value, func(inner ast.Node) bool {
					if selector, isSelector := inner.(*ast.SelectorExpr); isSelector {
						facts.declared |= programReadsByConstant[selector.Sel.Name]
					}
					return true
				})
			}
		case *ast.CompositeLit:
			if selector, isRule := ruleLiteralSelector(typed.Type); isRule && isRuleSelector(selector, "Rule") {
				facts.definesRule = true
			}
		case *ast.CallExpr:
			for _, argument := range typed.Args {
				if isContext(argument) {
					facts.handsContextOn = true
				}
			}
			// A context method that reads the program for the rule: FilePathFromRoot measures the file from
			// rule.ProjectRoot, which reads the tsconfig's path and the run's directory.
			selector, isSelector := typed.Fun.(*ast.SelectorExpr)
			if isSelector && isContext(selector.X) {
				if read, reads := contextProgramReads[selector.Sel.Name]; reads {
					facts.readsThroughContext = true
					facts.reads |= read
				}
			}
		}
		return true
	})

	if fingerprint != "" {
		facts.locationKey = fingerprintLocationKey(file, fingerprint)
		read, known := helpers[file.Name.Name+"."+fingerprint]
		if !known {
			facts.unseenCallees = append(facts.unseenCallees, file.Name.Name+"."+fingerprint)
		}
		facts.reads |= read
	}

	uses := usesOf(file, file.Name.Name, isContextProgram)
	for _, method := range uses.methods {
		read, known := programReadsByMethod[method]
		if !known {
			facts.unseenCallees = append(facts.unseenCallees, "Program."+method)
			continue
		}
		facts.reads |= read
	}
	for _, callee := range uses.callees {
		read, known := helpers[callee]
		if !known {
			facts.unseenCallees = append(facts.unseenCallees, callee)
			continue
		}
		facts.reads |= read
	}
	return facts
}

// undeclaredReads is what a file reads and does not declare. unmodeled is what it reads with its location key's
// modeled readers taking no location: a location the key models needs no ReadsFileLocation, and any other does.
func undeclaredReads(facts programFacts, unmodeled programRead) programRead {
	missing := facts.reads &^ facts.declared
	if facts.locationKey != "" {
		missing = missing&^readsFileLocation | unmodeled&readsFileLocation&^facts.declared
	}
	return missing
}

// fingerprintLocationKey is the locationKeys helper the function named fingerprint in file calls, or empty.
func fingerprintLocationKey(file *ast.File, fingerprint string) string {
	calls := ""
	for _, declaration := range file.Decls {
		function, isFunction := declaration.(*ast.FuncDecl)
		if !isFunction || function.Name.Name != fingerprint || function.Recv != nil || function.Body == nil {
			continue
		}
		ast.Inspect(function.Body, func(node ast.Node) bool {
			call, isCall := node.(*ast.CallExpr)
			if !isCall {
				return true
			}
			if selector, isSelector := call.Fun.(*ast.SelectorExpr); isSelector {
				if packageName, isIdentifier := selector.X.(*ast.Ident); isIdentifier &&
					locationKeys[packageName.Name+"."+selector.Sel.Name] != nil {
					calls = packageName.Name + "." + selector.Sel.Name
				}
			}
			return true
		})
	}
	return calls
}

// isRuleSelector reports whether an expression is `rule.<name>`.
func isRuleSelector(expression ast.Expr, name string) bool {
	selector, isSelector := expression.(*ast.SelectorExpr)
	if !isSelector {
		return false
	}
	packageName, isIdentifier := selector.X.(*ast.Ident)
	return isIdentifier && packageName.Name == "rule" && selector.Sel.Name == name
}

// ruleLiteralSelector is the `<qualifier>.Rule` a composite literal's type names, seen through the options type
// argument: a Rule is generic over its options, so a rule's literal is `rule.Rule[Options]{...}`, and a scan that
// matched only the bare selector would find no rule at all and pass on nothing.
func ruleLiteralSelector(literalType ast.Expr) (*ast.SelectorExpr, bool) {
	named := literalType
	if indexed, isIndexed := literalType.(*ast.IndexExpr); isIndexed {
		named = indexed.X
	}
	selector, isSelector := named.(*ast.SelectorExpr)
	if !isSelector || selector.Sel.Name != "Rule" {
		return nil, false
	}
	return selector, true
}

// ruleSourceFiles lists the non-test Go files under internal/typescript_language/rules.
func ruleSourceFiles(test *testing.T) []string {
	test.Helper()
	return goSourceFilesUnder(test, "../../typescript_language/rules")
}

// ruleInterfaceSourceFiles lists the non-test Go files of the rule package, whose helpers taking a
// Program (rule.FingerprintPath) read it for the rules that call them.
func ruleInterfaceSourceFiles(test *testing.T) []string {
	test.Helper()
	return goSourceFilesUnder(test, "../../typescript_language/rule")
}

// compilationSourceFiles lists the non-test Go files of the lowering package, whose hir.Compilation takes a
// rule.Program from the rules that call it and reads the project's next.config through it.
func compilationSourceFiles(test *testing.T) []string {
	test.Helper()
	return goSourceFilesUnder(test, "../../typescript_language/ecmascript/high_level_intermediate_representation")
}

// A rule asking hir.Compilation for a verdict reads what the configuration reader reads, through the Program it
// hands in: the guard follows the verdict into next_configuration.ReactCompilerFor, so a caller that doesn't
// declare those reads fails TestRulesDeclareExactlyWhatTheyReadOfTheProgram by name. The verdict is read in a
// file cache shared by every rule on a file, and the reader in a cache keyed by the program, so at run time only
// the first asker would touch its view; this holds every caller to the declaration whichever asks first.
func TestTheCompilationVerdictCarriesTheConfigurationReads(test *testing.T) {
	test.Parallel()

	helpers := programHelperReads(test, append(append(checkingSourceFiles(test), ruleInterfaceSourceFiles(test)...),
		compilationSourceFiles(test)...))
	configuration := helpers["next_configuration.ReactCompilerFor"]
	if configuration == 0 {
		test.Fatal("next_configuration.ReactCompilerFor reads nothing the guard can count, so this proves nothing")
	}
	// The plugin's `sources` match the file's absolute name, so every rule reaching the verdict declares the read the
	// findings cache keys on the project's location (#cqzwpnc), or keys it in its fingerprint (locationKeys).
	if configuration&readsFileLocation == 0 {
		test.Errorf("next_configuration.ReactCompilerFor reads %s, without ReadsFileLocation", configuration)
	}
	for _, entry := range []string{
		"high_level_intermediate_representation.Compilation",
		"high_level_intermediate_representation.CompilationOfRoot",
	} {
		reads, known := helpers[entry]
		if !known {
			test.Errorf("%s takes no rule.Program the guard can follow", entry)
			continue
		}
		if entry == "high_level_intermediate_representation.Compilation" && reads != configuration {
			test.Errorf("%s reads %s, want the configuration reader's %s", entry, reads, configuration)
		}
	}
}

// checkingSourceFiles lists the non-test Go files of the shared type-checking helpers, which take a
// rule.Program from the rules that call them.
func checkingSourceFiles(test *testing.T) []string {
	test.Helper()
	return goSourceFilesUnder(test, "../../typescript_language/type_checking")
}
