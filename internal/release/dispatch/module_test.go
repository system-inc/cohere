package dispatch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// cohereTree writes a directory whose go.mod declares cohere's module, as a checkout's does and as an untrusted tree
// claiming it would, and returns it with its links resolved, as the lookup answers.
func cohereTree(test *testing.T) string {
	test.Helper()
	directory, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	if writeError := os.WriteFile(filepath.Join(directory, "go.mod"),
		[]byte("module github.com/system-inc/cohere\n\ngo 1.27\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	return directory
}

func TestADevelopmentCohereFindsTheCheckoutHoldingItsBinary(test *testing.T) {
	test.Parallel()
	checkout := cohereTree(test)
	executable := filepath.Join(checkout, ".build", "cohere-dispatch")

	found, findError := FindDevelopmentModuleDirectory(executable, "", true)
	if findError != nil || found != checkout {
		test.Fatalf("found %q (%v), want the checkout holding the binary, %s", found, findError, checkout)
	}
}

func TestADevelopmentCohereTakesTheCheckoutSourceNames(test *testing.T) {
	test.Parallel()
	checkout := cohereTree(test)

	found, findError := FindDevelopmentModuleDirectory(filepath.Join(test.TempDir(), "cohere"), checkout, true)
	if findError != nil || found != checkout {
		test.Fatalf("found %q (%v), want the checkout %s names, %s", found, findError, SourceVariable, checkout)
	}
}

// The lookup takes no working directory at all, so a tree claiming cohere's module that a cohere merely runs in is
// never its source; what it refuses instead says how to name a checkout.
func TestADevelopmentCohereOutsideACheckoutNamesTheVariableInsteadOfGuessing(test *testing.T) {
	test.Parallel()

	_, findError := FindDevelopmentModuleDirectory(filepath.Join(test.TempDir(), "cohere"), "", true)
	if findError == nil || !strings.Contains(findError.Error(), "set "+SourceVariable) {
		test.Fatalf("a cohere outside any checkout answered %v, want a refusal naming %s", findError, SourceVariable)
	}
}

func TestTheModuleLookupRefusesWhatItCantTrust(test *testing.T) {
	test.Parallel()
	checkout := cohereTree(test)
	stranger := test.TempDir()
	if writeError := os.WriteFile(filepath.Join(stranger, "go.mod"), []byte("module example.com/other\n"),
		0o644); writeError != nil {
		test.Fatal(writeError)
	}

	for _, refused := range []struct {
		name        string
		executable  string
		source      string
		development bool
		says        string
	}{
		{"a released cohere, even inside a checkout", filepath.Join(checkout, "bin", "cohere"), "", false,
			"builds nothing from source"},
		{"a released cohere naming a checkout", "", checkout, false, "builds nothing from source"},
		{"a source that isn't cohere's module", "", stranger, true, "holds no go.mod declaring"},
		{"a relative source", "", "cohere", true, "isn't an absolute path"},
	} {
		found, findError := FindDevelopmentModuleDirectory(refused.executable, refused.source, refused.development)
		if findError == nil {
			test.Errorf("%s was found at %s", refused.name, found)
			continue
		}
		if !strings.Contains(findError.Error(), refused.says) {
			test.Errorf("%s was refused saying %q, which doesn't say %q", refused.name, findError, refused.says)
		}
	}
}
