package platform

import "sync"

type inner struct{ mutex sync.Mutex }
