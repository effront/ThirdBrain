package policy

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"log/slog"
	"time"
)

// ErrNotFound is the only error returned to external callers for both
// "object not found" and "not authorized". This prevents resource enumeration.
var ErrNotFound = errors.New("not found")

// antiEnumError wraps the real reason for a denial but exposes only
// ErrNotFound to external callers. The real reason is available internally
// for logging and debugging.
type antiEnumError struct {
	realReason error
}

// AntiEnumError wraps a real authorization error so that callers see only
// ErrNotFound. The real reason is preserved for internal logging.
func AntiEnumError(realReason error) error {
	if realReason == nil {
		return ErrNotFound
	}
	return &antiEnumError{realReason: realReason}
}

// Error returns the external-safe message, always "not found".
func (e *antiEnumError) Error() string {
	return ErrNotFound.Error()
}

// Unwrap allows errors.Is(err, ErrNotFound) to match.
func (e *antiEnumError) Unwrap() error {
	return ErrNotFound
}

// RealReason returns the actual reason for the denial, for internal logging.
func (e *antiEnumError) RealReason() error {
	return e.realReason
}

// RealReason extracts the internal reason from an anti-enumeration error.
// If the error is not an antiEnumError, it returns the error itself.
func RealReason(err error) error {
	var ae *antiEnumError
	if errors.As(err, &ae) {
		return ae.realReason
	}
	return err
}

// LogDenial logs the real reason for a denial at debug level while ensuring
// the external error remains ErrNotFound.
func LogDenial(ctx context.Context, logger *slog.Logger, principalID string, action Action, resourceID string, realReason error) {
	if logger == nil {
		return
	}
	logger.DebugContext(ctx, "policy: access denied",
		"principal_id", principalID,
		"action", string(action),
		"resource_id", resourceID,
		"reason", realReason.Error())
}

// ConstantTimeNotFound adds a small, constant-ish delay to mask timing
// differences between "not found" and "not authorized" code paths. The
// delay includes a small random jitter sourced from crypto/rand so that
// an observer cannot distinguish the two cases by measuring response time.
func ConstantTimeNotFound(ctx context.Context) {
	// Base delay of 1ms with up to 500us of crypto-random jitter.
	const baseDelay = 1 * time.Millisecond
	const maxJitter = 500 // microseconds

	jitter := cryptoRandMicroseconds(maxJitter)

	delay := baseDelay + time.Duration(jitter)*time.Microsecond

	select {
	case <-ctx.Done():
	case <-time.After(delay):
	}
}

// cryptoRandMicroseconds returns a crypto-random uint16 value in [0, upperBound).
func cryptoRandMicroseconds(upperBound int) int {
	if upperBound <= 0 {
		return 0
	}
	var buf [2]byte
	_, err := rand.Read(buf[:])
	if err != nil {
		// Fallback to zero jitter if crypto/rand fails (should never happen).
		return 0
	}
	v := binary.LittleEndian.Uint16(buf[:])
	return int(v) % upperBound
}
