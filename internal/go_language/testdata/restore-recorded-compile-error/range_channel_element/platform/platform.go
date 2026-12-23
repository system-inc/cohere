package platform

type Item struct{}

type Items chan Item

func All() Items { return nil }
