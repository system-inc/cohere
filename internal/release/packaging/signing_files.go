package release

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// SigningFiles are what a release signs and notarizes its Mac binaries with on a machine that isn't a Mac (#hhxxbsy):
// rcodesign, which writes the same signature Apple's codesign does, and the certificate and the notary key as files,
// since only a Mac has a keychain. It is the other road to what Identity and KeychainProfile do, never both at once.
//
// GitHub's Macs are the machines it runs short of, and signing needs nothing of one, so with this a Mac builds
// cohere-swift and holds no secret.
//
// A file's path goes on the command line and what it holds never does, as with the keychain.
type SigningFiles struct {
	// Signer is the rcodesign executable. Empty means a release signs with Apple's codesign, or not at all.
	Signer string

	// Certificate is the Developer ID Application certificate and its private key, as a `.p12`.
	Certificate string

	// CertificatePassword is a file whose first line is the password Certificate opens with.
	CertificatePassword string

	// NotaryKey is the App Store Connect API key, in the JSON `rcodesign encode-app-store-connect-api-key` writes.
	// Empty means the binaries are signed and not notarized.
	NotaryKey string
}

// notaryWait is how long a submission is waited on. Apple answers in a minute or two, and rcodesign's own limit is ten.
const notaryWait = 20 * time.Minute

// requireOneSigningRoad refuses signing that names both roads, or half of the one from files. A field accepted and
// ignored would read as honored, and a certificate with no password fails only after the binaries are built.
func requireOneSigningRoad(signing Signing) error {
	files := signing.Files
	if files == (SigningFiles{}) {
		return nil
	}
	if signing.Identity != "" || signing.KeychainProfile != "" || signing.NotaryKeychain != "" {
		return fmt.Errorf("signing from files takes no identity and no keychain, and this names both, so which one " +
			"signs can't be told")
	}
	for _, needed := range []struct{ name, path string }{
		{"rcodesign", files.Signer},
		{"the certificate", files.Certificate},
		{"the certificate's password", files.CertificatePassword},
	} {
		if needed.path == "" {
			return fmt.Errorf("signing from files needs %s, and none was named", needed.name)
		}
	}
	return nil
}

// signWithFiles signs a macOS binary in place with rcodesign, and reads the signature back.
func signWithFiles(binaryPath string, files SigningFiles) error {
	output, outputError := exec.Command(files.Signer, fileSigningArguments(binaryPath, files)...).CombinedOutput()
	if outputError != nil {
		return fmt.Errorf("signing %s with rcodesign: %w\n%s", binaryPath, outputError, output)
	}
	report, outputError := exec.Command(files.Signer, "print-signature-info", binaryPath).Output()
	if outputError != nil {
		return fmt.Errorf("reading the signature on %s: %w", binaryPath, outputError)
	}
	return judgeSignatureReport(string(report), binaryPath)
}

// fileSigningArguments are what rcodesign is given to sign binaryPath. A test holds the exact list, since no test
// signs.
//
// `runtime` is the hardened runtime, which the notary service requires, as it does the timestamp rcodesign asks Apple
// for by itself. The identifier is stated because Go's linker leaves an ad hoc signature on every arm64 binary, whose
// identifier, `a.out`, rcodesign otherwise keeps, where codesign takes the file's name. `/dev/null` is no configuration
// file, so one in the checkout or the runner's home can't change what is signed.
func fileSigningArguments(binaryPath string, files SigningFiles) []string {
	return []string{
		"sign",
		"--config-file", "/dev/null",
		"--p12-file", files.Certificate,
		"--p12-password-file", files.CertificatePassword,
		"--code-signature-flags", "runtime",
		"--binary-identifier", filepath.Base(binaryPath),
		binaryPath,
	}
}

