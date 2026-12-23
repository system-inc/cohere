package platform

type Outer struct {
	First
	Second
}

type First struct{ Closed bool }

type Second struct{}
