package comments

import "fmt"

// An example's output comment is what the program prints, compared by go test, never our prose, so the word in it is
// not read; an ordinary comment in the same example is.
func ExampleRing() {
	// Rings the door adapter once. // want `The comment's "door" says "door"`
	fmt.Println("door")
	// Output: door
}
