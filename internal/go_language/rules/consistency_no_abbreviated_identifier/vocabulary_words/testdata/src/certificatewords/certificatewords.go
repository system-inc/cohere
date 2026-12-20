// Package certificatewords declares `cert` and its plural `certs` as a whole name, a prefix, a suffix and a segment,
// beside a dependency's LoadCert called and its Options.Cert set, the standard library's x509.CertPool named as a type
// and its AppendCertsFromPEM called, which are other systems' spellings, and words that hold the same letters.
package certificatewords

import (
	"crypto/x509"
	"listener"
)

func readCertFile(path string) string { // want `Identifier "readCertFile" abbreviates "Cert"\. Use "readCertificateFile"\.`
	return path
}

// The key Cert is the dependency's field, and the value set to it the binding this file declares.
func serve(path string) bool {
	cert := listener.LoadCert(readCertFile(path)) // want `Identifier "cert" should not be abbreviated\. Use "certificate" or a more descriptive name\.`
	return listener.Listen(listener.Options{Cert: cert, Key: path})
}

func trust(pem []byte) *x509.CertPool {
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(pem)
	return pool
}

type bundle struct {
	certPem            []byte   // want `Identifier "certPem" should not be abbreviated\. Use "certificatePem"\.`
	serverCert         string   // want `Identifier "serverCert" should not end with "Cert"\. Use "serverCertificate"\.`
	certs              []string // want `Identifier "certs" should not be abbreviated\. Use "certificates" or a more descriptive name\.`
	certificate        string
	serverCertificates []string
	isCertain          bool
	uncertainty        int
	concertHall        string
}
