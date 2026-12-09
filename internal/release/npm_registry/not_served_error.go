package npm_registry

import (
	"fmt"
	"strings"
	"time"
)

// NotServedError is a wait that reached its bound with packages still unserved.
type NotServedError struct {
	Version  string
	Bound    time.Duration
	Unserved []Unserved
}

func (notServedError *NotServedError) Error() string {
	reasons := make([]string, 0, len(notServedError.Unserved))
	for _, unserved := range notServedError.Unserved {
		reasons = append(reasons, unserved.Package+" ("+unserved.Reason+")")
	}
	return fmt.Sprintf(
		"%s did not serve %d of the packages at %s within %s: %s",
		Registry,
		len(notServedError.Unserved),
		notServedError.Version,
		notServedError.Bound,
		strings.Join(reasons, ", "),
	)
}
