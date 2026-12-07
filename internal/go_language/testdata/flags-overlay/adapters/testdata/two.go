package greeting

// Two is the second adapter's greeting, and nothing in it is wrong.
func Two() string {
	return Hello() + " two"
}
