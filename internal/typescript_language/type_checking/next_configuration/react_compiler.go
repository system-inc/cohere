package next_configuration

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/property"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// Whether Next runs the React Compiler on a file, and in which mode, read from the project's own next.config through
// the program, so a rule never assumes it (#7c2y6ad).
//
// Next 16.5 takes `reactCompiler` as `true`, `false` or an options object (config-schema.js). `true` hands
// babel-plugin-react-compiler `{}`, so it runs on its defaults: compilationMode `infer`, panicThreshold `none`, and
// the default `sources`, which compile every file whose name holds no `node_modules`. An object hands the plugin its
// own keys, with `environment` cut down to `enablePreserveExistingMemoizationGuarantees`
// (get-babel-loader-config.js). Next moves `experimental.reactCompiler` to `reactCompiler` whenever `experimental`
// holds the key, over a `reactCompiler` set beside it (warnOptionHasBeenMovedOutOfExperimental in config.js).
//
// The reader evaluates only what the syntax settles: next.config's default export, through parentheses, `as` and
// `satisfies`, a `const` to its initializer, an import to the export it names in the file it resolves to, a function
// Next calls, or one called where an object is wanted, to the one thing it can return, and an object's spreads in
// order, a later key winning. A value it can't settle that way, any other call, a condition, a `let`, a parameter, a
// binding changed, handed to a call or held under a second name in a file it read, a package's export, is Undecided,
// with the reason and where. It never guesses.
//
// What it can't see, and says so: `__NEXT_ENABLE_REACT_COMPILER`, an environment variable that turns the compiler on
// where next.config sets no `reactCompiler`; a change to the configuration made in a file it isn't read from, or
// through a value such a file made out of the configuration's, a namespace it exports again or an object holding one; a
// change through a module loaded by anything but an import, `import()` or `require()` of its name; and how turbopack
// wires the plugin, beyond its per-file prefilter. The per-file answer follows Next's webpack loader and the plugin's
// `sources`.

// ReactCompilerState is whether Next runs the React Compiler.
type ReactCompilerState string

const (
	// ReactCompilerOn is next.config turning the compiler on, read statically.
	ReactCompilerOn ReactCompilerState = "On"

	// ReactCompilerOff is next.config leaving the compiler off, or a file the compiler never sees.
	ReactCompilerOff ReactCompilerState = "Off"

	// ReactCompilerUndecided is a configuration the syntax doesn't settle. A rule reads it as a gap, named with
	// Reason, and never as on or off.
	ReactCompilerUndecided ReactCompilerState = "Undecided"
)

// ReactCompiler is what next.config says about the React Compiler, for a project or for one file of it.
type ReactCompiler struct {
	State ReactCompilerState

	// CompilationMode is the plugin's compilationMode when State is On: `infer` unless the config names another,
	// written as the config writes it.
	CompilationMode string

	// PanicThreshold is the plugin's panicThreshold when State is On: `none` unless the config names another.
	PanicThreshold string

	// Sources are the substrings the config's `sources` names, one of which a file's name must hold to be compiled.
	// Nil when it names none, where the plugin's default compiles every file whose name holds no `node_modules`.
	Sources []string

	// PreserveExistingMemoizationGuarantees is the environment flag Next passes through when State is On, true unless
	// the config sets it false. Under it the compiler keeps the memoization a useMemo or useCallback already gives.
	PreserveExistingMemoizationGuarantees bool

	// Reason says where the answer was read, a file and line, or for Undecided what couldn't be read and where.
	Reason string
}

// defaultCompilationMode and defaultPanicThreshold are the plugin's defaults (babel-plugin-react-compiler 1.0.0,
// defaultOptions), which `reactCompiler: true` runs on.
const (
	defaultCompilationMode = "infer"
	defaultPanicThreshold  = "none"
)

// reactCompilerOptionKeys are the options of an object `reactCompiler` the reader models. Any other key is an option
// of the plugin's, `gating` or `noEmit` among them, that can change what it compiles, so the answer is Undecided.
var reactCompilerOptionKeys = []string{"compilationMode", "panicThreshold", "sources", "environment"}

// nodeModulesDirectory is the test Next's Babel loader runs on a file's name before it hands it to the compiler
// (next/dist/build/babel/loader/get-config.js), whatever `sources` says.
var nodeModulesDirectory = regexp.MustCompile(`[/\\]node_modules[/\\]`)

// maximumDepth bounds how many bindings, imports and spreads one read follows, so a cycle reads as Undecided rather
// than running forever.
const maximumDepth = 32

// unreadEnvironmentNote is what an Off for a missing `reactCompiler` can't rule out.
const unreadEnvironmentNote = "so Next leaves the React Compiler off unless `__NEXT_ENABLE_REACT_COMPILER` is `true` " +
	"where it builds, an environment variable cohere doesn't read"

// reactCompilerCache holds one reading per program, for the reason next_configuration_closure.go gives: the file cache
// is per file, the program does not exist at registration, and the reading is a fact about the whole run.
var reactCompilerCache struct {
	sync.Mutex
	program rule.ProgramIdentity
	reading *reactCompilerReading
}

