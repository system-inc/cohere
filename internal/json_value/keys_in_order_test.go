package json_value

import (
	"slices"
	"testing"
)

// The keys come back in written order, which no Go map can give, nested objects contribute none of theirs, and a
// key written twice is there twice.
func TestObjectKeysInOrderKeepsTheWrittenOrder(test *testing.T) {
	test.Parallel()
	cases := []struct {
		text string
		want []string
	}{
		{`{}`, nil},
		{`{"zebra":1,"apple":{"inner":2},"mango":[3]}`, []string{"zebra", "apple", "mango"}},
		{`{"default":"./a.css","style":"./b.css"}`, []string{"default", "style"}},
		{`{"twice":1,"once":2,"twice":3}`, []string{"twice", "once", "twice"}},
	}
	for _, aCase := range cases {
		test.Run(aCase.text, func(test *testing.T) {
			test.Parallel()
			keys, keysError := ObjectKeysInOrder([]byte(aCase.text))
			if keysError != nil {
				test.Fatal(keysError)
			}
			if !slices.Equal(keys, aCase.want) {
				test.Errorf("got %v, want %v", keys, aCase.want)
			}
		})
	}
}

func TestObjectKeysInOrderRefusesWhatIsNotAnObject(test *testing.T) {
	test.Parallel()
	for _, text := range []string{`[]`, `"text"`, `{"open":`, ``} {
		if keys, keysError := ObjectKeysInOrder([]byte(text)); keysError == nil {
			test.Errorf("%q read as an object with keys %v", text, keys)
		}
	}
}
