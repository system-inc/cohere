package guard

import (
	"go/ast"
	"go/types"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/testing/go_types"
)

// readKind is what a read of the compiler can give a rule of a file other than its own.
type readKind uint8

const (
	// readsSyntax is what a shape holds: a node, a name or a literal's value, a type, or a fact about a file that every
	// key holds beside the shape.
	readsSyntax readKind = iota + 1

	// readsText is a file's text, comments and spacing among it. A rule that can reach another file may make one only
	// of its own.
	readsText

	// readsFile hands over another file, or a declaration in one, with no node of that file given.
	readsFile

	// readsPlace is where something sits, or how long it is. A shape leaves both out, and this scan can't tell the
	// rule's own places from another file's, so the rows and the harness's moved and padded runs hold these.
	readsPlace
)

// compilerRead is one read of the compiler that needsAnswer asks about: what it gives, and why that is so.
type compilerRead struct {
	kind readKind
	why  string
}

// needsAnswer reports a function, method, field or variable of the compiler that could give a rule something no
// shape holds, by what it takes and hands back, so one nobody has read is refused at its first use (compilerReads):
//
//   - anything of a source file or a scanner, and any function handed one;
//   - anything that hands back text, unless it was handed text, which was read somewhere else;
//   - anything that hands back a file, or a node with no node given.
//
// The rest hand back types, symbols, flags, numbers and answers, or a node reached from a node, and the file that node
// sits in was reached by one of these. The exceptions found are the compiler's EmitResolver and what stands on it,
// which lead from a node to another file's: most wait for a lock the walk holds, and the one that takes none reaches
// only a global declaration, whose file every key holds by its bytes. Package tspath takes and hands back the names of
// files, and reads none.
func needsAnswer(object types.Object) bool {
	if object.Pkg() != nil && object.Pkg().Name() == "tspath" {
		return false
	}
	switch typed := object.(type) {
	case *types.Func:
		return functionNeedsAnswer(typed.Signature())
	case *types.Var:
		if !typed.IsField() {
			// The shim hands on some of the compiler's functions as variables.
			if signature, isFunction := typed.Type().Underlying().(*types.Signature); isFunction {
				return functionNeedsAnswer(signature)
			}
			return holds(typed.Type(), isTextType) || holds(typed.Type(), isFileType)
		}
		owner := fieldOwner(typed)
		if owner == nil {
			return true
		}
		return isFileType(owner) || holds(typed.Type(), isTextType) || holds(typed.Type(), isFileType) ||
			holds(typed.Type(), isNodeType) && !isNodeType(owner)
	}
	return false
}

func functionNeedsAnswer(signature *types.Signature) bool {
	var given []types.Type
	var handed []types.Type
	if signature.Recv() != nil {
		given = append(given, signature.Recv().Type())
		if isFileType(signature.Recv().Type()) {
			return true
		}
	}
	for index := range signature.Params().Len() {
		parameter := signature.Params().At(index).Type()
		if holds(parameter, isFileType) {
			return true
		}
		// What a function hands to a callback it hands back.
		if callback, isCallback := parameter.Underlying().(*types.Signature); isCallback {
			for callbackIndex := range callback.Params().Len() {
				handed = append(handed, callback.Params().At(callbackIndex).Type())
			}
			continue
		}
		given = append(given, parameter)
	}
	for index := range signature.Results().Len() {
		handed = append(handed, signature.Results().At(index).Type())
	}
	any := func(subjects []types.Type, matches func(types.Type) bool) bool {
		for _, subject := range subjects {
			if holds(subject, matches) {
				return true
			}
		}
		return false
	}
	return any(handed, isFileType) ||
		any(handed, isTextType) && !any(given, isTextType) ||
		any(handed, isNodeType) && !any(given, isNodeType)
}

// holds reports whether subject is, or is made of, a type that matches: what it points to, lists, maps or yields. It
// stops at a named struct, whose fields are asked about where they are read.
func holds(subject types.Type, matches func(types.Type) bool) bool {
	return holdsWithin(subject, matches, 0)
}

