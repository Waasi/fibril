package disk

import (
	"sync"
	"time"
)

type Storage struct {
	folder string
	secret []byte
	mutex  *sync.RWMutex
}

type details struct {
	Type        string    `json:"type"`
	Disposition string    `json:"disposition,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
}
