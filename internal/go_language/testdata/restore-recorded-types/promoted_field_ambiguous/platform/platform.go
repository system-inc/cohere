package platform

type Outer struct {
	First
	Second
}

type base struct{ Closed bool }

type First struct{ base }
