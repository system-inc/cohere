package nexus

import (
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

// pathAliasReach is where the alias suggested for a relative import leads, spelled as the options of the messages'
// phrase that says so.
type pathAliasReach string

const (
	// pathAliasFound leads to the file the import does.
	pathAliasFound pathAliasReach = "found"
	// pathAliasElsewhere leads somewhere else or nowhere: no pattern of the tsconfig's `paths` matches it, or the one
	// that does maps it to another path.
	pathAliasElsewhere pathAliasReach = "elsewhere"
	// pathAliasRootDirs leads to the path the import names, where `rootDirs` may have sent the import to another.
	pathAliasRootDirs pathAliasReach = "rootDirs"
	// pathAliasDeclared is the name of a module declared by name, which TypeScript takes before any file.
	pathAliasDeclared pathAliasReach = "declared"
	// pathAliasUnread can't be asked about, with no program.
	pathAliasUnread pathAliasReach = "unread"
)

// pathAliasWithheld is why an import gets no fix, by where its alias leads.
var pathAliasWithheld = map[pathAliasReach]string{
	pathAliasElsewhere: "the tsconfig's `paths` don't lead the alias to the path the import names",
	pathAliasRootDirs:  "the tsconfig's `rootDirs` may lead the import to another file than the alias",
	pathAliasDeclared:  "a `declare module` answers to the alias",
	pathAliasUnread:    "no program to read the tsconfig's `paths` from",
}

// pathAliasMessage is a message that suggests an alias, with how it ends.
type pathAliasMessage struct {
	policy.MessageHandle

	endings map[pathAliasReach]policy.MessageOption
}

func pathAliasMessageOf(id string) pathAliasMessage {
	message := pathAliasMessage{
		MessageHandle: policy.MessageOf("nexus/import-require-path-alias", id),
		endings:       map[pathAliasReach]policy.MessageOption{},
	}
	for _, reach := range []pathAliasReach{
		pathAliasFound,
		pathAliasElsewhere,
		pathAliasRootDirs,
		pathAliasDeclared,
		pathAliasUnread,
	} {
		message.endings[reach] = message.Option("reach", string(reach))
	}
	return message
}

// pathAliasReachOf is where suggestion leads, an alias for the relative import that names the absolute path target.
//
// The alias is asked of the tsconfig's `paths` alone, as the compiler matches them: an exact name first, then the
// pattern with the longest prefix, and its first target. Where that is the path the import names, both are looked up
// the same way from there, so they lead to one file whatever its extension, one TypeScript doesn't resolve included,
// such as a stylesheet. Asking the disk instead would cost a lookup for each import and a fingerprint of the answers.
//
// It refuses some aliases that do lead there: an exact name mapped to a file with its extension written, a second
// target the compiler falls back to, and a written alias that a package.json's `imports` or a workspace package
// answers instead of `paths`.
func pathAliasReachOf(program rule.Program, suggestion string, target string) pathAliasReach {
	if program == nil {
		return pathAliasUnread
	}
	mapped := mapped_module.Paths(program.Options(), program.GetCurrentDirectory(), suggestion)
	switch {
	case len(mapped) == 0 || mapped[0] != target:
		return pathAliasElsewhere
	case len(program.Options().RootDirs) > 0:
		return pathAliasRootDirs
	case ambientModuleNames(program)[suggestion]:
		return pathAliasDeclared
	}
	return pathAliasFound
}
