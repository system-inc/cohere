package rule

// Stub is a rule that exists and does nothing: the name, aliases, option arity, whether it needs options and the
// package its Run lives in, with no code behind them. It registers through Register like a Registration does, so a
// test binary that links no rule package can still tell the config loader which rules exist. Binding a Stub accepts
// any options and yields a rule that listens to nothing.
//
// It lives here because Registrant's one method is unexported, and a Stub is a Registrant without a typed Rule.
type Stub struct {
	Name            string
	Aliases         []string
	Arity           OptionArity
	RequiresOptions bool
	RunPackage      string
}

// entry is the stub as the framework holds it.
func (stub Stub) entry() (Entry, error) {
	traits := Traits{Name: stub.Name, Aliases: stub.Aliases}
	bound := Bound{Traits: traits, Run: func(Context) Listeners { return Listeners{} }}
	entry := Entry{
		Traits:          traits,
		Arity:           stub.Arity,
		RequiresOptions: stub.RequiresOptions,
		Unconfigured:    bound,
		RunPackage:      stub.RunPackage,
	}
	if stub.Arity != OptionArityNone {
		entry.Bind = func([]byte, OptionsBase) (Bound, error) { return bound, nil }
	}
	return entry, nil
}
