package guard

import (
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strings"
)

// pathTaint is what an expression holds of an absolute path: a source file's name, an absolute directory a path may
// be measured from, or both.
type pathTaint uint8

const (
	// holdsFileName is a source file's absolute name, or text cut from one with its directories kept.
	holdsFileName pathTaint = 1 << iota

	// holdsRoot is an absolute directory the program names: the project root, the run's directory, the default
	// library's. A file name tested against one is measured from it, which reads the same at any location.
	holdsRoot

	// holdsSegment is a piece of a path split at its separators or cut at a pattern: a folder's name, the text
	// before or after a cut. Compared whole against constant text it answers by a directory's name, which a whole
	// absolute path compared against a constant does not.
	holdsSegment
)

// fileNameMethods are the ast package's methods that answer a source file's absolute name: its name as given, and
// the canonical keys the program files it under.
var fileNameMethods = map[string]bool{"FileName": true, "PathKey": true}

// rootReaders answer an absolute directory a path may be measured from, by the scan's name for them.
var rootReaders = map[string]bool{
	"compiler.Program.GetCurrentDirectory": true,
	"rule.Program.DefaultLibraryPath":      true,
	"rule.Program.GetCurrentDirectory":     true,
	"rule.Context.ProjectRoot":             true,
	"rule.ProjectRoot":                     true,
	"rule.programView.DefaultLibraryPath":  true,
	"rule.programView.GetCurrentDirectory": true,
}

// optionsBaseDirectories are the absolute directories rule.OptionsBase hands a rule's decoder: the config's, the
// project root, and a Base project's modules and workers folders.
var optionsBaseDirectories = map[string]bool{
	"BaseModulesFolder":      true,
	"BaseWorkersFolder":      true,
	"ConfigurationDirectory": true,
	"ProjectRoot":            true,
}

// pathFromRootReaders answer a path that reads the same at any location: from the project root, from a directory
// handed in, or only the base name or its extension.
var pathFromRootReaders = map[string]bool{
	"filepath.Base":                       true,
	"filepath.Ext":                        true,
	"filepath.Rel":                        true,
	"mapped_module.NameOf":                true,
	"path.Base":                           true,
	"path.Ext":                            true,
	"rule.Context.FilePathFromRoot":       true,
	"rule.FingerprintPath":                true,
	"rule.PathFromRoot":                   true,
	"rule.RelativePathFromRoot":           true,
	"tspath.ConvertToRelativePath":        true,
	"tspath.GetAnyExtensionFromPath":      true,
	"tspath.GetBaseFileName":              true,
	"tspath.GetRelativePathFromDirectory": true,
	"tspath.GetRelativePathFromFile":      true,
}

// segmenters split a path into pieces: its folders, or the text either side of a pattern.
var segmenters = map[string]bool{
	"filepath.SplitList": true,
	"strings.Cut":        true,
	"strings.Fields":     true,
	"strings.FieldsFunc": true,
	"strings.Split":      true,
	"strings.SplitAfter": true,
	"strings.SplitN":     true,
}

// prefixCutters cut a prefix off a path, which leaves the path below it when the code computed the prefix: a directory,
// not a constant.
var prefixCutters = map[string]bool{"strings.CutPrefix": true, "strings.TrimPrefix": true}

// textTest is where a test's tested string and its pattern are among a call's arguments, the pattern -1 when the
// receiver is the pattern or there is none, and which constant patterns can only match within the base name.
type textTest struct {
	subject int
	pattern int

	// baseNameOnly reports whether a pattern the code spells can only match within the file's base name, which reads
	// the same at any location: a suffix with no slash but a leading one, or a last index of a slash or a dot.
	baseNameOnly func(pattern string) bool
}

