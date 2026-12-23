package platform

type Item struct{}

type Items func(yield Yield)

type Yield func(item Item) bool

func All() Items { return nil }
