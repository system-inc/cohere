package platform

type Cancel func()

func Start() Cancel { return func() {} }
