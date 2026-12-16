package imports

import (
	"slices"
	"sort"
	"strings"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// isRelativeImportSource reports a path from the importing file, `./`, `../`, or the folder itself.
func isRelativeImportSource(source string) bool {
	return source == "." || source == ".." || strings.HasPrefix(source, "./") || strings.HasPrefix(source, "../")
}

// houseAlias is one alias a program declares: the prefix an import through it starts with, slash included, and the
// heading its imports sit under.
type houseAlias struct {
	prefix  string
	heading string
}

// HouseAliases are the aliases a program declares in its `paths`, each keyed `@name/*`. They come from the tree, not
// from a list here, so `@base/x` heads Base in a Base tree and is Third-party in a Structure tree, which declares no
// such alias. A program with no `paths` has none, and every `@x/` import there is Third-party.
type HouseAliases struct {
	aliases []houseAlias
}

// HouseAliasesOf reads the aliases from a program's `paths` keys. A key counts when it is shaped `@name/*` with a name
// of one segment; `@/*`, `~/*` and `@scope/package/*` are not house aliases.
func HouseAliasesOf(pathKeys []string) HouseAliases {
	houseAliases := HouseAliases{}
	for _, pathKey := range pathKeys {
		name, isAlias := strings.CutSuffix(pathKey, "/*")
		if !isAlias || !strings.HasPrefix(name, "@") || len(name) < 2 || strings.ContainsAny(name, "/*") {
			continue
		}
		houseAliases.aliases = append(houseAliases.aliases, houseAlias{
			prefix:  name + "/",
			heading: aliasHeading(name[1:]),
		})
	}
	return houseAliases
}

// HouseAliasesFor reads the aliases a rule's program declares, for a rule that declares ReadsCompilerOptions. A file
// with no program, which a syntax-only run hands a rule, has none, as a program with no `paths` has none.
func HouseAliasesFor(ruleContext rule.Context) HouseAliases {
	if ruleContext.Program == nil {
		return HouseAliases{}
	}
	options := ruleContext.Program.Options()
	if options == nil {
		return HouseAliases{}
	}
	return HouseAliasesOf(slices.Collect(options.Paths.Keys()))
}

// aliasHeading names an alias's heading in title case: each word of the name, split at a hyphen, an underscore or a
// dot, with its first letter capitalised and the rest as written. `nexus-project` is Nexus Project and `connected`
// is Connected, so the five fixed headings and any other alias's are named the same way.
func aliasHeading(name string) string {
	words := strings.FieldsFunc(name, func(character rune) bool {
		return character == '-' || character == '_' || character == '.'
	})
	for index, word := range words {
		words[index] = strings.ToUpper(word[:1]) + word[1:]
	}
	return strings.Join(words, " ")
}

// HeadingOf names the heading an import belongs under, read from its specifier alone: a relative path is Local, an
// import through a declared alias is that alias's heading, one on the platform list is Platform, and anything else is
// Third-party.
//
// The alias is asked before the platform list so that a tree's own alias names its own code whatever it is called.
func (houseAliases HouseAliases) HeadingOf(source string) string {
	if isRelativeImportSource(source) {
		return LocalHeading
	}
	for _, alias := range houseAliases.aliases {
		if strings.HasPrefix(source, alias.prefix) {
			return alias.heading
		}
	}
	if IsPlatformImportSource(source) {
		return PlatformHeading
	}
	return ThirdPartyHeading
}

// Headings is every heading in the order it renders: OrganizedGroupOrder, with each declared alias outside it placed
// after Project and before Local, those in the order of their names (CompareCaseFolded). An alias whose name reads as
// a fixed heading's, `@local/*` as Local, shares that heading rather than rendering a second one.
func (houseAliases HouseAliases) Headings() []string {
	fixed := map[string]bool{}
	for _, heading := range OrganizedGroupOrder {
		fixed[heading] = true
	}
	others := []string{}
	for _, alias := range houseAliases.aliases {
		// A colliding alias shares the fixed heading, acceptable while no tree declares one (#76rs2g8's census).
		if fixed[alias.heading] {
			continue
		}
		fixed[alias.heading] = true
		others = append(others, alias.heading)
	}
	sort.Slice(others, func(first int, second int) bool {
		return CompareCaseFolded(others[first], others[second]) < 0
	})

	headings := make([]string, 0, len(OrganizedGroupOrder)+len(others))
	headings = append(headings, OrganizedGroupOrder[:len(OrganizedGroupOrder)-1]...)
	headings = append(headings, others...)
	return append(headings, LocalHeading)
}
