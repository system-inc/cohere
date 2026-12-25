// Package nexus holds the rules that describe how Nexus code reads, ported from the TypeScript
// originals in Nexus's ESLint plugin.
//
// The judgment in these rules was made once, in prose, in those files. Porting carries the prose
// across deliberately: a rule that says only what is wrong gets disabled the first time it is
// inconvenient, while a rule that says why gets fixed.
package nexus

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/policy"
)

// ImportRequireNodeNamespaceOptions chooses how much of Node the rule holds to the namespace form.
type ImportRequireNodeNamespaceOptions struct {
	// EveryNodeImport holds every import of Node to the namespace form: any "node:" specifier is a
	// built-in, the modules that exist only with the prefix (`node:test`, `node:sqlite`) and every
	// subpath among them, each under the alias expectedAlias derives, and a named import or a
	// `node:assert/strict` default gets the fix that re-roots its uses.
	//
	// Off, the rule reads as it always has: only the modules on its list, in either spelling, with
	// no fix for a named or default import. It is named for what it covers rather than for how strict
	// it is, so a config that turns it on says which imports it now holds. The style set turns
	// it on, and once every consumer reads it on, the option goes and this is the rule's only reading
	// (#rpwf994).
	EveryNodeImport bool `json:"everyNodeImport"`
}

// nodeBuiltins are the built-ins Node also loads without the "node:" prefix, in that bare spelling,
// subpaths included. It is Node's own `builtinModules` (v24) without the underscored internals.
//
// Under EveryNodeImport it decides only whether a bare specifier is a built-in, so `'fs'` can be
// told to say `'node:fs'`. A "node:" specifier is a built-in by its prefix and is never looked up
// here, which is what keeps the modules that exist only with the prefix (`node:test`, `node:sqlite`,
// `node:sea`, `node:test/reporters`) and any module a later Node adds inside the rule. A list cannot
// be complete for long, and the prefix is the module saying whose it is.
//
// The subpaths are listed one by one rather than matched by their first segment, because a bare
// `'buffer/'` or `'path/something'` is the npm package of that name, which a bundler resolves, and
// not Node's.
var nodeBuiltins = map[string]bool{
	"assert": true, "assert/strict": true, "async_hooks": true, "buffer": true,
	"child_process": true, "cluster": true, "console": true, "constants": true, "crypto": true,
	"dgram": true, "diagnostics_channel": true, "dns": true, "dns/promises": true, "domain": true,
	"events": true, "fs": true, "fs/promises": true, "http": true, "http2": true, "https": true,
	"inspector": true, "inspector/promises": true, "module": true, "net": true, "os": true,
	"path": true, "path/posix": true, "path/win32": true, "perf_hooks": true, "process": true,
	"punycode": true, "querystring": true, "readline": true, "readline/promises": true,
	"repl": true, "stream": true, "stream/consumers": true, "stream/promises": true,
	"stream/web": true, "string_decoder": true, "sys": true, "timers": true,
	"timers/promises": true, "tls": true, "trace_events": true, "tty": true, "url": true,
	"util": true, "util/types": true, "v8": true, "vm": true, "wasi": true, "worker_threads": true,
	"zlib": true,
}

// `node:assert/strict` is the only assert we use, and nexus imports it as NodeAssert, so
// the strict subpath takes the module's own alias rather than NodeAssertStrict.
// listedSubpaths are the only subpaths the rule knows without EveryNodeImport, so with it off the
// rule reads exactly the modules it always has: the bare names on nodeBuiltins and these three.
var listedSubpaths = map[string]bool{
	"fs/promises": true, "stream/promises": true, "timers/promises": true,
}

// aliasExceptions are the modules whose alias is not the mechanical one expectedAlias derives.
//
// Only EveryNodeImport reaches it, since `assert/strict` is not a module the rule knows without it.
var aliasExceptions = map[string]string{
	"assert/strict": "NodeAssert",
}

