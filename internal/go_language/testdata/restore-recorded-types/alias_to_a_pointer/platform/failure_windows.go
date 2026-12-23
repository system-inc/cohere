package platform

type Failure struct{ X int }

func (*Failure) Error() string { return "" }
