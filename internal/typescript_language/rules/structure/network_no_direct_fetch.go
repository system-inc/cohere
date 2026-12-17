package structure

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

// networkNoDirectFetchText is the rule's message, whose wording lives in
// `policy/messages/network-no-direct-fetch.json`.
var networkNoDirectFetchText = policy.MessageOf("structure/network-no-direct-fetch", "noDirectFetch")

// messageNoDirectFetch is the finding, rendered when it is reported so the text comes from the current catalog.
func messageNoDirectFetch() rule.Message {
	return rule.Message{Id: networkNoDirectFetchText.Id, Description: networkNoDirectFetchText.Render(nil)}
}

// networkServiceModule is the module the finding points a page to, as every Structure file imports
// it, and networkServiceName the class it exports.
const (
	networkServiceModule = "@structure/source/services/network/NetworkService"
	networkServiceName   = "NetworkService"
)

// NetworkNoDirectFetch flags a direct call to fetch.
//
//	valid:   networkService.request(url)
//	valid:   fetch(url)                     (inside NetworkService.ts only)
//	valid:   fetch(url)                     (in a program whose `paths` reach no NetworkService)
//	invalid: fetch(url)
//	invalid: window.fetch(url)
//	invalid: globalThis.fetch(url)
//
// Three spellings reach the same primitive, enumerated before the listener rather than after: the
// bare call, and the two global objects it hangs off. A rule catching only the bare form would be
// trivially worked around by writing `window.fetch`, which is not a workaround anyone would think of
// deliberately but is exactly what a copied snippet contains.
//
// The exemption is by path rather than by an inline comment, because the file that implements the
// wrapper is a fixed and knowable place rather than a judgment call, and a rule that forbids the
// thing it asks people to use is a rule people learn to disable.
//
// A file is judged only where the class the finding points to is there to use: the program's `paths`
// map `@structure/source/services/network/NetworkService` to a file that exports a value named
// NetworkService, read through mapped_module.Export, the same gate nexus's capability rules have.
// Nexus sits below Structure and can't import it, and its own native HTTP adapter is exactly where
// fetch belongs, so a file of a program that reaches no Structure, Nexus judged by its own settings,
// is quiet, while a Structure project's page is judged. The export is told by the module's own
// symbol, so a NetworkService declared anywhere else opens nothing. It is read the first time a file
// calls fetch, since most files never do.
//
// No fix. Replacing a fetch with a NetworkService call means choosing a method, a response shape,
// and an error path, which is the work the rule is asking for rather than something to generate.
var NetworkNoDirectFetch = rule.Rule[rule.NoOptions]{
	Name: "structure/network-no-direct-fetch",

	// Whether NetworkService is there is what the module's file exports, asked of the checker.
	NeedsTypeChecker: true,
	// The `paths` that map the module are a compiler option, and the file they map it to is another
	// file, whose text decides what it exports, so its text is the program fingerprint.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsOtherFiles,
	ProgramFingerprint: networkServiceFingerprint,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.SourceFile == nil {
			return nil
		}

		// The implementation is the one place the raw primitive is allowed, so it declines the file
		// before any node is visited.
		if FileContextFor(ruleContext.SourceFile.FileName().AsString()).IsNetworkServiceFile {
			return nil
		}

		// Whether the program's Structure exports NetworkService, read once per file, at its first fetch.
		reachesNetworkService := false
		reachesNetworkServiceRead := false
		readReachesNetworkService := func() bool {
			if !reachesNetworkServiceRead {
				reachesNetworkServiceRead = true
				reachesNetworkService = mapped_module.Export(ruleContext.Program, ruleContext.TypeChecker,
					networkServiceModule, networkServiceName, ast.SymbolFlagsValue) != nil
			}
			return reachesNetworkService
		}

		return rule.Listeners{
			ast.KindCallExpression: func(node *ast.Node) {
				if isFetchCallee(node.AsCallExpression().Expression) && readReachesNetworkService() {
					ruleContext.ReportNode(node, messageNoDirectFetch())
				}
			},
		}
	},
}

// networkServiceFingerprint is the rule's program fingerprint: the path and text of each file
// Structure's NetworkService module maps to, since what it exports decides whether a file is judged.
func networkServiceFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	return mapped_module.FilesContentFingerprint(program, []string{networkServiceModule})
}

// fetchGlobalObjects are the globals fetch can be reached through.
var fetchGlobalObjects = map[string]bool{"window": true, "globalThis": true}

// isFetchCallee reports whether a callee names fetch, bare or through a known global.
//
// Only the two documented globals count. A `service.fetch(...)` is somebody's own method that
// happens to share the name, and reading every `.fetch` as the primitive would flag the wrapper
// calls this rule exists to encourage.
func isFetchCallee(callee *ast.Node) bool {
	unwrapped := ast.SkipParentheses(callee)
	if unwrapped == nil {
		return false
	}

	switch unwrapped.Kind {
	case ast.KindIdentifier:
		return unwrapped.Text() == "fetch"

	case ast.KindPropertyAccessExpression:
		access := unwrapped.AsPropertyAccessExpression()
		name := access.Name()
		if name == nil || name.Text() != "fetch" {
			return false
		}
		object := ast.SkipParentheses(access.Expression)
		return object != nil && object.Kind == ast.KindIdentifier && fetchGlobalObjects[object.Text()]
	}
	return false
}
