package release

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Signing describes how the macOS binaries are signed and notarized.
//
// What Gatekeeper actually does, measured rather than assumed, because the answer decides how much
// of this is required:
//
//   - An unsigned binary with no quarantine attribute runs normally. This is what an `npm install`
//     produces today: package managers extract tarballs without setting `com.apple.quarantine`, so
//     a consumer installing cohere from the registry is not blocked.
//   - The same binary with the quarantine attribute set is killed by the kernel: exit 137, `SIGKILL`,
//     and zero bytes on both stdout and stderr. Measured directly on a staged darwin/arm64 build.
//
// That second case is the reason to sign. It is reached whenever the binary travels as a file
// rather than as a package (a release asset downloaded from a browser or curl, a tarball someone
// forwards, a binary copied out of CI), and it fails in the worst available way: silently, with no
// output to explain it. A developer seeing an empty result would reasonably read it as a clean run,
// which is precisely the confusion cohere exists to eliminate.
//
// So signing is not optional-but-nice. It converts a silent kill into a normal execution, and the
// launcher's signal handling converts anything left over into a loud non-zero rather than a green
// nothing.
type Signing struct {
	// Identity is the codesigning identity, as `security find-identity -v -p codesigning` prints
	// it. Notarization requires a "Developer ID Application" certificate specifically; an "Apple
	// Development" certificate signs successfully and is then rejected by the notary service, which
	// is a failure that only appears at the end of a release.
	//
	// Measured rather than assumed, by signing a real staged binary with the Apple Development
	// identity on this machine and assessing it read-only:
	//
	//	unsigned            Signature=adhoc                  spctl: rejected
	//	Apple Development   Authority=Apple Development ...   spctl: rejected
	//
	// So signing with the wrong certificate type changes the signature and not the verdict. It is
	// worth stating because the intermediate state looks like progress: `codesign --verify` passes,
	// the binary carries a real Apple chain and a TeamIdentifier, and Gatekeeper still refuses it.
	// A release that signed with what was available and stopped there would read as done.
	Identity string

	// KeychainProfile is the `notarytool` profile holding the notary credentials, stored with
	// `xcrun notarytool store-credentials`. Credentials are never passed as arguments, because a
	// command line is visible to every process on the machine and ends up in CI logs.
	KeychainProfile string

	// NotaryKeychain is the path of the keychain file holding KeychainProfile, passed to every
	// `notarytool` call. A release runner keeps its profile in a keychain made for the run, and
	// notarytool takes a keychain by path, never by name: `--keychain build.keychain` is refused as a
	// file that doesn't exist. Empty means the user's own keychains.
	NotaryKeychain string

	// Files signs and notarizes from files, on a machine with no keychain, in place of the three above.
	Files SigningFiles
}

// IsConfigured reports whether signing can run.
func (signing Signing) IsConfigured() bool {
	return signing.Identity != "" || signing.Files.Signer != ""
}

// CanNotarize reports whether notarization can run.
//
// Signing and notarizing are separate steps with separate credentials, and a release can legitimately
// do the first without the second: a signed binary still fails a quarantined launch until the
// notary service has seen it, but it fails differently and it is a strictly better state than
// unsigned. Treating them as one step would mean losing the signature when only the notary
// credentials are missing.
func (signing Signing) CanNotarize() bool {
	return signing.IsConfigured() && (signing.KeychainProfile != "" || signing.Files.NotaryKey != "")
}

// Sign codesigns a macOS binary in place.
//
// The signature is applied with a hardened runtime and a timestamp because the notary service
// rejects binaries without either, and it rejects them after the upload rather than before, so
// omitting these turns a fast local error into a slow remote one.
func Sign(binaryPath string, signing Signing) error {
	if !signing.IsConfigured() {
		return fmt.Errorf("no signing identity configured")
	}
	if signing.Files.Signer != "" {
		return signWithFiles(binaryPath, signing.Files)
	}

	command := exec.Command(
		"codesign",
		"--sign", signing.Identity,
		// Replace any existing signature. Go's linker applies an ad-hoc signature on arm64, so
		// every darwin binary arrives here already signed and an unforced codesign fails.
		"--force",
		// Required by the notary service.
		"--options", "runtime",
		"--timestamp",
		binaryPath,
	)
	command.Stderr = os.Stderr

	if runError := command.Run(); runError != nil {
		return fmt.Errorf("codesigning %s: %w", binaryPath, runError)
	}

	return VerifySignature(binaryPath)
}

