package program

import "github.com/microsoft/TypeScript/tsc/shim/ast"

// Files is every file the cache holds, in no order, for a test that digests what programs share.
func (parses *BatchParses) Files() []*ast.SourceFile {
	parses.mutex.Lock()
	defer parses.mutex.Unlock()
	files := make([]*ast.SourceFile, 0, len(parses.entries))
	for _, entry := range parses.entries {
		if entry.file != nil {
			files = append(files, entry.file)
		}
	}
	return files
}

// ParseText is the cache's answer for options and text, as the host asks it of a file read from the batch's disk.
func (parses *BatchParses) ParseText(options ast.SourceFileParseOptions, text string) *ast.SourceFile {
	file, _ := parses.parse(options, &batchRead{text: text, ok: true})
	return file
}
