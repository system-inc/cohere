package rule

import (
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/bundled"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/microsoft/TypeScript/tsc/shim/vfs/osvfs"
)

// languageLibraryNamesRunningNothingElse are the names the language's library files declare whose calls run nothing
// that the call doesn't show, or that can't be called at all. A name inside a namespace goes by its path. Before a
// new one is added here, read what it can call: one that runs a function kept somewhere else, or a method of an
// object the program builds, goes in languageLibraryNamesRunningOtherCode instead. A property that holds a function,
// as PromiseWithResolvers' `resolve` does, is never taken for the language's, whichever list its interface is on.
var languageLibraryNamesRunningNothingElse = strings.Fields(`
	AbstractModuleSource AggregateError AggregateErrorConstructor Array ArrayBuffer ArrayBufferConstructor
	ArrayBufferTypes ArrayBufferView ArrayConstructor ArrayIterator ArrayLike BigInt BigInt64Array
	BigInt64ArrayConstructor BigIntConstructor BigIntToLocaleStringOptions BigUint64Array BigUint64ArrayConstructor
	Boolean BooleanConstructor ConcatArray DataView DataViewConstructor Date DateConstructor Error ErrorConstructor
	ErrorOptions EvalError EvalErrorConstructor FinalizationRegistry FinalizationRegistryConstructor Float16Array
	Float16ArrayConstructor Float32Array Float32ArrayConstructor Float64Array Float64ArrayConstructor IArguments
	ImportAssertions ImportAttributes ImportCallOptions ImportMeta Infinity Int16Array Int16ArrayConstructor
	Int32Array Int32ArrayConstructor Int8Array Int8ArrayConstructor Intl Intl.Collator Intl.CollatorConstructor
	Intl.CollatorOptions Intl.DateTimeFormat Intl.DateTimeFormatConstructor Intl.DateTimeFormatOptions
	Intl.DateTimeFormatPart Intl.DateTimeFormatPartTypesRegistry Intl.DateTimeRangeFormatPart Intl.DisplayNames
	Intl.DisplayNamesOptions Intl.DurationFormat Intl.DurationFormatOptions Intl.ListFormat Intl.ListFormatOptions
	Intl.Locale Intl.LocaleOptions Intl.NumberFormat Intl.NumberFormatConstructor Intl.NumberFormatOptions
	Intl.NumberFormatOptionsCurrencyDisplayRegistry Intl.NumberFormatOptionsSignDisplayRegistry
	Intl.NumberFormatOptionsStyleRegistry Intl.NumberFormatOptionsUseGroupingRegistry Intl.NumberFormatPart
	Intl.NumberFormatPartTypeRegistry Intl.NumberFormatRangePartTypeRegistry Intl.NumberRangeFormatPart
	Intl.PluralRules Intl.PluralRulesConstructor Intl.PluralRulesOptions Intl.RelativeTimeFormat
	Intl.RelativeTimeFormatOptions Intl.ResolvedCollatorOptions Intl.ResolvedDateTimeFormatOptions
	Intl.ResolvedDisplayNamesOptions Intl.ResolvedDurationFormatOptions Intl.ResolvedListFormatOptions
	Intl.ResolvedNumberFormatOptions Intl.ResolvedPluralRulesOptions Intl.ResolvedRelativeTimeFormatOptions
	Intl.ResolvedSegmenterOptions Intl.SegmentData Intl.SegmentIterator Intl.Segmenter Intl.SegmenterOptions
	Intl.Segments Intl.TextInfo Intl.WeekInfo Intl.getCanonicalLocales Intl.supportedValuesOf IteratorReturnResult
	IteratorYieldResult JSON Map MapConstructor MapIterator Math NaN Number NumberConstructor Object
	ObjectConstructor Promise PromiseConstructor PromiseFulfilledResult PromiseRejectedResult
	PromiseWithResolvers RangeError
	RangeErrorConstructor RawJSON RawJSONInstance ReadonlyArray ReadonlyMap ReadonlySet ReferenceError
	ReferenceErrorConstructor RegExp RegExpConstructor RegExpExecArray RegExpIndicesArray RegExpMatchArray
	RegExpStringIterator Set SetConstructor SetIterator SharedArrayBuffer SharedArrayBufferConstructor String
	StringConstructor StringIterator SuppressedError SuppressedErrorConstructor Symbol SymbolConstructor SyntaxError
	SyntaxErrorConstructor TemplateStringsArray Temporal Temporal.DateLikeObject Temporal.DateTimeLikeObject
	Temporal.DisambiguationOptions Temporal.Duration Temporal.DurationConstructor Temporal.DurationLikeObject
	Temporal.DurationRelativeToOptions Temporal.DurationRoundingOptions Temporal.DurationToStringOptions
	Temporal.DurationTotalOptions Temporal.Instant Temporal.InstantConstructor Temporal.InstantToStringOptions
	Temporal.Now Temporal.Now.instant Temporal.Now.plainDateISO Temporal.Now.plainDateTimeISO
	Temporal.Now.plainTimeISO Temporal.Now.timeZoneId Temporal.Now.zonedDateTimeISO Temporal.OverflowOptions
	Temporal.PlainDate Temporal.PlainDateConstructor Temporal.PlainDateTime Temporal.PlainDateTimeConstructor
	Temporal.PlainDateTimeToStringOptions Temporal.PlainDateToStringOptions Temporal.PlainDateToZonedDateTimeOptions
	Temporal.PlainMonthDay Temporal.PlainMonthDayConstructor Temporal.PlainMonthDayToPlainDateOptions
	Temporal.PlainTime Temporal.PlainTimeConstructor Temporal.PlainTimeToStringOptions Temporal.PlainYearMonth
	Temporal.PlainYearMonthConstructor Temporal.PlainYearMonthToPlainDateOptions Temporal.RoundingOptions
	Temporal.RoundingOptionsWithLargestUnit Temporal.TimeLikeObject Temporal.ToStringRoundingOptions
	Temporal.ToStringRoundingOptionsWithFractionalSeconds Temporal.TransitionOptions Temporal.YearMonthLikeObject
	Temporal.ZonedDateTime Temporal.ZonedDateTimeConstructor Temporal.ZonedDateTimeFromOptions
	Temporal.ZonedDateTimeLikeObject Temporal.ZonedDateTimeToLocaleStringOptions
	Temporal.ZonedDateTimeToStringOptions ThisType TypeError TypeErrorConstructor URIError URIErrorConstructor
	Uint16Array Uint16ArrayConstructor Uint32Array Uint32ArrayConstructor Uint8Array Uint8ArrayConstructor
	Uint8ClampedArray Uint8ClampedArrayConstructor WeakKeyTypes WeakMap WeakMapConstructor WeakRef
	WeakRefConstructor WeakSet WeakSetConstructor decodeURI decodeURIComponent encodeURI encodeURIComponent escape
	isFinite isNaN parseFloat parseInt unescape
`)

