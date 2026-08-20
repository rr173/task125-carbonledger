package store

import (
	"database/sql"
	"errors"
	"strings"
)

// isUniqueViolation reports whether err is a SQLite UNIQUE constraint
// violation. The pure-Go modernc driver surfaces these via the sqlite.Error
// type whose Error() string contains "UNIQUE constraint failed: ...".
func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, sql.ErrNoRows) {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "UNIQUE constraint")
}

// nowStr is the SQL expression for the current UTC timestamp; exposed for
// any direct-SQL callers that want a server-side stamp.
const nowStr = "datetime('now')"
