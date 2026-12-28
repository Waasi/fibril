package data

import "time"

func (record *Record) Base() *Record {
	return record
}

func (record *Record) StampCreated(now time.Time) {
	record.CreatedAt = timestamp(now)
	record.UpdatedAt = record.CreatedAt
}

func (record *Record) StampUpdated(now time.Time) {
	record.UpdatedAt = timestamp(now)
}

func (id ID) IsZero() bool {
	return id == ""
}

func (id ID) String() string {
	return string(id)
}

func timestamp(now time.Time) time.Time {
	return now.UTC().Truncate(timestampPrecision)
}