// hostLibraryFileNames are the library files that declare a host rather than the language, and `lib.d.ts`, which
// only names others.
var hostLibraryFileNames = []string{
	"lib.d.ts", "lib.dom.asynciterable.d.ts", "lib.dom.d.ts", "lib.dom.iterable.d.ts", "lib.scripthost.d.ts",
	"lib.webworker.asynciterable.d.ts", "lib.webworker.d.ts", "lib.webworker.importscripts.d.ts",
	"lib.webworker.iterable.d.ts",
}

// Every name the bundled library files of the language declare is sorted, into the calls that can run other code or
// into the ones that can't, and into one of them only. A name left on neither list fails here before
// IsLanguageLibraryComputation can take it for harmless. A name on a list that no file declares fails too, since a
// misspelled one would guard nothing.
func TestEveryNameTheLanguageDeclaresIsSorted(test *testing.T) {
	test.Parallel()
	declared := map[string]bool{}
	fileSystem := bundled.WrapFS(osvfs.FS())
	languageFiles := 0
	for _, libraryName := range bundled.LibNames {
		if !isLanguageLibraryFileName(libraryName) {
			if !slices.Contains(hostLibraryFileNames, libraryName) {
				test.Errorf("%s is neither the language's nor a host's", libraryName)
			}
			continue
		}
		languageFiles++
		fileName := bundled.LibPath().ResolveFile(libraryName)
		text, read := fileSystem.ReadFile(fileName)
		if !read {
			test.Fatalf("%s can't be read", libraryName)
		}
		file := parser.ParseSourceFile(ast.SourceFileParseOptions{
			FileName: fileName,
			PathKey:  tspath.PathKey(fileName.AsString()),
		}, text, core.ScriptKindTS)
		for _, name := range libraryNamesDeclaredBy(test, libraryName, file.Statements.Nodes, "") {
			declared[name] = true
		}
	}
	if languageFiles < 90 || len(declared) < 200 {
		test.Fatalf("only %d files and %d names were read, so this proves nothing", languageFiles, len(declared))
	}

	harmless := map[string]bool{}
	for _, name := range languageLibraryNamesRunningNothingElse {
		harmless[name] = true
		if !declared[name] {
			test.Errorf("%s is sorted, and no library file declares it", name)
		}
	}
	for name := range languageLibraryNamesRunningOtherCode {
		if !declared[name] {
			test.Errorf("%s is sorted as running other code, and no library file declares it", name)
		}
	}
	for name := range declared {
		outermost, _, _ := strings.Cut(name, ".")
		switch runsOther := languageLibraryNamesRunningOtherCode[outermost]; {
		case runsOther && harmless[name]:
			test.Errorf("%s is on both lists", name)
		case !runsOther && !harmless[name]:
			test.Errorf("%s is on neither list: say whether a call of it can run code the call doesn't show", name)
		}
	}
}

// libraryNamesDeclaredBy is the name, by its path, of everything statements declare that isn't only a type alias, and
// of what the namespaces among them hold.
func libraryNamesDeclaredBy(test *testing.T, libraryName string, statements []*ast.Node, path string) []string {
	test.Helper()
	var names []string
	for _, statement := range statements {
		switch statement.Kind {
		case ast.KindInterfaceDeclaration, ast.KindClassDeclaration, ast.KindFunctionDeclaration:
			names = append(names, path+statement.Name().Text())
		case ast.KindVariableStatement:
			list := statement.AsVariableStatement().DeclarationList.AsVariableDeclarationList()
			for _, variable := range list.Declarations.Nodes {
				names = append(names, path+variable.Name().Text())
			}
		case ast.KindModuleDeclaration:
			inside := path
			if !ast.IsGlobalScopeAugmentation(statement) {
				names = append(names, path+statement.Name().Text())
				inside = path + statement.Name().Text() + "."
			}
			body := statement.Body()
			if body == nil || body.Kind != ast.KindModuleBlock {
				test.Fatalf("%s: a namespace this test doesn't read", libraryName)
			}
			names = append(names,
				libraryNamesDeclaredBy(test, libraryName, body.AsModuleBlock().Statements.Nodes, inside)...)
		case ast.KindTypeAliasDeclaration, ast.KindExportDeclaration:
		default:
			test.Fatalf("%s: a %s, which this test doesn't read", libraryName, statement.Kind)
		}
	}
	return names
}
