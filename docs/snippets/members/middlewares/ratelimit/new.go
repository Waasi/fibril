package ratelimit

import (
	"time"

	"github.com/waasi/fibril/pkgs/conventions"

	"shop/types"
)

const window = 15 * time.Minute

func New(deps types.Deps) RateLimitMiddleware {
	return RateLimitMiddleware{
		SignInByEmail:           conventions.LimitRequests(10, window, byEmailAndAddress(deps)),
		SignInByAddress:         conventions.LimitRequests(100, window, byAddress(deps)),
		SignUpByAddress:         conventions.LimitRequests(20, window, byAddress(deps)),
		ForgotPasswordByEmail:   conventions.LimitRequests(5, window, byEmail),
		ForgotPasswordByAddress: conventions.LimitRequests(20, window, byAddress(deps)),
		ResetPasswordByAddress:  conventions.LimitRequests(20, window, byAddress(deps)),
	}
}
