// One root of the signature record: the digest of its exact rows, where its unknown rows fall and each row's
// property set (#1mcvp3r). signature_record.go says what the record holds.
package tailwind

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// SignatureRecordRoot is one root's rows in name order: a digest over the lines of those this port answered
// exactly or with nothing, which unknown, and each one's property set as an index into Sets.
type SignatureRecordRoot struct {
	Digest  string
	Unknown []bool
	Sets    []int
}

// DigestMatches is whether rows, this port's answers for the root, digest as the record holds.
func (recorded SignatureRecordRoot) DigestMatches(rows []SignatureRow) bool {
	var lines []string
	for _, row := range rows {
		if !row.IsUnknown() {
			lines = append(lines, row.Line())
		}
	}
	return signatureRecordDigest(lines) == recorded.Digest
}

// signatureRecordDigest is answerDigest over a root's digested lines, or `-` for a root with none.
func signatureRecordDigest(lines []string) string {
	if len(lines) == 0 {
		return "-"
	}
	return answerDigest(lines)
}

// answerDigest is the first 16 hex digits of the SHA-256 of lines, one to a line. 64 bits keeps a record of
// digests small while leaving a chance collision out of reach for a few hundred roots.
func answerDigest(lines []string) string {
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n") + "\n"))
	return hex.EncodeToString(sum[:8])
}
