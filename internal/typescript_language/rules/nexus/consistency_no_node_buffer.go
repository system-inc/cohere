package nexus

import (
	"crypto/sha256"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

// byteEncodingModule is where nexus converts bytes, the module the rule sends a file to and requires.
const byteEncodingModule = "@nexus/source/encoding/ByteEncoding"

// byteEncodingOwner is nexus's encoding folder, matched as a path substring. ByteEncoding converts through
// `Buffer` where it must, so the folder is exempt, the way nexus's own source is from import-no-node-builtin.
const byteEncodingOwner = "/source/encoding/"

// nodeBufferName is the name Node declares its byte type and its constructor under, and the package that declares
// them is nodeBufferPackage.
const (
	nodeBufferName    = "Buffer"
	nodeBufferPackage = "@types/node"
)

// consistencyNoNodeBufferNoCallPrefix opens the note of a finding nexus has no call for, so the census lists the gaps.
const consistencyNoNodeBufferNoCallPrefix = "no nexus call: "

// consistencyNoNodeBufferTexts are the rule's messages by id, whose wording lives in
// `policy/messages/typescript/consistency-no-node-buffer.json`.
var consistencyNoNodeBufferTexts = func() map[string]policy.MessageHandle {
	texts := map[string]policy.MessageHandle{}
	for _, id := range []string{
		"importedBuffer",
		"typeReference",
		"valueReference",
		"fromUtf8",
		"fromBase64",
		"fromBase64Url",
		"fromHex",
		"fromLatin1",
		"fromBytes",
		"allocate",
		"concatenate",
		"byteLength",
		"isBuffer",
		"compare",
		"noNexusCall",
	} {
		texts[id] = policy.MessageOf("nexus/consistency-no-node-buffer", id)
	}
	return texts
}()

// consistencyNoNodeBufferFromEncodings are the encodings `Buffer.from(text, encoding)` takes that a nexus call
// decodes, by the message that names the call. `ascii` encodes as `latin1` does, by Node's own documentation.
var consistencyNoNodeBufferFromEncodings = map[string]string{
	"utf8":      "fromUtf8",
	"utf-8":     "fromUtf8",
	"base64":    "fromBase64",
	"base64url": "fromBase64Url",
	"hex":       "fromHex",
	"latin1":    "fromLatin1",
	"binary":    "fromLatin1",
	"ascii":     "fromLatin1",
}

// consistencyNoNodeBufferMembers are the members of `Buffer` other than `from` that a nexus call or a plain
// `Uint8Array` replaces, by the message that names it.
var consistencyNoNodeBufferMembers = map[string]string{
	"alloc":           "allocate",
	"allocUnsafe":     "allocate",
	"allocUnsafeSlow": "allocate",
	"concat":          "concatenate",
	"byteLength":      "byteLength",
	"isBuffer":        "isBuffer",
	"compare":         "compare",
}

// consistencyNoNodeBufferFinding is what the rule says about one reference: the message that names its
// replacement, and the label it is counted under, the member and the form it was used in.
type consistencyNoNodeBufferFinding struct {
	Id    string
	Label string
}

// ConsistencyNoNodeBuffer reports Node's `Buffer` in a project whose nexus has its byte encodings. `Buffer` is a
// `Uint8Array` subclass that exists only in Node, not in a browser, on Workers or in Adamic, and its
// `toString(encoding)` hides the encoding in a string argument. Bytes are a plain `Uint8Array`, and each
// conversion is a named call in `@nexus/source/encoding/ByteEncoding`.
//
//	invalid: const bytes = Buffer.from(text, 'base64');
//	invalid: import { Buffer } from 'node:buffer';
//	invalid: function hash(input: Buffer): string
//	valid:   const bytes = base64ToBytes(text);
//	valid:   function hash(input: Uint8Array): string
//
// # By symbol
//
// A reference is Node's `Buffer` when the checker resolves it, through an import's alias, to the symbol
// `@types/node` declares by that name: the global, and the same symbol `node:buffer` and `buffer` export. So a
// global use, a named import, a renamed import's every use, `NodeBufferModule.Buffer` and `globalThis.Buffer`
// are all reported, and a local `class Buffer` or `type Buffer`, a property named `Buffer` on another object,
// `ArrayBuffer`, `SharedArrayBuffer`, a polyfill package's `Buffer`, and the word in a string or a comment are
// not. The rule is one rule by symbol, not by specifier: `node:buffer` also exports `Blob`, `File` and
// `constants`, which aren't `Buffer`, and the import of the module as a whole is import-no-node-builtin's.
//
// An import is reported once, on its specifier, and each use on its own. A use names its replacement where one
// exists: `Buffer.from` by its argument (text by its encoding, bytes, an array or an `ArrayBuffer` by
// `new Uint8Array`), `new Buffer` the same way, `alloc`, `concat`, `byteLength`, `isBuffer` and `compare` by
// theirs, and a type reference or `instanceof Buffer` by `Uint8Array`. Any other member, an encoding no nexus
// call decodes, and a `from` whose argument may be text or bytes say nexus has no call for it yet, and are
// counted under a note by member, so a census lists the gaps.
//
// # Which programs
//
// Only a program that has nexus's byte encodings: one whose `paths` map `@nexus/source/encoding/ByteEncoding`
// to a file in the program, read as import-no-node-builtin reads nexus's File. A project without it has
// nothing to use instead, and isn't judged. That read is of the program, so the files the module's name maps
// to are the rule's program fingerprint: the run after a project gains the module judges every file again.
// Nexus's own encoding folder is exempt, since ByteEncoding converts through `Buffer` where it must.
//
// # Known limit
//
// The rule reads names, so a value whose type is a `Buffer` with no `Buffer` written anywhere, as
// `readFileSync(path)` answers one, isn't reported, nor is its `.toString('base64')` or its `.equals(other)`.
//
// # No fix
//
// Which call a site needs is a person's read of its encoding, and nexus's decoders are stricter than `Buffer`'s:
// `base64ToBytes` and `hexToBytes` throw on input `Buffer` would skip, so a rewrite could turn a quiet partial
// read into a throw. The finding names the call and the author makes it.
var ConsistencyNoNodeBuffer = rule.Rule[rule.NoOptions]{
	Name: "nexus/consistency-no-node-buffer",

	// A reference is Node's `Buffer` by the symbol it resolves to, and `from` reads its argument's type.
	NeedsTypeChecker: true,

	// Whether the program has the byte encodings is where its `paths` map the name, a compiler option, and
	// whether a file sits there, a read of the program's other files.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
	ProgramFingerprint: consistencyNoNodeBufferFingerprint,
	TypeReach:          rule.TypeReachShapes,

	// Nexus's encoding folder is declined, so is a file that never writes `Buffer`, and every file of a
	// program without the byte encodings.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil || ruleContext.SourceFile == nil {
			return nil
		}
		// From the project root, so a checkout under a folder named like the owner's judges every file (#cqzwpnc).
		if strings.Contains(ruleContext.FilePathFromRoot(), byteEncodingOwner) {
			return nil
		}
		// Every reference is written `Buffer` somewhere in the file, a renamed import's included, so a file
		// without the word has none, and most files are declined before the program is read.
		if !strings.Contains(ruleContext.SourceFile.Text(), nodeBufferName) {
			return nil
		}
		if !mapped_module.ProgramHas(ruleContext.Program, byteEncodingModule) {
			return nil
		}
		names := consistencyNoNodeBufferLocalNames(ruleContext.SourceFile)
		return rule.Listeners{
			ast.KindIdentifier: func(node *ast.Node) {
				if !names[node.Text()] {
					return
				}
				consistencyNoNodeBufferCheck(ruleContext, node)
			},
		}
	},
}

