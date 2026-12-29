package migrate

import (
	"context"
	"io"
	"time"
)

type Step[DB any] func(ctx context.Context, database DB) error

type Migration[DB any] struct {
	Version int64
	Name    string
	Up      Step[DB]
	Down    Step[DB]
}

type Applied struct {
	Version   int64     `bson:"_id"`
	Name      string    `bson:"name"`
	AppliedAt time.Time `bson:"appliedAt"`
}

type History interface {
	Applied(ctx context.Context) ([]Applied, error)
	Record(ctx context.Context, applied Applied) error
	Forget(ctx context.Context, version int64) error
}

type State struct {
	Version     int64
	Name        string
	Applied     bool
	MissingCode bool
}

type Runner[DB any] struct {
	database   DB
	history    History
	migrations []Migration[DB]
	output     io.Writer
	afterUp    []Step[DB]
	isDryRun   bool
}
