// Package directory stands in for a package we do not own, whose names hold `admin`. The rule is not run over it: its
// names are the ones adminwords must be allowed to call and set.
package directory

// Options is the dependency's own type, so its Admin field keeps the dependency's spelling wherever it is set.
type Options struct {
	Admin bool
}

// Admin is the dependency's own function, so a call of it declares nothing.
func Admin(name string) bool {
	return name != ""
}

// Grant takes the dependency's Options.
func Grant(options Options) bool {
	return options.Admin
}
