package platform

type Item struct{}

type Items *Pair

type Pair [2]Item

func All() Items { return nil }