func holdsWithin(subject types.Type, matches func(types.Type) bool, depth int) bool {
	const deepest = 8
	if depth > deepest {
		return true
	}
	if matches(subject) {
		return true
	}
	within := func(part types.Type) bool { return holdsWithin(part, matches, depth+1) }
	unaliased := types.Unalias(subject)
	if named, isNamed := unaliased.(*types.Named); isNamed {
		for index := range named.TypeArgs().Len() {
			if within(named.TypeArgs().At(index)) {
				return true
			}
		}
	}
	switch typed := unaliased.Underlying().(type) {
	case *types.Pointer:
		return within(typed.Elem())
	case *types.Slice:
		return within(typed.Elem())
	case *types.Array:
		return within(typed.Elem())
	case *types.Chan:
		return within(typed.Elem())
	case *types.Map:
		return within(typed.Key()) || within(typed.Elem())
	case *types.Signature:
		for index := range typed.Params().Len() {
			if within(typed.Params().At(index).Type()) {
				return true
			}
		}
		for index := range typed.Results().Len() {
			if within(typed.Results().At(index).Type()) {
				return true
			}
		}
	}
	return false
}

// isTextType reports text: a string, or a slice of bytes or runes. A path of tspath's own types is a file's name.
func isTextType(subject types.Type) bool {
	unaliased := types.Unalias(subject)
	if named, isNamed := unaliased.(*types.Named); isNamed && named.Obj().Pkg() != nil &&
		named.Obj().Pkg().Name() == "tspath" {
		return false
	}
	switch typed := unaliased.Underlying().(type) {
	case *types.Basic:
		return typed.Info()&types.IsString != 0
	case *types.Slice:
		element, isBasic := typed.Elem().Underlying().(*types.Basic)
		return isBasic && (element.Kind() == types.Byte || element.Kind() == types.Rune)
	}
	return false
}

// isFileType reports what a file's text can be read off: a source file, by its own type or the compiler's interface for
// one, or a scanner.
func isFileType(subject types.Type) bool {
	return isCompilerType(subject, "ast", "SourceFile") || isCompilerType(subject, "ast", "SourceFileLike") ||
		isCompilerType(subject, "scanner", "Scanner")
}

// isNodeType reports a node: the compiler's Node, a list of them, or one of the structs a node's data is.
func isNodeType(subject types.Type) bool {
	if isCompilerType(subject, "ast", "Node") || isCompilerType(subject, "ast", "NodeList") ||
		isCompilerType(subject, "ast", "ModifierList") {
		return true
	}
	pointed := types.Unalias(subject)
	if pointer, isPointer := pointed.(*types.Pointer); isPointer {
		pointed = types.Unalias(pointer.Elem())
	}
	named, isNamed := pointed.(*types.Named)
	if !isNamed || named.Obj().Pkg() == nil || named.Obj().Pkg().Name() != "ast" ||
		!strings.Contains(named.Obj().Pkg().Path(), "TypeScript/tsc") {
		return false
	}
	if _, isStruct := named.Underlying().(*types.Struct); !isStruct {
		return false
	}
	found, _, _ := types.LookupFieldOrMethod(types.NewPointer(named), true, named.Obj().Pkg(), "AsNode")
	_, isMethod := found.(*types.Func)
	return isMethod || strings.HasSuffix(named.Obj().Name(), "Base")
}

// fieldOwner is the struct type a field of the compiler is declared in, or nil when no named type of its package holds
// it.
func fieldOwner(field *types.Var) types.Type {
	if field.Pkg() == nil {
		return nil
	}
	scope := field.Pkg().Scope()
	for _, name := range scope.Names() {
		typeName, isType := scope.Lookup(name).(*types.TypeName)
		if !isType {
			continue
		}
		structure, isStruct := types.Unalias(typeName.Type()).Underlying().(*types.Struct)
		if !isStruct {
			continue
		}
		for index := range structure.NumFields() {
			if structure.Field(index).Origin() == field.Origin() {
				return types.Unalias(typeName.Type())
			}
		}
	}
	return nil
}

