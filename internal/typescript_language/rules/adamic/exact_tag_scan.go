package adamic

import (
	"crypto/sha256"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// exactMarkerName is the ExactType marker's declared name (type_checking.ExactMarker).
var exactMarkerName = type_checking.ExactMarker.Name

// exactContractScans holds whether one program holds an `@exact` tag or an ExactType marker. Every file's walk asks,
// and the scan reads every file the program holds, so it is made once per program.
var exactContractScans struct {
	sync.Mutex
	program rule.ProgramIdentity
	held    bool
	made    bool
}

/*
 * programHoldsExactContract is whether the program may hold the exact contract at all: a file outside declaration
 * files, whose tags exactTagsOf never reads, may hold an `@exact` tag (textMayHoldExactTag), or any file, declaration
 * files included, declares an alias named ExactType (exactMarkerHomeDeclared). adamic/single-spread checks the
 * contract only in a program that does: in one that doesn't, no call, name, chain or slot can reach a declaration held
 * exact, and no tag or marker can be misplaced, so every check would find nothing. The slot judgment walks every site
 * the flow walker finds, most of what the contract costs (#tyf8b6f).
 *
 * The gate and the trust have to share one switch, or a held value would be trusted with every check off. A marker
 * grants trust only by resolving, through the checker, to an alias named ExactType that some file of the program
 * declares, so the gate looks for that declaration by the name the checker reads, never for the text a file spells
 * it with: a marker renamed in a declaration file's re-export, or spelled with a unicode escape, still opens it.
 *
 * It decides no verdict: a finding needs a tagged or marked declaration in its file's import closure, which the
 * program then holds. So the gate saves work and never changes what is reported, and exactContractFingerprint keys the
 * cache on it only because reading every file is a read beyond the closure.
 */
func programHoldsExactContract(program rule.Program) bool {
	cache := &exactContractScans
	cache.Lock()
	defer cache.Unlock()
	if cache.made && cache.program == program.Identity() {
		return cache.held
	}
	held := false
	for _, sourceFile := range program.SourceFiles() {
		if (!sourceFile.IsDeclarationFile && textMayHoldExactTag(sourceFile.Text())) ||
			exactMarkerHomeDeclared(sourceFile.Statements.Nodes) {
			held = true
			break
		}
	}
	cache.program, cache.held, cache.made = program.Identity(), held, true
	return held
}

/*
 * textMayHoldExactTag is whether a file's text has `@exact` where the JSDoc parser could read it as the tag: inside a
 * `/**` comment not yet closed, after whitespace or an asterisk, as a tag starts at a line's beginning or after a
 * space, and followed by no character that would make the name longer. It reads text, not the parsed comments, so it
 * stays a superset, a `/**` inside a string included, and leaves out what can't be the tag: ahra's `'@exact'` import
 * alias and a backticked mention in a comment.
 */
func textMayHoldExactTag(text string) bool {
	written := "@" + exactTag
	for offset := 0; ; {
		found := strings.Index(text[offset:], written)
		if found < 0 {
			return false
		}
		start := offset + found
		end := start + len(written)
		offset = end
		if start > 0 && !strings.ContainsRune(" \t\r\n*", rune(text[start-1])) {
			continue
		}
		if end < len(text) && isIdentifierPartByte(text[end]) {
			continue
		}
		if strings.LastIndex(text[:start], "/**") > strings.LastIndex(text[:start], "*/") {
			return true
		}
	}
}

// exactMarkerHomeDeclared is whether statements declare a type alias named ExactType, by the name the checker reads
// with any escape decoded, at their top level or in a namespace or `declare module` block among them, the only places
// the marker's home, which is exported, can be.
func exactMarkerHomeDeclared(statements []*ast.Node) bool {
	for _, statement := range statements {
		switch statement.Kind {
		case ast.KindTypeAliasDeclaration:
			if name := statement.Name(); name != nil && name.Text() == exactMarkerName {
				return true
			}
		case ast.KindModuleDeclaration:
			body := statement.Body()
			for body != nil && body.Kind == ast.KindModuleDeclaration {
				body = body.Body()
			}
			if body != nil && body.Kind == ast.KindModuleBlock &&
				exactMarkerHomeDeclared(body.AsModuleBlock().Statements.Nodes) {
				return true
			}
		}
	}
	return false
}

// isIdentifierPartByte is an ASCII letter, digit, `_` or `$`, which would continue a tag's name. Any other byte, one
// of a multibyte character included, ends it, which keeps textMayHoldExactTag a superset.
func isIdentifierPartByte(character byte) bool {
	return character == '_' || character == '$' || ('0' <= character && character <= '9') ||
		('a' <= character && character <= 'z') || ('A' <= character && character <= 'Z')
}

// exactContractFingerprint is adamic/single-spread's ProgramFingerprint, what it reads beyond a file's import closure:
// whether the program holds an `@exact` tag or an ExactType marker (programHoldsExactContract), and where it does,
// every file that may declare a holder (exactHolderFingerprint), whose names the holder set reads (exact_holders.go).
func exactContractFingerprint(program rule.Program, options rule.Given[rule.NoOptions]) [sha256.Size]byte {
	if programHoldsExactContract(program) {
		holders := exactHolderFingerprint(program)
		return sha256.Sum256(append([]byte("an @exact tag or an ExactType marker\x00"), holders[:]...))
	}
	return sha256.Sum256([]byte("no @exact tag and no ExactType marker"))
}
