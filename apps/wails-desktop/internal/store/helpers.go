package store

import (
	"database/sql"
	"time"
)

// now is the current time in the store's text format.
func now() string { return formatTime(time.Now()) }

// formatTime is the format stored in every timestamp column: UTC RFC3339, so
// SQLite's text comparison orders timestamps chronologically.
func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// timePtr formats an optional timestamp: nil stays NULL.
func timePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := formatTime(*t)
	return &s
}

// nullString is a non-NULL sql.NullString.
func nullString(v string) sql.NullString {
	return sql.NullString{String: v, Valid: true}
}

// nullStringPtr maps an optional Go string to SQL's NULL-able text.
func nullStringPtr(v *string) sql.NullString {
	if v == nil {
		return sql.NullString{}
	}
	return nullString(*v)
}

// boolInt stores a Go bool as SQLite's 0/1 INTEGER.
func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// nonNil makes a nil slice encode as [] instead of null in JSON columns.
func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
