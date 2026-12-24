// Package mapped_module is how a rule asks whether its program has one of nexus's modules: where the program's `paths`
// map the module's name, and which of the program's files sit there. Every file reaches nexus by its alias, so a
// program whose `paths` don't map the name, or map it to no file in the program, has no such module for a file to use.
// nexus/correctness-require-narrow-catch reads its bug check's module this way, nexus/consistency-no-node-buffer the
// byte encodings it sends a file to, nexus/import-no-node-builtin the File that says its nexus wraps Node,
// nexus/import-require-path-alias where an alias it would write leads, whatever module that names,
// nexus/correctness-require-literal-graphql the modules its gql comes from,
// nexus/consistency-require-schema-name the schema types nexus exports,
// nexus/correctness-require-schema-serialization the `Json` and schema types nexus exports,
// nexus/consistency-require-schema-field-by-reference the schema builders nexus exports,
// nexus/consistency-require-api-function-export-name the `ApiFunction` class nexus exports,
// structure/network-require-hook-variables-type the module a typed document's variables type is declared in,
// structure/react-component-require-properties-type-suffix the `SchemaOutputType` nexus exports, and
// structure/network-no-direct-fetch the `NetworkService` Structure exports. nexus/consistency-no-hand-rolled-delay,
// nexus/consistency-no-iso-string-date-cut, nexus/correctness-no-nullish-stripping-assertion and
// @typescript-eslint/no-non-null-assertion ask whether a file could import what their message would name (CanImport).
//
// Each is a read beyond the file a rule was handed: the `paths` are ReadsCompilerOptions, and a file looked up by name
// is ReadsOtherFiles, so a rule calling Files, Export, ProgramHas, CanImport or a fingerprint declares both and puts
// the files it found in its program fingerprint. FilesContentFingerprint follows those files' imports, the file a rule
// was handed among them, so it is ReadsModuleResolution as well. IsDeclaredIn looks up no file, so it is
// ReadsCompilerOptions alone, and so is IsReachedThroughPaths.
//
// It sits on the shared shelf because rule packages in two namespaces ask it, nexus's and Structure's, and a rule
// package imports only leaf packages (TestRulePackagesStayLeaves). type_checking's shelf rather than ecmascript's,
// since the guard that counts what each rule reads of its Program follows a Program handed to a helper there.
package mapped_module

import (
	"crypto/sha256"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/import_closure"
)

// Extensions are the extensions a file a module's name maps to is written with, Adamic's `.a` among
// them, the declaration file's first so its `.ts` is cut whole.
var Extensions = []string{".d.ts", ".ts", ".tsx", ".mts", ".cts", ".a"}

// ProgramHas says whether the program's `paths` map a module's name to a file in the program. A nil
// program, one that could not be built, has no module to read.
func ProgramHas(program rule.Program, moduleName string) bool {
	if program == nil {
		return false
	}
	modulePaths := Paths(program.Options(), program.GetCurrentDirectory(), moduleName)
	return len(Files(program, modulePaths)) > 0
}

// CanImport says whether a file of the program can import a module by its name: the program's `paths` map the name to
// a file in the program, or to one on disk that nothing imports yet. A rule asks it before its message, fix or
// suggestion names the module, since most projects have neither nexus nor Structure and can't use what they don't have.
//
// ProgramHas asks whether a rule is about a program, and answers no until some file imports the module. A message that
// asked it would stop naming `delay` to a project that has nexus and hasn't used `delay` yet.
//
// A rule that asks holds the answer in its program fingerprint (CanImportFingerprint).
func CanImport(program rule.Program, moduleName string) bool {
	if program == nil {
		return false
	}
	modulePaths := Paths(program.Options(), program.GetCurrentDirectory(), moduleName)
	if len(modulePaths) == 0 {
		return false
	}
	if len(Files(program, modulePaths)) > 0 {
		return true
	}
	fileSystem := program.FileSystem()
	for _, modulePath := range modulePaths {
		for _, stem := range []string{modulePath, modulePath + "/index"} {
			for _, extension := range Extensions {
				if fileSystem.FileExists(tspath.RootedFilePath(stem + extension)) {
					return true
				}
			}
		}
	}
	return false
}

