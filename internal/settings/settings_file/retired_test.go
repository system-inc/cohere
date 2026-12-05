package settings_file

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// A directory holding a retired settings file alone is refused in words that name the old file and the new one, and
// one holding the new file, or both, or neither, is not.
func TestARetiredSettingsFileAloneIsRefusedByName(test *testing.T) {
	test.Parallel()
	for _, retired := range Retired {
		for _, holding := range []struct {
			name    string
			files   []string
			refused bool
		}{
			{"the old file alone", []string{retired.OldName}, true},
			{"the new file alone", []string{retired.NewName}, false},
			{"both", []string{retired.OldName, retired.NewName}, false},
			{"neither", nil, false},
		} {
			test.Run(retired.OldName+", "+holding.name, func(test *testing.T) {
				test.Parallel()
				directory := test.TempDir()
				for _, file := range holding.files {
					writeError := os.WriteFile(filepath.Join(directory, file), []byte("{}"), 0o644)
					if writeError != nil {
						test.Fatal(writeError)
					}
				}
				refusal := Refuse(directory)
				if !holding.refused {
					if refusal != nil {
						test.Fatalf("refused: %v", refusal)
					}
					return
				}
				want := filepath.Join(directory, retired.OldName) + ": " + retired.OldName +
					" is no longer read; rename it " + retired.NewName
				if refusal == nil || refusal.Error() != want || !errors.Is(refusal, ErrorRetired) {
					test.Fatalf("got %v, want %q wrapping ErrRetired", refusal, want)
				}
			})
		}
	}
}