// textTests are the functions that test a string for text, by the scan's name for them: substring, prefix, suffix
// and position tests, regular expressions, path and glob matches, and the membership of a path's segments.
var textTests = map[string]textTest{
	"boundaries.globMatches":              {subject: 1, pattern: 0},
	"filepath.Match":                      {subject: 1, pattern: 0},
	"path.Match":                          {subject: 1, pattern: 0},
	"regexp.MatchString":                  {subject: 1, pattern: 0},
	"regexp.Regexp.FindAllString":         {subject: 0, pattern: -1},
	"regexp.Regexp.FindAllStringIndex":    {subject: 0, pattern: -1},
	"regexp.Regexp.FindAllStringSubmatch": {subject: 0, pattern: -1},
	"regexp.Regexp.FindString":            {subject: 0, pattern: -1},
	"regexp.Regexp.FindStringIndex":       {subject: 0, pattern: -1},
	"regexp.Regexp.FindStringSubmatch":    {subject: 0, pattern: -1},
	"regexp.Regexp.MatchString":           {subject: 0, pattern: -1},
	"slices.Contains":                     {subject: 0, pattern: 1},
	"slices.Index":                        {subject: 0, pattern: 1},
	"strings.Contains":                    {subject: 0, pattern: 1},
	"strings.ContainsAny":                 {subject: 0, pattern: 1},
	"strings.ContainsRune":                {subject: 0, pattern: 1},
	"strings.Count":                       {subject: 0, pattern: 1},
	"strings.Cut":                         {subject: 0, pattern: 1},
	"strings.CutPrefix":                   {subject: 0, pattern: 1},
	"strings.CutSuffix":                   {subject: 0, pattern: 1, baseNameOnly: withinTheBaseName},
	"strings.EqualFold":                   {subject: 0, pattern: 1},
	"strings.HasPrefix":                   {subject: 0, pattern: 1},
	"strings.HasSuffix":                   {subject: 0, pattern: 1, baseNameOnly: withinTheBaseName},
	"strings.Index":                       {subject: 0, pattern: 1},
	"strings.IndexAny":                    {subject: 0, pattern: 1},
	"strings.IndexByte":                   {subject: 0, pattern: 1},
	"strings.IndexRune":                   {subject: 0, pattern: 1},
	"strings.LastIndex":                   {subject: 0, pattern: 1, baseNameOnly: findsTheBaseName},
	"strings.LastIndexAny":                {subject: 0, pattern: 1, baseNameOnly: findsTheBaseName},
	"strings.LastIndexByte":               {subject: 0, pattern: 1, baseNameOnly: findsTheBaseName},
	"tspath.ContainsIgnoredDirectory":     {subject: 0, pattern: -1},
	"tspath.ContainsIgnoredPath":          {subject: 0, pattern: -1},
	"tspath.ContainsIgnoredPathKey":       {subject: 0, pattern: -1},
}

// absoluteFileNameScan reads packages for a test of a source file's absolute name for text, and keeps what it found.
type absoluteFileNameScan struct {
	// root is the module's directory, which every site is named relative to.
	root string

	packages []absoluteFileNamePackage

	// variables is what every variable, parameter and struct field holds, where it holds an absolute path.
	variables map[types.Object]pathTaint

	// returns is what every function the scan reads returns, where it returns an absolute path.
	returns map[types.Object]pathTaint

	// declarations is every function the scan reads, so a call hands its arguments' paths to the parameters they
	// reach: each function the packages declare, by its object, and each literal a local variable holds, by the
	// variable.
	declarations map[types.Object]callable

	// literals is the variable each held literal is the function of, whose returns are the variable's.
	literals map[*ast.FuncLit]types.Object

	// ranged is what each range clause's value ranges over, and initialized each package-level variable's value, so
	// a pattern drawn from a list of constants is known to be those constants.
	ranged      map[types.Object]ast.Expr
	initialized map[types.Object]ast.Expr

	// sources counts the reads of a source file's name the scan found, so a scan that resolved none of them cannot
	// read as a tree with nothing to report.
	sources int

	// ruleRuns is each rule's Run literal, and whether the rule declares ReadsFileLocation; readsLocation is each
	// function the rules reach only from rules declaring it. A test there reads where the file sits on purpose, and
	// the findings cache keys those rules on the project's location, so it is not reported (#cqzwpnc).
	ruleRuns      map[*ast.FuncLit]bool
	readsLocation map[types.Object]bool

	// findings is every site found, `path:line: package tests the absolute file name with function`, sorted.
	findings []string
}

// callable is a function the scan reads: its receiver, nil for a function or a literal, and its parameters.
type callable struct {
	receiver   *ast.FieldList
	parameters *ast.FieldList
}

// absoluteFileNamePackage is one package the scan reads, with the name its findings give it.
type absoluteFileNamePackage struct {
	label           string
	fileSet         *token.FileSet
	typeInformation *types.Info
	files           []*ast.File
}