// moduleNameExpansions are the path segments whose expansion is not a mechanical PascalCase of the
// segment. An alias exists to be read, and "NodeFs" tells a reader less than "NodeFileSystem" does.
//
// This is the one table of expansions. expectedAlias reads it for every segment of a path, so `fs`
// expands to FileSystem alone (`node:fs`) and as the first segment of a subpath
// (`node:fs/promises`).
var moduleNameExpansions = map[string]string{
	"fs": "FileSystem", "os": "OperatingSystem", "vm": "VirtualMachine",
	"tls": "Tls", "tty": "Tty", "net": "Net", "dns": "Dns", "dgram": "Dgram",
	"url": "Url", "sys": "Sys", "v8": "V8",
}

// useShape is what one identifier spelled like an imported name is to the fix.
type useShape int

const (
	// useNotAUse is a property name, a label or another module's export name: spelled like the
	// import without being a use of it, so the fix leaves it alone.
	useNotAUse useShape = iota
	// useUnsafe declares the name again, re-exports it, writes it or is a JSX tag, and refuses the
	// whole fix, since a rewrite would change what the code means.
	useUnsafe
	// useShorthand is a shorthand property `{ describe }`, whose key a rewrite must keep.
	useShorthand
	// useReference reads the binding, and is what the fix re-roots.
	useReference
)

// bareModuleName strips the "node:" prefix when present.
func bareModuleName(source string) string {
	return strings.TrimPrefix(source, "node:")
}

// isNodeBuiltin reports whether a specifier names a Node built-in the rule holds. Under
// everyNodeImport that is any "node:" specifier, or a bare one Node also loads without the prefix.
// Without it, it is a module on the list, in either spelling, as the rule has always read.
func isNodeBuiltin(source string, everyNodeImport bool) bool {
	bare, hasPrefix := strings.CutPrefix(source, "node:")
	if everyNodeImport {
		return bare != "" && (hasPrefix || nodeBuiltins[bare])
	}
	return nodeBuiltins[bare] && (!strings.Contains(bare, "/") || listedSubpaths[bare])
}

// expectedAlias derives the namespace alias a built-in must be imported under: Node, then each
// segment of the module's path expanded and in PascalCase.
//
//	node:fs              NodeFileSystem
//	node:child_process   NodeChildProcess
//	node:test            NodeTest
//	node:path/posix      NodePathPosix
//	node:test/reporters  NodeTestReporters
//	node:fs/promises     NodeFileSystemPromises
//
// A subpath ending in `promises` needs no exception: the mechanical form is the one we
// already writes (NodeFileSystemPromises, NodeStreamPromises, NodeTimersPromises).
func expectedAlias(source string) string {
	bare := bareModuleName(source)
	if alias, isException := aliasExceptions[bare]; isException {
		return alias
	}

	var builder strings.Builder
	builder.WriteString("Node")
	for _, segment := range strings.Split(bare, "/") {
		if expansion, hasExpansion := moduleNameExpansions[segment]; hasExpansion {
			builder.WriteString(expansion)
			continue
		}
		// "child_process" becomes "ChildProcess".
		for _, part := range strings.FieldsFunc(segment, func(character rune) bool {
			return character == '_' || character == '-'
		}) {
			builder.WriteString(strings.ToUpper(part[:1]))
			builder.WriteString(part[1:])
		}
	}
	return builder.String()
}

// The three messages interpolate what the TypeScript original interpolates: the specifier as
// written, the alias it should be imported under, and for the alias arm the alias it actually has.
// An earlier port carried a fixed example, "import * as NodeFileSystem from 'node:fs'", in the
// namespace message, which told `import NodePath from 'node:path'` to import a different module
// under a different name. The reasons are cohere's own and stay; the specifics are the original's.

// importRequireNodeNamespaceRequireNamespaceImportText is the rule's `requireNamespaceImport` message,
// whose wording lives in `policy/messages/typescript/import-require-node-namespace.json`.
var importRequireNodeNamespaceRequireNamespaceImportText = nodeNameMessageOf("requireNamespaceImport")

