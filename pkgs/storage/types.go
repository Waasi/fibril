package storage

import (
	"context"
	"time"

	"github.com/waasi/fibril/pkgs/models"
)

type Storage interface {
	Upload(ctx context.Context, upload Upload) (Link, error)
	Check(ctx context.Context, key string) (Stored, error)
	Keep(ctx context.Context, stored Stored, kept Kept) error
	Download(ctx context.Context, key string, lifetime time.Duration) (string, error)
	Delete(ctx context.Context, key string) error
	Clean(ctx context.Context, before time.Time) (int, error)
}

type Server interface {
	Serve(key string, request models.FileRequest) (models.FileAnswer, error)
}

type Upload struct {
	Key      string
	Type     string
	Lifetime time.Duration
}

type Link struct {
	Key       string    `json:"key"`
	ExpiresAt time.Time `json:"expiresAt"`
	Parts     []Part    `json:"parts"`
}

type Part struct {
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers"`
	Offset  int64             `json:"offset"`
	Size    int64             `json:"size"`
}

type Stored struct {
	Key     string
	Type    string
	Size    int64
	Version string
	Start   []byte
}

type Kept struct {
	Key         string
	Type        string
	Disposition string
}

type Settings struct {
	UploadLifetime time.Duration
	ViewLifetime   time.Duration
	CleanAfter     time.Duration
	PublicURL      string
}

type Links struct {
	storage  Storage
	settings Settings
}