// judgeSignatureReport refuses the binary at binaryPath unless report, what `rcodesign print-signature-info` printed of
// it, is of a signature Apple can notarize: a Developer ID certificate's, over the hardened runtime, timestamped, that
// verifies, under the binary's own name.
//
// It is VerifySignature for a machine with no codesign, and refuses what that does: a signature that doesn't verify,
// and an ad hoc one, which is what a signing step that did nothing leaves. The certificate's kind is held here too,
// since any other signs without complaint and Apple refuses it minutes later. That the certificate is Apple's own is
// the notary service's to say, and codesign's on the Mac that proves the package.
func judgeSignatureReport(report string, binaryPath string) error {
	lines := map[string]bool{}
	for line := range strings.SplitSeq(report, "\n") {
		lines[strings.TrimSpace(line)] = true
	}
	if lines["signature: null"] || lines["cms: null"] {
		return fmt.Errorf("%s carries no signature or only an ad hoc one, which Gatekeeper does not accept, so the "+
			"signing step did not take\n%s", binaryPath, report)
	}
	for _, needed := range []struct{ line, says string }{
		{"flags: CodeSignatureFlags(RUNTIME)", "is not signed for the hardened runtime alone"},
		{"identifier: " + filepath.Base(binaryPath), "is not signed under its own name"},
		{"apple_certificate_profile: developer-id-application", "is not signed by a " +
			"Developer ID Application certificate"},
		{"signature_verifies: true", "carries a signature that was not verified"},
		{"time_stamp_token:", "carries no timestamp"},
	} {
		if !lines[needed.line] {
			return fmt.Errorf("%s %s: rcodesign does not say %q\n%s", binaryPath, needed.says, needed.line, report)
		}
	}
	if lines["signature_verifies: false"] {
		return fmt.Errorf("%s carries a signature or a timestamp that does not verify\n%s", binaryPath, report)
	}
	return nil
}

// notarizeWithFiles is Notarize through rcodesign, which speaks to the same service and waits for the same verdict.
func notarizeWithFiles(binaryPath string, zipPath string, files SigningFiles, progress io.Writer) error {
	if archiveError := archiveBinary(binaryPath, zipPath); archiveError != nil {
		return fmt.Errorf("archiving %s for the notary service: %w", binaryPath, archiveError)
	}
	// Everything rcodesign has to say goes to stderr, Apple's log of the submission included.
	output, outputError := submitToNotary(binaryPath, progress, time.Sleep, func() ([]byte, string, error) {
		output, outputError := exec.Command(files.Signer, fileNotaryArguments(zipPath, files)...).CombinedOutput()
		return output, string(output), outputError
	})
	if outputError != nil {
		return fmt.Errorf("notarizing %s: %w\n%s", binaryPath, outputError, output)
	}
	identifier, judgeError := judgeNotaryOutput(string(output))
	if judgeError != nil {
		return fmt.Errorf("notarizing %s: %w\n%s", binaryPath, judgeError, output)
	}
	return announce(progress, "notarized %s: Accepted, submission %s\n", binaryPath, identifier)
}

// fileNotaryArguments are what rcodesign is given to submit zipPath and wait for its verdict. A test holds the exact
// list, since no test reaches Apple.
func fileNotaryArguments(zipPath string, files SigningFiles) []string {
	return []string{
		"notary-submit",
		"--config-file", "/dev/null",
		"--api-key-file", files.NotaryKey,
		"--wait",
		"--max-wait-seconds", fmt.Sprintf("%.0f", notaryWait.Seconds()),
		zipPath,
	}
}

// The two lines of rcodesign's output that name a submission and its state, as notarization.rs writes them at 0.29.0:
// the first once Apple has taken it, and the second at every poll, the last of them the verdict.
var (
	notarySubmissionLine = regexp.MustCompile(`(?m)^created submission ID: (\S+)$`)
	notaryStateLine      = regexp.MustCompile(`(?m)^poll state after \d+s: (\w+)$`)
)

// judgeNotaryOutput returns the submission's identifier when the last state rcodesign printed is Accepted. rcodesign
// exits with an error on any other verdict, and this doesn't take its exit code for one, for the reason Notarize gives.
func judgeNotaryOutput(output string) (string, error) {
	submission := notarySubmissionLine.FindStringSubmatch(output)
	if submission == nil {
		return "", fmt.Errorf("rcodesign names no submission")
	}
	states := notaryStateLine.FindAllStringSubmatch(output, -1)
	if len(states) == 0 {
		return "", fmt.Errorf("rcodesign names no verdict on submission %s", submission[1])
	}
	if verdict := states[len(states)-1][1]; verdict != "Accepted" {
		return "", fmt.Errorf("the notary service answered %q for submission %s", verdict, submission[1])
	}
	return submission[1], nil
}

// archiveBinary writes a zip at zipPath holding the binary at binaryPath alone, executable, which is how the notary
// service takes a bare executable. A signature sits inside the Mach-O file, so nothing beside the bytes is lost here.
func archiveBinary(binaryPath string, zipPath string) error {
	contents, readError := os.ReadFile(binaryPath)
	if readError != nil {
		return readError
	}
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	header := &zip.FileHeader{Name: filepath.Base(binaryPath), Method: zip.Deflate}
	header.SetMode(0o755)
	entry, createError := writer.CreateHeader(header)
	if createError != nil {
		return createError
	}
	if _, writeError := entry.Write(contents); writeError != nil {
		return writeError
	}
	if closeError := writer.Close(); closeError != nil {
		return closeError
	}
	return os.WriteFile(zipPath, archive.Bytes(), 0o600)
}
