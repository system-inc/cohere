// One class of the signature record's population and this port's answer for it, beside Tailwind's, as the
// record digests it (#1mcvp3r). signature_record.go says what the record holds.
package tailwind

// SignatureSide is one feature set's answer for a class: the state and, when exact, the signature's hash.
type SignatureSide struct {
	State SignatureState
	Hash  string
}

// SignatureRow is one class of the population, with this port's answer under the plugin's default
// features, collapse on, and with collapse off.
type SignatureRow struct {
	ClassName   string
	IsTarget    bool
	Collapsed   SignatureSide
	Uncollapsed SignatureSide
}

// TailwindSignature is Tailwind's answer for one class, as signatures.mjs prints it: the hash of its
// signature with collapse on and off, `-` where it compiles to nothing, and the properties the collapsed
// signature declares, space-joined and sorted.
type TailwindSignature struct {
	Collapsed   string
	Uncollapsed string
	Properties  string
}

// signatureSide is one feature set's answer for a class.
func signatureSide(compiler *SignatureCompiler, className string, features SignatureFeatures) SignatureSide {
	signature, state := compiler.ClassSignature(className, features)
	if state != SignatureExact {
		return SignatureSide{State: state}
	}
	return SignatureSide{State: state, Hash: signatureHash(signature)}
}

// Line is the row's digested line as this port answers it: the class, then each side's hash, `-` for a
// class that compiles to nothing, or `?` for one it cannot compile.
func (row SignatureRow) Line() string {
	side := func(answer SignatureSide) string {
		switch answer.State {
		case SignatureExact:
			return answer.Hash
		case SignatureNone:
			return "-"
		}
		return "?"
	}
	return row.ClassName + "\t" + side(row.Collapsed) + "\t" + side(row.Uncollapsed)
}

// TailwindLine is the row's digested line as Tailwind answers it, with `?` on a side this port cannot
// compile, so the line says what the port is held to and nothing it is not.
func (row SignatureRow) TailwindLine(tailwind TailwindSignature) string {
	side := func(answer SignatureSide, hash string) string {
		if answer.State == SignatureUnknown {
			return "?"
		}
		return hash
	}
	return row.ClassName + "\t" + side(row.Collapsed, tailwind.Collapsed) + "\t" +
		side(row.Uncollapsed, tailwind.Uncollapsed)
}

// IsUnknown is whether the row is bounded rather than digested: its collapsed signature, the one the pass
// compares, is one this port cannot compile.
func (row SignatureRow) IsUnknown() bool {
	return row.Collapsed.State == SignatureUnknown
}
