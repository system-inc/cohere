package release

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// VerifySignature is the release's only check that a signature took, and nothing reaches it without a
// Developer ID certificate, so a broken check would first show itself on a release runner. That
// happened: a rename turned its `codesign --verify` into `codesign --cohere`, which codesign refuses as
// an unknown option, and every signed release would have failed after signing its first binary. These
// hold its reading of codesign to answers the real codesign gave, through a stand-in that runs nothing:
// the arguments of every call, a real signature that passes, the same bytes re-signed ad hoc, which must
// be refused as ad hoc rather than as anything else, and a verify that fails.
//
// Recorded on 2026-11-25 on macOS 27.2.1 (26B131), by running on a Mac and pasting what each printed:
//
//	codesign --verify --strict --verbose=2 /usr/bin/true
//	codesign --display --verbose=2 /usr/bin/true
//	cp /usr/bin/true <copy> && codesign --force --sign - <copy>
//	codesign --display --verbose=2 <copy>
//	codesign --verify --strict --verbose=2 <a path with no file>    (exit 1)
//
// The path each named is {path}. The reading rests on two strings, `Signature=adhoc` on an ad hoc
// signature and none on a real one, and release.yml re-proves both against live codesign on every signed
// release ("Prove the recorded codesign answers still describe live codesign").

// recordedPath stands for the binary's path wherever codesign printed it.
const recordedPath = "{path}"

// recordedVerifyPasses is `--verify` on /usr/bin/true, which exited zero. The ad hoc copy printed the
// same, under its own path.
const recordedVerifyPasses = `{path}: valid on disk
{path}: satisfies its Designated Requirement
`

// recordedVerifyFails is `--verify` on a path with no file, which exited 1.
const recordedVerifyFails = `{path}: No such file or directory
`

// recordedAppleDisplay is `--display` on /usr/bin/true, which Apple signed. codesign separates the
// signing time from its PM with a narrow no-break space, kept here as an escape.
const recordedAppleDisplay = `Executable={path}
Identifier=com.apple.true
Format=Mach-O universal (x86_64 arm64e arm64e.x1)
CodeDirectory v=20400 size=231 flags=0x0(none) hashes=2+2 location=embedded
Platform identifier=27
Signature size=4202
Authority=macOS Software Signing
Authority=Apple Code Signing Certification Authority
Authority=Apple Root CA
Signed Time=Oct 3, 2026 at 4:43:56` +
	"\u202fPM\n" +
	`Info.plist=not bound
TeamIdentifier=not set
Sealed Resources=none
Internal requirements count=1 size=64
Total signatures=1
Chosen signature=1
`

// recordedAdHocDisplay is `--display` on a copy of /usr/bin/true re-signed ad hoc, which is what Go's
// linker leaves on every arm64 binary, so it is what a signing step that did nothing looks like.
const recordedAdHocDisplay = `Executable={path}
Identifier=true-55554944f0be3f1fc8a6397b98caad1e88811916
Format=Mach-O universal (x86_64 arm64e arm64e.x1)
CodeDirectory v=20400 size=262 flags=0x2(adhoc) hashes=2+2 location=embedded
Signature=adhoc
Info.plist=not bound
TeamIdentifier=not set
Sealed Resources=none
Internal requirements count=0 size=12
Total signatures=1
Chosen signature=1
`

// verifiedPath is the binary the stand-in is asked about; no file is there, since nothing reads one.
const verifiedPath = "/release/dist/cohere-darwin-arm64/bin/cohere"

// codesignAnswer is one recorded run: what it printed, and whether it exited non-zero.
type codesignAnswer struct {
	output string
	failed bool
}

// recordedCodesign stands in for codesign. It answers each call by its first argument from the
// recordings, with the path put back, and keeps every call's arguments. It runs nothing.
type recordedCodesign struct {
	answers map[string]codesignAnswer
	calls   [][]string
}

func (codesign *recordedCodesign) run(arguments ...string) ([]byte, error) {
	codesign.calls = append(codesign.calls, arguments)
	if len(arguments) == 0 {
		return nil, errors.New("codesign was called with no arguments")
	}
	answer, recorded := codesign.answers[arguments[0]]
	if !recorded {
		return nil, fmt.Errorf("no recorded answer for codesign %s", strings.Join(arguments, " "))
	}
	output := []byte(strings.ReplaceAll(answer.output, recordedPath, verifiedPath))
	if answer.failed {
		// What exec reports for codesign's exit 1.
		return output, errors.New("exit status 1")
	}
	return output, nil
}

// requireCalls holds the stand-in's calls to exactly the wanted ones, in order.
func (codesign *recordedCodesign) requireCalls(test *testing.T, wanted ...[]string) {
	test.Helper()
	if !slices.EqualFunc(codesign.calls, wanted, slices.Equal[[]string]) {
		test.Fatalf("codesign was called with %q, wanted %q", codesign.calls, wanted)
	}
}

var (
	verifyArguments  = []string{"--verify", "--strict", "--verbose=2", verifiedPath}
	displayArguments = []string{"--display", "--verbose=2", verifiedPath}
)

func TestVerifySignaturePassesARealSignature(test *testing.T) {
	test.Parallel()

	codesign := &recordedCodesign{answers: map[string]codesignAnswer{
		"--verify":  {output: recordedVerifyPasses},
		"--display": {output: recordedAppleDisplay},
	}}
	if verifySignatureError := verifySignatureWith(codesign.run, verifiedPath); verifySignatureError != nil {
		test.Fatalf("an Apple signed binary was refused: %v", verifySignatureError)
	}
	codesign.requireCalls(test, verifyArguments, displayArguments)
}

