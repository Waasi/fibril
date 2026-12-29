package clerk

import "time"

const (
	SessionCookie = "__session"

	accessTokenType  = "at+jwt"
	pendingSession   = "pending"
	verifiedEmail    = "verified"
	userCreated      = "user.created"
	userUpdated      = "user.updated"
	userDeleted      = "user.deleted"
	secretPrefix     = "whsec_"
	secretKeyPrefix  = "sk_"
	signatureVersion = "v1,"

	clockDifference  = 5 * time.Second
	fetchTimeout     = 10 * time.Second
	refreshInterval  = 10 * time.Second
	retryInterval    = time.Second
	webhookTolerance = 5 * time.Minute
	saveAttempts     = 5
)
