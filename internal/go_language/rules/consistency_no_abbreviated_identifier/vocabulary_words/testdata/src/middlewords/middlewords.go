// Package middlewords declares shortened words between two others, `sig` and `ext` with their three meanings, `avg` and
// `btn`, beside the standard library's x509.ExtKeyUsage, filepath.Ext and flag.Args, which are Go's spellings, and
// words that hold the same letters.
package middlewords

import (
	"crypto/x509"
	"flag"
	"path/filepath"
)

type signArgsShape struct { // want `Identifier "signArgsShape" abbreviates "Args"\. Use "signArgumentsShape"\.`
	rawSig       string  // want `Identifier "rawSig" should not end with "Sig"\. Use "rawSignature", "rawSignal" or "rawSignificant", whichever it means\.`
	avgRating    float64 // want `Identifier "avgRating" should not be abbreviated\. Use "averageRating"\.`
	submitBtn    string  // want `Identifier "submitBtn" should not end with "Btn"\. Use "submitButton"\.`
	signature    string
	memberOptsIn bool // want `Identifier "memberOptsIn" abbreviates "Opts"\. Use "Options" for options, or a name with "opted" where somebody opts in or out\.`
	designCount  int
}

func readConfigKind(path string) string { // want `Identifier "readConfigKind" abbreviates "Config"\. Use "readConfigurationKind"\.`
	fileExt := filepath.Ext(path) // want `Identifier "fileExt" should not end with "Ext"\. Use "fileExtension", "fileExternal" or "fileExtended", whichever it means\.`
	return fileExt
}

func usages(certificate *x509.Certificate) []x509.ExtKeyUsage {
	return certificate.ExtKeyUsage
}

func nextContext(text string) string {
	return text + flag.Arg(0) + readConfigKind(text)
}