// add queues one package's files, less its tests, for the scan.
func (scan *absoluteFileNameScan) add(label string, fileSet *token.FileSet, typeInformation *types.Info,
	files []*ast.File) {
	var kept []*ast.File
	for _, file := range files {
		if !strings.HasSuffix(fileSet.Position(file.Pos()).Filename, "_test.go") {
			kept = append(kept, file)
		}
	}
	scan.packages = append(scan.packages, absoluteFileNamePackage{
		label:           label,
		fileSet:         fileSet,
		typeInformation: typeInformation,
		files:           kept,
	})
}

// run follows every absolute path from where it is read to where it is tested, to a fixed point across the packages,
// then names each test.
func (scan *absoluteFileNameScan) run() {
	scan.variables = map[types.Object]pathTaint{}
	scan.returns = map[types.Object]pathTaint{}
	scan.declarations = map[types.Object]callable{}
	scan.literals = map[*ast.FuncLit]types.Object{}
	scan.ranged = map[types.Object]ast.Expr{}
	scan.initialized = map[types.Object]ast.Expr{}
	for _, scanned := range scan.packages {
		information := scanned.typeInformation
		hold := func(target ast.Expr, value ast.Expr) {
			literal, isLiteral := value.(*ast.FuncLit)
			name, isName := target.(*ast.Ident)
			if !isLiteral || !isName {
				return
			}
			object := information.Defs[name]
			if object == nil {
				object = information.Uses[name]
			}
			if object != nil {
				scan.declarations[object] = callable{parameters: literal.Type.Params}
				scan.literals[literal] = object
			}
		}
		for _, file := range scanned.files {
			ast.Inspect(file, func(node ast.Node) bool {
				switch typed := node.(type) {
				case *ast.FuncDecl:
					if object, isFunction := information.Defs[typed.Name].(*types.Func); isFunction {
						scan.declarations[object] = callable{receiver: typed.Recv, parameters: typed.Type.Params}
					}
				case *ast.AssignStmt:
					if len(typed.Lhs) == len(typed.Rhs) {
						for index, target := range typed.Lhs {
							hold(target, typed.Rhs[index])
						}
					}
				case *ast.ValueSpec:
					if len(typed.Names) == len(typed.Values) {
						for index, name := range typed.Names {
							hold(name, typed.Values[index])
							object := information.Defs[name]
							if object != nil && object.Parent() == object.Pkg().Scope() {
								scan.initialized[object] = typed.Values[index]
							}
						}
					}
				case *ast.RangeStmt:
					if value, isName := typed.Value.(*ast.Ident); isName && information.Defs[value] != nil {
						scan.ranged[information.Defs[value]] = typed.X
					}
				}
				return true
			})
		}
	}
	for changed := true; changed; {
		changed = false
		for _, scanned := range scan.packages {
			reader := absoluteFileNameReader{scan: scan, scanned: scanned}
			for _, file := range scanned.files {
				if reader.propagate(file) {
					changed = true
				}
			}
		}
	}
	scan.markLocationReaders()
	found := map[string]bool{}
	for _, scanned := range scan.packages {
		reader := absoluteFileNameReader{scan: scan, scanned: scanned}
		for _, file := range scanned.files {
			for _, site := range reader.tests(file) {
				found[site] = true
			}
		}
	}
	scan.findings = scan.findings[:0]
	for site := range found {
		scan.findings = append(scan.findings, site)
	}
	sort.Strings(scan.findings)
}

// calleeName is how the scan names a call's function: `strings.Contains`, `tspath.GetBaseFileName`, a method as
// `Regexp.MatchString`, by its package's name.
func calleeName(object types.Object) string {
	if object == nil || object.Pkg() == nil {
		return ""
	}
	if function, isFunction := object.(*types.Func); isFunction {
		if receiver := function.Signature().Recv(); receiver != nil {
			receiverType := receiver.Type()
			if pointer, isPointer := receiverType.(*types.Pointer); isPointer {
				receiverType = pointer.Elem()
			}
			if named, isNamed := receiverType.(*types.Named); isNamed {
				return object.Pkg().Name() + "." + named.Obj().Name() + "." + object.Name()
			}
			return object.Pkg().Name() + ".(interface)." + object.Name()
		}
	}
	return object.Pkg().Name() + "." + object.Name()
}

