// answerDigest, which the class list's and the lookup's records still compare by (#1mcvp3r). The
// signature record holds Tailwind's text instead (#fje72wc), so nothing here is the signature record's.
package tailwind

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// answerDigest is the first 16 hex digits of the SHA-256 of lines, one to a line. 64 bits keeps a record of
// digests small while leaving a chance collision out of reach for a few hundred roots.
func answerDigest(lines []string) string {
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n") + "\n"))
	return hex.EncodeToString(sum[:8])
}