// CanImportFingerprint is the program fingerprint of a rule that asks only CanImport: for each module's name, the
// answer. An edit to the module changes no answer, so it walks no file again.
func CanImportFingerprint(program rule.Program, moduleNames []string) [sha256.Size]byte {
	hash := sha256.New()
	for _, moduleName := range moduleNames {
		hash.Write([]byte(moduleName))
		if CanImport(program, moduleName) {
			hash.Write([]byte{0, 1})
		} else {
			hash.Write([]byte{0, 0})
		}
	}
	var fingerprint [sha256.Size]byte
	copy(fingerprint[:], hash.Sum(nil))
	return fingerprint
}

// IsDeclaredIn says whether a declaration sits in a file the program's `paths` map a module's name to, so a rule
// tells nexus's own declaration of a name from a look-alike declared anywhere else. The declaration's file comes from
// the checker, and only its name is compared, so it reads the compiler options alone.
func IsDeclaredIn(program rule.Program, moduleName string, declaration *ast.Node) bool {
	if program == nil || declaration == nil {
		return false
	}
	declarationFile := ast.GetSourceFileOfNode(declaration)
	if declarationFile == nil {
		return false
	}
	modulePaths := Paths(program.Options(), program.GetCurrentDirectory(), moduleName)
	return IsFile(modulePaths, program.UseCaseSensitiveFileNames(), declarationFile.FileName().AsString())
}

// Files are the program's files a module's name maps to, looked up by name: each mapped path, or the
// index of a mapped directory, with each of the module's extensions.
func Files(program rule.Program, modulePaths []string) []*ast.SourceFile {
	moduleFiles := []*ast.SourceFile{}
	for _, modulePath := range modulePaths {
		for _, stem := range []string{modulePath, modulePath + "/index"} {
			for _, extension := range Extensions {
				if moduleFile := program.GetSourceFile(stem + extension); moduleFile != nil {
					moduleFiles = append(moduleFiles, moduleFile)
				}
			}
		}
	}
	return moduleFiles
}

// Export is the declaration one of the files a module's name maps to exports under name, followed through any
// alias, when it is of the kind flags names, and nil when none is, so a rule compares a symbol with the module's own
// by identity rather than by its spelling. What a file exports is its text and what it imports, so a rule asking keeps
// the files and their import closure in its program fingerprint (FilesContentFingerprint).
func Export(
	program rule.Program,
	typeChecker *checker.Checker,
	moduleName string,
	name string,
	flags ast.SymbolFlags,
) *ast.Symbol {
	if program == nil || typeChecker == nil {
		return nil
	}
	for _, moduleFile := range Files(program, Paths(program.Options(), program.GetCurrentDirectory(), moduleName)) {
		module := typeChecker.GetSymbolOfDeclaration(moduleFile.AsNode())
		if module == nil {
			// A file that isn't a module exports nothing.
			continue
		}
		for _, exported := range typeChecker.GetExportsOfModule(module) {
			if exported.Name() != name {
				continue
			}
			declared := exported
			if exported.Flags()&ast.SymbolFlagsAlias != 0 {
				declared = checker.SkipAlias(exported, typeChecker)
			}
			if declared != nil && declared.Flags()&flags != 0 {
				return declared
			}
		}
	}
	return nil
}

// IsFile says whether a file is one a module's name maps to: a mapped path, from Paths, with
// a source extension, or the index file of a mapped directory. caseSensitive is whether the program's host tells
// file names apart by case.
func IsFile(modulePaths []string, caseSensitive bool, fileName string) bool {
	stem := tspath.NormalizeSlashes(fileName)
	for _, extension := range Extensions {
		if trimmed, cut := strings.CutSuffix(stem, extension); cut {
			stem = trimmed
			break
		}
	}
	for _, modulePath := range modulePaths {
		for _, candidate := range []string{modulePath, modulePath + "/index"} {
			if candidate == stem || (!caseSensitive && strings.EqualFold(candidate, stem)) {
				return true
			}
		}
	}
	return false
}

