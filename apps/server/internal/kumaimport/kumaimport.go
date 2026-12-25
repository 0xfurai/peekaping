// Package kumaimport turns the SQLite database of an Uptime Kuma 2.x or 3.0 install into the
// workspace document that workspaceport imports, and a list of everything that comes over changed
// or doesn't come over (PP-39). It writes nothing.
//
// The database is a file that somebody uploads, so nothing in it is trusted: it is opened read-only
// and only named columns of ordinary tables are read (source.go).
//
// Every setting of Kuma that Peekaping has no place for is a note, if the install uses it: a setting
// at the value Kuma gives a new record says nothing, and gets none.
package kumaimport

import (
	"context"
	"errors"

	"peekaping/internal/modules/workspaceport"
)

// The reasons a file is refused as a whole. Nothing of it is imported.
var (
	// ErrNotKuma is a file that is not an SQLite database, or one without Uptime Kuma's tables
	ErrNotKuma = errors.New("the file is not an Uptime Kuma database")
	// ErrDamaged is a database that SQLite can't read through
	ErrDamaged = errors.New("the database is damaged")
	// ErrOldVersion is a database of Uptime Kuma 1.x
	ErrOldVersion = errors.New("the database is from Uptime Kuma 1.x")
	// ErrTooLarge is a database whose setup, without the history, is more than this server reads
	ErrTooLarge = errors.New("the setup in the database is too large")
)

// Result is what a Kuma database gives: the document to import, and a note for everything that the
// document holds differently from Kuma or doesn't hold
type Result struct {
	Document *workspaceport.Document
	Notes    []workspaceport.Change
}

// Check returns what is wrong with a document in itself (workspaceport.Service). A record of Kuma
// that it finds a problem with is left out, with the problem as the note's reason, so that one bad
// record doesn't keep the rest from being imported.
type Check func(*workspaceport.Document) []workspaceport.Problem

// Convert reads the database at path
func Convert(ctx context.Context, path string, check Check) (*Result, error) {
	data, err := read(ctx, path)
	if err != nil {
		return nil, err
	}
	c := newConverter(data)
	doc := c.document()
	c.leaveOutInvalid(doc, check)
	sortDocument(doc)
	return &Result{Document: doc, Notes: c.notes}, nil
}
