package utils

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

func classifyRequestError(err error) (reason string, sqliteCode int) {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline_exceeded", 0
	case errors.Is(err, context.Canceled):
		return "request_canceled", 0
	case errors.Is(err, sql.ErrConnDone), errors.Is(err, driver.ErrBadConn):
		return "database_connection", 0
	}

	if sqliteError, ok := errors.AsType[*sqlite.Error](err); ok {
		code := sqliteError.Code()
		switch code & 0xff {
		case sqlite3.SQLITE_BUSY:
			return "database_busy", code
		case sqlite3.SQLITE_LOCKED:
			return "database_locked", code
		case sqlite3.SQLITE_READONLY:
			return "database_readonly", code
		case sqlite3.SQLITE_IOERR:
			return "database_io_error", code
		default:
			return "sqlite_error", code
		}
	}

	// database/sql не экспортирует ошибку закрытого пула. Текст причины в журнал не передаётся.
	for cause := err; cause != nil; cause = errors.Unwrap(cause) {
		if cause.Error() == "sql: database is closed" {
			return "database_closed", 0
		}
	}
	return "internal_error", 0
}