// compilerReadName is how compilerReads names a function, method, field or variable of the compiler: its package's
// name, then a method's or a field's type, then its own, `ast.SourceFile.Text`.
func compilerReadName(object types.Object) string {
	var owner types.Type
	switch typed := object.(type) {
	case *types.Func:
		if typed.Signature().Recv() != nil {
			owner = typed.Signature().Recv().Type()
		}
	case *types.Var:
		if typed.IsField() {
			owner = fieldOwner(typed)
		}
	}
	name := object.Name()
	if owner != nil {
		pointed := types.Unalias(owner)
		if pointer, isPointer := pointed.(*types.Pointer); isPointer {
			pointed = types.Unalias(pointer.Elem())
		}
		if named, isNamed := pointed.(*types.Named); isNamed {
			name = named.Obj().Name() + "." + name
		}
	}
	return object.Pkg().Name() + "." + name
}

// compilerReads is every read of the compiler that needsAnswer asks about and a rule on shapes makes, read once and
// answered here. A call missing from it is refused by name (typeReachScan.unanswered), so a new one is read before
// the first rule rests on it, and an entry no rule reaches is refused too, so this stays what the rules do.
var compilerReads = map[string]compilerRead{
	// A node's own words. A shape keeps every name, literal and doc comment as written.
	"ast.Node.Text": {
		readsSyntax,
		"a name, a literal's value or a doc comment's words; it panics on a file",
	},
	"ast.Identifier.Text": {readsSyntax, "a name"},
	"ast.LiteralLikeNodeBase.Text": {
		readsSyntax,
		"a literal's value, or a JSX element's text, which is content and kept whole",
	},
	"ast.EntityNameToString": {
		readsSyntax,
		"the names in a dotted name, or what the reader it is handed says of each",
	},
	"ast.GetPropertyNameForPropertyNameNode": {readsSyntax, "a property's name, from its node"},
	"ast.TryGetTextOfPropertyName":           {readsSyntax, "a property's name, from its node"},
	"ast.Kind.String":                        {readsSyntax, "a kind's name"},

	// Symbols and types. What the checker prints or names comes from nodes.
	"ast.Symbol.Name":   {readsSyntax, "a symbol's name"},
	"ast.SymbolMap.All": {readsSyntax, "the names of symbols"},
	"checker.Checker.TypeToString": {readsSyntax, "a type as the checker prints it, with comments stripped; the one " +
		"text it copies is a " +
		"declaration's name as written, and a shape keeps that whole (isSpelledOutName)"},
	"checker.Checker.TypeToStringEx":      {readsSyntax, "what TypeToString prints, with the caller's flags and place"},
	"checker.IntrinsicType.IntrinsicName": {readsSyntax, "`string`, `any` and the like"},
	"checker.TemplateLiteralType.Texts": {
		readsSyntax,
		"the fixed parts of a template literal type",
	},
	"checker.GetPropertyNameFromType": {readsSyntax, "a property's name, from a literal type"},
	"checker.CheckerGetAccessedPropertyName": {
		readsSyntax,
		"the name of the property an access reads",
	},
	"checker.TypePredicate.ParameterName": {
		readsSyntax,
		"the name of the parameter a predicate is about",
	},

	// Another file, or a declaration that may sit in one.
	"ast.Symbol.Declarations": {readsFile, "a symbol's declarations, wherever they are"},
	"ast.Symbol.ValueDeclaration": {
		readsFile,
		"a symbol's first value declaration, wherever it is",
	},
	"checker.Signature.Declaration":  {readsFile, "a signature's declaration"},
	"checker.DeclarationOfSignature": {readsFile, "a signature's declaration"},
	"checker.IndexInfo.Declaration":  {readsFile, "an index signature's declaration"},
	"checker.Checker.GetTypeOnlyAliasDeclaration": {
		readsFile,
		"the `import type` or `export type` a symbol came through",
	},

	// The program's files, wherever they are asked for: behind rule.Program's methods, which otherFileProgramMethods
	// asks a fingerprint of, or past them.
	"compiler.Program.GetSourceFile":                  {readsFile, "a file of the program, by name"},
	"compiler.Program.GetSourceFileByPath":            {readsFile, "a file of the program, by path"},
	"compiler.Program.GetSourceFileForResolvedModule": {readsFile, "the file an import resolved to"},
	"compiler.Program.SourceFiles":                    {readsFile, "every file of the program"},
	"compiler.Program.IsSourceFileFromExternalLibrary": {
		readsSyntax,
		"whether a file is an installed package's",
	},

	// A file reached from a node, and what every key holds of a file beside its shape.
	"ast.GetSourceFileOfNode": {readsSyntax, "the file a node sits in, which the way to the node answered for; " +
		"its text is asked about " +
		"where it is read"},
	"ast.Node.AsSourceFile": {readsSyntax, "the node itself, when it is a file"},
	"ast.FlowNode.Node": {
		readsSyntax,
		"the node a flow node stands for, reached from a node of the same function",
	},
	"ast.SourceFile.FileName":          {readsSyntax, "a file's name"},
	"ast.SourceFile.PathKey":           {readsSyntax, "a file's name"},
	"ast.SourceFile.IsDeclarationFile": {readsSyntax, "a file's kind, from its name"},
	"ast.SourceFile.LanguageVariant":   {readsSyntax, "whether a file is JSX, from its name"},
	"ast.SourceFile.Statements":        {readsSyntax, "a file's top-level nodes"},
	"ast.SourceFile.Imports":           {readsSyntax, "a file's import specifiers"},
	"ast.SourceFile.IsBound": {
		readsSyntax,
		"whether the checker has bound a file yet, which guards a read of its symbols",
	},
	"ast.SourceFile.ExternalModuleIndicator": {readsSyntax, "the node that makes a file a module"},
	"ast.SourceFileMetaData.PackageJsonType": {
		readsSyntax,
		"a file's module format, which every fingerprint holds",
	},
	"ast.IsExternalModule": {readsSyntax, "whether a file is a module, from its nodes and format"},
	"ast.IsExternalOrCommonJSModule": {
		readsSyntax,
		"whether a file is a module, from its nodes and format",
	},
	"ast.IsJsonSourceFile": {readsSyntax, "whether a file is JSON, from its name"},
	"ast.IsSourceFileJS":   {readsSyntax, "whether a file is JavaScript, from its name"},
	"parser.ParseSourceFile": {
		readsSyntax,
		"a file parsed from text it is handed, which was read somewhere else",
	},

	// Settings and names every key holds.
	"core.CompilerOptions.JsxFactory":         {readsSyntax, "a compiler option"},
	"core.CompilerOptions.JsxFragmentFactory": {readsSyntax, "a compiler option"},
	"core.CompilerOptions.Lib":                {readsSyntax, "a compiler option"},
	"core.CompilerOptions.Paths":              {readsSyntax, "a compiler option"},
	"module.PackageId.Name":                   {readsSyntax, "an installed package's name"},
	"module.ResolvedModule.Extension":         {readsSyntax, "a resolved file's extension"},
	"module.ModeAwareCacheKey.Name":           {readsSyntax, "an import specifier"},
	"tsoptions.GetDefaultLibFileName":         {readsSyntax, "a library's file name"},
	"bundled.LibNames":                        {readsSyntax, "the names of the libraries built into cohere"},

	// Text, comments and spacing.
	"ast.SourceFile.Text":              {readsText, "a file's text"},
	"ast.SourceFile.CommentDirectives": {readsText, "a file's `@ts-` comments"},
	"vfs.FS.ReadFile":                  {readsText, "a file read off the disk"},
	"scanner.GetScannerForSourceFile":  {readsText, "a scanner over a file's text"},
	"scanner.Scanner.TokenText": {
		readsText,
		"the words of a token, a comment among them once it is told to keep them",
	},
	"scanner.Scanner.Scan":       {readsSyntax, "the next token's kind; making the scanner was the read"},
	"scanner.Scanner.Token":      {readsSyntax, "a token's kind; making the scanner was the read"},
	"scanner.Scanner.TokenStart": {readsPlace, "where a token starts"},
	"scanner.Scanner.TokenEnd":   {readsPlace, "where a token ends"},

	// Places.
	"scanner.GetTokenPosOfNode":                  {readsPlace, "where a node starts, past the comments before it"},
	"scanner.GetRangeOfTokenAtPosition":          {readsPlace, "where a token starts and ends"},
	"scanner.GetErrorRangeForNode":               {readsPlace, "where the compiler would underline a node"},
	"scanner.GetECMALineAndByteOffsetOfPosition": {readsPlace, "the line a place is on"},
	"scanner.GetECMALineOfPosition":              {readsPlace, "the line a place is on"},
	"scanner.GetLineAndCharacterOfPosition":      {readsPlace, "the line a place is on, and how far along it"},
	"scanner.GetECMALineStarts":                  {readsPlace, "where the lines of a file start"},
}