// Paths maps a module's name through compiler `paths` as the compiler does: a key equal to the name
// wins, else the wildcard key with the longest prefix that matches, and its targets are taken in order, resolved
// against the directory of the tsconfig that wrote them. Each comes without an extension. Nil when no key matches,
// which means the file's program can't import the module by its alias.
func Paths(options *core.CompilerOptions, currentDirectory string, moduleName string) []string {
	if options == nil || options.Paths.Size() == 0 {
		return nil
	}
	var matchedTargets []string
	matchedWildcard := ""
	longestPrefix := -1
	for pattern, targets := range options.Paths.Entries() {
		if pattern == moduleName {
			matchedTargets, matchedWildcard = targets, ""
			break
		}
		star := strings.IndexByte(pattern, '*')
		if star < 0 || strings.Count(pattern, "*") != 1 {
			continue
		}
		prefix, suffix := pattern[:star], pattern[star+1:]
		if len(moduleName) < len(prefix)+len(suffix) ||
			!strings.HasPrefix(moduleName, prefix) ||
			!strings.HasSuffix(moduleName, suffix) ||
			len(prefix) <= longestPrefix {
			continue
		}
		longestPrefix = len(prefix)
		matchedTargets = targets
		matchedWildcard = moduleName[len(prefix) : len(moduleName)-len(suffix)]
	}
	if len(matchedTargets) == 0 {
		return nil
	}
	basePath := slashed(options.GetPathsBasePath(tspath.RootedDirectoryPath(currentDirectory)).AsString())
	paths := make([]string, 0, len(matchedTargets))
	for _, target := range matchedTargets {
		substituted := strings.Replace(target, "*", matchedWildcard, 1)
		paths = append(paths, tspath.NormalizePath(tspath.ResolvePath(basePath, substituted)))
	}
	return paths
}

// IsReachedThroughPaths says whether the compiler reached the file a name resolved to through a key of the program's
// `paths`: a key matches the name, and the file sits where that key maps it, as the mapped file itself, whatever
// extension either is written with, or inside a mapped folder. A package's file doesn't, though a key as wide as `*`
// matches the package's name, since the compiler found it by searching node_modules. resolvedFileName is the compiler's
// own, normalized already. Two names are all it compares, so it reads the compiler options.
func IsReachedThroughPaths(program rule.Program, moduleName string, resolvedFileName string) bool {
	if program == nil {
		return false
	}
	for _, mappedPath := range Paths(program.Options(), program.GetCurrentDirectory(), moduleName) {
		// What follows the mapped path is the file's extension, or the rest of its path inside a mapped folder.
		rest, isUnder := strings.CutPrefix(resolvedFileName, tspath.RemoveFileExtension(mappedPath))
		if isUnder && (strings.HasPrefix(rest, ".") || strings.HasPrefix(rest, "/")) {
			return true
		}
	}
	return false
}

// FilesFingerprint is the program fingerprint of a rule that asks only whether its program has some
// modules: for each module's name, the path of each file it maps to. Whether a file sits there is all such a rule
// reads of it, so its text is left out, and an edit to the module doesn't walk every file again. The paths that
// map it are compiler options, which the findings key already holds.
func FilesFingerprint(program rule.Program, moduleNames []string) [sha256.Size]byte {
	hash := sha256.New()
	for _, moduleName := range moduleNames {
		hash.Write([]byte(moduleName))
		hash.Write([]byte{0})
		modulePaths := Paths(program.Options(), program.GetCurrentDirectory(), moduleName)
		for _, moduleFile := range Files(program, modulePaths) {
			hash.Write([]byte(rule.FingerprintPath(program, moduleFile.FileName().AsString())))
			hash.Write([]byte{0})
		}
	}
	var fingerprint [sha256.Size]byte
	copy(fingerprint[:], hash.Sum(nil))
	return fingerprint
}

