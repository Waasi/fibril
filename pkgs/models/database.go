package models

import (
	"fmt"
	"strings"
)

func ParseDatabase(name string) (Database, error) {
	switch database := Database(strings.ToLower(strings.TrimSpace(name))); database {
	case NoDatabase, "none":
		return NoDatabase, nil
	case Mongo:
		return Mongo, nil
	}
	return NoDatabase, fmt.Errorf("%w: %q, choose mongo or none", ErrUnknownDatabase, name)
}
