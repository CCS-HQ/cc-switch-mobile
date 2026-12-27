//go:build !android

package scanner

import "context"

func scanNative(context.Context) (string, error) {
	return "", ErrUnsupported
}
