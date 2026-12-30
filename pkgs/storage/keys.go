package storage

import (
	"crypto/rand"
	"fmt"
	"strconv"
	"strings"
)

func NewUploadKey(size int64) string {
	return uploadFolder + rand.Text() + "-" + strconv.FormatInt(size, 10)
}

func NewKey(isPublic bool) string {
	if isPublic {
		return publicFolder + rand.Text()
	}
	return privateFolder + rand.Text()
}

func UploadSize(key string) (int64, error) {
	parts := uploadPattern.FindStringSubmatch(key)
	if parts == nil {
		return 0, invalidKey(key)
	}
	size, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || size > MaximumSize {
		return 0, invalidKey(key)
	}
	return size, nil
}

func CheckKey(key string) error {
	if keptPattern.MatchString(key) {
		return nil
	}
	_, err := UploadSize(key)
	return err
}

func CheckKept(key string) error {
	if !keptPattern.MatchString(key) {
		return invalidKey(key)
	}
	return nil
}

func IsPublic(key string) bool {
	return keptPattern.MatchString(key) && strings.HasPrefix(key, publicFolder)
}

func invalidKey(key string) error {
	return fmt.Errorf("%w: %.60q", ErrInvalidKey, key)
}