// unreadPackage is a package outside the ones the scan loads that a rule may call into, and why.
type unreadPackage struct {
	// holdsWhatItIsHanded is a package that keeps, orders or walks what it is handed and reads nothing of it, so it may
	// be handed a file or a node. Any other may be handed words alone.
	holdsWhatItIsHanded bool

	why string
}

// unreadPackages is every package whose functions a rule on shapes reaches with no body for the scan to read. One
// missing from it is refused, whatever it imports: a package that never touches the compiler can still read the disk,
// or a file handed to it as an interface.
var unreadPackages = map[string]unreadPackage{
	"cmp": {holdsWhatItIsHanded: true, why: "it orders words and numbers"},
	"github.com/system-inc/cohere/modules/mutation_aliasing": {
		holdsWhatItIsHanded: true,
		why:                 "a graph over blocks and values it is handed as keys, and it never touches the compiler",
	},
	"github.com/system-inc/cohere/modules/static_single_assignment": {
		holdsWhatItIsHanded: true,
		why:                 "a graph over blocks and values it is handed as keys, and it never touches the compiler",
	},
	"maps":        {holdsWhatItIsHanded: true, why: "it walks what it is handed"},
	"slices":      {holdsWhatItIsHanded: true, why: "it walks, sorts and copies what it is handed"},
	"sort":        {holdsWhatItIsHanded: true, why: "it orders what it is handed, by a function of ours"},
	"sync":        {holdsWhatItIsHanded: true, why: "it keeps what it is handed"},
	"sync/atomic": {holdsWhatItIsHanded: true, why: "it keeps what it is handed"},
	"weak":        {holdsWhatItIsHanded: true, why: "it keeps what it is handed"},

	"bytes":                         {why: "words"},
	"crypto/sha256":                 {why: "a hash of words"},
	"encoding/binary":               {why: "numbers, written as bytes"},
	"encoding/hex":                  {why: "bytes, written as letters"},
	"encoding/json":                 {why: "a rule's options"},
	"errors":                        {why: "words"},
	"fmt":                           {why: "words, and any method of ours it calls to print a value is followed"},
	"github.com/dlclark/regexp2/v2": {why: "a pattern matched against words"},
	"github.com/system-inc/cohere/internal/json_value":                 {why: "words"},
	"github.com/system-inc/cohere/internal/settings/workerd":           {why: "a worker's entry, by name"},
	"github.com/system-inc/cohere/internal/text":                       {why: "words"},
	"github.com/system-inc/cohere/internal/text_rules/abbreviation":    {why: "words"},
	"github.com/system-inc/cohere/internal/text_rules/file_name_words": {why: "words"},
	"github.com/system-inc/cohere/internal/text_rules/folder_words":    {why: "words"},
	"github.com/system-inc/cohere/internal/text_rules/product_names":   {why: "words"},
	"github.com/system-inc/cohere/internal/text_rules/replaced_words":  {why: "words"},
	"github.com/system-inc/cohere/internal/text_rules/shouting":        {why: "words"},
	"github.com/system-inc/cohere/internal/text_rules/sql_text":        {why: "words"},
	"github.com/system-inc/cohere/internal/text_rules/warning_comment": {why: "words"},
	"github.com/system-inc/cohere/internal/text_rules/word_casing":     {why: "words"},
	"github.com/system-inc/cohere/modules/unicode_properties":          {why: "letters"},
	"github.com/system-inc/cohere/policy":                              {why: "a rule's messages"},
	"golang.org/x/text/language":                                       {why: "the name of a language"},
	"hash":                                                             {why: "a hash of words"},
	"io":                                                               {why: "words written to a hash"},
	"math":                                                             {why: "numbers"},
	"math/big":                                                         {why: "numbers"},
	"math/bits":                                                        {why: "numbers"},
	"os": {
		why: "the disk, which isDiskRead refuses at every call",
	},
	"path": {why: "names of files"},
	"path/filepath": {
		why: "names of files, and whether a link leads elsewhere",
	},
	"reflect": {
		why: "a rule's options, copied and told apart",
	},
	"regexp":  {why: "words"},
	"runtime": {why: "the scheduler, while a pattern runs"},
	"strconv": {why: "words"},
	"strings": {why: "words"},
	"testing": {
		why: "whether this is a test binary, where a rule that asks about one it doesn't name in its Guards panics",
	},
	"time":          {why: "how long a rule took"},
	"unicode":       {why: "letters"},
	"unicode/utf16": {why: "letters"},
	"unicode/utf8":  {why: "letters"},
}

