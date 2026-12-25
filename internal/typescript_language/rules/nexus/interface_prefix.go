package nexus

import (
	"strings"
	"unicode"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/text_rules/word_casing"
	"github.com/system-inc/cohere/policy"
)

// interfacePrefix is the letter some codebases open an interface's name with, `IOrder`.
const interfacePrefix = "I"

// inlineFrameWord opens a name that says HTML's iframe, `IFrameProperties`, as TypeScript's own HTMLIFrameElement
// spells it. The I is a word of the element's name, inline, so taking it off would name some other frame. It is no
// brand, so policy/Brands.json, whose bar is an owner's spelling, does not hold it.
const inlineFrameWord = "IFrame"

// plainTypeName is a type's name with the interface prefix taken off and its initialisms spelled as words,
// `ApiResponse` for `IAPIResponse`.
type plainTypeName struct {
	// text is the name, or, where isCertain is false, the name with only the prefix off.
	text string
	// isCertain is whether word casing is sure where the name's words split (word_casing.SuggestedName). A name that is
	// no more than a guess is not one to suggest.
	isCertain bool
}

// withoutInterfacePrefix is name with the `I` that only says interface taken off, and whether it opens with one.
// node is where the name stands, its declaration or its source file, and what that file declares and imports around it
// is read beside the name's own letters (isLetterOfItsOwn, continuesLetterOfItsOwn). No other file is read, so an edit
// elsewhere never changes the answer.
//
// It is the one reading of the prefix. nexus/consistency-no-interface-prefix reports a name it changes, and
// nexus/consistency-require-type-suffix and nexus/consistency-no-uppercase-initialism take the prefix off every type's
// name they suggest, so none of the three asks for a name another refuses. One name is past this: a type named `I`
// alone is told `IType` or `IInterface` by the suffix rule, which this reading takes for a prefix before the suffix.
func withoutInterfacePrefix(node *ast.Node, name string) (plainTypeName, bool) {
	plainName, hasPrefix := cutInterfacePrefix(name)
	if !hasPrefix || isLetterOfItsOwn(node, name, plainName) || continuesLetterOfItsOwn(node, name) {
		return plainTypeName{}, false
	}
	if spelled, isCertain := word_casing.SuggestedName(plainName); isCertain {
		return plainTypeName{text: spelled, isCertain: true}, true
	}
	return plainTypeName{text: plainName}, true
}

// cutInterfacePrefix reads the prefix by the name's letters alone: an `I` before a word, a capital and two small
// letters as in `IOrder`, or before an initialism policy/Initialisms.json lists, `IUiState` and `IHTTPClient`. So
// `Identifier`, `IpAddress`, `IDsType` and `IOStream` open with none.
//
// Three kinds of name have those letters and keep them. One opens with an initialism or a word of that same list, the I
// its first letter: `IDBStore`, `ISODate`, `IOsVersion`. One opens with a brand policy/Brands.json lists, its small i
// written as the capital a type opens with: `IPhoneModel`. And one opens with inlineFrameWord.
//
// A name in screaming snake case, `IHTTP_STATUS`, opens with none either, with a type's suffix after it or without one.
// Such a spelling is most often another system's, copied whole, and the I with it.
func cutInterfacePrefix(name string) (string, bool) {
	plainName, opensWithLetter := strings.CutPrefix(name, interfacePrefix)
	if !opensWithLetter || (!opensWithWord(plainName) && !word_casing.OpensWithListedWord(plainName)) ||
		word_casing.OpensWithListedWord(name) {
		return name, false
	}
	if isScreamingSnakeCase(withoutTypeSuffix(name)) {
		return name, false
	}
	spelledAsOwned := strings.ToLower(interfacePrefix) + plainName
	if brand, opensOnBrand := policy.Brands.LeadingBrand(spelledAsOwned); opensOnBrand &&
		endsWord(strings.TrimPrefix(spelledAsOwned, brand)) {
		return name, false
	}
	if rest, opensOnFrame := strings.CutPrefix(name, inlineFrameWord); opensOnFrame && endsWord(rest) {
		return name, false
	}
	return plainName, true
}

