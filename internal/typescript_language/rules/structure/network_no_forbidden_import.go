package structure

import (
	"crypto/sha256"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

// The rule's messages, one handle per id, whose wording lives in
// `policy/messages/typescript/network-no-forbidden-import.json`.
var (
	networkNoForbiddenImportNoDirectTanStackQueryText = policy.MessageOf(
		"structure/network-no-forbidden-import",
		"noDirectTanStackQuery",
	)
	networkNoForbiddenImportNoDirectApolloText = policy.MessageOf(
		"structure/network-no-forbidden-import",
		"noDirectApollo",
	)
)

// The modules a message sends a page to, each named only to a project that can import it. The Api hooks came to
// Structure after its NetworkService, whose `networkService.request` every Structure with the module has.
const (
	apiReadHookModule    = "@structure/source/api/functions/hooks/useApiRead"
	apiWriteHookModule   = "@structure/source/api/functions/hooks/useApiWrite"
	requestServiceModule = "@structure/source/services/network/NetworkService"
)

// forbiddenImportAdvice is what the messages say in one kind of project: what to use instead of each library, and what
// a TanStack query costs there.
type forbiddenImportAdvice struct {
	insteadOfApollo   policy.MessageOption
	insteadOfTanStack policy.MessageOption
	tanStackCost      policy.MessageOption
}

// The advice in a project with Structure's Api hooks, in one whose Structure is older and has its NetworkService alone,
// and in one that can import neither.
var (
	adviceWithApiHooks = forbiddenImportAdvice{
		insteadOfApollo:   networkNoForbiddenImportNoDirectApolloText.Option("instead", "apiHooks"),
		insteadOfTanStack: networkNoForbiddenImportNoDirectTanStackQueryText.Option("instead", "apiHooks"),
		tanStackCost:      networkNoForbiddenImportNoDirectTanStackQueryText.Option("cost", "secondCache"),
	}
	adviceWithNetworkService = forbiddenImportAdvice{
		insteadOfApollo:   networkNoForbiddenImportNoDirectApolloText.Option("instead", "networkService"),
		insteadOfTanStack: networkNoForbiddenImportNoDirectTanStackQueryText.Option("instead", "networkService"),
		// An older NetworkService keeps its own reads in TanStack's cache, so a second cache is no reason there.
		tanStackCost: networkNoForbiddenImportNoDirectTanStackQueryText.Option("cost", "besideTheService"),
	}
	adviceWithNeither = forbiddenImportAdvice{
		insteadOfApollo:   networkNoForbiddenImportNoDirectApolloText.Option("instead", "none"),
		insteadOfTanStack: networkNoForbiddenImportNoDirectTanStackQueryText.Option("instead", "none"),
		tanStackCost:      networkNoForbiddenImportNoDirectTanStackQueryText.Option("cost", "secondCache"),
	}
)

// forbiddenImportAdviceFor is the advice for a program: by the Api hooks its files can import, imported yet or not, and
// otherwise by whether NetworkService is in it. NetworkService is not looked for on disk, as
// structure/network-no-direct-fetch doesn't look for it: a run keeps each file it looked for and found among its
// inputs, so every edit to a NetworkService no file imports would judge the project again
// (TestAnEditThatKeepsTheExportReplays).
func forbiddenImportAdviceFor(program rule.Program) forbiddenImportAdvice {
	switch {
	case mapped_module.CanImport(program, apiReadHookModule) && mapped_module.CanImport(program, apiWriteHookModule):
		return adviceWithApiHooks
	case mapped_module.ProgramHas(program, requestServiceModule):
		return adviceWithNetworkService
	default:
		return adviceWithNeither
	}
}

// messageNoDirectTanStackQuery is the finding, rendered when it is reported so the text comes from the current catalog.
func messageNoDirectTanStackQuery(program rule.Program) rule.Message {
	advice := forbiddenImportAdviceFor(program)
	return rule.Message{
		Id: networkNoForbiddenImportNoDirectTanStackQueryText.Id,
		Description: networkNoForbiddenImportNoDirectTanStackQueryText.Render(nil,
			advice.insteadOfTanStack, advice.tanStackCost),
	}
}

// messageNoDirectApollo is the finding, rendered when it is reported so the text comes from the current catalog.
func messageNoDirectApollo(program rule.Program) rule.Message {
	return rule.Message{
		Id: networkNoForbiddenImportNoDirectApolloText.Id,
		Description: networkNoForbiddenImportNoDirectApolloText.Render(nil,
			forbiddenImportAdviceFor(program).insteadOfApollo),
	}
}

// NetworkNoForbiddenImport flags a direct import of a library Structure's network layer stands in for.
//
//	valid:   import { useApiRead } from '@structure/source/api/functions/hooks/useApiRead'
//	invalid: import { useQuery } from '@tanstack/react-query'   (anywhere, NetworkService's module too)
//	invalid: import { gql } from '@apollo/client'
//
// Two message ids because the two imports are forbidden for two different reasons, and a reader who sees the wrong one
// goes looking for the wrong fix. TanStack is a second cache beside NetworkService's own store, and Apollo is a client
// for GraphQL, which no page asks its API in.
//
// The two tests are deliberately different shapes. TanStack is an exact match that holds in every file, so nothing
// quietly brings it back, and Apollo is a prefix match so every package under the scope is caught.
//
// What is reported doesn't turn on the project, and what it says to use instead does (forbiddenImportAdviceFor).
//
// No fix. Each wants a different replacement, and choosing it means knowing what the call site was doing with the
// import.
var NetworkNoForbiddenImport = rule.Rule[rule.NoOptions]{
	Name: "structure/network-no-forbidden-import",
	// Whether the program can import or has what a message names reads its `paths` and whether a file is there.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsOtherFiles,
	ProgramFingerprint: forbiddenImportFingerprint,
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.SourceFile == nil {
			return nil
		}

		return rule.Listeners{
			ast.KindImportDeclaration: func(node *ast.Node) {
				declaration := node.AsImportDeclaration()
				if declaration.ModuleSpecifier == nil || !ast.IsStringLiteralLike(declaration.ModuleSpecifier) {
					return
				}
				source := declaration.ModuleSpecifier.Text()

				// No folder is exempt, NetworkService's module included: its reads and writes live on
				// its own store, so a TanStack import anywhere is a second cache coming back.
				if source == "@tanstack/react-query" {
					ruleContext.ReportNode(node, messageNoDirectTanStackQuery(ruleContext.Program))
				}

				// A prefix match rather than an exact one, so every package in the scope is
				// caught rather than only the client entry point.
				if strings.HasPrefix(source, "@apollo/") {
					ruleContext.ReportNode(node, messageNoDirectApollo(ruleContext.Program))
				}
			},
		}
	},
}

// forbiddenImportFingerprint is the rule's program fingerprint: whether the program can import each Api hook a message
// may name, and whether NetworkService is in it.
func forbiddenImportFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	hooks := mapped_module.CanImportFingerprint(program, []string{apiReadHookModule, apiWriteHookModule})
	service := mapped_module.FilesFingerprint(program, []string{requestServiceModule})
	return sha256.Sum256(append(hooks[:], service[:]...))
}
