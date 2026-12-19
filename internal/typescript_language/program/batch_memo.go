package program

import "sync"

// batchCell is one question's answer, asked of the base once.
type batchCell[Value any] struct {
	once  sync.Once
	value Value
}

// batchMemo answers each key from its base once, however many ask at the same time.
type batchMemo[Key comparable, Value any] struct {
	cells sync.Map
}

func (memo *batchMemo[Key, Value]) get(key Key, ask func() Value) Value {
	loaded, _ := memo.cells.LoadOrStore(key, &batchCell[Value]{})
	cell, isCell := loaded.(*batchCell[Value])
	if !isCell {
		// Invariant: this method is the only writer of cells, and it stores nothing else.
		panic("program: a batch memo holds a cell of another type")
	}
	cell.once.Do(func() { cell.value = ask() })
	return cell.value
}

// length is how many keys have been asked.
func (memo *batchMemo[Key, Value]) length() int {
	count := 0
	memo.cells.Range(func(any, any) bool {
		count++
		return true
	})
	return count
}