// opensWithWord is whether text opens with a capital and two small letters.
func opensWithWord(text string) bool {
	characters := []rune(text)
	return len(characters) >= 3 && unicode.IsUpper(characters[0]) && unicode.IsLower(characters[1]) &&
		unicode.IsLower(characters[2])
}

// endsWord is whether the word before rest ends there: rest is empty or opens with anything but a small letter, so
// `IPad` ends in `IPadLayout` and does not in `IPadding`.
func endsWord(rest string) bool {
	for _, character := range rest {
		return !unicode.IsLower(character)
	}
	return true
}

// romanNumerals open the names beside a first one, a scale's `IIChord` and `IVChord` beside `IChord`, as V and X do,
// which are read among the capitals. Each is read as nexus/consistency-no-uppercase-initialism spells it too, so
// `IChord` is still left once `IIChord` has become `IiChord`. A longer numeral is not read: `VII` before a rest is as
// likely an initialism, as `CI` is in `CIConfig`.
var romanNumerals = []string{"II", "III", "IV", "Ii", "Iii", "Iv"}

// propertiesSuffixes end the name of the properties or options some function takes, which opens with the function's own
// name: IAgreeCheckboxProps for the component `IAgreeCheckbox`.
var propertiesSuffixes = []string{"Props", "Properties", "Options"}

// isLetterOfItsOwn is whether the file shows that the I of name is a word and no prefix, in one of two ways:
//
//   - a type beside it has the same rest after another capital, as a controller's `PTerm` beside `ITerm` or a steel
//     table's `HBeam` beside `IBeam`, or after another of the romanNumerals (hasSibling);
//   - the name without its Props, Properties or Options is a function or a constant the file has, as `IAgreeCheckbox`
//     is beside `IAgreeCheckboxProps` (hasPlainValue).
//
// Each is read with a type's suffix off as well, so a name renamed as nexus/consistency-require-type-suffix asks,
// `ITermInterface`, is read as `ITerm` is.
func isLetterOfItsOwn(node *ast.Node, name string, plainName string) bool {
	root := withoutTypeSuffix(plainName)
	for letter := 'A'; letter <= 'Z'; letter++ {
		if string(letter) != interfacePrefix && hasSibling(node, string(letter), root) {
			return true
		}
	}
	for _, numeral := range romanNumerals {
		if hasSibling(node, numeral, root) {
			return true
		}
	}
	named := withoutTypeSuffix(name)
	for _, suffix := range propertiesSuffixes {
		for _, candidate := range []string{name, named} {
			if owner, isProperties := strings.CutSuffix(candidate, suffix); isProperties && hasPlainValue(node, owner) {
				return true
			}
		}
	}
	return false
}

// withoutTypeSuffix is name with the suffix nexus/consistency-require-type-suffix asks of a type taken off, or name
// itself when it has none or is nothing more, as the `Type` of `IType` is.
func withoutTypeSuffix(name string) string {
	for _, suffix := range typeAliasSuffixes {
		if root, hasSuffix := strings.CutSuffix(name, suffix); hasSuffix && root != "" {
			return root
		}
	}
	return name
}

// continuesLetterOfItsOwn is whether name goes on from a type the file has whose I is a letter of its own, as
// `IBeamConnection` goes on from `IBeam` beside `HBeam`. The type's name has to end at the end of a word, so `IBeamish`
// does not go on from it. name's own suffix is no word of it, so `IBeamInterface` goes on from nothing.
func continuesLetterOfItsOwn(node *ast.Node, name string) bool {
	root := withoutTypeSuffix(name)
	for index := range root {
		opening := root[:index]
		if len(opening) <= len(interfacePrefix) || !endsWord(root[index:]) || !hasType(node, opening, 0) {
			continue
		}
		if plainOpening, hasPrefix := cutInterfacePrefix(opening); hasPrefix &&
			isLetterOfItsOwn(node, opening, plainOpening) {
			return true
		}
	}
	return false
}

