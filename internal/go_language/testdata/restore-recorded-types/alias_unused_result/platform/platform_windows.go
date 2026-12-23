package platform

type Name = string

type T struct{ X int }

func (*T) String() Name { return "" }
