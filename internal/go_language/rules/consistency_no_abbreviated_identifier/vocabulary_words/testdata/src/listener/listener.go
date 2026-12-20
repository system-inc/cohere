// Package listener stands in for a package we do not own, whose names hold `cert`, as a TLS library's do. The rule
// is not run over it: its names are the ones certificatewords must be allowed to call and set.
package listener

// Options is the dependency's own type, so its Cert field keeps the dependency's spelling wherever it is set.
type Options struct {
	Cert string
	Key  string
}

// LoadCert is the dependency's own function, so a call of it declares nothing.
func LoadCert(path string) string {
	return path
}

// Listen takes the dependency's Options.
func Listen(options Options) bool {
	return options.Cert != "" && options.Key != ""
}