// unreadPackageOf is unreadPackages' answer for object's package.
func unreadPackageOf(object types.Object) (unreadPackage, bool) {
	if object == nil || object.Pkg() == nil {
		return unreadPackage{}, false
	}
	answer, isAnswered := unreadPackages[object.Pkg().Path()]
	return answer, isAnswered
}

// isRulePackage reports the rule interface's package.
func isRulePackage(subject *types.Package) bool {
	return subject != nil && strings.HasSuffix(subject.Path(), "/internal/typescript_language/rule")
}

// calledObject is the function, or the variable holding one, a call names, or nil for a call of anything else: a
// conversion, a literal, or what another call hands back.
func calledObject(call *ast.CallExpr, typeInformation *types.Info) types.Object {
	callee := ast.Unparen(call.Fun)
	switch indexed := callee.(type) {
	case *ast.IndexExpr:
		callee = ast.Unparen(indexed.X)
	case *ast.IndexListExpr:
		callee = ast.Unparen(indexed.X)
	}
	switch named := callee.(type) {
	case *ast.Ident:
		return declaredObject(typeInformation.Uses[named])
	case *ast.SelectorExpr:
		return declaredObject(typeInformation.Uses[named.Sel])
	}
	return nil
}

// handsOwnFile reports a call of a compiler function that reads text or places of the file it is handed, where that is
// the rule context's own.
func handsOwnFile(call *ast.CallExpr, typeInformation *types.Info) bool {
	called, isFunction := calledObject(call, typeInformation).(*types.Func)
	if !isFunction || called.Pkg() == nil || !strings.Contains(called.Pkg().Path(), "TypeScript/tsc") {
		return false
	}
	handed := 0
	for _, argument := range call.Args {
		if !isFileType(typeInformation.TypeOf(argument)) {
			continue
		}
		if !isOwnSourceFile(argument, typeInformation) {
			return false
		}
		handed++
	}
	return handed != 0
}

