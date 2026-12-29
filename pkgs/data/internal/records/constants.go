package records

import "time"

const (
	FamilyField      = "familyId"
	UserField        = "userId"
	CreatedField     = "createdAt"
	ExpiresField     = "expiresAt"
	InvalidatedField = "invalidatedAt"

	HashField   = "hash"
	DigestField = "digest"

	tokenSeparator = "."
	undoTimeout    = 5 * time.Second
)