// ReactCompilerOf is what the program's next.config says about the React Compiler. A rule calling it declares
// ReadsCompilerOptions, ReadsModuleResolution and ReadsOtherFiles, and keeps ReactCompilerFingerprint in its program
// fingerprint. A nil program, one that could not be built, is Undecided.
func ReactCompilerOf(program rule.Program) ReactCompiler {
	if program == nil {
		return ReactCompiler{State: ReactCompilerUndecided, Reason: "the program could not be built"}
	}
	reactCompilerCache.Lock()
	defer reactCompilerCache.Unlock()
	return reactCompilerReadingFor(program).answer
}

// ReactCompilerFor is ReactCompilerOf for one file: Off where Next would never hand it to the compiler. That is a
// declaration file; a file under node_modules, which Next's loader skips; a file outside the plugin's `sources`; and a
// file importing `server-only`, which Next refuses in a client bundle, the one compilation it runs the compiler in.
//
// On means the compiler runs on the file in every client bundle that holds it. Whether one does is a question of the
// whole module graph from each `'use client'` boundary, which this doesn't read, so a module only server components
// import reads On though no bundle the compiler sees holds it.
func ReactCompilerFor(program rule.Program, sourceFile *ast.SourceFile) ReactCompiler {
	answer := ReactCompilerOf(program)
	if answer.State != ReactCompilerOn || sourceFile == nil {
		return answer
	}
	fileName := sourceFile.FileName().AsString()
	switch {
	case sourceFile.IsDeclarationFile:
		return ReactCompiler{State: ReactCompilerOff, Reason: "a declaration file holds no code to compile"}
	case nodeModulesDirectory.MatchString(fileName):
		return ReactCompiler{State: ReactCompilerOff, Reason: "Next compiles no file under node_modules"}
	case answer.Sources == nil && strings.Contains(fileName, "node_modules"):
		return ReactCompiler{
			State:  ReactCompilerOff,
			Reason: "the plugin's default sources compile no file whose name holds `node_modules`",
		}
	case answer.Sources != nil && !slices.ContainsFunc(answer.Sources, func(source string) bool {
		return strings.Contains(fileName, source)
	}):
		return ReactCompiler{State: ReactCompilerOff, Reason: "the file is outside the sources reactCompiler names"}
	case importsServerOnly(sourceFile):
		return ReactCompiler{
			State:  ReactCompilerOff,
			Reason: "the file imports `server-only`, so no client bundle holds it, and the compiler runs only there",
		}
	}
	return answer
}

// ReactCompilerFingerprint is the program fingerprint of a rule that reads ReactCompilerOf: the path and text of
// every file the reader opened, and each import it resolved and to which file, so an edit to next.config or to a
// file it spreads judges every file again, and an edit anywhere else replays.
func ReactCompilerFingerprint(program rule.Program) [sha256.Size]byte {
	reactCompilerCache.Lock()
	defer reactCompilerCache.Unlock()
	reading := reactCompilerReadingFor(program)
	hash := sha256.New()
	for _, file := range reading.files {
		hash.Write([]byte(rule.FingerprintPath(program, file.FileName().AsString())))
		hash.Write([]byte{0})
		text := sha256.Sum256([]byte(file.Text()))
		hash.Write(text[:])
	}
	for _, fact := range reading.facts {
		hash.Write([]byte(fact))
		hash.Write([]byte{0})
	}
	// The reading itself, its state, mode, threshold and sources, beside the bytes it came from, so the fingerprint
	// holds what a rule reads of next.config however the reader comes to it.
	hash.Write([]byte(reading.answer.String()))
	var fingerprint [sha256.Size]byte
	copy(fingerprint[:], hash.Sum(nil))
	return fingerprint
}

// ReactCompilerLocation is the project root's absolute path when ReactCompilerFor's answers can turn on where the
// project sits, or empty when they read nothing of it. A file's answer matches its absolute name: against each of the
// plugin's `sources` as a substring, as the plugin does, and against `node_modules`. The findings key holds each file's
// path from the root, so a name that falls wholly within that path reads the same wherever the tree is copied. One
// that can take part of the path the key leaves out reads where the project sits: the root's own path, for a file
// under it, and for a file above it, as a tsconfig including `../shared` puts there, the path of the deepest directory
// holding the root and every file the compiler could be handed. Either is fixed by the root's absolute path and the
// key's paths, so a rule reading ReactCompilerFor keys on the root when this returns it, and only then. It reads every
// source file's name, which is ReadsOtherFiles, and compares paths as the program's file system does.
func ReactCompilerLocation(program rule.Program) string {
	reactCompilerCache.Lock()
	reading := reactCompilerReadingFor(program)
	reactCompilerCache.Unlock()
	if reading.answer.State != ReactCompilerOn {
		return ""
	}
	root := rule.ProjectRoot(program)
	caseSensitive := program.UseCaseSensitiveFileNames()
	location := root
	for _, file := range program.SourceFiles() {
		fileName := file.FileName().AsString()
		if file.IsDeclarationFile || nodeModulesDirectory.MatchString(fileName) {
			continue
		}
		location = directoryHolding(location, fileName, caseSensitive)
	}
	directories := []string{root}
	if location != root {
		directories = append(directories, location)
	}
	if namesOverlap(directories, append([]string{"node_modules"}, reading.answer.Sources...), caseSensitive) {
		return root
	}
	return ""
}