// FilesContentFingerprint is the program fingerprint of a rule that reads what some modules export: for each module's
// name, the path of each file it maps to, and a hash of everything those files' import closure holds
// (import_closure.Fingerprint). An export's type can be declared in another file, `export const Clock: ClockInterface`
// say, and that type's members in a third, so an edit to any of them judges every file again. The paths that map a
// name are compiler options, which the findings key already holds.
func FilesContentFingerprint(program rule.Program, moduleNames []string) [sha256.Size]byte {
	var moduleFiles []*ast.SourceFile
	for _, moduleName := range moduleNames {
		modulePaths := Paths(program.Options(), program.GetCurrentDirectory(), moduleName)
		moduleFiles = append(moduleFiles, Files(program, modulePaths)...)
	}
	names := FilesFingerprint(program, moduleNames)
	closure := import_closure.Fingerprint(program, moduleFiles)
	return sha256.Sum256(append(names[:], closure[:]...))
}

// NameOf is the name a file is imported as through the program's `paths`, among the names beginning with namePrefix:
// `@nexus/source/Clock` for nexus's Clock.ts in a program mapping `"@nexus/*": ["./libraries/nexus/*"]`, and false when
// no key beginning so maps a folder or file holding it. It is Paths read the other way, so a rule asks whether a file
// is one of our library's by where the program reaches that library, never by a folder's name: every copy the
// program imports by the alias answers, vendored or installed, wherever the checkout sits (#cqzwpnc).
func NameOf(
	options *core.CompilerOptions,
	currentDirectory string,
	caseSensitive bool,
	namePrefix string,
	fileName string,
) (string, bool) {
	if options == nil || options.Paths.Size() == 0 {
		return "", false
	}
	stem := tspath.NormalizeSlashes(fileName)
	for _, extension := range Extensions {
		if trimmed, cut := strings.CutSuffix(stem, extension); cut {
			stem = trimmed
			break
		}
	}
	basePath := slashed(options.GetPathsBasePath(tspath.RootedDirectoryPath(currentDirectory)).AsString())
	for pattern, targets := range options.Paths.Entries() {
		if name, mapped := nameThrough(pattern, targets, basePath, caseSensitive, namePrefix, stem); mapped {
			return name, true
		}
	}
	return "", false
}

// nameThrough is the name stem, a file's path without its extension, is imported as through one `paths` key and its
// targets, resolved against basePath, when the name begins with namePrefix.
func nameThrough(
	pattern string,
	targets []string,
	basePath string,
	caseSensitive bool,
	namePrefix string,
	stem string,
) (string, bool) {
	keyPrefix, keySuffix, wildcard := strings.Cut(pattern, "*")
	if strings.Contains(keySuffix, "*") {
		return "", false
	}
	for _, target := range targets {
		resolved := tspath.NormalizePath(tspath.ResolvePath(basePath, target))
		name := ""
		if !wildcard {
			if resolved != stem && resolved+"/index" != stem &&
				(caseSensitive || (!strings.EqualFold(resolved, stem) && !strings.EqualFold(resolved+"/index", stem))) {
				continue
			}
			name = pattern
		} else {
			targetPrefix, targetSuffix, targetWildcard := strings.Cut(resolved, "*")
			if !targetWildcard || len(stem) < len(targetPrefix)+len(targetSuffix) {
				continue
			}
			head, tail := stem[:len(targetPrefix)], stem[len(stem)-len(targetSuffix):]
			if head != targetPrefix && (caseSensitive || !strings.EqualFold(head, targetPrefix)) {
				continue
			}
			if tail != targetSuffix && (caseSensitive || !strings.EqualFold(tail, targetSuffix)) {
				continue
			}
			// The part of the file's path below the mapped folder is the wildcard's: a module name, no absolute path.
			below := stem[len(targetPrefix):]
			name = keyPrefix + below[:len(below)-len(targetSuffix)] + keySuffix
		}
		if strings.HasPrefix(name, namePrefix) {
			return name, true
		}
	}
	return "", false
}

// slashed is a path with every backslash a forward slash, so a Windows path compares with one `paths` resolved.
func slashed(path string) string {
	return strings.ReplaceAll(path, "\\", "/")
}
