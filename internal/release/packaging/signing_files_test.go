package release

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Signing from files runs rcodesign and reaches Apple, which no test does, so these hold what a release gives rcodesign
// and how it reads the answers, against what rcodesign 0.29.0 printed on GitHub's Linux on 2026-12-23 (rehearsal
// 51425965775). It read a Go program, `func main() {}`, built for darwin/arm64 and signed with a Developer ID
// certificate made there and thrown away (developer_id.yml), signed with no certificate (ad_hoc.yml), and as Go's
// linker leaves it (linker_signed.yml); and the same program for darwin/amd64, which the linker doesn't sign
// (unsigned.yml).

// recordedSignatureReport is one of those reports, byte for byte.
func recordedSignatureReport(test *testing.T, name string) string {
	test.Helper()
	report, readError := os.ReadFile(filepath.Join("testdata", "rcodesign", name))
	if readError != nil {
		test.Fatal(readError)
	}
	return string(report)
}

// signedBinaryPath is the binary the reports are read for, whose name is the identifier it was signed under.
const signedBinaryPath = "/release/dist/cohere-darwin-arm64/bin/cohere"

func TestASignatureReportOfADeveloperIdSignaturePasses(test *testing.T) {
	test.Parallel()

	report := recordedSignatureReport(test, "developer_id.yml")
	if judgeSignatureReportError := judgeSignatureReport(report, signedBinaryPath); judgeSignatureReportError != nil {
		test.Fatalf("a Developer ID signature was refused: %v", judgeSignatureReportError)
	}
}

// Every signature a release must not ship is refused for its own reason: the three rcodesign printed with nothing
// changed, and the good one with the one line that would tell each other fault.
func TestASignatureReportOfAnyOtherSignatureIsRefusedSayingWhy(test *testing.T) {
	test.Parallel()

	good := recordedSignatureReport(test, "developer_id.yml")
	// changed is the good report with one line's text replaced, which must be there to replace.
	changed := func(from string, to string) string {
		if !strings.Contains(good, from) {
			test.Fatalf("the recorded report holds no %q to change", from)
		}
		return strings.Replace(good, from, to, 1)
	}
	for _, refused := range []struct {
		name   string
		report string
		says   string
	}{
		{"no signature", recordedSignatureReport(test, "unsigned.yml"), "no signature or only an ad hoc one"},
		{"what Go's linker leaves", recordedSignatureReport(test, "linker_signed.yml"), "only an ad hoc one"},
		{"an ad hoc signature", recordedSignatureReport(test, "ad_hoc.yml"), "only an ad hoc one"},
		{"no hardened runtime", changed("CodeSignatureFlags(RUNTIME)", "CodeSignatureFlags(0x0)"), "hardened runtime"},
		{"the linker's name", changed("identifier: cohere", "identifier: a.out"), "under its own name"},
		{"another kind of certificate", changed("profile: developer-id-application", "profile: apple-development"),
			"Developer ID Application certificate"},
		{"no timestamp", changed("time_stamp_token:", "time_stamp_token: null"), "no timestamp"},
		{"one signature that doesn't verify", changed("signature_verifies: true", "signature_verifies: false"),
			"does not verify"},
		{"nothing at all", "", "hardened runtime"},
	} {
		judgeSignatureReportError := judgeSignatureReport(refused.report, signedBinaryPath)
		if judgeSignatureReportError == nil {
			test.Errorf("%s was accepted", refused.name)
			continue
		}
		if !strings.Contains(judgeSignatureReportError.Error(), refused.says) {
			test.Errorf("%s was refused without saying %q: %v", refused.name, refused.says, judgeSignatureReportError)
		}
	}
}

var filesToSignWith = SigningFiles{
	Signer:              "/tools/rcodesign",
	Certificate:         "/secrets/certificate.p12",
	CertificatePassword: "/secrets/password",
	NotaryKey:           "/secrets/notary.json",
}

func TestRcodesignIsGivenExactlyItsArguments(test *testing.T) {
	test.Parallel()

	want := []string{"sign", "--config-file", "/dev/null", "--p12-file", "/secrets/certificate.p12",
		"--p12-password-file", "/secrets/password", "--code-signature-flags", "runtime",
		"--binary-identifier", "cohere", signedBinaryPath}
	if arguments := fileSigningArguments(signedBinaryPath, filesToSignWith); !slices.Equal(arguments, want) {
		test.Errorf("rcodesign signs with %q, want %q", arguments, want)
	}

	want = []string{"notary-submit", "--config-file", "/dev/null", "--api-key-file", "/secrets/notary.json", "--wait",
		"--max-wait-seconds", "1200", "cohere.zip"}
	if arguments := fileNotaryArguments("cohere.zip", filesToSignWith); !slices.Equal(arguments, want) {
		test.Errorf("rcodesign notarizes with %q, want %q", arguments, want)
	}
}