// namesOverlap reports whether any of names can take part of any of directories' paths, matched as a substring of a
// path under one (nameOverlaps). On a file system that ignores case, a file's name may spell a directory in other
// letters than the path read here, so a name overlapping it in either spelling counts.
func namesOverlap(directories []string, names []string, caseSensitive bool) bool {
	for _, directory := range directories {
		prefix := strings.TrimSuffix(directory, "/") + "/"
		for _, name := range names {
			if nameOverlaps(prefix, name) ||
				(!caseSensitive && nameOverlaps(strings.ToLower(prefix), strings.ToLower(name))) {
				return true
			}
		}
	}
	return false
}

// directoryHolding is directory, or the nearest directory above it, that holds fileName, comparing paths as a file
// system that is case sensitive or not does.
func directoryHolding(directory string, fileName string, caseSensitive bool) string {
	sensitivity := tspath.CaseInsensitive
	if caseSensitive {
		sensitivity = tspath.CaseSensitive
	}
	holding := directory
	for !tspath.ContainsPath(holding, fileName, sensitivity) {
		parent := tspath.GetDirectoryPath(holding)
		if parent == holding {
			break
		}
		holding = parent
	}
	return holding
}

// nameOverlaps reports whether name, matched as a substring of a path that starts with prefix, can take any of
// prefix's characters: it occurs in prefix, or begins with one of prefix's suffixes.
func nameOverlaps(prefix string, name string) bool {
	if strings.Contains(prefix, name) {
		return true
	}
	for length := 1; length < len(name); length++ {
		if strings.HasSuffix(prefix, name[:length]) {
			return true
		}
	}
	return false
}

// reactCompilerReadingFor returns the program's reading, reading it on the first ask. The caller holds the cache's
// lock.
func reactCompilerReadingFor(program rule.Program) *reactCompilerReading {
	if reactCompilerCache.program == program.Identity() && reactCompilerCache.reading != nil {
		return reactCompilerCache.reading
	}
	reading := &reactCompilerReading{}
	reading.answer = readReactCompiler(program, reading)
	reactCompilerCache.program = program.Identity()
	reactCompilerCache.reading = reading
	return reading
}

// readReactCompiler reads the program's next.config, the first of Next's names at the project root. A name Next
// would load that the program doesn't hold is Undecided, since Next reads it and cohere can't; none at all is Off.
func readReactCompiler(program rule.Program, reading *reactCompilerReading) ReactCompiler {
	for _, name := range FileNames {
		fileName := tspath.CombinePaths(rule.ProjectRoot(program), name)
		configuration := program.GetSourceFile(fileName)
		if configuration == nil {
			if program.FileSystem().FileExists(tspath.RootedFilePath(fileName)) {
				reading.note("outside the program: " + name)
				return undecided(name + " is outside the program, so cohere can't read it")
			}
			continue
		}
		reading.open(configuration)
		return readReactCompilerFrom(program, reading, configuration)
	}
	return ReactCompiler{State: ReactCompilerOff, Reason: "the project has no next.config, " + unreadEnvironmentNote}
}

// readReactCompilerFrom reads `reactCompiler` from next.config's default export, and is Undecided where a value it was
// read from could be changed through a second import or by a function's other caller.
func readReactCompilerFrom(
	program rule.Program,
	reading *reactCompilerReading,
	configuration *ast.SourceFile,
) ReactCompiler {
	answer := readDefaultExport(program, reading, configuration)
	if answer.State == ReactCompilerUndecided {
		return answer
	}
	if reason := secondImportReason(program, reading); reason != "" {
		return undecided(reason)
	}
	if reason := handedBackReason(program, reading); reason != "" {
		return undecided(reason)
	}
	return answer
}

// readDefaultExport reads `reactCompiler` from next.config's default export as it is written.
func readDefaultExport(
	program rule.Program,
	reading *reactCompilerReading,
	configuration *ast.SourceFile,
) ReactCompiler {
	exported, exportedReason := exportedValue(program, reading, configuration, "default", 0)
	if exportedReason != "" {
		return undecided(exportedReason)
	}
	reading.follow(exported)
	settings, settingsReason := objectOf(program, reading, exported, defaultExportPlace, 0)
	if settingsReason != "" {
		return undecided("next.config's default export " + settingsReason)
	}

	// Next moves experimental.reactCompiler over reactCompiler whenever experimental holds the key.
	experimental := propertyOf(program, reading, settings, "experimental", 0)
	if experimental.undecided != "" {
		return undecided(experimental.undecided)
	}
	if experimental.value != nil {
		experimentalSettings, experimentalReason := objectOf(program, reading, experimental.value, heldPlace, 0)
		if experimentalReason != "" {
			return undecided("experimental " + experimentalReason)
		}
		moved := propertyOf(program, reading, experimentalSettings, "reactCompiler", 0)
		if moved.undecided != "" {
			return undecided(moved.undecided)
		}
		if moved.value != nil {
			return reactCompilerValue(program, reading, moved.value, 0)
		}
	}

	setting := propertyOf(program, reading, settings, "reactCompiler", 0)
	if setting.undecided != "" {
		return undecided(setting.undecided)
	}
	if setting.value == nil {
		return ReactCompiler{
			State: ReactCompilerOff,
			Reason: rule.FingerprintPath(program, configuration.FileName().AsString()) + " sets no reactCompiler, " +
				unreadEnvironmentNote,
		}
	}
	return reactCompilerValue(program, reading, setting.value, 0)
}