// VerifySignature confirms a binary carries a real signature.
//
// This runs after every signing rather than trusting codesign's exit code, for the same reason the
// build checks that a binary exists after `go build` reports success: the artifact is the truth. A
// signature that did not take produces a binary that ships, installs, and is killed on the first
// machine that receives it through a quarantining path.
func VerifySignature(binaryPath string) error {
	return verifySignatureWith(runCodesign, binaryPath)
}

// runCodesign runs codesign with the arguments and returns what it printed to either stream.
func runCodesign(arguments ...string) ([]byte, error) {
	return exec.Command("codesign", arguments...).CombinedOutput()
}

// verifySignatureWith is VerifySignature over a codesign of the caller's, so its reading of codesign's
// answers is tested in process against answers recorded from the real one.
func verifySignatureWith(codesign func(arguments ...string) ([]byte, error), binaryPath string) error {
	output, outputError := codesign("--verify", "--strict", "--verbose=2", binaryPath)
	if outputError != nil {
		return fmt.Errorf("the signature on %s did not verify: %w\n%s", binaryPath, outputError, output)
	}

	// An ad-hoc signature verifies successfully and is worth nothing to Gatekeeper. Go's linker
	// applies one to every arm64 binary, so a signing step that silently did nothing leaves a
	// binary that passes `codesign --verify` and is still killed on a quarantined launch. Checking
	// for it is what separates "verified" from "verified as actually signed by us".
	details, outputError := codesign("--display", "--verbose=2", binaryPath)
	if outputError != nil {
		return fmt.Errorf("reading the signature on %s: %w", binaryPath, outputError)
	}
	if strings.Contains(string(details), "Signature=adhoc") {
		return fmt.Errorf(
			"%s carries only an ad-hoc signature, which Gatekeeper does not accept, so the signing step did not take",
			binaryPath,
		)
	}

	return nil
}

// Notarize submits a signed binary to Apple and waits for the verdict, which must be Accepted.
//
// A binary is submitted inside a zip because the notary service takes archives rather than bare
// executables. The verdict is waited on rather than polled later, because a release that continues
// past an unfinished submission can publish a binary the service later rejects. And it is read,
// not inferred from the exit code: notarytool can finish a submission whose status is Invalid, and
// a release that took that for a pass would print "signed and notarized" over a binary Apple refused.
//
// Stapling is deliberately not attempted. A ticket can only be stapled to a bundle, a disk image,
// or an installer package, never to a bare executable, so a Mach-O binary is validated by an online
// check against Apple's service on first launch instead. This is a real limitation rather than an
// oversight: a machine that is entirely offline the first time it runs a quarantined cohere will be
// blocked. The npm install path does not set quarantine at all, so this does not affect it.
//
// Each submission is announced to progress as it starts and as it is accepted, since it waits minutes on Apple's
// service; a nil progress announces nothing, and an announcement that cannot be written stops the release. One that the
// network failed under is made again (submitToNotary).
func Notarize(binaryPath string, signing Signing, progress io.Writer) error {
	if !signing.CanNotarize() {
		return fmt.Errorf("no notarytool keychain profile and no notary key configured")
	}
	// Said before anything is made or started, so a release whose progress can't be written stops before the
	// archive, and before any process runs.
	if announceError := announce(progress, "notarizing %s\n", binaryPath); announceError != nil {
		return announceError
	}

	directory, temporaryDirectoryError := os.MkdirTemp("", "cohere-notarize-")
	if temporaryDirectoryError != nil {
		return fmt.Errorf("making a directory for the notary archive: %w", temporaryDirectoryError)
	}
	// Ignored: the directory is under the system's temporary directory, and an archive left there is a copy of a
	// signed binary that nothing reads again.
	defer os.RemoveAll(directory)
	zipPath := filepath.Join(directory, filepath.Base(binaryPath)+".zip")
	if signing.Files.Signer != "" {
		return notarizeWithFiles(binaryPath, zipPath, signing.Files, progress)
	}
	// ditto rather than zip, as Apple's notarization guide uses: it keeps the signature's extended
	// attributes, which zip can drop.
	if output, outputError := exec.Command(
		"ditto",
		"-c",
		"-k",
		"--keepParent",
		binaryPath,
		zipPath,
	).CombinedOutput(); outputError != nil {
		return fmt.Errorf("archiving %s for the notary service: %w\n%s", binaryPath, outputError, output)
	}

	arguments := append([]string{"notarytool", "submit", zipPath},
		notaryCredentials(signing)...)
	// Without --wait the command returns as soon as the upload finishes, and a release would
	// continue on a submission that has not been judged yet.
	arguments = append(arguments, "--wait", "--output-format", "json")
	output, outputError := submitToNotary(binaryPath, progress, time.Sleep, func() ([]byte, string, error) {
		var said bytes.Buffer
		command := exec.Command("xcrun", arguments...)
		// Shown as it is said, since the wait is minutes, and kept for telling a network error from Apple's answer.
		command.Stderr = io.MultiWriter(os.Stderr, &said)
		output, outputError := command.Output()
		return output, said.String(), outputError
	})
	if outputError != nil {
		return fmt.Errorf("notarizing %s: %w\n%s", binaryPath, outputError, output)
	}

	verdict, readNotaryVerdictError := readNotaryVerdict(output)
	if readNotaryVerdictError != nil {
		return fmt.Errorf("notarizing %s: %w", binaryPath, readNotaryVerdictError)
	}
	if verdict.Status != "Accepted" {
		// Apple's log names each problem by file and reason, which is the only place the cause is.
		logArguments := append([]string{"notarytool", "log", verdict.Identifier}, notaryCredentials(signing)...)
		notaryLog, logError := exec.Command("xcrun", logArguments...).CombinedOutput()
		if logError != nil {
			return fmt.Errorf("the notary service answered %q for %s (submission %s), and its log was not read: %w\n%s",
				verdict.Status, binaryPath, verdict.Identifier, logError, notaryLog)
		}
		return fmt.Errorf("the notary service answered %q for %s (submission %s)\n%s",
			verdict.Status, binaryPath, verdict.Identifier, notaryLog)
	}
	return announce(progress, "notarized %s: Accepted, submission %s\n", binaryPath, verdict.Identifier)
}