func messageRequireNamespaceImport(source string, expected string, bare string, reach nodeNameReach) rule.Message {
	return rule.Message{
		Id: "requireNamespaceImport",
		Description: importRequireNodeNamespaceRequireNamespaceImportText.Render(map[string]string{
			"source":   source,
			"expected": expected,
			"bare":     bare,
		}, importRequireNodeNamespaceRequireNamespaceImportText.endings[reach]),
	}
}

// importRequireNodeNamespaceRequireNodePrefixText is the rule's `requireNodePrefix` message,
// whose wording lives in `policy/messages/typescript/import-require-node-namespace.json`.
var importRequireNodeNamespaceRequireNodePrefixText = nodeNameMessageOf("requireNodePrefix")

func messageRequireNodePrefix(source string, expected string, bare string, reach nodeNameReach) rule.Message {
	return rule.Message{
		Id: "requireNodePrefix",
		Description: importRequireNodeNamespaceRequireNodePrefixText.Render(map[string]string{
			"source":   source,
			"expected": expected,
			"bare":     bare,
		}, importRequireNodeNamespaceRequireNodePrefixText.endings[reach]),
	}
}

// importRequireNodeNamespaceRequireCorrectAliasText is the rule's `requireCorrectAlias` message,
// whose wording lives in `policy/messages/typescript/import-require-node-namespace.json`.
var importRequireNodeNamespaceRequireCorrectAliasText = policy.MessageOf(
	"nexus/import-require-node-namespace",
	"requireCorrectAlias",
)

func messageRequireCorrectAlias(expected string, actual string, bare string) rule.Message {
	return rule.Message{
		Id: "requireCorrectAlias",
		Description: importRequireNodeNamespaceRequireCorrectAliasText.Render(map[string]string{
			"expected": expected,
			"actual":   actual,
			"bare":     bare,
		}),
	}
}

