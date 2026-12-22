package program_facts

import (
	"crypto/sha256"
	"fmt"
	"sort"

	"github.com/microsoft/TypeScript/tsc/shim/compiler"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// FileResolutions hashes every module specifier and type reference a file wrote and the file each resolved to, or that
// it resolved to nothing, and answers the files the program holds for them. Sorted, so the order the compiler resolved
// in cannot move the hash. named is how the hash names a path.
//
// First the file's module format: the `type` of the package.json it is under, the format the compiler took from it, and
// which package.json that is. No text of the program holds it, and the checker reads it of the file and of each file
// it imports: whether a top-level `await` is allowed, whether a `require` may reach it, and what a default import of
// it is (#b10vhyg).
//
// Each module holds what else the checker reads of how it resolved. The same file reached through another pattern of a
// package.json's `imports` or `exports` can turn TS5097 on or off, an import that must not write `.ts` (#b10vhyg). The
// rest choose an error's words: the package's name, without its version, which no message holds, and the files a
// failed resolution passed over.
//
// Each holds whether the compiler called its target an installed package's (IsExternalLibraryImport), which rules
// read through the file's own resolution. The compiler decides it from the target's absolute path, any folder
// named node_modules in it counting, so under a root inside one every import reads as installed. The target is
// named from the root and the findings key holds no root (#cqzwpnc), so the flag itself is what tells a copy
// moved into or out of such a folder apart.
func FileResolutions(
	program *compiler.Program,
	path tspath.PathKey,
	named func(path string) string,
) ([sha256.Size]byte, []tspath.PathKey) {
	modules := program.GetResolvedModules()[path]
	references := program.GetResolvedTypeReferenceDirectives()[path]
	lines := make([]string, 0, 1+len(modules)+len(references))
	toward := make([]tspath.PathKey, 0, len(modules)+len(references))
	format := program.GetSourceFileMetaData(path)
	lines = append(lines, fmt.Sprintf("format\x00%s\x00%d\x00%s", format.PackageJsonType, format.ImpliedNodeFormat,
		named(format.PackageJsonDirectory.AsString())))
	for key, resolution := range modules {
		target, external, manner := "", false, ""
		if resolution != nil {
			target = named(resolution.ResolvedFileName.AsString())
			external = resolution.IsExternalLibraryImport
			manner = fmt.Sprintf("%s\x00%t\x00%t\x00%t\x00%s\x00%s\x00%s",
				resolution.Extension,
				resolution.ResolvedUsingTsExtension,
				resolution.ResolvedUsingExtraExtensions,
				resolution.IsCustomResolution,
				resolution.PackageId.Name,
				named(resolution.AlternateResult.AsString()),
				named(resolution.UnclaimedContentMapperFile.AsString()),
			)
			if resolution.ResolvedFileName != "" {
				if imported := program.GetSourceFileForResolvedModule(resolution); imported != nil {
					toward = append(toward, imported.PathKey())
				}
			}
		}
		lines = append(lines, fmt.Sprintf("module\x00%s\x00%d\x00%s\x00%t\x00%s",
			key.Name, key.Mode, target, external, manner))
	}
	for key, reference := range references {
		target, external := "", false
		if reference != nil {
			target = named(reference.ResolvedFileName.AsString())
			external = reference.IsExternalLibraryImport
			if reference.ResolvedFileName != "" {
				if referenced := program.GetSourceFile(reference.ResolvedFileName); referenced != nil {
					toward = append(toward, referenced.PathKey())
				}
			}
		}
		lines = append(lines, fmt.Sprintf("type\x00%s\x00%d\x00%s\x00%t", key.Name, key.Mode, target, external))
	}
	sort.Strings(lines)
	hash := sha256.New()
	for _, line := range lines {
		hash.Write([]byte(line))
		hash.Write([]byte{0})
	}
	var sum [sha256.Size]byte
	copy(sum[:], hash.Sum(nil))
	return sum, toward
}
