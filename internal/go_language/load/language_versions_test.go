package load

import (
	"go/version"
	"maps"
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/load/load_testing"
)

// The language version a package in no module is checked at is the go command's, read off its `GOVERSION` as go env
// reports it: a release, a development toolchain's and one built with experiments each name their minor version, and
// an answer that names none gives none, as go/packages' gocommand.GoVersion reads the same go's release tags.
func TestTheToolchainLanguageIsTheGoCommandsMinorVersion(test *testing.T) {
	test.Parallel()
	cases := map[string]string{
		"go1.26.1":                             "go1.26",
		"go1.27":                               "go1.27",
		"go1.28rc1":                            "go1.28",
		"go1.27.4 X:jsonv2":                    "go1.27",
		"devel go1.28-6e4b1e3d Tue Dec 1 2026": "go1.28",
		"":                                     "",
		"devel":                                "",
	}
	for goVersion, want := range cases {
		answer := &GoEnvironment{answer: map[string]string{"GOVERSION": goVersion}}
		if found := answer.ToolchainLanguage(); found != want {
			test.Errorf("want %q of the go command at %q, got %q", want, goVersion, found)
		}
	}
}

// A package in no module, one under `GOPATH` in `GOPATH` mode, is checked at the language version of the go command
// that answered its listing, as cmd/go compiles it and v0.53's go/packages checks it, so each of its files is recorded
// at that version, which an analyzer gated on one reads as known. The answer's `GOVERSION` is what decides it, never
// the release cohere-go was built with: handed an answer that names another go, the file reads as that go's.
func TestAPackageInNoModuleIsCheckedAtTheGoCommandsLanguage(test *testing.T) {
	test.Parallel()
	directory := filepath.Join(load_testing.ExtractedArchive(test, "no_module.txtar"), "gopath")
	environment := []string{"GOPATH=" + directory, "GO111MODULE=off", "GOWORK=off"}
	answer, answerError := ReadGoEnvironment(directory, environment, nil, nil)
	if answerError != nil {
		test.Fatal(answerError)
	}
	if !version.IsValid(answer.ToolchainLanguage()) {
		test.Fatalf("the go command's `GOVERSION` %q names no language version, so this proves nothing",
			answer.value("GOVERSION"))
	}
	other := *answer
	other.answer = maps.Clone(answer.answer)
	other.answer["GOVERSION"] = "go1.21.13"
	for _, each := range []struct {
		answer *GoEnvironment
		want   string
	}{
		{answer: answer, want: answer.ToolchainLanguage()},
		{answer: &other, want: "go1.21"},
	} {
		loaded, loadError := PackagesCached(directory, []string{"plain"}, environment, nil,
			Caching{GoEnvironment: each.answer})
		if loadError != nil {
			test.Fatal(loadError)
		}
		if len(loaded.Roots) != 1 || loaded.Roots[0].Module != nil {
			test.Fatalf("want plain alone, in no module, got %d roots", len(loaded.Roots))
		}
		load_testing.RequireFileVersions(test, loaded.Roots[0], each.want)
	}
}