// ImportRequireNodeNamespace enforces namespace imports with a Node-prefixed alias for Node
// built-ins, in both the bare and "node:" spellings.
//
//	valid:   import * as NodeFileSystem from 'node:fs'
//	valid:   import * as NodeTest from 'node:test'
//	valid:   import * as NodeAssert from 'node:assert/strict'
//	invalid: import fs from 'node:fs'
//	invalid: import { describe } from 'node:test'
//	invalid: import * as fs from 'node:fs'
//	invalid: import * as Reporters from 'node:test/reporters'
//	invalid: import * as NodeFileSystem from 'fs'
//
// By default the rule reads the modules on its list (nodeBuiltins, with three promises subpaths), in
// either spelling, and reports a named or default import with no fix. The everyNodeImport option
// widens it to every Node import, and everything below the examples describes that reading.
//
// Under everyNodeImport, every "node:" specifier is a built-in, so the modules that exist only with
// the prefix and every subpath are held to the same form as `node:fs`. The bare list (nodeBuiltins)
// is consulted only for specifiers without the prefix.
//
// # The fix
//
// Under everyNodeImport, a named import becomes one namespace import, and every use of each name is re-rooted at it:
// `import { describe, test } from 'node:test'` with `describe(...)` in the body becomes
// `import * as NodeTest from 'node:test'` with `NodeTest.describe(...)`. Rewriting the import line
// alone would leave every use unresolved, which typechecks before the fix and fails to compile after
// it, the worst shape a fixer can have; so the uses are part of the one fix, merged so the fix pass
// applies all of it or none.
//
// The uses are found by name, without a checker, and that is sound only because the fix is refused
// wherever a name could mean anything else. It is offered only when:
//
//   - nothing else in the file declares the name, so every identifier spelled like it, outside
//     property names and labels, is a use of the import (no shadowing parameter, local or type
//     parameter to tell apart);
//   - nothing in the file declares the alias, so `NodeTest.describe` cannot land inside a scope where
//     `NodeTest` is something else. The one binding of the alias it accepts is a namespace import of
//     the same module, and then the named import is folded into it and removed, with an
//     `import type * as` lifted to a value import when what is folded carries values;
//   - no name is re-exported (`export { describe }`, `export default describe`), since the fix would
//     have to change what the module exports;
//   - no use is written to, destructured into, or a JSX tag (`<describe />` names an intrinsic
//     element, not the binding);
//   - every imported name is an identifier other than `default`.
//
// A shorthand property `{ describe }` is expanded to `{ describe: NodeTest.describe }`, which keeps
// the object's key. An import whose every specifier is type-only becomes `import type * as`, so a
// file that imported only types does not start loading the module.
//
// A default import is never the namespace: measured on Node v24 across all 58 built-ins, each
// module's `default` is a different object from its namespace, and for some it is callable
// (`node:assert/strict`'s default is the `assert` function), which a namespace never is. So a
// default import gets no fix, with one exception. `import assert from 'node:assert/strict'` is how
// we wrote assertions, and there Node was probed for what each use reads: `assert.equal`
// becomes `NodeAssert.equal`, only when every use is a member read of that shape
// (strictAssertMembers holds the recording of what Node answered).
//
// A wrong alias gets no fix either: renaming it means renaming every reference, the same scope
// question, and the finding names the alias it should have.
//
// Where a file imports one module in more than one declaration, each fix is widened over all of them,
// so only one lands per pass and the next pass folds the others into the namespace it wrote.
//
// Every fix that writes `node:` over a bare name, or folds one spelling into the other, is offered only
// where the bare name is Node's own module and the `node:` name is there too (nodeNameReachOf). Anywhere
// else the import is reported all the same, its message says what to check first, and a note says why
// there is no fix.
var ImportRequireNodeNamespace = rule.Rule[ImportRequireNodeNamespaceOptions]{
	Name: "nexus/import-require-node-namespace",
	// Whether a bare name is Node's own module is asked of the disk and of what the program's files declare,
	// which only the program fingerprint can hold, and it names each file from the project's root.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsOtherFiles,
	ProgramFingerprint: nodeNamespaceFingerprint,
	Run: func(ruleContext rule.Context, options rule.Given[ImportRequireNodeNamespaceOptions]) rule.Listeners {
		everyNodeImport := false
		if settings, hasSettings := options.Read(); hasSettings {
			everyNodeImport = settings.EveryNodeImport
		}
		return rule.Listeners{
			ast.KindImportDeclaration: func(node *ast.Node) {
				declaration := node.AsImportDeclaration()
				// In code that isn't finished, as `from buffer/'`, what is imported can be any expression.
				if declaration == nil || declaration.ModuleSpecifier == nil ||
					!ast.IsStringLiteralLike(declaration.ModuleSpecifier) {
					return
				}

				source := declaration.ModuleSpecifier.Text()
				if !isNodeBuiltin(source, everyNodeImport) {
					return
				}

				bare := bareModuleName(source)
				expected := expectedAlias(source)
				reach := nodeNameReachOf(ruleContext.Program, ruleContext.SourceFile, declaration.ModuleSpecifier)
				if withheld, isWithheld := nodeNameWithheld[reach]; isWithheld {
					ruleContext.Note("no fix: " + withheld)
				}

				namespaceImport, hasNamespaceImport := namespaceImportOf(declaration)
				if !hasNamespaceImport {
					message := messageRequireNamespaceImport(source, expected, bare, reach)
					if !everyNodeImport || reach != nodeNameFound {
						ruleContext.ReportNode(node, message)
						return
					}
					fix, isSafe := namespaceFixOf(ruleContext, node, expected, bare)
					if !isSafe {
						fix, isSafe = strictAssertDefaultFixOf(ruleContext, node, expected, bare)
					}
					if isSafe {
						ruleContext.ReportNodeWithFixes(node, message, fix)
						return
					}
					ruleContext.ReportNode(node, message)
					return
				}

				// The prefix and the alias are independent defects, so a line can carry both and
				// must report both. Returning after the first would hide the second until the
				// first was fixed and the gate run again.
				//
				// Each finding points where the original's does: the prefix at the whole declaration
				// (its `node`), with the repair still confined to the specifier inside it, and the
				// alias at the `* as alias` specifier (its `namespaceSpecifier`) rather than at the
				// name alone.
				if !strings.HasPrefix(source, "node:") {
					message := messageRequireNodePrefix(source, expected, bare, reach)
					if reach == nodeNameFound {
						ruleContext.ReportNodeWithFixes(node, message,
							ruleContext.ReplaceNode(declaration.ModuleSpecifier, "'node:"+bare+"'"))
					} else {
						ruleContext.ReportNode(node, message)
					}
				}

				if alias := namespaceImport.Name(); alias != nil && alias.Text() != expected {
					// No fix: renaming the alias without renaming its references through scope
					// would leave the file uncompilable, the same trap the named-import fix avoids
					// only by refusing every file where a name could mean something else.
					ruleContext.ReportNode(namespaceImport, messageRequireCorrectAlias(expected, alias.Text(), bare))
				}
			},
		}
	},
}

