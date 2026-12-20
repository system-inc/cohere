package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/text_rules/file_name_words"
	"github.com/system-inc/cohere/internal/text_rules/replaced_words"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// The rule's three messages, whose wording lives in `policy/messages/typescript/consistency-no-replaced-word.json`.
// Each names the word and then says the entry's own message, what we write instead, so no message calls the
// word an abbreviation.
var (
	replacedWordInNameText     = policy.MessageOf("nexus/consistency-no-replaced-word", "replacedWordInName")
	replacedWordInFileNameText = policy.MessageOf("nexus/consistency-no-replaced-word", "replacedWordInFileName")
	replacedWordInLiteralText  = policy.MessageOf("nexus/consistency-no-replaced-word", "replacedWordInLiteral")
)

// ConsistencyNoReplacedWord refuses a name we declare, a file's name, and a string literal type we declare, holding a
// word we have replaced, an entry of policy/ReplacedWords.json naming TypeScript, read inside any word of the name, or
// only as a whole word for an entry marked so, as orm is, whose letters sit inside `format` and `platform`, or only
// opening a word for an entry marked so, as door is, which ends `indoor` and `backdoor` (#rdj544w, #dgpahfj, #02havrw).
// Kirk's word: we moved away from fetch terminology, since code asks through Nexus's Http.request and an adapter sends.
// orm and drizzle left the projects once their data ran through Nexus, and door once callers called a capability and an
// adapter plugged in.
//
//	valid:   const response = await fetch(url)
//	valid:   createClient({ fetch: customSend })        (the library's parameter declares `fetch`)
//	valid:   class Worker implements ExportedHandler { fetch = ... }
//	valid:   const FETCH_HEAD = '...'                    (capitals spell another system's constant)
//	valid:   import { sql } from 'drizzle-orm'           (a package's specifier, and its export referenced)
//	valid:   const format = ...                          (orm is read only as a whole word)
//	valid:   const indoor = ...                          (door is read only opening a word)
//	valid:   const scanCommand = 'loom-door-scan'        (a string value, Loom's grammar)
//	invalid: function fetchUser() {}
//	invalid: const isRefetching = true
//	invalid: interface OptionsInterface { fetch: () => void }
//	invalid: FetchClient.ts
//	invalid: type StatusType = 'Ready' | 'FetchError'
//	invalid: const ormAdapter = ...
//	invalid: UserOrm.ts
//	invalid: const drizzleClient = ...
//	invalid: const doorName = ...
//	invalid: DoorKeeper.ts
//
// Whose a name is, it never decides itself: it asks the judgment nexus/consistency-no-abbreviated-identifier asks
// (declared_name_ownership.go), so a reference, an import, a member of an External type, a key a library's parameter
// declares, a member a contract it extends or implements declares, a name Next.js reads off a route file and a
// library-merging interface are left alone by both rules alike. The platform's own fetch is called, a reference, so it
// is never judged; a local of that name is a declaration, and is. A key or member Cloudflare's runtime calls by name
// on a handler or a binding is the runtime's only where the site says so by type, `implements ExportedHandler` or
// `satisfies Fetcher`, since a member shaped like the platform's fetch would also be Nexus's own adapter member, the
// one we rename. A quoted key no identifier could spell, as an HTTP header's `'sec-fetch-mode'` or a rule's
// `'structure/network-no-direct-fetch'`, names something outside the language and is not read.
//
// A string literal type is judged where nexus/consistency-require-pascal-case-string-literal judges one, and left
// alone where that rule leaves it (declared_value_literal.go): a literal declaring the values a thing can hold, never a
// type argument or an indexed access, which name something declared elsewhere, never one in an External type or on a
// property a contract declares, and never text a person reads, which holds a space. Its words are cut as a name's are,
// so `'FetchError'` and `'refetch'` say fetch, with a registered rule's name set aside as a file name's is, so
// `'structure/network-no-direct-fetch'` names a rule. The two rules ask different questions of one literal, its shape
// and its words, so `'fetch'` carries one finding from each, and never two from this one.
//
// A file's name is read as nexus/consistency-no-abbreviated-file-name reads it (typeScriptFileNameWords), with the
// words of a registered rule's name set aside, so network-no-direct-fetch.ts is named for a rule; it is judged only
// where the run hands the project root. Its own off switch is the point of a rule apart from the abbreviation rules:
// a repository that cannot meet it yet turns it off alone, keeping every abbreviation judged.
//
// No fix. A replaced word has no one spelling to rename it to: the message says what we write instead.
var ConsistencyNoReplacedWord = rule.Rule[ProjectRootOptions]{
	Name:             "nexus/consistency-no-replaced-word",
	NeedsTypeChecker: true,
	ProgramReads:     rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary | rule.ReadsModuleResolution,
	Run: func(ruleContext rule.Context, options rule.Given[ProjectRootOptions]) rule.Listeners {
		ownership := newDeclaredNameOwnership(ruleContext, ruleContext.FilePathFromRoot())
		judge := func(node *ast.Node) {
			name := declaredNameText(node)
			// The cheapest question first, and the one nearly every name answers no to: does it hold a replaced
			// word's letters at all.
			if !replaced_words.TypeScript.Holds(name) {
				return
			}
			// A quoted key no identifier could spell, an HTTP header's `'sec-fetch-mode'` or a rule's
			// `'structure/network-no-direct-fetch'`, names something outside the language, whose spelling is its
			// owner's, so its words are not read. A quoted key an identifier could spell, `'fetchedAt'`, is a name.
			if node.Kind == ast.KindStringLiteral && !scanner.IsIdentifierText(name, core.LanguageVariantStandard) {
				return
			}
			property, declared := ownership.declares(node, name)
			if !declared {
				return
			}
			finding, found := replaced_words.TypeScript.Find(name)
			if !found || !ownership.confirms(node, property) {
				return
			}
			// The identifier's own text, not its leading trivia, so a suppression on the line above it covers it.
			ruleContext.ReportRange(rule.TokenRange(ruleContext.SourceFile, node), rule.Message{
				Id: replacedWordInNameText.Id,
				Description: replacedWordInNameText.Render(map[string]string{
					"name":    name,
					"word":    finding.Entry.Word,
					"message": finding.Entry.Message,
				}),
			})
		}
		listeners := declaredNameListeners(judge)
		listeners[ast.KindLiteralType] = func(node *ast.Node) {
			// A literal type is also `null`, `true`, `false`, a number or a bigint, none of which spells a word, and
			// whose node holds no text to ask.
			literal := node.AsLiteralTypeNode().Literal
			if literal == nil ||
				(literal.Kind != ast.KindStringLiteral && literal.Kind != ast.KindNoSubstitutionTemplateLiteral) ||
				!replaced_words.TypeScript.Holds(literal.Text()) || !isDeclaredValueLiteral(ruleContext, node) {
				return
			}
			finding, found := replaced_words.TypeScript.FindInWords(
				registeredRuleNames().WithoutRuleName(file_name_words.WordsOf(literal.Text())),
			)
			if !found {
				return
			}
			ruleContext.ReportNode(node, rule.Message{
				Id: replacedWordInLiteralText.Id,
				Description: replacedWordInLiteralText.Render(map[string]string{
					"value":   literal.Text(),
					"word":    finding.Entry.Word,
					"message": finding.Entry.Message,
				}),
			})
		}

		settings, configured := options.Read()
		if !configured || ruleContext.SourceFile == nil {
			// No root was handed in, so a folder of someone else's inside the project cannot be told from the
			// checkout's own folders, as nexus/consistency-no-abbreviated-file-name declines then too. The names inside
			// the file are still judged.
			return listeners
		}
		fileName, words, judged := typeScriptFileNameWords(
			settings.ProjectRoot,
			ruleContext.SourceFile.FileName().AsString(),
		)
		if !judged {
			return listeners
		}
		finding, found := replaced_words.TypeScript.FindInWords(registeredRuleNames().WithoutRuleName(words))
		if !found {
			return listeners
		}
		listeners[ast.KindSourceFile] = func(node *ast.Node) {
			ruleContext.ReportRange(node.Loc.WithEnd(node.Loc.Pos()), rule.Message{
				Id: replacedWordInFileNameText.Id,
				Description: replacedWordInFileNameText.Render(map[string]string{
					"fileName": fileName,
					"word":     finding.Entry.Word,
					"message":  finding.Entry.Message,
				}),
			})
		}
		return listeners
	},
}
