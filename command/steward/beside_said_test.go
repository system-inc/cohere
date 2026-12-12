package main

import (
	"bytes"
	"testing"
)

// What a check beside the steps said is kept to its last checkOutputMost bytes once it holds twice that, its parts in
// order and bound for their streams as they were said, and the bytes dropped from its start are counted.
func TestWhatACheckBesideSaidKeepsItsLastBytes(test *testing.T) {
	test.Parallel()
	said := &besideSaid{}
	first := bytes.Repeat([]byte("a"), checkOutputMost)
	second := bytes.Repeat([]byte("b"), checkOutputMost)
	third := bytes.Repeat([]byte("c"), checkOutputMost/2+1)
	if _, writeError := said.Write(first); writeError != nil {
		test.Fatal(writeError)
	}
	said.addAccount(string(second))
	if _, writeError := said.Write(third); writeError != nil {
		test.Fatal(writeError)
	}
	kept := []byte{}
	accounts := []bool{}
	for _, part := range said.taken() {
		kept = append(kept, part.text...)
		accounts = append(accounts, part.account)
	}
	total := len(first) + len(second) + len(third)
	if len(kept) != checkOutputMost || said.dropped() != total-checkOutputMost {
		test.Fatalf("it keeps %d bytes and counts %d dropped, want %d kept and %d dropped", len(kept),
			said.dropped(), checkOutputMost, total-checkOutputMost)
	}
	if want := append(bytes.Clone(second[len(third):]), third...); !bytes.Equal(kept, want) ||
		len(accounts) != 2 || !accounts[0] || accounts[1] {
		test.Errorf("it keeps parts bound for the account %v, not the last bytes said, the account's then the "+
			"errors'", accounts)
	}
}
