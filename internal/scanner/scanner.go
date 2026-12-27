package scanner

import (
	"context"
	"errors"
)

// ErrUnsupported is returned on platforms without built-in native QR camera scanning.
var ErrUnsupported = errors.New("native QR scanner is unavailable on this platform")

// Scan opens a native QR scanner when supported by the platform.
// Elsewhere it returns ErrUnsupported so the UI falls back to system camera DeepLink
// or clipboard pairing URI paste.
func Scan(ctx context.Context) (string, error) {
	return scanNative(ctx)
}
