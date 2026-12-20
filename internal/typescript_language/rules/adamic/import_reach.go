package adamic

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// importReach answers whether a file's import closure holds a file declaring a mapped phantom alias, remembering each
// file it has settled, for brandOwnerCandidates.
type importReach struct {
	program     rule.Program
	mappedFiles map[string]bool
	reaches     map[string]bool
}

// reachesMapped is whether file, or a file it imports, transitively, holds a mapped phantom alias. A walk that finds
// none settles every file it met as reaching none, since each one's closure lies inside file's.
func (reach importReach) reachesMapped(file *ast.SourceFile) bool {
	if answer, settled := reach.reaches[file.FileName().AsString()]; settled {
		return answer
	}
	met := map[string]bool{file.FileName().AsString(): true}
	queue := []*ast.SourceFile{file}
	found := false
	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]
		name := next.FileName().AsString()
		answer, settled := reach.reaches[name]
		if reach.mappedFiles[name] || settled && answer {
			found = true
			break
		}
		// A file settled as reaching none has no mapped alias anywhere in its closure.
		if settled {
			continue
		}
		for _, specifier := range next.Imports() {
			resolved := reach.program.ResolveModule(next, specifier)
			if !resolved.IsResolved() {
				continue
			}
			target := reach.program.GetSourceFileForResolvedModule(resolved.ResolvedFileName)
			if target == nil || met[target.FileName().AsString()] {
				continue
			}
			met[target.FileName().AsString()] = true
			queue = append(queue, target)
		}
	}
	if found {
		reach.reaches[file.FileName().AsString()] = true
		return true
	}
	for name := range met {
		reach.reaches[name] = false
	}
	return false
}
