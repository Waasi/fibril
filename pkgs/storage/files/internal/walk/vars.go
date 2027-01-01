package walk

import (
	"reflect"

	"github.com/waasi/fibril/pkgs/models"
)

var FileType = reflect.TypeFor[models.StoredFile]()