// consistencyNoNodeBufferFingerprint is the rule's program fingerprint: the path of each file the byte encodings'
// name maps to.
func consistencyNoNodeBufferFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	return mapped_module.FilesFingerprint(program, []string{byteEncodingModule})
}

// consistencyNoNodeBufferLocalNames are the names a reference to `Buffer` can be written by in a file: `Buffer`,
// and the local name of each import that renames it, `import { Buffer as NodeBuffer }`. A name here is only a
// candidate, and the checker decides.
func consistencyNoNodeBufferLocalNames(sourceFile *ast.SourceFile) map[string]bool {
	names := map[string]bool{nodeBufferName: true}
	for _, statement := range sourceFile.Statements.Nodes {
		for _, specifier := range imports.BindingsOf(statement).Named {
			imported := specifier.AsImportSpecifier().PropertyName
			if imported != nil && imported.Text() == nodeBufferName && specifier.Name() != nil {
				names[specifier.Name().Text()] = true
			}
		}
	}
	return names
}

// consistencyNoNodeBufferCheck reports an identifier that resolves to Node's `Buffer`, naming what replaces it.
func consistencyNoNodeBufferCheck(ruleContext rule.Context, identifier *ast.Node) {
	parent := identifier.Parent
	anchor := identifier
	if parent != nil && (parent.Kind == ast.KindImportSpecifier || parent.Kind == ast.KindExportSpecifier) {
		// A specifier is reported once, by the name it binds or re-exports, so a renamed import's two names are one
		// finding.
		if identifier != consistencyNoNodeBufferSpecifierName(parent) {
			return
		}
		anchor = parent
	}
	if !consistencyNoNodeBufferIsNodeBuffer(ruleContext, identifier) {
		return
	}
	finding := consistencyNoNodeBufferFindingFor(ruleContext, identifier)
	if anchor != identifier {
		finding = consistencyNoNodeBufferFinding{Id: "importedBuffer", Label: "import"}
	}
	ruleContext.Note(finding.Label)
	values := map[string]string{}
	if finding.Id == "noNexusCall" {
		values["member"] = strings.TrimPrefix(finding.Label, consistencyNoNodeBufferNoCallPrefix)
	}
	ruleContext.ReportNode(anchor, rule.Message{
		Id:          finding.Id,
		Description: consistencyNoNodeBufferTexts[finding.Id].Render(values),
	})
}

