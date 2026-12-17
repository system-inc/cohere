package program

import (
	"reflect"

	"github.com/microsoft/TypeScript/tsc/shim/core"
)

// moduleResolutionBlind are the compiler options SameModuleResolution leaves out: each decides what is type-checked,
// reported or emitted, or is the command line's or the build's own, and none decides which file an import names, or
// whether it loads at run time. Every other option is compared, so one added to the compiler later is compared too
// until someone puts it here.
var moduleResolutionBlind = map[string]bool{
	"AllowUmdGlobalAccess": true, "AllowUnreachableCode": true, "AllowUnusedLabels": true,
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
// every option but those moduleResolutionBlind names is equal, as the compiler's own Equals compares them. `paths`
// resolve from PathsBasePath, which is compared with the rest, so two tsconfigs in one directory that write the same
// `paths` resolve alike, and one in another directory does not. Deny by default: an option not named blind that
// differs answers false, which costs a caller a build, never a wrong reach.
func SameModuleResolution(left *core.CompilerOptions, right *core.CompilerOptions) bool {
	if left == nil || right == nil {
		return left == right
	}
	return withoutBlindOptions(left).Equals(withoutBlindOptions(right))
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
