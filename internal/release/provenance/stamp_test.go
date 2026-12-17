package provenance

import (
	"encoding/json"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
)

// A program built with every `-X` stamp a release and a launcher name, through StampPackage, reads each stamped value
// back from Current (#agy724m). A stamp that names a path no variable lives at is dropped by the linker without a word,
// and the binary ships as "dev", so this is the one place the stamps' path is proven to land. The toolchain's stamp is
// left out, since Current reads the toolchain from the runtime first.
func TestAProgramStampedThroughStampPackageReadsEveryStampBack(test *testing.T) {
	test.Parallel()
	stamps := map[string]string{
		"version":            "9.8.7",
		"compilerCommit":     "c0ffee0000000000000000000000000000000000",
		"compilerUpstream":   "owner/compiler",
		"selfCommit":         "5e1f000000000000000000000000000000000000",
		"formatterIdentity":  "formatter-identity",
		"sourceTreeModified": "true",
		"profileDigest":      "d16e57",
	}
	linkerFlags := ""
	for name, value := range stamps {
		linkerFlags += " -X " + StampPackage + "." + name + "=" + value
	}
	program := filepath.Join(test.TempDir(), "stamped")
	build_inputs.Record(test, ".", "./testdata/stamped")
	if output, buildError := exec.Command("go", "build", "-buildvcs=false", "-o", program, "-ldflags="+linkerFlags,
		"./testdata/stamped").CombinedOutput(); buildError != nil {
		test.Fatalf("building the stamped program: %v\n%s", buildError, output)
	}
	output, runError := exec.Command(program).Output()
	if runError != nil {
		test.Fatalf("running the stamped program: %v", runError)
	}
	var read Provenance
	if decodeError := json.Unmarshal(output, &read); decodeError != nil {
		test.Fatalf("decoding %q: %v", output, decodeError)
	}
	want := Provenance{
		Version:            stamps["version"],
		CompilerCommit:     stamps["compilerCommit"],
		CompilerUpstream:   stamps["compilerUpstream"],
		SelfCommit:         stamps["selfCommit"],
		FormatterIdentity:  stamps["formatterIdentity"],
		SourceTreeModified: true,
		ProfileDigest:      stamps["profileDigest"],
	}
	got := Provenance{Version: read.Version, CompilerCommit: read.CompilerCommit,
		CompilerUpstream: read.CompilerUpstream, SelfCommit: read.SelfCommit, FormatterIdentity: read.FormatterIdentity,
		SourceTreeModified: read.SourceTreeModified, ProfileDigest: read.ProfileDigest}
	if got != want {
		test.Errorf("the stamped program reads its provenance as\n%+v\nwant\n%+v", got, want)
	}
}
