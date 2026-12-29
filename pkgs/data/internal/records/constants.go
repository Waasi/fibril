package records

import "time"

const (
	FamilyField      = "familyId"
	UserField        = "userId"
	CreatedField     = "createdAt"
	ExpiresField     = "expiresAt"
	InvalidatedField = "invalidatedAt"
	ReplacementField = "replacement"

	HashField   = "hash"
	DigestField = "digest"

	tokenSeparator = "."
	sealPurpose    = "replacement of a refresh token"
	sealKeyLength  = 32
	undoTimeout    = 5 * time.Second
)
