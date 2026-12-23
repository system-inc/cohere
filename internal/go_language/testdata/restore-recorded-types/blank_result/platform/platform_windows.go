package platform

type Failure struct{ X int }

func Do() *Failure { return nil }

func Pair() (int, *Failure) { return 0, nil }

func (*Failure) Error() string { return "" }
