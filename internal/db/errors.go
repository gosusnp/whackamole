// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package db

import (
	"errors"
	"fmt"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// Match these with errors.Is to tell a refusal from a failure. So far
// only errors the web UI reaches carry one.
var (
	ErrInvalid  = errors.New("invalid input")
	ErrNotFound = errors.New("not found")
	// ErrConflict refuses a sound request that the current state does not allow.
	ErrConflict = errors.New("conflict")
)

// kindError gives an error a kind without changing its message, which people
// and agents read.
type kindError struct {
	error
	kind error
}

func (e kindError) Is(target error) bool { return target == e.kind }

func (e kindError) Unwrap() error { return e.error }

func invalid(err error) error { return kindError{err, ErrInvalid} }

func invalidf(format string, args ...any) error { return invalid(fmt.Errorf(format, args...)) }

func notFoundf(format string, args ...any) error {
	return kindError{fmt.Errorf(format, args...), ErrNotFound}
}

func conflictf(format string, args ...any) error {
	return kindError{fmt.Errorf(format, args...), ErrConflict}
}

// constraintError gives err its kind if a constraint refused the write: a value
// already taken is a conflict, a reference to nothing is invalid.
func constraintError(err error) error {
	var e *sqlite.Error
	if errors.As(err, &e) {
		switch e.Code() {
		case sqlite3.SQLITE_CONSTRAINT_UNIQUE:
			return kindError{err, ErrConflict}
		case sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY:
			return invalid(err)
		}
	}
	return err
}
