package program

import (
	"reflect"
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// moduleResolutionBlind are the compiler options SameModuleResolution leaves out of its field by field comparison:
// each decides what is type-checked, reported or emitted, or is the command line's or the build's own, and none
// decides which file an import names, or whether it loads at run time, except through a value the compiler derives
// from it, which resolutionReadsOf compares instead: allowJs and checkJs reach resolution only through GetAllowJS, and
// the target only through the module kind. Every other option is compared, so one added to the compiler later is
// compared too until someone puts it here. `types` and `typeRoots` decide which declarations a program holds, not
// where an import resolves; SameTypeDirectives compares them.
var moduleResolutionBlind = map[string]bool{
	"AllowJs": true, "AllowUmdGlobalAccess": true, "AllowUnreachableCode": true, "AllowUnusedLabels": true,
	"AssumeChangesOnlyAffectDirectDependencies": true, "CheckJs": true, "Composite": true,
	"EmitDeclarationOnly": true, "EmitBOM": true, "EmitDecoratorMetadata": true, "Declaration": true,
	"DeclarationMap": true, "DisableSizeLimit": true, "ErasableSyntaxOnly": true,
	"ExactOptionalPropertyTypes": true, "ExperimentalDecorators": true, "ForceConsistentCasingInFileNames": true,
	"IsolatedModules": true, "IsolatedDeclarations": true, "IgnoreDeprecations": true, "InlineSourceMap": true,
	"InlineSources": true, "Init": true, "Incremental": true, "Lib": true, "LibReplacement": true, "Locale": true,
	"MapRoot": true, "NewLine": true, "NoEmit": true, "NoCheck": true, "NoErrorTruncation": true,
	"NoFallthroughCasesInSwitch": true, "NoImplicitAny": true, "NoImplicitThis": true, "NoImplicitReturns": true,
	"NoEmitHelpers": true, "NoLib": true, "NoPropertyAccessFromIndexSignature": true,
	"NoUncheckedIndexedAccess": true, "NoEmitOnError": true, "NoUnusedLocals": true, "NoUnusedParameters": true,
	"NoImplicitOverride": true, "NoUncheckedSideEffectImports": true, "PreserveConstEnums": true,
	"RemoveComments": true, "SkipLibCheck": true, "SourceMap": true, "SourceRoot": true,
	"StableTypeOrdering": true, "Strict": true, "StrictBindCallApply": true, "StrictBuiltinIteratorReturn": true,
	"StrictFunctionTypes": true, "StrictNullChecks": true, "StrictPropertyInitialization": true,
	"StripInternal": true, "SkipDefaultLibCheck": true, "SuppressOutputPathCheck": true, "Target": true,
	"TsBuildInfoFile": true, "TypeRoots": true, "Types": true, "UseDefineForClassFields": true,
	"UseUnknownInCatchVariables": true, "AlwaysStrict": true, "DownlevelIteration": true, "ConfigFilePath": true,
	"Diagnostics": true, "ExtendedDiagnostics": true, "GenerateCpuProfile": true, "GenerateTrace": true,
	"ListEmittedFiles": true, "ListFiles": true, "ExplainFiles": true, "ListFilesOnly": true,
	"NoEmitForJsFiles": true, "PreserveWatchOutput": true, "Pretty": true, "Version": true, "Watch": true,
	"ShowConfig": true, "Build": true, "Help": true, "All": true, "PprofDir": true, "SingleThreaded": true,
	"Quiet": true, "Checkers": true,
}

// SameModuleResolution reports whether two programs under left and right resolve every import of a file to the same
// module, and load it at run time alike, so a run-time reach read in one is the other's (Graph.RunTimeReach, #zbed9xx):
// every option but those moduleResolutionBlind names is equal, as the compiler's own Equals compares them, and so is
// every value resolution reads through a getter (resolutionReadsOf), since a blind option can still move one: checkJs
// turns allowJs on where allowJs is unset, and the target picks the module kind where module is unset. `paths`
// resolve from PathsBasePath, which is compared with the rest, so two tsconfigs in one directory that write the same
// `paths` resolve alike, and one in another directory does not. Deny by default: an option not named blind that
// differs answers false, which costs a caller a build, never a wrong reach.
func SameModuleResolution(left *core.CompilerOptions, right *core.CompilerOptions) bool {
	if left == nil || right == nil {
		return left == right
	}
	return resolutionReadsOf(left) == resolutionReadsOf(right) &&
		withoutBlindOptions(left).Equals(withoutBlindOptions(right))
}

// resolutionReads is what module resolution reads of a program's options through the compiler's getters, each of
// which derives its value from other options where its own is unset.
type resolutionReads struct {
	allowJavaScript            bool
	moduleKind                 core.ModuleKind
	moduleResolution           core.ModuleResolutionKind
	resolveJsonModule          bool
	packageJsonExports         bool
	packageJsonImports         bool
	allowImportingTsExtensions bool
}

// resolutionReadsOf is what module resolution reads of options. See resolutionReads.
func resolutionReadsOf(options *core.CompilerOptions) resolutionReads {
	return resolutionReads{
		allowJavaScript:            options.GetAllowJS(),
		moduleKind:                 options.GetEmitModuleKind(),
		moduleResolution:           options.GetModuleResolutionKind(),
		resolveJsonModule:          options.GetResolveJsonModule(),
		packageJsonExports:         options.GetResolvePackageJsonExports(),
		packageJsonImports:         options.GetResolvePackageJsonImports(),
		allowImportingTsExtensions: options.GetAllowImportingTsExtensions(),
	}
}

// SameTypeDirectives reports whether programs under left and right load the same type packages of their own, which no
// import names (#zbed9xx): the same `types`, unset in both or the same list, and the same type roots as each reads
// them, written or, when unset, every node_modules/@types above its tsconfig's directory, currentDirectory standing in
// for a tsconfig's. Decided from the options alone, never from where a name resolves, so any difference answers false:
// a `types` package can be a workspace link back into the repository whose declaration imports a project file.
func SameTypeDirectives(left *core.CompilerOptions, right *core.CompilerOptions, currentDirectory string) bool {
	if left == nil || right == nil {
		return left == right
	}
	if (left.Types == nil) != (right.Types == nil) || !slices.Equal(left.Types, right.Types) {
		return false
	}
	directory := tspath.RootedDirectoryPath(tspath.NormalizePath(currentDirectory))
	leftRoots, _ := left.GetEffectiveTypeRoots(directory)
	rightRoots, _ := right.GetEffectiveTypeRoots(directory)
	return slices.Equal(leftRoots, rightRoots)
}

// withoutBlindOptions is a copy of options with every option moduleResolutionBlind names cleared.
func withoutBlindOptions(options *core.CompilerOptions) *core.CompilerOptions {
	cleared := options.Clone()
	value := reflect.ValueOf(cleared).Elem()
	for name := range moduleResolutionBlind {
		if field := value.FieldByName(name); field.IsValid() && field.CanSet() {
			field.Set(reflect.Zero(field.Type()))
		}
	}
	return cleared
}