// reactCompilerValue reads the value `reactCompiler` holds: true, false, or an options object.
func reactCompilerValue(program rule.Program, reading *reactCompilerReading, value *ast.Node, depth int) ReactCompiler {
	if depth > maximumDepth {
		return undecided("reactCompiler at " + location(program, value) + " follows too many bindings to read")
	}
	written := ast.SkipOuterExpressions(value, ast.OEKAll)
	switch written.Kind {
	case ast.KindTrueKeyword:
		return ReactCompiler{
			State:                                 ReactCompilerOn,
			CompilationMode:                       defaultCompilationMode,
			PanicThreshold:                        defaultPanicThreshold,
			PreserveExistingMemoizationGuarantees: true,
			Reason:                                "reactCompiler is true at " + location(program, written),
		}
	case ast.KindFalseKeyword:
		return ReactCompiler{State: ReactCompilerOff, Reason: "reactCompiler is false at " + location(program, written)}
	case ast.KindIdentifier:
		bound, boundReason := bindingValue(program, reading, written, depth)
		if boundReason != "" {
			return undecided("reactCompiler " + boundReason)
		}
		return reactCompilerValue(program, reading, bound, depth+1)
	case ast.KindObjectLiteralExpression:
		return reactCompilerOptions(program, reading, written, depth)
	}
	return undecided("reactCompiler is computed at " + location(program, written))
}

// reactCompilerOptions reads an options object: each key the reader models, where the object sets it last, and
// Undecided for any other key, a spread, or a value the syntax doesn't settle.
func reactCompilerOptions(
	program rule.Program,
	reading *reactCompilerReading,
	options *ast.Node,
	depth int,
) ReactCompiler {
	for _, member := range options.Properties() {
		if member.Kind == ast.KindSpreadAssignment {
			return undecided("reactCompiler's options spread a value at " + location(program, member))
		}
		name, settled := property.Name(member.Name(), property.Static)
		if !settled {
			return undecided("reactCompiler's options have a computed key at " + location(program, member))
		}
		if member.Kind != ast.KindPropertyAssignment && member.Kind != ast.KindShorthandPropertyAssignment {
			return undecided("reactCompiler's " + name + " is a method or accessor at " + location(program, member))
		}
		if !slices.Contains(reactCompilerOptionKeys, name) {
			return undecided("reactCompiler names " + name + " at " + location(program, member) +
				", an option of the plugin this reader doesn't model")
		}
	}

	answer := ReactCompiler{
		State:                                 ReactCompilerOn,
		CompilationMode:                       defaultCompilationMode,
		PanicThreshold:                        defaultPanicThreshold,
		PreserveExistingMemoizationGuarantees: true,
		Reason:                                "reactCompiler is an options object at " + location(program, options),
	}
	for _, key := range []string{"compilationMode", "panicThreshold"} {
		set := propertyOf(program, reading, options, key, depth)
		if set.value == nil {
			continue
		}
		text, textReason := stringOf(program, reading, set.value, depth)
		if textReason != "" {
			return undecided("reactCompiler's " + key + " " + textReason)
		}
		if key == "compilationMode" {
			answer.CompilationMode = text
		} else {
			answer.PanicThreshold = text
		}
	}

	if sources := propertyOf(program, reading, options, "sources", depth); sources.value != nil {
		list, listReason := stringsOf(program, reading, sources.value, depth)
		if listReason != "" {
			return undecided("reactCompiler's sources " + listReason)
		}
		answer.Sources = list
	}

	// Next passes the plugin only this flag of `environment`, so any other key in it changes nothing.
	if environment := propertyOf(program, reading, options, "environment", depth); environment.value != nil {
		environmentSettings, environmentReason := objectOf(program, reading, environment.value, heldPlace, depth)
		if environmentReason != "" {
			return undecided("reactCompiler's environment " + environmentReason)
		}
		preserve := propertyOf(program, reading, environmentSettings, "enablePreserveExistingMemoizationGuarantees",
			depth)
		if preserve.undecided != "" {
			return undecided(preserve.undecided)
		}
		if preserve.value != nil {
			flag, flagReason := booleanOf(program, reading, preserve.value, depth)
			if flagReason != "" {
				return undecided("enablePreserveExistingMemoizationGuarantees " + flagReason)
			}
			answer.PreserveExistingMemoizationGuarantees = flag
		}
	}
	return answer
}

// found is what a key of an object holds, as far as the syntax settles it: the value's expression, nothing when the
// object holds no such key, or why it can't be told.
type found struct {
	value     *ast.Node
	undecided string
}

