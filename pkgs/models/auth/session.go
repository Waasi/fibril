package auth

import (
	"cmp"
	"errors"
	"fmt"
	"time"
)

func (session Session) IsActive(now time.Time) bool {
	return session.InvalidatedAt.IsZero() && now.Before(session.ExpiresAt)
}

func (problem FieldError) Error() string {
	return problem.Message
}

func FieldErrors(err error) []FieldError {
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		var problems []FieldError
		for _, part := range joined.Unwrap() {
			problems = append(problems, FieldErrors(part)...)
		}
		return problems
	}
	if problem, ok := errors.AsType[FieldError](err); ok {
		return []FieldError{problem}
	}
	return nil
}

func (settings Settings) Complete() (Settings, error) {
	settings.RefreshLifetime = cmp.Or(settings.RefreshLifetime, DefaultLifetime)
	settings.Retention = cmp.Or(settings.Retention, max(DefaultLifetime, settings.RefreshLifetime))
	settings.GraceWindow = cmp.Or(settings.GraceWindow, DefaultGraceWindow)
	switch {
	case settings.RefreshLifetime < 0 || settings.Retention < 0:
		return Settings{}, fmt.Errorf("%w: lifetimes can't be negative", ErrInvalidSettings)
	case settings.Retention < settings.RefreshLifetime:
		return Settings{}, fmt.Errorf("%w: keep invalidated sessions for at least the refresh lifetime, %s, not %s", ErrInvalidSettings, settings.RefreshLifetime, settings.Retention)
	case settings.Retention > longestRetention:
		return Settings{}, fmt.Errorf("%w: sessions can be kept for at most %s", ErrInvalidSettings, longestRetention)
	}
	if settings.GraceWindow < 0 || settings.GraceWindow > longestGraceWindow {
		return Settings{}, fmt.Errorf("%w: a used refresh token can be repeated for at most %s, not %s", ErrInvalidSettings, longestGraceWindow, settings.GraceWindow)
	}
	settings.Retention = wholeSeconds(settings.Retention)
	return settings, nil
}

func wholeSeconds(duration time.Duration) time.Duration {
	return (duration + time.Second - 1).Truncate(time.Second)
}
