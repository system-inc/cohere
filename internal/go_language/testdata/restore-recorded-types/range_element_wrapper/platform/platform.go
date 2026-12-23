package platform

type Base struct{}

func (Base) Logf(format string, arguments ...any) {}

type Item struct{ Base }

type List []Item

func Items() List { return nil }