// consistencyNoNodeBufferSpecifierName is the identifier of a specifier the checker resolves to what it imports
// or exports: an import's local name, and an export's name in the module it re-exports from.
func consistencyNoNodeBufferSpecifierName(specifier *ast.Node) *ast.Node {
	if specifier.Kind == ast.KindExportSpecifier {
		if propertyName := specifier.AsExportSpecifier().PropertyName; propertyName != nil {
			return propertyName
		}
	}
	return specifier.Name()
}

// consistencyNoNodeBufferIsNodeBuffer says whether an identifier resolves, through an import's alias when it is
// one, to the `Buffer` `@types/node` declares.
func consistencyNoNodeBufferIsNodeBuffer(ruleContext rule.Context, identifier *ast.Node) bool {
	symbol := ruleContext.TypeChecker.GetSymbolAtLocation(identifier)
	if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = checker.SkipAlias(symbol, ruleContext.TypeChecker)
	}
	return symbol != nil && symbol.Name() == nodeBufferName &&
		rule.IsDeclaredInPackage(ruleContext.Program, symbol, nodeBufferPackage)
}

// consistencyNoNodeBufferFindingFor is what replaces a reference to `Buffer`, read from where it sits.
func consistencyNoNodeBufferFindingFor(ruleContext rule.Context, identifier *ast.Node) consistencyNoNodeBufferFinding {
	// `globalThis.Buffer` and `NodeBufferModule.Buffer` are a reference as a whole, in a value or in a type.
	reference := identifier
	if parent := identifier.Parent; parent != nil &&
		(parent.Kind == ast.KindPropertyAccessExpression && parent.Name() == identifier ||
			parent.Kind == ast.KindQualifiedName && parent.AsQualifiedName().Right == identifier) {
		reference = parent
	}
	if ast.IsPartOfTypeNode(reference) {
		return consistencyNoNodeBufferFinding{Id: "typeReference", Label: "type"}
	}
	parent := reference.Parent
	switch {
	case parent == nil:
	case ast.IsInstanceOfExpression(parent) && parent.AsBinaryExpression().Right == reference:
		return consistencyNoNodeBufferFinding{Id: "typeReference", Label: "instanceof"}
	case parent.Kind == ast.KindNewExpression && parent.AsNewExpression().Expression == reference:
		var arguments []*ast.Node
		if parent.AsNewExpression().Arguments != nil {
			arguments = parent.AsNewExpression().Arguments.Nodes
		}
		return consistencyNoNodeBufferFrom(ruleContext, "new Buffer", arguments)
	case parent.Kind == ast.KindPropertyAccessExpression && parent.AsPropertyAccessExpression().Expression == reference:
		member := parent.Name().Text()
		var arguments []*ast.Node
		if call := parent.Parent; call != nil && call.Kind == ast.KindCallExpression &&
			call.AsCallExpression().Expression == parent && call.AsCallExpression().Arguments != nil {
			arguments = call.AsCallExpression().Arguments.Nodes
		}
		if member == "from" && arguments != nil {
			return consistencyNoNodeBufferFrom(ruleContext, "Buffer.from", arguments)
		}
		if id, found := consistencyNoNodeBufferMembers[member]; found {
			return consistencyNoNodeBufferFinding{Id: id, Label: "Buffer." + member}
		}
		return consistencyNoNodeBufferFinding{
			Id:    "noNexusCall",
			Label: consistencyNoNodeBufferNoCallPrefix + "Buffer." + member,
		}
	}
	return consistencyNoNodeBufferFinding{Id: "valueReference", Label: "value"}
}

