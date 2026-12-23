package platform

type Sealed interface{ sealed() }

type Variant struct{}

func Get() Variant { return Variant{} }
