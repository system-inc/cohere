package platform

type Items func(yield Yield)

func All() Items { return nil }