// propertyOf reads key from an object literal, from its last member back, as the object's value would hold it: a
// later key wins over an earlier one and over a spread before it.
func propertyOf(
	program rule.Program,
	reading *reactCompilerReading,
	object *ast.Node,
	key string,
	depth int,
) found {
	if depth > maximumDepth {
		return found{undecided: "the object " + tooDeep(program, object)}
	}
	members := object.Properties()
	for index := len(members) - 1; index >= 0; index-- {
		member := members[index]
		if member.Kind == ast.KindSpreadAssignment {
			if spread := spreadPropertyOf(program, reading, member.Expression(), key, depth+1); spread != (found{}) {
				return spread
			}
			continue
		}
		name, settled := property.Name(member.Name(), property.Static)
		if !settled {
			return found{undecided: "a computed key at " + location(program, member) + " could be " + key}
		}
		if name != key {
			continue
		}
		switch member.Kind {
		case ast.KindPropertyAssignment:
			return found{value: member.Initializer()}
		case ast.KindShorthandPropertyAssignment:
			return found{value: member.Name()}
		}
		return found{undecided: key + " is a method or accessor at " + location(program, member)}
	}
	return found{}
}

// spreadPropertyOf reads key from what a spread spreads. A condition whose every branch holds no such key holds
// none, as `...(origins ? { origins } : {})` does; a branch that might is Undecided, since which one runs isn't
// settled.
func spreadPropertyOf(
	program rule.Program,
	reading *reactCompilerReading,
	spread *ast.Node,
	key string,
	depth int,
) found {
	written := ast.SkipOuterExpressions(spread, ast.OEKAll)
	branches := []*ast.Node(nil)
	switch written.Kind {
	case ast.KindNullKeyword:
		return found{}
	case ast.KindConditionalExpression:
		conditional := written.AsConditionalExpression()
		branches = []*ast.Node{conditional.WhenTrue, conditional.WhenFalse}
	case ast.KindBinaryExpression:
		binary := written.AsBinaryExpression()
		if binary.OperatorToken.Kind == ast.KindAmpersandAmpersandToken {
			branches = []*ast.Node{binary.Right}
		}
	}
	if branches != nil {
		for _, branch := range branches {
			if spreadPropertyOf(program, reading, branch, key, depth+1) != (found{}) {
				return found{undecided: "the spread at " + location(program, written) + " holds " + key +
					" only under a condition"}
			}
		}
		return found{}
	}
	object, objectReason := objectOf(program, reading, written, heldPlace, depth)
	if objectReason != "" {
		return found{undecided: "the spread at " + location(program, written) + " can't be read: " + objectReason}
	}
	return propertyOf(program, reading, object, key, depth+1)
}

// objectOf is the object literal an expression evaluates to, through parentheses, `as`, `satisfies`, bindings and
// functions, or why it isn't one the syntax settles. place is what becomes of the value where next.config holds it: a
// function is an object only where Next calls it, and an async function's call only where its promise is awaited.
func objectOf(
	program rule.Program,
	reading *reactCompilerReading,
	value *ast.Node,
	place configurationPlace,
	depth int,
) (*ast.Node, string) {
	if depth > maximumDepth {
		return nil, tooDeep(program, value)
	}
	written := ast.SkipOuterExpressions(value, ast.OEKAll)
	switch written.Kind {
	case ast.KindObjectLiteralExpression:
		return written, ""
	case ast.KindIdentifier:
		bound, boundReason := bindingValue(program, reading, written, depth)
		if boundReason != "" {
			return nil, boundReason
		}
		return objectOf(program, reading, bound, place, depth+1)
	case ast.KindCallExpression:
		return calledObject(program, reading, written, place, depth)
	case ast.KindFunctionDeclaration, ast.KindFunctionExpression, ast.KindArrowFunction:
		if place != defaultExportPlace {
			return nil, "is a function at " + location(program, written) + ", which nothing calls there"
		}
		return returnedObject(program, reading, written, place, depth)
	}
	return nil, "is computed at " + location(program, written)
}

// stringOf is the text a string literal, or a binding to one, holds.
func stringOf(program rule.Program, reading *reactCompilerReading, value *ast.Node, depth int) (string, string) {
	if depth > maximumDepth {
		return "", "follows too many bindings at " + location(program, value) + " to read"
	}
	written := ast.SkipOuterExpressions(value, ast.OEKAll)
	switch written.Kind {
	case ast.KindStringLiteral, ast.KindNoSubstitutionTemplateLiteral:
		return written.Text(), ""
	case ast.KindIdentifier:
		bound, boundReason := bindingValue(program, reading, written, depth)
		if boundReason != "" {
			return "", boundReason
		}
		return stringOf(program, reading, bound, depth+1)
	}
	return "", "is computed at " + location(program, written)
}

// stringsOf is the texts an array of string literals holds. A function, which the plugin also takes, is computed.
func stringsOf(program rule.Program, reading *reactCompilerReading, value *ast.Node, depth int) ([]string, string) {
	if depth > maximumDepth {
		return nil, "follows too many bindings at " + location(program, value) + " to read"
	}
	written := ast.SkipOuterExpressions(value, ast.OEKAll)
	switch written.Kind {
	case ast.KindArrayLiteralExpression:
		texts := []string{}
		for _, element := range written.Elements() {
			text, textReason := stringOf(program, reading, element, depth)
			if textReason != "" {
				return nil, textReason
			}
			texts = append(texts, text)
		}
		return texts, ""
	case ast.KindIdentifier:
		bound, boundReason := bindingValue(program, reading, written, depth)
		if boundReason != "" {
			return nil, boundReason
		}
		return stringsOf(program, reading, bound, depth+1)
	}
	return nil, "is computed at " + location(program, written)
}