// namespaceImportOf returns the `* as alias` node of a namespace import, and whether the declaration
// is one at all. A declaration with no import clause (a bare side-effect import) is neither.
func namespaceImportOf(declaration *ast.ImportDeclaration) (*ast.Node, bool) {
	if declaration.ImportClause == nil {
		return nil, false
	}
	clause := declaration.ImportClause.AsImportClause()
	if clause == nil || clause.NamedBindings == nil {
		return nil, false
	}
	if clause.NamedBindings.Kind != ast.KindNamespaceImport {
		return nil, false
	}
	return clause.NamedBindings, true
}

// namespaceFixOf builds the fix that turns a named import of a built-in into a namespace import
// under alias and re-roots every use of each name at it, and reports whether the fix is safe to
// offer. ImportRequireNodeNamespace's documentation lists what makes it safe.
func namespaceFixOf(ruleContext rule.Context, node *ast.Node, alias string, bare string) (rule.Fix, bool) {
	declaration := node.AsImportDeclaration()
	// A side-effect import binds nothing to re-root, and a default beside the names would be lost.
	bindings := imports.BindingsOf(node)
	if declaration.ImportClause == nil || bindings.Default != nil || bindings.Namespace != nil {
		return rule.Fix{}, false
	}

	// Type-only when the clause says so, or when every specifier does; `import {}` is neither.
	isTypeOnly := declaration.ImportClause.IsTypeOnly()
	if !isTypeOnly && len(bindings.Named) > 0 {
		isTypeOnly = true
		for _, specifier := range bindings.Named {
			isTypeOnly = isTypeOnly && specifier.IsTypeOnly()
		}
	}

	edits, isAliasFree := namespaceImportEditsOf(ruleContext, node, alias, bare, isTypeOnly)
	if !isAliasFree {
		return rule.Fix{}, false
	}

	for _, specifier := range bindings.Named {
		imported := specifier.PropertyName()
		if imported == nil {
			imported = specifier.Name()
		}
		local := specifier.Name()
		if imported == nil || local == nil || imported.Kind != ast.KindIdentifier || imported.Text() == "default" {
			return rule.Fix{}, false
		}
		member := alias + "." + imported.Text()
		for _, use := range reference.IdentifiersNamed(ruleContext, local.Text()) {
			if use == local {
				continue
			}
			switch shapeOfUse(use) {
			case useUnsafe:
				return rule.Fix{}, false
			case useShorthand:
				// `{ describe }` keeps its key: `{ describe: NodeTest.describe }`.
				edits = append(edits, ruleContext.ReplaceNode(use, use.Text()+": "+member))
			case useReference:
				edits = append(edits, ruleContext.ReplaceNode(use, member))
			}
		}
	}

	fix, isMerged := ruleContext.MergeFixes(edits)
	if !isMerged {
		return rule.Fix{}, false
	}
	return retainSameModuleImports(ruleContext, node, bare, fix), true
}

