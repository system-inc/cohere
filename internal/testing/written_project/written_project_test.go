package written_project

import (
	"os"
	"path/filepath"
	"testing"
)

// Each file lands at its slash path below the root Files returns, its directories made, with its contents.
func TestEachFileIsWrittenAtItsPathBelowTheRoot(test *testing.T) {
	test.Parallel()
	files := map[string]string{"Cohere.ts": "export default {};\n", "workers/api/wrangler.toml": "name = \"api\"\n"}
	root := Files(test, files)
	for name, want := range files {
		contents, readError := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if readError != nil {
			test.Fatal(readError)
		}
		if string(contents) != want {
			test.Errorf("%s holds %q, want %q", name, contents, want)
		}
	}
}
