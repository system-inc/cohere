package platform

type Cause struct{ X int }

func (*Cause) Error() string { return "" }