// The notary's answers are written here as rcodesign 0.29.0's source writes them (notarization.rs), since only a real
// submission makes them and no rehearsal holds Apple's key. The refusal in the middle was recorded, from a key Apple
// doesn't know.
func TestOnlyAnAcceptedSubmissionIsNotarized(test *testing.T) {
	test.Parallel()

	const submitted = "creating Notary API submission for cohere.zip (sha256: 30b5)\n" +
		"created submission ID: 2efe2717-52ef-43a5-96dc-0797e4ca1041\n" +
		"poll state after 0s: InProgress\n"
	identifier, judgeNotaryOutputError := judgeNotaryOutput(submitted + "poll state after 41s: Accepted\n" +
		"notary log> {\n")
	if judgeNotaryOutputError != nil || identifier != "2efe2717-52ef-43a5-96dc-0797e4ca1041" {
		test.Fatalf("an accepted submission read as %q, %v", identifier, judgeNotaryOutputError)
	}

	for _, refused := range []struct{ output, says string }{
		{submitted, `answered "InProgress"`},
		{submitted + "poll state after 41s: Invalid\n", `answered "Invalid"`},
		{"creating Notary API submission for signed.zip (sha256: 30b5)\nError: appstore connect error:\n" +
			"POST https://appstoreconnect.apple.com/notary/v2/submissions\nUnauthenticated\n", "names no submission"},
		{"created submission ID: 2efe2717\nS3 upload completed successfully\n", "names no verdict"},
		{"", "names no submission"},
		// Apple's log is quoted a line at a time, and nothing in it is a state.
		{submitted + "notary log> poll state after 1s: Accepted\n", `answered "InProgress"`},
	} {
		_, judgeNotaryOutputError := judgeNotaryOutput(refused.output)
		if judgeNotaryOutputError == nil {
			test.Errorf("%q was read as accepted", refused.output)
			continue
		}
		if !strings.Contains(judgeNotaryOutputError.Error(), refused.says) {
			test.Errorf("refused without saying %q: %v", refused.says, judgeNotaryOutputError)
		}
	}
}

func TestTheNotaryArchiveHoldsTheBinaryAloneAndExecutable(test *testing.T) {
	test.Parallel()

	directory := test.TempDir()
	binaryPath := filepath.Join(directory, "cohere-swift")
	contents := bytes.Repeat([]byte("signed "), 4096)
	if writeError := os.WriteFile(binaryPath, contents, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	zipPath := filepath.Join(directory, "cohere-swift.zip")
	if archiveBinaryError := archiveBinary(binaryPath, zipPath); archiveBinaryError != nil {
		test.Fatal(archiveBinaryError)
	}

	reader, openError := zip.OpenReader(zipPath)
	if openError != nil {
		test.Fatal(openError)
	}
	defer reader.Close() // Ignored: the archive was only read, so a failed close loses nothing.
	if len(reader.File) != 1 || reader.File[0].Name != "cohere-swift" || reader.File[0].Mode().Perm() != 0o755 {
		test.Fatalf("the archive holds %d files, the first %s, %v", len(reader.File), reader.File[0].Name,
			reader.File[0].Mode())
	}
	entry, openError := reader.File[0].Open()
	if openError != nil {
		test.Fatal(openError)
	}
	defer entry.Close() // Ignored: the entry was only read, so a failed close loses nothing.
	archived, readError := io.ReadAll(entry)
	if readError != nil || !bytes.Equal(archived, contents) {
		test.Fatalf("the archive holds %d bytes of the binary's %d: %v", len(archived), len(contents), readError)
	}
}

// A release names one road to a signature, whole, or none. The refusal is Build's, before it asks git anything.
func TestABuildRefusesTwoSigningRoadsAndHalfOfOne(test *testing.T) {
	test.Parallel()

	half := filesToSignWith
	half.CertificatePassword = ""
	for _, refused := range []struct {
		name    string
		signing Signing
		says    string
	}{
		{"files beside an identity", Signing{Identity: "Developer ID", Files: filesToSignWith}, "names both"},
		{"files beside a notary profile", Signing{KeychainProfile: "notary", Files: filesToSignWith}, "names both"},
		{"files with no password", Signing{Files: half}, "needs the certificate's password"},
		{"a notary key alone", Signing{Files: SigningFiles{NotaryKey: "key"}}, "needs rcodesign"},
	} {
		answer := &givenAnswer{isContained: false}
		_, buildError := build(Options{
			ModuleDirectory: test.TempDir(),
			OutputDirectory: test.TempDir(),
			Version:         stampedVersion,
			Signing:         refused.signing,
		}, answer.contains)
		if buildError == nil || !strings.Contains(buildError.Error(), refused.says) {
			test.Errorf("%s: want a refusal saying %q, got %v", refused.name, refused.says, buildError)
		}
		if answer.askedCommit != "" {
			test.Errorf("%s: git was asked about %s before the refusal", refused.name, answer.askedCommit)
		}
	}
	for _, signing := range []Signing{
		{},
		{Identity: "Developer ID", KeychainProfile: "notary"},
		{Files: filesToSignWith},
	} {
		if requireOneSigningRoadError := requireOneSigningRoad(signing); requireOneSigningRoadError != nil {
			test.Errorf("%+v is one road or none, and was refused: %v", signing, requireOneSigningRoadError)
		}
	}
}

// What the summary says of a release signed from files is what it says of one signed from a keychain.
func TestSigningFromFilesCountsAsSigning(test *testing.T) {
	test.Parallel()

	unnotarized := filesToSignWith
	unnotarized.NotaryKey = ""
	state := DescribeSigningState(Signing{Files: filesToSignWith})
	if !strings.Contains(state, "signed and notarized") {
		test.Errorf("a release signed and notarized from files says %q", state)
	}
	state = DescribeSigningState(Signing{Files: unnotarized})
	if !strings.Contains(state, "signed but not notarized") {
		test.Errorf("a release signed from files with no notary key says %q", state)
	}
}
