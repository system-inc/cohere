// Command verify_signature runs the release's own VerifySignature on one binary and prints its verdict.
//
//	go run ./internal/release/tools/verify_signature <binary>
//
// It exits 0 when the binary carries a real signature, 1 when VerifySignature refuses it, and 2 when it is
// not given exactly one binary, so a mistyped call never reads as a refusal.
//
// release.yml runs it on every release, on a copy of the darwin-arm64 binary re-signed ad hoc, which it must
// refuse as ad hoc, and on the signed binary when signing is configured, which it must pass. That is the live
// proof of how VerifySignature reads codesign. Its tests answer from recordings through a stand-in that hands
// back one buffer, so they cannot show that runCodesign reads the stream codesign really writes: `--display`
// writes only to stderr, and a reader of stdout alone would see nothing there and pass an ad hoc signature.
package main

import (
	"fmt"
	"os"

	"github.com/system-inc/cohere/internal/release/packaging"
)

func main() {
	if len(os.Args) != 2 {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintln(os.Stderr, "usage: verify_signature <binary>")
		os.Exit(2)
	}
	if verifySignatureError := release.VerifySignature(os.Args[1]); verifySignatureError != nil {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintln(os.Stderr, "verify_signature: refused:", verifySignatureError)
		os.Exit(1)
	}
	// Ignored: the exit code is the verdict, and this line only reports it.
	fmt.Println("verify_signature: passed:", os.Args[1], "carries a real signature")
}
