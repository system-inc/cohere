package adamic

import mathbits "math/bits"

// numberSet is a set of the numbers below the one it was made for, a bit each.
type numberSet []uint64

func newNumberSet(count int) numberSet {
	return make(numberSet, (count+63)/64)
}

// add puts number in the set, and is whether it wasn't there.
func (set numberSet) add(number uint32) bool {
	bit := uint64(1) << (number % 64)
	isNew := set[number/64]&bit == 0
	set[number/64] |= bit
	return isNew
}

func (set numberSet) holds(number uint32) bool {
	return set[number/64]&(1<<(number%64)) != 0
}

// appendTo is numbers with each of the set's after them, lowest first.
func (set numberSet) appendTo(numbers []uint32) []uint32 {
	for place, bits := range set {
		for ; bits != 0; bits &= bits - 1 {
			numbers = append(numbers, uint32(place*64+mathbits.TrailingZeros64(bits)))
		}
	}
	return numbers
}