// booleanOf is the value a `true` or `false`, or a binding to one, holds.
func booleanOf(program rule.Program, reading *reactCompilerReading, value *ast.Node, depth int) (bool, string) {
	if depth > maximumDepth {
		return false, "follows too many bindings at " + location(program, value) + " to read"
	}
	written := ast.SkipOuterExpressions(value, ast.OEKAll)
	switch written.Kind {
	case ast.KindTrueKeyword:
		return true, ""
	case ast.KindFalseKeyword:
		return false, ""
	case ast.KindIdentifier:
		bound, boundReason := bindingValue(program, reading, written, depth)
		if boundReason != "" {
			return false, boundReason
		}
		return booleanOf(program, reading, bound, depth+1)
	}
	return false, "is computed at " + location(program, written)
}

// bindingValue is the expression a name holds: a `const`'s initializer, a function, or the export an import names, read
// from the file it resolves to. A name inside a function is the function's own where the function declares it
// (localBinding), and the module's otherwise. A binding changed or handed to a call in its file, an object its file
// hands on under another name (handedOn), a `let` or `var`, and anything else is a reason instead.
func bindingValue(
	program rule.Program,
	reading *reactCompilerReading,
	identifier *ast.Node,
	depth int,
) (*ast.Node, string) {
	name := identifier.Text()
	value, reason, isLocal := localBinding(program, identifier)
	if !isLocal {
		value, reason = moduleBindingValue(program, reading, identifier, depth)
	} else if write := writeOf(ast.GetSourceFileOfNode(identifier), name); reason == "" && write != nil {
		reason = changedAt(program, write)
	}
	if reason != "" {
		return nil, reason
	}
	if reading.comparing {
		return value, ""
	}
	scope := ast.GetSourceFileOfNode(identifier).AsNode()
	if isLocal {
		scope = ast.GetContainingFunction(value)
	}
	if reason = handedOnReason(program, reading, name, value, handedOn(identifier, value, scope)); reason != "" {
		return nil, reason
	}
	reading.follow(value)
	if canBeChanged(value) {
		reading.followOut(identifier, scope)
	}
	return value, ""
}

// changedAt is the reason a binding with a write to it isn't read.
func changedAt(program rule.Program, write *ast.Node) string {
	return "is changed or handed to a call at " + location(program, write) + ", which cohere doesn't follow"
}

// moduleBindingValue is what a module-scope binding of identifier's file holds, whatever scope identifier is in.
func moduleBindingValue(
	program rule.Program,
	reading *reactCompilerReading,
	identifier *ast.Node,
	depth int,
) (*ast.Node, string) {
	file := ast.GetSourceFileOfNode(identifier)
	name := identifier.Text()
	if write := writeOf(file, name); write != nil {
		return nil, changedAt(program, write)
	}
	// A function is read once every statement is, since JavaScript lets a later one or a `var` take its name.
	var function *ast.Node
	var bodiless *ast.Node
	for _, statement := range file.Statements.Nodes {
		switch statement.Kind {
		case ast.KindVariableStatement:
			for _, declaration := range statement.AsVariableStatement().DeclarationList.AsVariableDeclarationList().
				Declarations.Nodes {
				declared := declaration.Name()
				if declared.Kind != ast.KindIdentifier || declared.Text() != name {
					continue
				}
				if !ast.IsVarConst(declaration) {
					return nil, name + " is a let or var at " + location(program, declaration) +
						", which can be reassigned"
				}
				if declaration.Initializer() == nil {
					return nil, name + " has no value at " + location(program, declaration)
				}
				return declaration.Initializer(), ""
			}
		case ast.KindImportDeclaration:
			bindings := imports.BindingsOf(statement)
			if bindings.Default != nil && bindings.Default.Text() == name {
				return importedValue(program, reading, file, statement, bindings.Default, "default", depth)
			}
			for _, element := range bindings.Named {
				if element.Name().Text() == name {
					return importedValue(program, reading, file, statement, element, imports.ImportedNameOf(element),
						depth)
				}
			}
			if bindings.Namespace != nil && bindings.Namespace.Name().Text() == name {
				return nil, name + " is a namespace import at " + location(program, statement)
			}
		case ast.KindFunctionDeclaration:
			if declared := statement.Name(); declared == nil || declared.Text() != name {
				continue
			}
			if statement.Body() == nil {
				bodiless = statement
				continue
			}
			if function != nil {
				return nil, name + " is a function declared twice, the second time at " + location(program, statement)
			}
			function = statement
		case ast.KindClassDeclaration:
			if declared := statement.Name(); declared != nil && declared.Text() == name {
				return nil, name + " is a class at " + location(program, statement)
			}
		}
	}
	if function != nil {
		return function, ""
	}
	if bodiless != nil {
		return nil, name + " is a function with no body at " + location(program, bodiless)
	}
	return nil, name + " at " + location(program, identifier) + " is no module-scope binding cohere can read"
}

// importedValue is the export an import declaration takes as taken, read from the file its specifier resolves to.
func importedValue(
	program rule.Program,
	reading *reactCompilerReading,
	file *ast.SourceFile,
	declaration *ast.Node,
	taken *ast.Node,
	exportName string,
	depth int,
) (*ast.Node, string) {
	specifier := declaration.AsImportDeclaration().ModuleSpecifier
	return takenValue(program, reading, file, specifier, taken, exportName, depth)
}

