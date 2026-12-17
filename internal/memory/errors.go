package memory

import "errors"

var (
	ErrIdempotencyConflict = errors.New("memory: idempotency key conflict (same key, different digest)")
	ErrMissingField        = errors.New("memory: required field missing")
	ErrNoteNotFound        = errors.New("memory: note not found")
	ErrNoteTombstoned      = errors.New("memory: note is tombstoned")
	ErrInvalidReviewStatus = errors.New("memory: invalid review status")
	ErrObservationNotFound = errors.New("memory: observation not found")
	ErrProducerMismatch    = errors.New("memory: producer does not match authenticated principal")
	ErrInvalidTransition   = errors.New("memory: invalid status transition")
	ErrFindingNotFound     = errors.New("memory: finding not found")
	ErrInvalidSeverity     = errors.New("memory: invalid severity")
)