func TestVerifySignatureRefusesAnAdHocSignature(test *testing.T) {
	test.Parallel()

	codesign := &recordedCodesign{answers: map[string]codesignAnswer{
		"--verify":  {output: recordedVerifyPasses},
		"--display": {output: recordedAdHocDisplay},
	}}
	verifySignatureError := verifySignatureWith(codesign.run, verifiedPath)
	if verifySignatureError == nil {
		test.Fatal("an ad hoc signature was accepted")
	}
	if !strings.Contains(verifySignatureError.Error(), "ad-hoc signature") {
		test.Fatalf("refused, but not as ad hoc, so the check never read the signature: %v", verifySignatureError)
	}
	codesign.requireCalls(test, verifyArguments, displayArguments)
}

func TestVerifySignatureRefusesASignatureThatDoesNotVerify(test *testing.T) {
	test.Parallel()

	// The display is never asked for: a signature that does not verify is refused on that alone.
	codesign := &recordedCodesign{answers: map[string]codesignAnswer{
		"--verify":  {output: recordedVerifyFails, failed: true},
		"--display": {output: recordedAppleDisplay},
	}}
	verifySignatureError := verifySignatureWith(codesign.run, verifiedPath)
	if verifySignatureError == nil {
		test.Fatal("a signature codesign did not verify was accepted")
	}
	if !strings.Contains(verifySignatureError.Error(), "did not verify") ||
		!strings.Contains(verifySignatureError.Error(), verifiedPath+": No such file or directory") {
		test.Fatalf("refused, but not as a failed verify carrying codesign's words: %v", verifySignatureError)
	}
	codesign.requireCalls(test, verifyArguments)
}

// An announcement that cannot be written stops the notarization before anything goes to Apple, as a release's
// other prints stop it. The binary is archived first, so this runs ditto, and the progress is a closed file.
func TestNotarizeStopsWhenItsProgressCannotBeWritten(test *testing.T) {
	test.Parallel()
	if runtime.GOOS != "darwin" {
		test.Skip("ditto, which archives the binary for the notary service, exists only on macOS")
	}

	binaryPath := filepath.Join(test.TempDir(), "cohere")
	if writeError := os.WriteFile(binaryPath, []byte("a binary\n"), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	progress, createError := os.Create(filepath.Join(test.TempDir(), "progress"))
	if createError != nil {
		test.Fatal(createError)
	}
	if closeError := progress.Close(); closeError != nil {
		test.Fatal(closeError)
	}
	signing := Signing{Identity: "Developer ID Application: Nobody", KeychainProfile: "cohere-test-no-such-profile"}
	notarizeError := Notarize(binaryPath, signing, progress)
	if notarizeError == nil || !strings.Contains(notarizeError.Error(), "announcing the notarization") {
		test.Fatalf("a notarization whose progress could not be written went on: %v", notarizeError)
	}
}

// The verdict is read from notarytool's JSON, never from its exit code, so these hold the reading to
// Apple's own shape: an Accepted answer, an Invalid one, and output that carries no status at all.

func TestReadNotaryVerdictReadsTheStatus(test *testing.T) {
	test.Parallel()

	accepted, readNotaryVerdictError := readNotaryVerdict(
		[]byte(`{"id":"2efe2717-52ef-43a5-96dc-0797e4ca1041","message":"Processing complete","status":"Accepted"}`),
	)
	if readNotaryVerdictError != nil ||
		accepted.Status != "Accepted" ||
		accepted.Identifier != "2efe2717-52ef-43a5-96dc-0797e4ca1041" {
		test.Fatalf("an Accepted answer read as %+v, %v", accepted, readNotaryVerdictError)
	}

	invalid, readNotaryVerdictError := readNotaryVerdict(
		[]byte(`{"id":"8f1c2c55-0f5b-4a4e-9a9d-3d1f2b6a7e10","message":"Processing complete","status":"Invalid"}`),
	)
	if readNotaryVerdictError != nil || invalid.Status != "Invalid" {
		test.Fatalf("an Invalid answer read as %+v, %v", invalid, readNotaryVerdictError)
	}

	for _, output := range []string{``, `not json`, `{"id":"8f1c2c55-0f5b-4a4e-9a9d-3d1f2b6a7e10"}`} {
		if _, readNotaryVerdictError := readNotaryVerdict([]byte(output)); readNotaryVerdictError == nil {
			test.Errorf("%q was read as a verdict", output)
		}
	}
}

func TestNotaryCredentialsNameTheKeychainOnlyWhenThereIsOne(test *testing.T) {
	test.Parallel()

	withKeychain := notaryCredentials(
		Signing{KeychainProfile: "cohere-notary", NotaryKeychain: "/runner/build.keychain-db"},
	)
	if strings.Join(withKeychain, " ") != "--keychain-profile cohere-notary --keychain /runner/build.keychain-db" {
		test.Fatalf("with a keychain: %q", withKeychain)
	}
	withoutKeychain := notaryCredentials(Signing{KeychainProfile: "cohere-notary"})
	if strings.Join(withoutKeychain, " ") != "--keychain-profile cohere-notary" {
		test.Fatalf("without a keychain: %q", withoutKeychain)
	}
}
