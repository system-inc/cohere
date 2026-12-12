package program

import (
	"strconv"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// fallbackDirectoryName is the folder, beside the tsconfig, that a fallback module's declaration is named in. Nothing
// is read from it or written to it: the name only places the declaration in a diagnostic, and says whose it is.
const fallbackDirectoryName = ".cohere-fallback-modules"

// unansweredFallbacks is each of fallbacks the program needs and the project does not answer: some file imports its
// exact specifier, every such import resolved to nothing, and no ambient module declares it. One that any file's
// import resolved is answered by the project, an installed package above all, and is left alone, since an ambient
// module would win over it in the checker.
func (graph *Graph) unansweredFallbacks(fallbacks []FallbackModule) []FallbackModule {
	if len(fallbacks) == 0 {
		return nil
	}
	imported := map[string]bool{}
	resolved := map[string]bool{}
	for _, sourceFile := range graph.Program.GetSourceFiles() {
		for _, specifier := range sourceFile.Imports() {
			name := specifier.Text()
			if !isFallbackSpecifier(fallbacks, name) {
				continue
			}
			imported[name] = true
			resolution := graph.Program.GetResolvedModuleFromModuleSpecifier(sourceFile, specifier)
			if resolution != nil && resolution.IsResolved() {
				resolved[name] = true
			}
		}
	}
	declared := graph.ambientModuleDeclarations()
	var unanswered []FallbackModule
	for _, fallback := range fallbacks {
		answered := resolved[fallback.Specifier] || declared.answers(fallback.Specifier, false)
		if imported[fallback.Specifier] && !answered {
			unanswered = append(unanswered, fallback)
		}
	}
	return unanswered
}

// isFallbackSpecifier is whether name is exactly one of fallbacks' specifiers.
func isFallbackSpecifier(fallbacks []FallbackModule, name string) bool {
	for _, fallback := range fallbacks {
		if fallback.Specifier == name {
			return true
		}
	}
	return false
}

// fallbackDeclaration is fallback as an extra root: its declaration wrapped as the ambient module its specifier
// names, so every file that imports the specifier sees the declaration's exports. The file declares the module and
// nothing else, so it is a script, as an ambient module's file must be, whatever the declaration holds.
func fallbackDeclaration(graph *Graph, fallback FallbackModule) RootDeclaration {
	directory := tspath.GetDirectoryPath(graph.ConfigurationFileName)
	return RootDeclaration{
		Name: tspath.CombinePaths(directory, fallbackDirectoryName, fallback.Specifier+".d.ts"),
		Contents: []byte("declare module " + strconv.Quote(fallback.Specifier) + " {\n" + fallback.Declaration +
			"\n}\n"),
	}
}
