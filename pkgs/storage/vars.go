package storage

import "regexp"

var (
	uploadPattern = regexp.MustCompile(`^uploads/[A-Z2-7]{26}-([1-9][0-9]{0,9})$`)
	keptPattern   = regexp.MustCompile(`^(files|public)/[A-Z2-7]{26}$`)
)
