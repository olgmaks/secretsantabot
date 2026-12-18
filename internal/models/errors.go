// Package models holds the Secret Santa domain types and how they are stored in Firestore.
//
// Field names match the documents written by the earlier Java version, so both read the same data.
package models

import "errors"

// Errors returned by repositories.
var (
	ErrNotFound      = errors.New("not found")
	ErrAlreadyExists = errors.New("already exists")
)