// carriesSyntax reports a type that holds a file, a node or anything else of the compiler a file can be reached
// from, through what it points to, lists or maps, and through a struct's fields. An interface carries one when a file
// or a scanner answers it, `any` left out, which says nothing of what it holds. A function isn't followed: it is read
// where it is written.
//
// Mutates: seen the caller's set of types already walked, shared down the recursion so a cycle ends
func carriesSyntax(subject types.Type, fileTypes []types.Type, seen map[types.Type]bool) bool {
	if subject == nil {
		return false
	}
	unaliased := types.Unalias(subject)
	if seen[unaliased] {
		return false
	}
	seen[unaliased] = true
	named, isNamed := unaliased.(*types.Named)
	structure, isStruct := unaliased.Underlying().(*types.Struct)
	if isNamed && isStruct && named.Obj().Pkg() != nil && strings.Contains(named.Obj().Pkg().Path(), "TypeScript/tsc") {
		return true
	}
	if isStruct {
		for index := range structure.NumFields() {
			if carriesSyntax(structure.Field(index).Type(), fileTypes, seen) {
				return true
			}
		}
		return false
	}
	switch typed := unaliased.Underlying().(type) {
	case *types.Interface:
		return typed.NumMethods() != 0 && slices.ContainsFunc(fileTypes, func(fileType types.Type) bool {
			return types.Implements(fileType, typed)
		})
	case *types.Pointer:
		return carriesSyntax(typed.Elem(), fileTypes, seen)
	case *types.Slice:
		return carriesSyntax(typed.Elem(), fileTypes, seen)
	case *types.Array:
		return carriesSyntax(typed.Elem(), fileTypes, seen)
	case *types.Chan:
		return carriesSyntax(typed.Elem(), fileTypes, seen)
	case *types.Map:
		return carriesSyntax(typed.Key(), fileTypes, seen) || carriesSyntax(typed.Elem(), fileTypes, seen)
	}
	return false
}

