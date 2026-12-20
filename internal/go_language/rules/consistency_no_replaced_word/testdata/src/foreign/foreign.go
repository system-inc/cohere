// Package foreign is another package's names, which allowed uses, embeds, implements and re-exports: each is judged
// here, where it is declared, and never there.
package foreign

// Opener's method names the method of every type implementing it.
type Opener interface {
	OpenDoor()
}

// DoorBell is embedded by allowed's type, which names its field for it.
type DoorBell struct{}

// DoorValue is re-exported by allowed under its own name.
var DoorValue = 1
