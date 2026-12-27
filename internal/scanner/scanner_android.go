//go:build android

package scanner

import "context"

// On Android we prefer the system camera DeepLink (`ccswitch-mobile://pair?...`)
// and clipboard paste without pulling external Play Services Maven artifacts so
// offline APK builds stay self-contained. A native barcode intent can be plugged
// in here when Play Services or a bundled scanner is added.
func scanNative(context.Context) (string, error) {
	return "", ErrUnsupported
}
