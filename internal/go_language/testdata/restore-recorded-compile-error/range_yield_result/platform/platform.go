package platform

type Walk func(yield Yield)

func Items() Walk { return func(yield Yield) {} }