// strictAssertMembers are the members of `node:assert/strict` that read the same function off the
// module's default export as off its namespace, so `assert.equal` can become `NodeAssert.equal`.
//
// The table is a recording, not an assumption. testdata/import_require_node_namespace/
// strict_assert_probe.json holds what Node itself answered, made by hand with the script beside it
// and never by a test, and TestStrictAssertTablesAgreeWithTheRecording fails for a member here that
// the recording does not show identical (`===`) on the default and the namespace. On Node v24.14.1
// all 22 are.
//
// A direct call `assert(x)` has no member to read, and the default is not the namespace's `ok`: the
// recording shows `defaultIsNamespaceOk` false, the default being a function of its own named
// `strict`. The message Node generates for a failing call also quotes the call's own source, so
// even a call that behaved the same would report differently. A direct call refuses the fix.
var strictAssertMembers = map[string]bool{
	"Assert": true, "AssertionError": true, "CallTracker": true, "deepEqual": true,
	"deepStrictEqual": true, "doesNotMatch": true, "doesNotReject": true, "doesNotThrow": true,
	"equal": true, "fail": true, "ifError": true, "match": true, "notDeepEqual": true,
	"notDeepStrictEqual": true, "notEqual": true, "notStrictEqual": true, "ok": true,
	"partialDeepStrictEqual": true, "rejects": true, "strict": true, "strictEqual": true, "throws": true,
}

// strictAssertDefaultFixOf builds the fix for `import assert from 'node:assert/strict'`, and reports
// whether it is safe to offer. The default is not the namespace, so the binding is not re-rooted as a
// whole: a member read `assert.equal` becomes `NodeAssert.equal`, only because strictAssertMembers
// records that Node gives the same function both ways. Any other use, a direct call `assert(x)`, the
// binding passed as a value, a member not on that list, a member written or deleted, refuses the
// whole fix, as do the guards the named-import fix has.
func strictAssertDefaultFixOf(ruleContext rule.Context, node *ast.Node, alias string, bare string) (rule.Fix, bool) {
	declaration := node.AsImportDeclaration()
	bindings := imports.BindingsOf(node)
	if bare != "assert/strict" || declaration.ImportClause == nil || declaration.ImportClause.IsTypeOnly() ||
		bindings.Default == nil || bindings.Namespace != nil || len(bindings.Named) != 0 {
		return rule.Fix{}, false
	}

	edits, isAliasFree := namespaceImportEditsOf(ruleContext, node, alias, bare, false)
	if !isAliasFree {
		return rule.Fix{}, false
	}

	local := bindings.Default
	for _, use := range reference.IdentifiersNamed(ruleContext, local.Text()) {
		if use == local {
			continue
		}
		if shapeOfUse(use) == useNotAUse {
			continue
		}
		// Every other identifier spelled like the binding must be a read of a recorded member. A
		// direct call, a declaration, a write, a re-export or a shorthand property is not, so each
		// refuses here with any other use.
		parent := use.Parent
		isRecordedMemberRead := parent.Kind == ast.KindPropertyAccessExpression && parent.Expression() == use &&
			strictAssertMembers[parent.Name().Text()] && !type_checking.IsWriteTarget(parent) &&
			parent.Parent.Kind != ast.KindDeleteExpression
		if !isRecordedMemberRead {
			return rule.Fix{}, false
		}
		edits = append(edits, ruleContext.ReplaceNode(use, alias))
	}

	fix, isMerged := ruleContext.MergeFixes(edits)
	if !isMerged {
		return rule.Fix{}, false
	}
	return retainSameModuleImports(ruleContext, node, bare, fix), true
}

