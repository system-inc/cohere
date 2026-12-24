package structure

import (
	"crypto/sha256"
	"fmt"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

// networkNoDirectFetchText is the rule's message, whose wording lives in
// `policy/messages/typescript/network-no-direct-fetch.json`.
var networkNoDirectFetchText = policy.MessageOf("structure/network-no-direct-fetch", "noDirectFetch")

// messageNoDirectFetch is the finding, rendered when it is reported so the text comes from the current catalog.
//
// networkServiceModule is where the file's settings say NetworkService is, which the program was asked for already.
// Nexus's Http is another library's, so it is named only to a program that can import it.
func messageNoDirectFetch(program rule.Program, networkServiceModule string) rule.Message {
	elsewhere := networkNoDirectFetchPageAlone
	if mapped_module.CanImport(program, httpModule) {
		elsewhere = networkNoDirectFetchWithHttp
	}
	return rule.Message{
		Id: networkNoDirectFetchText.Id,
		Description: networkNoDirectFetchText.Render(
			map[string]string{"networkServiceModule": networkServiceModule}, elsewhere),
	}
}

// What the message says of code that is no page: nexus's Http, or nothing.
var (
	networkNoDirectFetchWithHttp  = networkNoDirectFetchText.Option("elsewhere", "library")
	networkNoDirectFetchPageAlone = networkNoDirectFetchText.Option("elsewhere", "none")
)

// httpModule is the module of nexus the message sends code that is no page to.
const httpModule = "@nexus/source/protocols/Http"

// networkServiceName is the class the finding points a page to.
const networkServiceName = "NetworkService"

// NetworkNoDirectFetchOptions name where the NetworkService a file is pointed to lives.
type NetworkNoDirectFetchOptions struct {
	// NetworkServiceModule is the module a file imports NetworkService from, written as the file's program
	// imports it, the specifier its `paths` map: Structure's set names
	// `@structure/source/services/network/NetworkService`. A file whose settings name none is skipped.
	NetworkServiceModule string `json:"networkServiceModule"`
}

// decodeNetworkNoDirectFetchOptions is the rule's options as the config wrote them, refused where the module holds
// whitespace, since no specifier a program's `paths` map does, so a config naming one fails to load naming the value
// rather than reading no module and skipping every file.
func decodeNetworkNoDirectFetchOptions(raw []byte) (NetworkNoDirectFetchOptions, error) {
	decoded, decodeError := rule.DecodeOptionsInto[NetworkNoDirectFetchOptions]()(raw)
	if decodeError != nil {
		return decoded, decodeError
	}
	if strings.IndexFunc(decoded.NetworkServiceModule, text.IsWhitespace) >= 0 {
		return decoded, fmt.Errorf(
			"networkServiceModule is %q, which is no module specifier: it is written as a file imports the module, "+
				"with no whitespace",
			decoded.NetworkServiceModule,
		)
	}
	return decoded, nil
}

// NetworkNoDirectFetch flags a direct call to fetch.
//
//	valid:   networkService.request(url)
//	valid:   fetch(url)                     (inside NetworkService.ts only)
//	valid:   fetch(url)                     (in a file whose settings name no NetworkService module)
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
// A file is judged only where the class the finding points to is there to use, which two gates ask.
//
//   - The file's own settings name the module NetworkService lives in, the option networkServiceModule,
//     as Structure's set does. Nexus sits below Structure and can't import it, and its own native HTTP
//     adapter is exactly where fetch belongs, so Nexus's settings name none. Its files often sit in a
//     Structure consumer's program, which maps Structure, so the program alone can't tell them from
//     the consumer's pages; their settings can. A file whose settings name no module is skipped, and
//     the skip is named, since the rule then checked nothing in it.
//   - The program's `paths` map that module to a file that exports a value named NetworkService, read
//     through mapped_module.Export, the same gate nexus's capability rules have, so a file of a
//     program that reaches no Structure is quiet whatever its settings say. The export is told by the
//     module's own symbol, so a NetworkService declared anywhere else opens nothing. It is read the
//     first time a file calls fetch, since most files never do.
//
// No fix. Replacing a fetch with a NetworkService call means choosing a method, a response shape,
// and an error path, which is the work the rule is asking for rather than something to generate.
var NetworkNoDirectFetch = rule.Rule[NetworkNoDirectFetchOptions]{
	Name: "structure/network-no-direct-fetch",

	// Whether NetworkService is there is what the module's file exports, asked of the checker.
	NeedsTypeChecker: true,
	// The `paths` that map the module are a compiler option, and the file they map it to is another file, whose text
	// decides what it exports, so its import closure is the program fingerprint.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
	ProgramFingerprint: networkServiceFingerprint,
	TypeReach:          rule.TypeReachShapes,

	Run: func(ruleContext rule.Context, options rule.Given[NetworkNoDirectFetchOptions]) rule.Listeners {
		if ruleContext.SourceFile == nil {
			return nil
		}

		// The implementation is the one place the raw primitive is allowed, so it declines the file
		// before any node is visited.
		if FileContextFor(
			ruleContext.SourceFile.FileName().AsString(),
			ruleContext.FilePathFromRoot(),
		).IsNetworkServiceFile {
			return nil
		}

		// The first gate: the file's settings name the module NetworkService lives in. A bare severity
		// names none, as an options element without the key does.
		configured, _ := options.Read()
		if configured.NetworkServiceModule == "" {
			ruleContext.Skip("the settings name no NetworkService module (networkServiceModule)")
			return nil
		}

		// The second gate: the program's `paths` map that module to a file exporting NetworkService, read
		// once per file, at its first fetch.
		reachesNetworkService := false
		reachesNetworkServiceRead := false
		readReachesNetworkService := func() bool {
			if !reachesNetworkServiceRead {
				reachesNetworkServiceRead = true
				reachesNetworkService = mapped_module.Export(ruleContext.Program, ruleContext.TypeChecker,
					configured.NetworkServiceModule, networkServiceName, ast.SymbolFlagsValue) != nil
			}
			return reachesNetworkService
		}

		return rule.Listeners{
			ast.KindCallExpression: func(node *ast.Node) {
				if isFetchCallee(node.AsCallExpression().Expression) && readReachesNetworkService() {
					ruleContext.ReportNode(node,
						messageNoDirectFetch(ruleContext.Program, configured.NetworkServiceModule))
				}
			},
		}
	},
}

// networkServiceFingerprint is the rule's program fingerprint: each file the settings' NetworkService module maps to,
// and everything those files import, since what it exports decides whether a file is judged, with whether the program
// can import nexus's Http, which the message names. Settings that name no module read no file.
func networkServiceFingerprint(
	program rule.Program,
	options rule.Given[NetworkNoDirectFetchOptions],
) [sha256.Size]byte {
	configured, _ := options.Read()
	if configured.NetworkServiceModule == "" {
		return mapped_module.FilesContentFingerprint(program, nil)
	}
	service := mapped_module.FilesContentFingerprint(program, []string{configured.NetworkServiceModule})
	http := mapped_module.CanImportFingerprint(program, []string{httpModule})
	return sha256.Sum256(append(service[:], http[:]...))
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
