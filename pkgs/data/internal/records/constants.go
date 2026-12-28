package records

import "time"

const (
	FamilyField      = "familyId"
	UserField        = "userId"
	CreatedField     = "createdAt"
	ExpiresField     = "expiresAt"
	InvalidatedField = "invalidatedAt"

	undoTimeout = 5 * time.Second
)
