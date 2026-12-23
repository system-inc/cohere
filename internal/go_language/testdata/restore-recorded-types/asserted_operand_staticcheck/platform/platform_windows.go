package platform

type Source interface {
	Read() int
	Close()
}