// declaredByTheSyntaxTree is whether a receiver's type is one the ast package declares: a source file, or the
// interface a source file satisfies by naming itself.
func declaredByTheSyntaxTree(receiverType types.Type) bool {
	pointee := receiverType
	if pointer, isPointer := receiverType.(*types.Pointer); isPointer {
		pointee = pointer.Elem()
	}
	named, isNamed := pointee.(*types.Named)
	return isNamed && named.Obj().Pkg() != nil && syntaxTreePackages[named.Obj().Pkg().Path()]
}

// holdsText is whether a value of the type can hold a path: a string, a type built on one (tspath's RootedFilePath
// and PathKey), or a slice, array, map or pointer of them.
func holdsText(valueType types.Type) bool {
	switch typed := valueType.Underlying().(type) {
	case *types.Basic:
		return typed.Info()&types.IsString != 0
	case *types.Slice:
		return holdsText(typed.Elem())
	case *types.Array:
		return holdsText(typed.Elem())
	case *types.Map:
		return holdsText(typed.Key()) || holdsText(typed.Elem())
	case *types.Pointer:
		return holdsText(typed.Elem())
	}
	return false
}

// resultHoldsText is whether a call's result, or any of its results, can hold a path.
func resultHoldsText(resultType types.Type) bool {
	if resultType == nil {
		return false
	}
	if tuple, isTuple := resultType.(*types.Tuple); isTuple {
		for index := range tuple.Len() {
			if holdsText(tuple.At(index).Type()) {
				return true
			}
		}
		return false
	}
	return holdsText(resultType)
}

// withinTheBaseName is a suffix confined to the base name: no slash, or one slash at its start, which matches the
// base name whole.
func withinTheBaseName(pattern string) bool {
	return !strings.Contains(strings.TrimPrefix(pattern, "/"), "/")
}

