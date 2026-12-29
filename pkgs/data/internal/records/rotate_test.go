package records_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/data/internal/records"
	"github.com/waasi/fibril/pkgs/models/auth"
)

const (
	member      data.ID = "65a00000000000000000000a"
	graceWindow         = time.Minute
)

var errOffline = errors.New("offline")

type rotations struct {
	records     map[string]records.Session
	afterCreate func()
	replacing   error
	replyLost   error
	reading     error
	undoing     error
}

func (sessions *rotations) Create(_ context.Context, session auth.Session) (auth.Session, error) {
	created, record, err := records.NewSession(session, auth.DefaultLifetime)
	sessions.records[record.Digest] = record
	if sessions.afterCreate != nil {
		sessions.afterCreate()
	}
	return created, err
}

func (sessions *rotations) Record(_ context.Context, id string) (records.Session, error) {
	record, exists := sessions.records[records.Digest(id)]
	if !exists {
		return records.Session{}, data.ErrNotFound
	}
	if !record.InvalidatedAt.IsZero() && sessions.reading != nil {
		return records.Session{}, sessions.reading
	}
	return record, nil
}

func (sessions *rotations) Replace(ctx context.Context, id, replacement string) error {
	if err := errors.Join(ctx.Err(), sessions.replacing); err != nil {
		return err
	}
	return errors.Join(sessions.end(id, replacement), sessions.replyLost)
}

func (sessions *rotations) Invalidate(ctx context.Context, id string) error {
	if err := errors.Join(ctx.Err(), sessions.undoing); err != nil {
		return err
	}
	return sessions.end(id, "")
}

func (sessions *rotations) InvalidateFamily(context.Context, string) error {
	return errOffline
}

func (sessions *rotations) end(id, replacement string) error {
	record, exists := sessions.records[records.Digest(id)]
	if !exists || !record.InvalidatedAt.IsZero() {
		return data.ErrNotFound
	}
	record.InvalidatedAt, record.Replacement = time.Now(), replacement
	sessions.records[record.Digest] = record
	return nil
}

func (sessions *rotations) active() int {
	count := 0
	for _, record := range sessions.records {
		if record.Session("").IsActive(time.Now()) {
			count++
		}
	}
	return count
}

func signedIn(t *testing.T) (*rotations, string) {
	t.Helper()
	sessions := &rotations{records: map[string]records.Session{}}
	created, err := sessions.Create(t.Context(), auth.Session{UserID: member, Kind: auth.APISession, ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	return sessions, created.RefreshToken
}

func TestACanceledRotationLeavesOnlyTheOriginalSession(t *testing.T) {
	sessions, token := signedIn(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	sessions.afterCreate = cancel
	replacement, err := records.Rotate(ctx, sessions, token, time.Now().Add(time.Hour), graceWindow)
	if !errors.Is(err, context.Canceled) || replacement != (auth.Session{}) || sessions.active() != 1 {
		t.Errorf("got %+v, %v, %d active", replacement, err, sessions.active())
	}
	sessions.afterCreate = nil
	if _, err := records.Rotate(t.Context(), sessions, token, time.Now().Add(time.Hour), graceWindow); err != nil {
		t.Errorf("the original: %v", err)
	}
}

func TestARotationReportsWhatFailed(t *testing.T) {
	for name, test := range map[string]struct {
		replacing, undoing error
		want               []error
	}{
		"replacing":             {errOffline, nil, []error{errOffline}},
		"replacing and undoing": {errOffline, errOffline, []error{errOffline, records.ErrNotUndone}},
	} {
		sessions, token := signedIn(t)
		sessions.replacing, sessions.undoing = test.replacing, test.undoing
		replacement, err := records.Rotate(t.Context(), sessions, token, time.Now().Add(time.Hour), graceWindow)
		for _, want := range test.want {
			if !errors.Is(err, want) || replacement != (auth.Session{}) {
				t.Errorf("%s: got %+v, %v", name, replacement, err)
			}
		}
	}
}

func TestALostRaceThatIsNotUndoneIsAFailure(t *testing.T) {
	sessions, token := signedIn(t)
	sessions.replacing, sessions.undoing = data.ErrNotFound, errOffline
	replacement, err := records.Rotate(t.Context(), sessions, token, time.Now().Add(time.Hour), graceWindow)
	if !errors.Is(err, records.ErrNotUndone) || !errors.Is(err, errOffline) || errors.Is(err, data.ErrNotFound) || replacement != (auth.Session{}) {
		t.Errorf("got %+v, %v", replacement, err)
	}
}

func TestARotationWithALostReplySucceeds(t *testing.T) {
	sessions, token := signedIn(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	sessions.replyLost = context.Canceled
	replacement, err := records.Rotate(ctx, sessions, token, time.Now().Add(time.Hour), graceWindow)
	if err != nil || replacement.RefreshToken == "" || sessions.active() != 1 {
		t.Fatalf("got %+v, %v, %d active", replacement, err, sessions.active())
	}
	if repeated, err := records.Rotate(t.Context(), sessions, token, time.Now().Add(time.Hour), graceWindow); err != nil || repeated.ID != replacement.ID {
		t.Errorf("the retry: got %+v, %v", repeated, err)
	}
}

func TestAnUnconfirmedRotationKeepsTheReplacement(t *testing.T) {
	sessions, token := signedIn(t)
	sessions.replyLost, sessions.reading = errOffline, errOffline
	replacement, err := records.Rotate(t.Context(), sessions, token, time.Now().Add(time.Hour), graceWindow)
	if !errors.Is(err, errOffline) || replacement != (auth.Session{}) {
		t.Errorf("got %+v, %v", replacement, err)
	}
	sessions.replyLost, sessions.reading = nil, nil
	if repeated, err := records.Rotate(t.Context(), sessions, token, time.Now().Add(time.Hour), graceWindow); err != nil || repeated.RefreshToken == "" {
		t.Errorf("the retry: got %+v, %v", repeated, err)
	}
}

func TestAFamilyThatCannotBeEndedIsNotReportedAsEnded(t *testing.T) {
	sessions, token := signedIn(t)
	if _, err := records.Rotate(t.Context(), sessions, token, time.Now().Add(time.Hour), 0); err != nil {
		t.Fatal(err)
	}
	if _, err := records.Rotate(t.Context(), sessions, token, time.Now().Add(time.Hour), 0); errors.Is(err, auth.ErrReusedToken) || !errors.Is(err, errOffline) {
		t.Errorf("got %v", err)
	}
}

func TestABrokenReplacementIsReported(t *testing.T) {
	for _, broken := range []string{"?", "AAAA", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"} {
		sessions, token := signedIn(t)
		id, _ := records.SplitToken(token)
		if err := sessions.end(id, broken); err != nil {
			t.Fatal(err)
		}
		if _, err := records.Rotate(t.Context(), sessions, token, time.Now().Add(time.Hour), graceWindow); !errors.Is(err, records.ErrBrokenSeal) {
			t.Errorf("%q: got %v", broken, err)
		}
	}
}
