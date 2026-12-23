package platform

type Failure struct{ *Cause }

func Do() *Failure { return nil }