// findsTheBaseName is a last-index pattern that finds where the base name begins, either separator or the two as a
// set, or where its extension does.
func findsTheBaseName(pattern string) bool {
	if pattern != "" && strings.Trim(pattern, `/\`) == "" {
		return true
	}
	return strings.HasPrefix(pattern, ".") && !strings.ContainsAny(pattern, `/\`)
}

// locationRoot is where a rule's walk begins: its Run literal, or a function its literal names, and whether the rule
// declares ReadsFileLocation.
type locationRoot struct {
	body     ast.Node
	reader   absoluteFileNameReader
	declares bool
	// modeled are the functions, `package.Function`, whose location reads the rule's program fingerprint keys
	// (locationKeys): reached from this root, they read where the file sits on purpose too, and nothing else does.
	modeled map[string]bool
}

// markLocationReaders finds every rule literal, rule.Rule[...]{...}, and the functions its Run and the functions it
// names reach through static calls, and keeps as reading the file's location those reached only from rules declaring
// ReadsFileLocation, and, for a rule keying where the project sits in its program fingerprint, the functions that key
// models (fingerprintLocationModels).
func (scan *absoluteFileNameScan) markLocationReaders() {
	scan.ruleRuns = map[*ast.FuncLit]bool{}
	scan.readsLocation = map[types.Object]bool{}
	bodies := map[types.Object]locationRoot{}
	var roots []locationRoot
	for _, scanned := range scan.packages {
		reader := absoluteFileNameReader{scan: scan, scanned: scanned}
		for _, file := range scanned.files {
			for _, declaration := range file.Decls {
				if function, isFunction := declaration.(*ast.FuncDecl); isFunction && function.Body != nil {
					if object := scanned.typeInformation.Defs[function.Name]; object != nil {
						bodies[object] = locationRoot{body: function.Body, reader: reader}
					}
				}
			}
		}
	}
	for _, scanned := range scan.packages {
		reader := absoluteFileNameReader{scan: scan, scanned: scanned}
		information := scanned.typeInformation
		for _, file := range scanned.files {
			ast.Inspect(file, func(node ast.Node) bool {
				literal, isLiteral := node.(*ast.CompositeLit)
				if !isLiteral || !isRuleLiteral(information.TypeOf(literal)) {
					return true
				}
				declares := declaresFileLocation(literal)
				modeled := fingerprintLocationModels(literal, information, bodies)
				for _, element := range literal.Elts {
					pair, isPair := element.(*ast.KeyValueExpr)
					if !isPair {
						continue
					}
					switch value := pair.Value.(type) {
					case *ast.FuncLit:
						scan.ruleRuns[value] = declares
						roots = append(roots, locationRoot{
							body: value.Body, reader: reader, declares: declares, modeled: modeled,
						})
					case *ast.Ident:
						if object := information.Uses[value]; object != nil {
							roots = append(roots, locationRoot{
								body: value, reader: reader, declares: declares, modeled: modeled,
							})
						}
					}
				}
				return true
			})
		}
	}
	reachedDeclaring := map[types.Object]bool{}
	reachedOther := map[types.Object]bool{}
	for _, root := range roots {
		visited := map[types.Object]bool{}
		queue := []locationRoot{root}
		for len(queue) > 0 {
			current := queue[0]
			queue = queue[1:]
			ast.Inspect(current.body, func(node ast.Node) bool {
				var callee types.Object
				switch typed := node.(type) {
				case *ast.CallExpr:
					callee = current.reader.calleeFunction(typed)
				case *ast.Ident:
					// A function named as a value, a ProgramFingerprint or a callback, runs for the rule too.
					used := current.reader.scanned.typeInformation.Uses[typed]
					if function, isFunction := used.(*types.Func); isFunction {
						callee = function.Origin()
					}
				}
				if body, known := bodies[callee]; known && !visited[callee] {
					visited[callee] = true
					if root.declares || (callee.Pkg() != nil && root.modeled[callee.Pkg().Name()+"."+callee.Name()]) {
						reachedDeclaring[callee] = true
					} else {
						reachedOther[callee] = true
					}
					queue = append(queue, body)
				}
				return true
			})
		}
	}
	for function := range reachedDeclaring {
		if !reachedOther[function] {
			scan.readsLocation[function] = true
		}
	}
}

// isRuleLiteral is whether a composite literal's type is the rule package's Rule, generic over its options.
func isRuleLiteral(literalType types.Type) bool {
	if literalType == nil {
		return false
	}
	named, isNamed := types.Unalias(literalType).(*types.Named)
	if !isNamed || named.Origin().Obj().Name() != "Rule" || named.Origin().Obj().Pkg() == nil {
		return false
	}
	return strings.HasSuffix(named.Origin().Obj().Pkg().Path(), "/typescript_language/rule")
}

// fingerprintLocationModels is the functions whose location reads a rule literal's ProgramFingerprint keys: those
// locationKeys names for each helper the fingerprint's own body calls (#5esed6j). Nil for a rule keying none.
func fingerprintLocationModels(literal *ast.CompositeLit, information *types.Info,
	bodies map[types.Object]locationRoot) map[string]bool {
	var modeled map[string]bool
	for _, element := range literal.Elts {
		pair, isPair := element.(*ast.KeyValueExpr)
		if !isPair {
			continue
		}
		key, isName := pair.Key.(*ast.Ident)
		value, isValue := pair.Value.(*ast.Ident)
		if !isName || key.Name != "ProgramFingerprint" || !isValue {
			continue
		}
		fingerprint, known := bodies[information.Uses[value]]
		if !known {
			continue
		}
		ast.Inspect(fingerprint.body, func(node ast.Node) bool {
			call, isCall := node.(*ast.CallExpr)
			if !isCall {
				return true
			}
			callee := fingerprint.reader.calleeFunction(call)
			if callee == nil || callee.Pkg() == nil {
				return true
			}
			for _, function := range locationKeys[callee.Pkg().Name()+"."+callee.Name()] {
				if modeled == nil {
					modeled = map[string]bool{}
				}
				modeled[function] = true
			}
			return true
		})
	}
	return modeled
}

// declaresFileLocation is whether a rule literal's ProgramReads names ReadsFileLocation.
func declaresFileLocation(literal *ast.CompositeLit) bool {
	declares := false
	for _, element := range literal.Elts {
		pair, isPair := element.(*ast.KeyValueExpr)
		if !isPair {
			continue
		}
		if key, isName := pair.Key.(*ast.Ident); !isName || key.Name != "ProgramReads" {
			continue
		}
		ast.Inspect(pair.Value, func(node ast.Node) bool {
			if selector, isSelector := node.(*ast.SelectorExpr); isSelector &&
				selector.Sel.Name == "ReadsFileLocation" {
				declares = true
			}
			return true
		})
	}
	return declares
}