// announce writes one line of a release's progress, or nothing to a nil progress.
func announce(progress io.Writer, format string, arguments ...any) error {
	if progress == nil {
		return nil
	}
	if _, writeError := fmt.Fprintf(progress, format, arguments...); writeError != nil {
		return fmt.Errorf("announcing the notarization: %w", writeError)
	}
	return nil
}

// notaryCredentials are the arguments that name the stored profile, and its keychain when it has one.
func notaryCredentials(signing Signing) []string {
	arguments := []string{"--keychain-profile", signing.KeychainProfile}
	if signing.NotaryKeychain != "" {
		arguments = append(arguments, "--keychain", signing.NotaryKeychain)
	}
	return arguments
}

// notaryVerdict is the part of `notarytool submit --output-format json` a release reads.
type notaryVerdict struct {
	Identifier string `json:"id"`
	Status     string `json:"status"`
}

// readNotaryVerdict reads notarytool's answer. One with no status is refused rather than read as
// anything, since the status is the whole point of waiting for it.
func readNotaryVerdict(output []byte) (notaryVerdict, error) {
	var verdict notaryVerdict
	if decodeError := json.Unmarshal(output, &verdict); decodeError != nil {
		return notaryVerdict{}, fmt.Errorf("reading the notary service's answer: %w\n%s", decodeError, output)
	}
	if verdict.Status == "" {
		return notaryVerdict{}, fmt.Errorf("the notary service's answer carries no status\n%s", output)
	}
	return verdict, nil
}

// DescribeSigningState explains what signing did or did not happen, for the release summary.
//
// An unsigned release is allowed, because signing requires credentials a contributor may not have
// and blocking every local staging on them would be worse. What is not allowed is an unsigned
// release that looks signed, so the state prints either way and says what the consequence is.
func DescribeSigningState(signing Signing) string {
	switch {
	case signing.CanNotarize():
		return "macOS binaries: signed and notarized"
	case signing.IsConfigured():
		return "macOS binaries: signed but not notarized, so a quarantined launch will still be blocked " +
			"until the notary service has seen this build"
	default:
		return "macOS binaries: not signed, which is fine for an npm install, but a copied or downloaded " +
			"binary will be killed by Gatekeeper with no output"
	}
}
