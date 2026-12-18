package adamic

import (
	"crypto/sha256"
	"strings"
	"sync"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// exactTagScans holds whether one program holds an `@exact` tag. Every file's walk asks, and the scan reads every
// file the program holds, so it is made once per program.
var exactTagScans struct {
	sync.Mutex
	program rule.ProgramIdentity
	held    bool
	made    bool
}

/*
 * programHoldsExactTag is whether any file the program holds, outside declaration files, whose tags exactTagsOf never
 * reads, may hold an `@exact` tag (textMayHoldExactTag). adamic/single-spread checks the contract only in a program
 * that does: in one that doesn't, no call, name, chain or slot can reach a tagged declaration, and no tag can name an
 * unknown parameter, so every check would find nothing. The slot judgment walks every site the flow walker finds, most
 * of what the contract costs (#tyf8b6f).
 *
 * It decides no verdict: a finding needs a tagged declaration in its file's import closure, which the program then
 * holds. So the gate saves work and never changes what is reported, and exactTagFingerprint keys the cache on it
 * only because reading every file is a read beyond the closure.
 */
func programHoldsExactTag(program rule.Program) bool {
	cache := &exactTagScans
	cache.Lock()
	defer cache.Unlock()
	if cache.made && cache.program == program.Identity() {
		return cache.held
	}
	held := false
	for _, sourceFile := range program.SourceFiles() {
		if !sourceFile.IsDeclarationFile && textMayHoldExactTag(sourceFile.Text()) {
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

// isIdentifierPartByte is an ASCII letter, digit, `_` or `$`, which would continue a tag's name. Any other byte, one
// of a multibyte character included, ends it, which keeps textMayHoldExactTag a superset.
func isIdentifierPartByte(character byte) bool {
	return character == '_' || character == '$' || ('0' <= character && character <= '9') ||
		('a' <= character && character <= 'z') || ('A' <= character && character <= 'Z')
}

// exactTagFingerprint is adamic/single-spread's ProgramFingerprint: whether the program holds an `@exact` tag
// (programHoldsExactTag), the one thing it reads beyond a file's import closure.
func exactTagFingerprint(program rule.Program, options rule.Given[rule.NoOptions]) [sha256.Size]byte {
	if programHoldsExactTag(program) {
		return sha256.Sum256([]byte("an @exact tag"))
	}
	return sha256.Sum256([]byte("no @exact tag"))
}
