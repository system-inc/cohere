package nexus

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// nodeNameReach is where the name an import gives a Node built-in leads, spelled as the options of the messages' phrase
// that says so.
type nodeNameReach string

const (
	// nodeNameFound leads to Node's own module, and its `node:` name leads there too.
	nodeNameFound nodeNameReach = "found"
	// nodeNameAnother leads to a file, by the name written or the `node:` one: the project's own through `paths`, or a
	// package's.
	nodeNameAnother nodeNameReach = "another"
	// nodeNameMissing is declared by types that don't declare the `node:` name, as @types/node once didn't.
	nodeNameMissing nodeNameReach = "missing"
	// nodeNameUnread can't be asked about.
	nodeNameUnread nodeNameReach = "unread"
)

// nodeNameWithheld is why an import gets no fix, by where its name leads.
var nodeNameWithheld = map[nodeNameReach]string{
	nodeNameAnother: "a file answers to the name, so it may not be Node's own module",
	nodeNameMissing: "the types that declare the name don't declare it with `node:`",
	nodeNameUnread:  "where the name leads can't be read",
}

// nodeNameMessage is a message that tells an import to take the `node:` name, with how it ends.
type nodeNameMessage struct {
	policy.MessageHandle

	endings map[nodeNameReach]policy.MessageOption
}

func nodeNameMessageOf(id string) nodeNameMessage {
	message := nodeNameMessage{
		MessageHandle: policy.MessageOf("nexus/import-require-node-namespace", id),
		endings:       map[nodeNameReach]policy.MessageOption{},
	}
	for _, reach := range []nodeNameReach{nodeNameFound, nodeNameAnother, nodeNameMissing, nodeNameUnread} {
		message.endings[reach] = message.Option("reach", string(reach))
	}
	return message
}

// nodeNameReachOf is where specifier leads, a built-in's name an import in file gives. One already written with `node:`
// is Node's by its prefix.
//
// TypeScript takes a module declared by name before any file, so where Node's types are installed it reads them for
// `buffer` whatever `paths` or a package supplies, and no type error would show an import moved from that file to
// Node's module. So the file is asked for itself, and any file refuses, a package another dependency brought in too.
// With nothing declared and no file, as in JavaScript without Node's types, both names are Node's when the code runs.
func nodeNameReachOf(program rule.Program, file *ast.SourceFile, specifier *ast.Node) nodeNameReach {
	name := specifier.Text()
	if strings.HasPrefix(name, "node:") {
		return nodeNameFound
	}
	// The compiler doesn't list an import inside a `declare module` that augments another, so the fingerprint can't
	// hold what is said of one.
	if program == nil || !slices.Contains(file.Imports(), specifier) {
		return nodeNameUnread
	}
	for _, asked := range []string{name, "node:" + name} {
		if program.ResolveModuleNameInPlaceOf(file, specifier, asked).IsResolved() {
			return nodeNameAnother
		}
	}
	declared := ambientModuleNames(program)
	if declared[name] && !declared["node:"+name] {
		return nodeNameMissing
	}
	return nodeNameFound
}

// nodeNamespaceFingerprint is nexus/import-require-node-namespace's program fingerprint: each import of a built-in by
// its bare name that gets no fix and why, by its file and its place among the file's. That is all a verdict reads
// outside its file, so installing a package of the name, mapping it or losing Node's types judges the import again, and
// a project whose every import can be rewritten holds one hash whatever it imports. It reads the built-ins
// everyNodeImport does whether or not the option is on, which only adds to what it holds.
func nodeNamespaceFingerprint(
	program rule.Program,
	_ rule.Given[ImportRequireNodeNamespaceOptions],
) [sha256.Size]byte {
	withheld := []string{}
	for _, file := range program.SourceFiles() {
		for place, specifier := range file.Imports() {
			if specifier.Parent.Kind != ast.KindImportDeclaration || !isNodeBuiltin(specifier.Text(), true) {
				continue
			}
			if reach := nodeNameReachOf(program, file, specifier); reach != nodeNameFound {
				withheld = append(withheld, fmt.Sprintf("%s\x00%d\x00%s",
					rule.FingerprintPath(program, file.FileName().AsString()), place, reach))
			}
		}
	}
	slices.Sort(withheld)
	return sha256.Sum256([]byte(strings.Join(withheld, "\n")))
}