// compilerFileTypes is the compiler's source file and scanner, as pointers, as the loaded packages import them.
func compilerFileTypes(loaded []*go_types.Package) []types.Type {
	found := map[string]types.Type{}
	for _, loadedPackage := range loaded {
		if loadedPackage.Types == nil {
			continue
		}
		for _, imported := range loadedPackage.Types.Imports() {
			if !strings.Contains(imported.Path(), "TypeScript/tsc") {
				continue
			}
			for _, name := range []string{"SourceFile", "Scanner"} {
				if typeName, isType := imported.Scope().Lookup(name).(*types.TypeName); isType && found[name] == nil {
					if pointer := types.NewPointer(types.Unalias(typeName.Type())); isFileType(pointer) {
						found[name] = pointer
					}
				}
			}
		}
	}
	var fileTypes []types.Type
	for _, name := range []string{"SourceFile", "Scanner"} {
		if found[name] != nil {
			fileTypes = append(fileTypes, found[name])
		}
	}
	return fileTypes
}

// fileMethodsOf is the method of a source file or a scanner a call through an interface could run, when one of them has
// every method the interface asks for. It goes by the interface the method is declared on, so a struct that embeds one
// is asked about as the interface is.
func fileMethodsOf(selection *types.Selection, fileTypes []types.Type) []types.Object {
	called, isMethod := selection.Obj().(*types.Func)
	if !isMethod || !isInterfaceMethod(called) {
		return nil
	}
	asked, isInterface := called.Signature().Recv().Type().Underlying().(*types.Interface)
	if !isInterface {
		return nil
	}
	var methods []types.Object
	for _, fileType := range fileTypes {
		if !types.Implements(fileType, asked) {
			continue
		}
		method, _, _ := types.LookupFieldOrMethod(fileType, true, called.Pkg(), called.Name())
		if method != nil {
			methods = append(methods, method)
		}
	}
	return methods
}
