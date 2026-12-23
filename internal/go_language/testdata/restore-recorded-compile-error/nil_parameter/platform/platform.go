package platform

type Register func(Handler)

func Registrar() Register { return nil }