// takenValue is what file takes from the module specifier names, under exportName there, as taken, an import's or an
// export's specifier, or why it can't be read.
func takenValue(
	program rule.Program,
	reading *reactCompilerReading,
	file *ast.SourceFile,
	specifier *ast.Node,
	taken *ast.Node,
	exportName string,
	depth int,
) (*ast.Node, string) {
	target, targetReason := resolvedFile(program, reading, file, specifier)
	if targetReason != "" {
		return nil, targetReason
	}
	value, valueReason := exportedValue(program, reading, target, exportName, depth+1)
	if valueReason != "" {
		return nil, valueReason
	}
	reading.take(taken)
	reading.follow(value)
	return value, ""
}

// resolvedFile is the program's file a module specifier of file resolves to, opened for the reading. The resolution
// is one of the reading's facts, so a file appearing where an import resolved to none moves the fingerprint.
func resolvedFile(
	program rule.Program,
	reading *reactCompilerReading,
	file *ast.SourceFile,
	specifier *ast.Node,
) (*ast.SourceFile, string) {
	fact := rule.FingerprintPath(program, file.FileName().AsString()) + " imports " +
		strconv.Quote(specifier.Text()) + " from "
	resolved := program.ResolveModule(file, specifier)
	if !resolved.IsResolved() {
		reading.note(fact + "no file")
		return nil, strconv.Quote(specifier.Text()) + " at " + location(program, specifier) + " resolves to no file"
	}
	if resolved.IsExternalLibraryImport {
		reading.note(fact + "a package")
		return nil, strconv.Quote(specifier.Text()) + " at " + location(program, specifier) +
			" is a package's, whose files cohere doesn't read"
	}
	target := program.GetSourceFileForResolvedModule(resolved.ResolvedFileName)
	if target == nil || target.IsDeclarationFile {
		reading.note(fact + "no source file")
		return nil, strconv.Quote(specifier.Text()) + " at " + location(program, specifier) +
			" resolves to no source file of the program"
	}
	reading.note(fact + rule.FingerprintPath(program, target.FileName().AsString()))
	reading.open(target)
	return target, ""
}

// exportedValue is what a file exports under exportName (exportedExpression), or why it can't be read, a file that
// might export another default once it has run (exportedAgain) among the reasons.
func exportedValue(
	program rule.Program,
	reading *reactCompilerReading,
	file *ast.SourceFile,
	exportName string,
	depth int,
) (*ast.Node, string) {
	value, reason := exportedExpression(program, reading, file, exportName, depth)
	if reason != "" {
		return nil, reason
	}
	if exportName == "default" {
		if again := exportedAgain(program, file, value); again != nil {
			return nil, "`module.exports` is set or reached again at " + location(program, again) +
				", where the default export could be changed"
		}
	}
	return value, ""
}

// exportedExpression is the expression a file exports under exportName: `export default`, `export =` or the first
// `module.exports =` for the default, an exported `const` or function, or an export clause naming a binding of the file
// or of a file it re-exports from.
func exportedExpression(
	program rule.Program,
	reading *reactCompilerReading,
	file *ast.SourceFile,
	exportName string,
	depth int,
) (*ast.Node, string) {
	if depth > maximumDepth {
		return nil, "follows too many exports to read " + exportName + " of " +
			rule.FingerprintPath(program, file.FileName().AsString())
	}
	exportsAll := false
	for _, statement := range file.Statements.Nodes {
		switch statement.Kind {
		case ast.KindExportAssignment:
			if exportName == "default" {
				return statement.Expression(), ""
			}
		case ast.KindExpressionStatement:
			if exportName == "default" {
				if assigned := moduleExportsValue(statement.Expression()); assigned != nil {
					return assigned, ""
				}
			}
		case ast.KindVariableStatement:
			if !ast.HasSyntacticModifier(statement, ast.ModifierFlagsExport) {
				continue
			}
			for _, declaration := range statement.AsVariableStatement().DeclarationList.AsVariableDeclarationList().
				Declarations.Nodes {
				declared := declaration.Name()
				if declared.Kind == ast.KindIdentifier && declared.Text() == exportName {
					return bindingValue(program, reading, declared, depth)
				}
			}
		case ast.KindFunctionDeclaration, ast.KindClassDeclaration:
			if !ast.HasSyntacticModifier(statement, ast.ModifierFlagsExport) {
				continue
			}
			declared := statement.Name()
			isDefault := ast.HasSyntacticModifier(statement, ast.ModifierFlagsDefault)
			named := declared != nil && declared.Text() == exportName
			if (!isDefault || exportName != "default") && (isDefault || !named) {
				continue
			}
			if statement.Kind == ast.KindClassDeclaration {
				return nil, "the export at " + location(program, statement) + " is a class"
			}
			if declared == nil {
				return statement, ""
			}
			function, functionReason := moduleBindingValue(program, reading, declared, depth)
			if functionReason != "" {
				return nil, functionReason
			}
			// A function can't be changed, so this only notes who else calls it.
			handedOnReason(program, reading, declared.Text(), function, handedOn(declared, function, file.AsNode()))
			return function, ""
		case ast.KindExportDeclaration:
			declaration := statement.AsExportDeclaration()
			if declaration.IsTypeOnly {
				continue
			}
			if declaration.ExportClause == nil {
				exportsAll = true
				continue
			}
			if declaration.ExportClause.Kind != ast.KindNamedExports {
				if declaration.ExportClause.Name().Text() == exportName {
					return nil, exportName + " is a namespace export at " + location(program, statement)
				}
				continue
			}
			for _, element := range declaration.ExportClause.AsNamedExports().Elements.Nodes {
				if element.Name().Text() != exportName || element.AsExportSpecifier().IsTypeOnly {
					continue
				}
				local := element.Name()
				if propertyName := element.PropertyName(); propertyName != nil {
					local = propertyName
				}
				if declaration.ModuleSpecifier == nil {
					return bindingValue(program, reading, local, depth)
				}
				return takenValue(program, reading, file, declaration.ModuleSpecifier, element, local.Text(), depth)
			}
		}
	}
	if exportsAll {
		return nil, rule.FingerprintPath(program, file.FileName().AsString()) + " exports " + exportName +
			" only through `export *`, if at all, which cohere doesn't follow"
	}
	return nil, rule.FingerprintPath(program, file.FileName().AsString()) + " exports no " + exportName
}