// namespaceImportEditsOf writes the import half of a fix: the declaration rewritten as the namespace
// import, or removed when a namespace import of the same module already binds alias. It reports
// false when alias is not free (sameModuleNamespaceOf).
func namespaceImportEditsOf(
	ruleContext rule.Context,
	node *ast.Node,
	alias string,
	bare string,
	isTypeOnly bool,
) ([]rule.Fix, bool) {
	declaration := node.AsImportDeclaration()
	existingNamespace, isAliasFree := sameModuleNamespaceOf(ruleContext, alias, bare)
	if !isAliasFree {
		return nil, false
	}

	edits := []rule.Fix{}
	declarationRange := rule.TokenRange(ruleContext.SourceFile, node)
	if existingNamespace != nil {
		// The namespace is already imported, so this declaration only goes, with its line.
		end := declarationRange.End()
		text := ruleContext.SourceFile.Text()
		if strings.HasPrefix(text[end:], "\r\n") {
			end += 2
		} else if strings.HasPrefix(text[end:], "\n") {
			end++
		}
		edits = append(edits, rule.Fix{Range: core.NewTextRange(declarationRange.Pos(), end), Text: ""})

		// A type-only namespace cannot reach the values this import carries, so it becomes a value
		// import. The module was already loaded at runtime by the import being folded, so nothing
		// starts loading that did not before.
		if existingNamespace.ImportClause().IsTypeOnly() && !isTypeOnly {
			existingSpecifier := existingNamespace.ModuleSpecifier()
			edits = append(edits, rule.Fix{
				Range: core.NewTextRange(
					rule.TokenRange(ruleContext.SourceFile, existingNamespace).Pos(),
					existingSpecifier.End(),
				),
				Text: "import * as " + alias + " from " + ruleContext.NodeText(existingSpecifier),
			})
		}
	} else {
		// The specifier keeps its spelling when it has the prefix, and gains it when it lacks it, so
		// a bare `'fs'` is repaired by the same fix rather than waiting for the prefix arm.
		specifierText := ruleContext.NodeText(declaration.ModuleSpecifier)
		if !strings.HasPrefix(declaration.ModuleSpecifier.Text(), "node:") {
			specifierText = "'node:" + bare + "'"
		}
		typeKeyword := ""
		if isTypeOnly {
			typeKeyword = "type "
		}
		edits = append(edits, rule.Fix{
			Range: core.NewTextRange(declarationRange.Pos(), declaration.ModuleSpecifier.End()),
			Text:  "import " + typeKeyword + "* as " + alias + " from " + specifierText,
		})
	}
	return edits, true
}

// sameModuleNamespaceOf answers whether alias is free for the fix to re-root uses at. It returns the
// namespace import of the same module that already binds alias, or nil when nothing in the file is
// spelled like alias at all.
//
// Any other declaration of alias refuses, wherever it is, since a use rewritten into its scope would
// read it. A namespace import by the bare name is of the same module only where that name is Node's own.
func sameModuleNamespaceOf(ruleContext rule.Context, alias string, bare string) (*ast.Node, bool) {
	occurrences := reference.IdentifiersNamed(ruleContext, alias)
	var existingNamespace *ast.Node
	for _, occurrence := range occurrences {
		if occurrence.Parent.Kind == ast.KindNamespaceImport {
			importDeclaration := occurrence.Parent.Parent.Parent
			isSameModule := importDeclaration.Kind == ast.KindImportDeclaration &&
				importDeclaration.Parent.Kind == ast.KindSourceFile &&
				ast.IsStringLiteral(importDeclaration.ModuleSpecifier()) &&
				bareModuleName(importDeclaration.ModuleSpecifier().Text()) == bare &&
				nodeNameReachOf(ruleContext.Program, ruleContext.SourceFile,
					importDeclaration.ModuleSpecifier()) == nodeNameFound
			if existingNamespace == nil && isSameModule {
				existingNamespace = importDeclaration
				continue
			}
			return nil, false
		}
		if ast.IsDeclarationName(occurrence) || occurrence.Parent.Kind == ast.KindImportSpecifier ||
			occurrence.Parent.Kind == ast.KindExportSpecifier {
			return nil, false
		}
	}
	// A use of alias with no binding in the file reads a global, which the new import would shadow.
	if existingNamespace == nil && len(occurrences) > 0 {
		return nil, false
	}
	return existingNamespace, true
}

