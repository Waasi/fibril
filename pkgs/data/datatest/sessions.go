package datatest

import (
	"context"
	"slices"
	"time"

	"github.com/waasi/fibril/pkgs/data"
	"github.com/waasi/fibril/pkgs/data/internal/records"
	"github.com/waasi/fibril/pkgs/models/auth"
)

func (sessions Sessions) Create(ctx context.Context, session auth.Session) (auth.Session, error) {
	if err := ctx.Err(); err != nil {
		return auth.Session{}, err
	}
	created, record, err := records.NewSession(session, sessions.settings.Retention)
	if err != nil {
		return auth.Session{}, err
	}
	sessions.signedIn.mutex.Lock()
	defer sessions.signedIn.mutex.Unlock()
	sessions.signedIn.records[record.Digest] = record
	return created, nil
}

func (sessions Sessions) Find(ctx context.Context, id string) (auth.Session, error) {
	record, err := rotations{sessions}.Record(ctx, id)
	if err != nil {
		return auth.Session{}, err
	}
	return record.Session(id), nil
}

func (sessions Sessions) Extend(ctx context.Context, id string, expiresAt time.Time) (auth.Session, error) {
	if err := records.CheckExpiry(expiresAt, sessions.settings.Retention); err != nil {
		return auth.Session{}, err
	}
	changed, err := sessions.change(ctx, hasID(id), func(record *records.Session) {
		if later := records.Timestamp(expiresAt); later.After(record.ExpiresAt) {
			record.ExpiresAt = later
		}
	})
	if err != nil {
		return auth.Session{}, err
	}
	if len(changed) == 0 {
		return auth.Session{}, data.ErrNotFound
	}
	return changed[0].Session(id), nil
}

func (sessions Sessions) Rotate(ctx context.Context, refreshToken string, expiresAt time.Time) (auth.Session, error) {
	return records.Rotate(ctx, rotations{sessions}, refreshToken, expiresAt, sessions.settings.GraceWindow)
}

func (sessions Sessions) Invalidate(ctx context.Context, id string) error {
	changed, err := sessions.change(ctx, hasID(id), invalidate)
	if err == nil && len(changed) == 0 {
		return data.ErrNotFound
	}
	return err
}

func (sessions Sessions) InvalidateFamily(ctx context.Context, familyID string) error {
	if err := records.CheckFamily(familyID); err != nil {
		return err
	}
	_, err := sessions.change(ctx, func(record records.Session) bool { return record.FamilyID == familyID }, invalidate)
	return err
}

func (sessions Sessions) InvalidateUser(ctx context.Context, userID data.ID) error {
	if err := records.CheckUser(userID); err != nil {
		return err
	}
	_, err := sessions.change(ctx, belongsTo(userID), invalidate)
	return err
}

func (sessions Sessions) Active(ctx context.Context, userID data.ID) ([]auth.Session, error) {
	if err := records.CheckUser(userID); err != nil {
		return nil, err
	}
	found, err := sessions.change(ctx, belongsTo(userID), func(*records.Session) {})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(found, func(left, right records.Session) int { return right.CreatedAt.Compare(left.CreatedAt) })
	active := make([]auth.Session, 0, len(found))
	for _, record := range found {
		active = append(active, record.Session(""))
	}
	return active, nil
}

func (sessions Sessions) change(ctx context.Context, isWanted func(records.Session) bool, apply func(record *records.Session)) ([]records.Session, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	sessions.signedIn.mutex.Lock()
	defer sessions.signedIn.mutex.Unlock()
	var changed []records.Session
	for digest, record := range sessions.signedIn.records {
		if !isWanted(record) || !record.Session("").IsActive(time.Now()) {
			continue
		}
		apply(&record)
		sessions.signedIn.records[digest] = record
		changed = append(changed, record)
	}
	return changed, nil
}

func (sessions rotations) Record(ctx context.Context, id string) (records.Session, error) {
	if err := ctx.Err(); err != nil {
		return records.Session{}, err
	}
	sessions.signedIn.mutex.Lock()
	defer sessions.signedIn.mutex.Unlock()
	record, exists := sessions.signedIn.records[records.Digest(id)]
	if !exists {
		return records.Session{}, data.ErrNotFound
	}
	return record, nil
}

func (sessions rotations) Replace(ctx context.Context, id, replacement string) error {
	changed, err := sessions.change(ctx, hasID(id), func(record *records.Session) {
		invalidate(record)
		record.Replacement = replacement
	})
	if err == nil && len(changed) == 0 {
		return data.ErrNotFound
	}
	return err
}

func hasID(id string) func(records.Session) bool {
	digest := records.Digest(id)
	return func(record records.Session) bool { return record.Digest == digest }
}

func belongsTo(userID data.ID) func(records.Session) bool {
	return func(record records.Session) bool { return keyOf(record.UserID) == keyOf(userID) }
}

func invalidate(record *records.Session) {
	record.InvalidatedAt = records.Timestamp(time.Now())
}