// moduleExportsValue is what an expression assigns to `module.exports`, or nil when it assigns nothing there.
func moduleExportsValue(expression *ast.Node) *ast.Node {
	if expression.Kind != ast.KindBinaryExpression {
		return nil
	}
	binary := expression.AsBinaryExpression()
	if binary.OperatorToken.Kind != ast.KindEqualsToken || binary.Left.Kind != ast.KindPropertyAccessExpression {
		return nil
	}
	access := binary.Left.AsPropertyAccessExpression()
	if access.Expression.Kind != ast.KindIdentifier || access.Expression.Text() != "module" ||
		access.Name().Text() != "exports" {
		return nil
	}
	return binary.Right
}

// writeOf is the first place a file might change what a binding named name holds: an assignment to it or to a member
// reached from it, a `delete` or `++` of one, or the binding or a member of it handed to a call, as
// `Object.assign(configuration, ...)` does. Nil when the file does none. Matched by name, so a same-named binding in
// an inner scope counts too, which can only turn an answer Undecided.
func writeOf(file *ast.SourceFile, name string) *ast.Node {
	var write *ast.Node
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if write != nil {
			return true
		}
		if node.Kind == ast.KindIdentifier && node.Text() == name && writesThrough(node) {
			write = node
			return true
		}
		node.ForEachChild(visit)
		return write != nil
	}
	file.AsNode().ForEachChild(visit)
	return write
}

// writesThrough says whether a reference, through the member accesses it is the object of and any cast around them, is
// written to or handed to a call.
func writesThrough(reference *ast.Node) bool {
	reached := reference
	for {
		parent := reached.Parent
		switch {
		case parent == nil:
			return false
		case ast.IsOuterExpression(parent, ast.OEKParentheses|ast.OEKAssertions):
			reached = parent
			continue
		case (parent.Kind == ast.KindPropertyAccessExpression || parent.Kind == ast.KindElementAccessExpression) &&
			parent.Expression() == reached:
			reached = parent
			continue
		}
		break
	}
	if reached != reference && reached.Parent != nil && reached.Parent.Kind == ast.KindDeleteExpression {
		return true
	}
	if ast.IsAssignmentTarget(reached) {
		return true
	}
	parent := reached.Parent
	if parent != nil && (parent.Kind == ast.KindCallExpression || parent.Kind == ast.KindNewExpression) {
		return slices.Contains(parent.Arguments(), reached)
	}
	return false
}

// importsServerOnly says whether a file imports `server-only`, which Next fails to build in a client bundle.
func importsServerOnly(sourceFile *ast.SourceFile) bool {
	for _, statement := range sourceFile.Statements.Nodes {
		if statement.Kind != ast.KindImportDeclaration {
			continue
		}
		specifier := statement.AsImportDeclaration().ModuleSpecifier
		if specifier != nil && ast.IsStringLiteralLike(specifier) && specifier.Text() == "server-only" {
			return true
		}
	}
	return false
}

// location is where a node sits, as a path relative to the program's directory and a line.
func location(program rule.Program, node *ast.Node) string {
	file := ast.GetSourceFileOfNode(node)
	if file == nil {
		return "an unknown place"
	}
	line := scanner.GetECMALineOfPosition(file, scanner.SkipTrivia(file.Text(), node.Pos()))
	return rule.FingerprintPath(program, file.FileName().AsString()) + ":" + strconv.Itoa(line+1)
}

// undecided is an Undecided answer for reason.
func undecided(reason string) ReactCompiler {
	return ReactCompiler{State: ReactCompilerUndecided, Reason: reason}
}

// String is the answer as one line, for a probe and a test's failure.
func (answer ReactCompiler) String() string {
	if answer.State != ReactCompilerOn {
		return fmt.Sprintf("%s (%s)", answer.State, answer.Reason)
	}
	return fmt.Sprintf("On, compilationMode %s, panicThreshold %s, sources %v, preserve memoization %t (%s)",
		answer.CompilationMode, answer.PanicThreshold, answer.Sources, answer.PreserveExistingMemoizationGuarantees,
		answer.Reason)
}
