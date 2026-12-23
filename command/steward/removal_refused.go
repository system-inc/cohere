package main

// removalRefused is why a checkout isn't to go: it stands where it stood, as it was.
type removalRefused struct {
	reason string
}

func (refused *removalRefused) Error() string {
	return refused.reason
}
