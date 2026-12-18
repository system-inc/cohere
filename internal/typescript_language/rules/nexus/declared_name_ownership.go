package nexus

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/binding"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/next_js"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// declaredNameOwnership is whether a name is one a file declares and owns, the judgment the rules that read a name's
// words share: nexus/consistency-no-abbreviated-identifier and nexus/consistency-no-replaced-word ask it of the same
// nodes in the same order, so a name one of them leaves alone as someone else's, the other does too (#rdj544w).
//
// A name is judged where it is declared, and its reads are not judged again (#2wgkyfn). Of the declarations, some are
// not ours: an import, an export specifier, a JSX attribute, a key a contract declares (abbreviatedOwnsProperty), a
// member of an External type, a name Next.js reads off a route file, an interface merging into a library's, and a
// schema's key that the interface its check is annotated to declares. Ownership comes from the checker and from where
// a member is declared, never from a list of names.
//
// The judgment comes in two halves around the vocabulary each rule asks: declares, syntax and the cheaper checker
// questions, before it, and confirms, the questions that read the file's guards or a library's merge, only for a name
// the vocabulary has found, since nearly every name is found by none.
type declaredNameOwnership struct {
	ruleContext rule.Context

	// routeContract is the names Next.js reads off this file by name, when it is a route file.
	routeContract map[string]bool

	// guardMirrors are the file's annotated guards, read once and only for a literal's key a vocabulary has already
	// found, since most files hold none.
	guardMirrors     []abbreviatedGuardMirror
	guardMirrorsRead bool
}

// newDeclaredNameOwnership is the ownership judgment for the file a rule is running on, whose path from the project root
// is fromRoot, which the route contract's `app` folder is read from (#cqzwpnc).
func newDeclaredNameOwnership(ruleContext rule.Context, fromRoot string) *declaredNameOwnership {
	return &declaredNameOwnership{
		ruleContext:   ruleContext,
		routeContract: next_js.RouteContractExports(fromRoot),
	}
}

// declaredNameListeners are the nodes a name-reading rule hears: identifiers, string literals, which name a property
// as a quoted or computed key, and private identifiers. Each is judged by declares and confirms.
func declaredNameListeners(judge func(node *ast.Node)) rule.Listeners {
	return rule.Listeners{ast.KindIdentifier: judge, ast.KindStringLiteral: judge, ast.KindPrivateIdentifier: judge}
}

// declaredNameText is the name a node spells, a private identifier's without its `#`.
func declaredNameText(node *ast.Node) string {
	if node.Kind == ast.KindPrivateIdentifier {
		return strings.TrimPrefix(node.Text(), "#")
	}
	return node.Text()
}

// declares reports whether node is a name this file declares and may own, before any vocabulary is asked, and whether
// it names a property: a key or a member, judged by abbreviatedOwnsProperty, rather than a binding.
func (ownership *declaredNameOwnership) declares(node *ast.Node, name string) (bool, bool) {
	property := abbreviatedPropertyMember(node) != nil
	if property {
		if !abbreviatedOwnsProperty(ownership.ruleContext, node) {
			return property, false
		}
	} else if node.Kind != ast.KindIdentifier || !declaresName(node) || binding.IsForeignName(node) {
		// A read, a write and a type reference are uses of a name chosen at its declaration, which is judged there,
		// once. Of the declarations, the foreign ones are imports, export specifiers and JSX attributes, named
		// elsewhere.
		return property, false
	}

	// A name Next.js reads off this route file by name is the framework's spelling, not ours, and a consumer's options
	// cannot be trusted to list it: `maxDuration` passes the abbreviation rule's `max[A-Z]` gate and no consumer named
	// it, so that rule told route authors to write `maximumDuration`, which Next then silently ignores. That is the
	// shape of the rename that cost five phi web routes their prerendering, so the floor comes from
	// `next_js.IsRouteContractExport` whatever the consumer passes, and `fetchCache` is Next's as `maxDuration` is.
	//
	// The module-scope declaration is exempt, but not a nested binding that shares its spelling: a `const config`
	// inside a function is this file's own name again and is judged on its merits.
	if !property && ownership.routeContract[name] && !declaresNestedBinding(node) {
		return property, false
	}
	return property, true
}

// confirms reports whether a name declares already said is this file's own still is, once a vocabulary has found it,
// asking the questions that cost the checker or a read of the file's guards.
func (ownership *declaredNameOwnership) confirms(node *ast.Node, property bool) bool {
	// An interface that merges into one a library declares, at a script's top level or inside `declare global`,
	// carries the library's name, as Structure's `CloudflareEnv` carries OpenNext's. Renaming it ends the merge, so
	// the name is the library's to judge, as the members such an interface adds already are (see
	// abbreviatedOwnsProperty).
	if !property && node.Parent.Kind == ast.KindInterfaceDeclaration &&
		rule.MergesWithLibrary(ownership.ruleContext, node.Parent) {
		return false
	}

	// A schema's key that the interface its check is annotated to declares was chosen at that declaration and is
	// judged there (abbreviated_guard_mirror.go).
	if member := abbreviatedPropertyMember(node); property && member.Parent != nil &&
		member.Parent.Kind == ast.KindObjectLiteralExpression {
		if !ownership.guardMirrorsRead {
			ownership.guardMirrors = abbreviatedGuardMirrors(ownership.ruleContext)
			ownership.guardMirrorsRead = true
		}
		if abbreviatedGuardMirrorsKey(ownership.ruleContext, ownership.guardMirrors, member) {
			return false
		}
	}
	return true
}
