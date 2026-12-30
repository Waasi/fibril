package memory

import "time"

func New() *Storage {
	return &Storage{
		files:   map[string]*file{},
		uploads: map[string]map[int64][]byte{},
		links:   map[string]link{},
		started: map[string]time.Time{},
	}
}
