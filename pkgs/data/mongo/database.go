package mongo

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/joho/godotenv"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

func Open() (Database, error) {
	if err := LoadEnvironment(); err != nil {
		return Database{}, err
	}
	address, name := os.Getenv(AddressVariable), os.Getenv(DatabaseVariable)
	if address == "" || name == "" {
		return Database{}, ErrNotConfigured
	}
	return NewDatabase(address, name)
}

func Connect(ctx context.Context) (Database, error) {
	database, err := Open()
	if err != nil {
		return Database{}, err
	}
	if err := database.Ping(ctx); err != nil {
		hosts := hostsOf(os.Getenv(AddressVariable))
		return Database{}, errors.Join(fmt.Errorf("%w at %s: %w", ErrUnreachable, hosts, err), database.Close(ctx))
	}
	return database, nil
}

func hostsOf(address string) string {
	_, location, hasScheme := strings.Cut(address, "://")
	if !hasScheme {
		return "the address in " + AddressVariable
	}
	hosts := location[strings.LastIndex(location, "@")+1:]
	if end := strings.IndexAny(hosts, "/?"); end >= 0 {
		hosts = hosts[:end]
	}
	return cmp.Or(hosts, "the address in "+AddressVariable)
}

func LoadEnvironment() error {
	folder, err := os.Getwd()
	if err != nil {
		return err
	}
	for current := folder; ; current = filepath.Dir(current) {
		if _, err := os.Stat(filepath.Join(current, "go.mod")); err == nil {
			folder = current
			break
		}
		if current == filepath.Dir(current) {
			break
		}
	}
	if err := godotenv.Load(filepath.Join(folder, environmentFilename)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("read %s: %w", environmentFilename, err)
	}
	return nil
}

func (database Database) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()
	return database.Client().Ping(ctx, readpref.Primary())
}

func (database Database) Close(ctx context.Context) error {
	return database.Client().Disconnect(ctx)
}