// shapeOfUse decides what one identifier spelled like an imported name is to the fix.
func shapeOfUse(use *ast.Node) useShape {
	leave := func() useShape { return useNotAUse }
	refuse := func() useShape { return useUnsafe }

	parent := use.Parent
	switch parent.Kind {
	case ast.KindPropertyAccessExpression, ast.KindPropertyDeclaration, ast.KindPropertySignature,
		ast.KindMethodDeclaration, ast.KindMethodSignature, ast.KindGetAccessor, ast.KindSetAccessor,
		ast.KindEnumMember, ast.KindPropertyAssignment:
		if parent.Name() == use {
			return leave()
		}
	case ast.KindQualifiedName:
		if parent.AsQualifiedName().Right == use {
			return leave()
		}
	case ast.KindImportType:
		if parent.AsImportTypeNode().Qualifier == use {
			return leave()
		}
	case ast.KindJsxAttribute, ast.KindJsxNamespacedName, ast.KindMetaProperty, ast.KindNamedTupleMember,
		ast.KindImportAttribute, ast.KindLabeledStatement, ast.KindBreakStatement, ast.KindContinueStatement:
		return leave()
	case ast.KindBindingElement:
		if parent.PropertyName() == use {
			return leave()
		}
	case ast.KindImportSpecifier:
		if parent.PropertyName() == use {
			return leave()
		}
		return refuse()
	case ast.KindExportSpecifier:
		// `export { describe } from 'elsewhere'` names another module's export, not this binding.
		if exportDeclaration := parent.Parent.Parent; exportDeclaration.Kind == ast.KindExportDeclaration &&
			exportDeclaration.AsExportDeclaration().ModuleSpecifier != nil {
			return leave()
		}
		localSide := parent.PropertyName()
		if localSide == nil {
			localSide = parent.Name()
		}
		if localSide == use {
			return refuse()
		}
		return leave()
	case ast.KindExportAssignment, ast.KindTypePredicate:
		return refuse()
	case ast.KindShorthandPropertyAssignment:
		if parent.AsShorthandPropertyAssignment().ObjectAssignmentInitializer != nil || ast.IsAssignmentTarget(use) {
			return refuse()
		}
		return useShorthand
	}
	if ast.IsJsxTagName(use) || ast.IsDeclarationName(use) || type_checking.IsWriteTarget(use) {
		return refuse()
	}
	return useReference
}

// retainSameModuleImports widens fix over every top-level import of the same module, so that two
// declarations of one module never both land in one pass. Each would write its own namespace import
// and the file would bind the alias twice; widened, the fix pass applies one, and on the next pass
// the other finds the namespace bound and folds into it.
func retainSameModuleImports(ruleContext rule.Context, node *ast.Node, bare string, fix rule.Fix) rule.Fix {
	retained := rule.TokenRange(ruleContext.SourceFile, node)
	hasSibling := false
	for _, statement := range ruleContext.SourceFile.Statements.Nodes {
		if statement == node || statement.Kind != ast.KindImportDeclaration ||
			!ast.IsStringLiteral(statement.ModuleSpecifier()) ||
			bareModuleName(statement.ModuleSpecifier().Text()) != bare {
			continue
		}
		hasSibling = true
		statementRange := rule.TokenRange(ruleContext.SourceFile, statement)
		retained = core.NewTextRange(
			min(retained.Pos(), statementRange.Pos()),
			max(retained.End(), statementRange.End()),
		)
	}
	if !hasSibling {
		return fix
	}
	return ruleContext.RetainRange(retained, fix)
}
