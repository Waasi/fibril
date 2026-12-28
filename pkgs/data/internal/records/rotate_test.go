package records_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/data/datatest"
	"github.com/waasi/fibril/pkgs/data/internal/records"
	"github.com/waasi/fibril/pkgs/models/auth"
)

const member data.ID = "65a00000000000000000000a"

var errOffline = errors.New("offline")

type interrupted struct {
	auth.Sessions
	afterCreate func()
	failure     error
}

func (sessions interrupted) Create(ctx context.Context, session auth.Session) (auth.Session, error) {
	created, err := sessions.Sessions.Create(ctx, session)
	if sessions.afterCreate != nil {
		sessions.afterCreate()
	}
	return created, err
}

func (sessions interrupted) Invalidate(ctx context.Context, id string) error {
	if sessions.failure != nil {
		return sessions.failure
	}
	return sessions.Sessions.Invalidate(ctx, id)
}

func signIn(t *testing.T, sessions auth.Sessions) auth.Session {
	t.Helper()
	created, err := sessions.Create(t.Context(), auth.Session{UserID: member, Kind: auth.APISession, ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	return created
}

func TestACanceledRotationLeavesOnlyTheOriginalSession(t *testing.T) {
	sessions := datatest.NewSessions()
	original := signIn(t, sessions)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	replacement, err := records.Rotate(ctx, interrupted{Sessions: sessions, afterCreate: cancel}, original.ID, time.Now().Add(time.Hour))
	if !errors.Is(err, context.Canceled) || replacement != (auth.Session{}) {
		t.Errorf("got %+v, %v", replacement, err)
	}
	active, err := sessions.Active(t.Context(), member)
	if err != nil || len(active) != 1 || !active[0].CreatedAt.Equal(original.CreatedAt) {
		t.Errorf("active: %+v, %v", active, err)
	}
	if found, err := sessions.Find(t.Context(), original.ID); err != nil || !found.IsActive(time.Now()) {
		t.Errorf("the original: %+v, %v", found, err)
	}
}

func TestARotationReportsThatItCouldNotBeUndone(t *testing.T) {
	sessions := datatest.NewSessions()
	original := signIn(t, sessions)
	replacement, err := records.Rotate(t.Context(), interrupted{Sessions: sessions, failure: errOffline}, original.ID, time.Now().Add(time.Hour))
	if !errors.Is(err, errOffline) || !errors.Is(err, records.ErrNotUndone) || replacement != (auth.Session{}) {
		t.Errorf("got %+v, %v", replacement, err)
	}
}
