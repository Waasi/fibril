package memory

import (
	"sync"
	"time"
)

type Storage struct {
	mutex   sync.Mutex
	files   map[string]*file
	uploads map[string]map[int64][]byte
	links   map[string]link
	started map[string]time.Time
}

type file struct {
	content     []byte
	mediaType   string
	disposition string
	version     string
}

type link struct {
	method    string
	key       string
	mediaType string
	offset    int64
	size      int64
	expires   time.Time
}