// consistencyNoNodeBufferFrom is what replaces `Buffer.from(...)` or `new Buffer(...)`, read from its arguments'
// types: text by its encoding, a size by `new Uint8Array(size)`, and bytes, an array or an `ArrayBuffer` by
// `new Uint8Array(...)`. callee is how the call was written, for the label.
func consistencyNoNodeBufferFrom(
	ruleContext rule.Context,
	callee string,
	arguments []*ast.Node,
) consistencyNoNodeBufferFinding {
	noCall := func(form string) consistencyNoNodeBufferFinding {
		return consistencyNoNodeBufferFinding{
			Id:    "noNexusCall",
			Label: consistencyNoNodeBufferNoCallPrefix + callee + form,
		}
	}
	if len(arguments) == 0 {
		return noCall("()")
	}
	switch consistencyNoNodeBufferArgumentKind(ruleContext, arguments[0]) {
	case "Text":
		if len(arguments) < 2 {
			return consistencyNoNodeBufferFinding{Id: "fromUtf8", Label: callee + "(text)"}
		}
		encoding, isLiteral := consistencyNoNodeBufferStringLiteral(ruleContext, arguments[1])
		if !isLiteral {
			return noCall("(text, encoding)")
		}
		encoding = strings.ToLower(encoding)
		if id, found := consistencyNoNodeBufferFromEncodings[encoding]; found {
			return consistencyNoNodeBufferFinding{Id: id, Label: callee + "(text, '" + encoding + "')"}
		}
		return noCall("(text, '" + encoding + "')")
	case "Size":
		return consistencyNoNodeBufferFinding{Id: "allocate", Label: callee + "(size)"}
	case "Bytes":
		return consistencyNoNodeBufferFinding{Id: "fromBytes", Label: callee + "(bytes)"}
	}
	return noCall("(value)")
}

// consistencyNoNodeBufferArgumentKind reads what `from`'s first argument is from its type: "Text" when every
// part is a string, "Size" when every part is a number, "Bytes" when no part is either and the type is known,
// and "" when it may be any of them.
func consistencyNoNodeBufferArgumentKind(ruleContext rule.Context, argument *ast.Node) string {
	argumentType := ruleContext.TypeChecker.GetTypeAtLocation(argument)
	if argumentType == nil || type_checking.IsTypeFlagSet(argumentType, checker.TypeFlagsAny|checker.TypeFlagsUnknown) {
		return ""
	}
	texts, sizes, others := 0, 0, 0
	for part := range type_checking.UnionTypePartsSequence(argumentType) {
		switch {
		case type_checking.IsTypeFlagSet(part, checker.TypeFlagsStringLike):
			texts++
		case type_checking.IsTypeFlagSet(part, checker.TypeFlagsNumberLike):
			sizes++
		case type_checking.IsTypeFlagSet(part, checker.TypeFlagsAny|checker.TypeFlagsUnknown):
			return ""
		default:
			others++
		}
	}
	switch {
	case texts > 0 && sizes == 0 && others == 0:
		return "Text"
	case sizes > 0 && texts == 0 && others == 0:
		return "Size"
	case others > 0 && texts == 0 && sizes == 0:
		return "Bytes"
	}
	return ""
}

// consistencyNoNodeBufferStringLiteral is an argument's value when its type is one string literal, as a literal
// written there or a constant holding one is.
func consistencyNoNodeBufferStringLiteral(ruleContext rule.Context, argument *ast.Node) (string, bool) {
	unwrapped := ast.SkipParentheses(argument)
	switch unwrapped.Kind {
	case ast.KindStringLiteral, ast.KindNoSubstitutionTemplateLiteral:
		return unwrapped.Text(), true
	}
	argumentType := ruleContext.TypeChecker.GetTypeAtLocation(unwrapped)
	if argumentType == nil || type_checking.IsUnionType(argumentType) ||
		!type_checking.IsTypeFlagSet(argumentType, checker.TypeFlagsStringLiteral) {
		return "", false
	}
	text, isString := argumentType.AsLiteralType().Value().(string)
	return text, isString
}
