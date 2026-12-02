// One feature set's answer for a class of the signature record's population (#1mcvp3r, #fje72wc).
// signature_record.go says what the record holds.
package tailwind

// SignatureSide is one feature set's answer for a class: the state and, when exact, the signature.
type SignatureSide struct {
	State     SignatureState
	Signature string
}

// signatureSide is one feature set's answer for a class.
func signatureSide(compiler *SignatureCompiler, className string, features SignatureFeatures) SignatureSide {
	signature, state := compiler.ClassSignature(className, features)
	return SignatureSide{State: state, Signature: signature}
}

// Printed is the side as a failure prints it: the signature, `-` for a class that compiles to nothing, or
// `?` for one this port cannot compile.
func (side SignatureSide) Printed() string {
	switch side.State {
	case SignatureExact:
		return side.Signature
	case SignatureNone:
		return "-"
	}
	return "?"
}

// Agrees is whether this side answers as Tailwind's signature does. A side this port cannot compile
// agrees with anything, since it claims nothing; the record's list of unknown classes holds where those
// fall.
func (side SignatureSide) Agrees(tailwindSignature string) bool {
	switch side.State {
	case SignatureExact:
		return side.Signature == tailwindSignature
	case SignatureNone:
		return tailwindSignature == ""
	}
	return true
}