// kindSaidByLetter is the kind of type a letter in front only says: `TUser` for a type alias, `EStatus` for an enum,
// `CUser` for a class and `AUser` for an abstract one. An import's kind is another file's to say, so an import is of
// every one of these kinds.
var kindSaidByLetter = map[string]ast.SymbolFlags{
	"T": ast.SymbolFlagsTypeAlias | ast.SymbolFlagsAlias,
	"E": ast.SymbolFlagsEnum | ast.SymbolFlagsAlias,
	"C": ast.SymbolFlagsClass | ast.SymbolFlagsAlias,
	"A": ast.SymbolFlagsClass | ast.SymbolFlagsAlias,
}

// hasSibling is whether a type named opening and then root stands where node does. One whose opening letter only says
// its kind (kindSaidByLetter) is the same habit as the I and shows nothing.
func hasSibling(node *ast.Node, opening string, root string) bool {
	return hasType(node, opening+root, kindSaidByLetter[opening])
}

// everyTypeEnding is each suffix a type's name may have, and none.
var everyTypeEnding = append([]string{""}, typeAliasSuffixes...)

// hasType is whether a type named root, with a type's suffix or without one, stands where node does, declared by the
// file or imported, and is of no kind in except.
func hasType(node *ast.Node, root string, except ast.SymbolFlags) bool {
	const typeKinds = ast.SymbolFlagsClass | ast.SymbolFlagsInterface | ast.SymbolFlagsTypeAlias |
		ast.SymbolFlagsEnum | ast.SymbolFlagsAlias
	for _, suffix := range everyTypeEnding {
		symbol := symbolInFile(node, root+suffix)
		if symbol != nil && symbol.Flags()&typeKinds != 0 && symbol.Flags()&except == 0 {
			return true
		}
	}
	return false
}

// hasPlainValue is whether name is a function or a constant the file declares, or an import the file calls, renders or
// otherwise uses as a value. A type or a class of the name shows nothing, since the prefix is judged on it too:
// `IUserOptions` beside `interface IUser` has the prefix as much as `IUser` does. An import built with `new` or
// extended is a class.
func hasPlainValue(node *ast.Node, name string) bool {
	symbol := symbolInFile(node, name)
	if symbol == nil {
		return false
	}
	if symbol.Flags()&(ast.SymbolFlagsFunction|ast.SymbolFlagsVariable) != 0 {
		return true
	}
	if symbol.Flags()&ast.SymbolFlagsAlias == 0 {
		return false
	}
	isUsedAsValue := false
	var visit func(child *ast.Node) bool
	visit = func(child *ast.Node) bool {
		if child.Kind == ast.KindIdentifier && child.Text() == name && ast.IsExpressionNode(child) &&
			child.Parent.Kind != ast.KindNewExpression && child.Parent.Kind != ast.KindExpressionWithTypeArguments {
			isUsedAsValue = true
		}
		return isUsedAsValue || child.ForEachChild(visit)
	}
	ast.GetSourceFileOfNode(node).AsNode().ForEachChild(visit)
	return isUsedAsValue
}

// symbolInFile is what name means where node stands, declared or imported by node's own file, or nil when the file has
// no such name there.
func symbolInFile(node *ast.Node, name string) *ast.Symbol {
	scope := node
	if scope.Kind != ast.KindSourceFile {
		scope = scope.Parent
	}
	for ; scope != nil; scope = scope.Parent {
		if symbol := localSymbol(scope, name); symbol != nil {
			return symbol
		}
	}
	return nil
}

// localSymbol is what name means among scope's own locals, or nil. An exported name's local symbol says no more than
// that it is exported, so its export symbol, which says what it is, is given for it. Locals reads a table without
// making one, which another worker's checker may be resolving names through.
func localSymbol(scope *ast.Node, name string) *ast.Symbol {
	symbol := scope.Locals().Get(name)
	if symbol != nil && symbol.ExportSymbol() != nil {
		return symbol.ExportSymbol()
	}
	return symbol
}
