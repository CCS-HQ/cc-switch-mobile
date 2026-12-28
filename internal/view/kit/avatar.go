package kit

import (
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"ccswitch-mobile/internal/view/theme"
)

const (
	avatarDecodeMaxSide = 128
	avatarCacheMaxItems = 96
)

type cachedAvatarBitmap struct {
	bmp *ui.Bitmap
	ok  bool
}

var (
	avatarBitmapMu    sync.Mutex
	avatarBitmapCache = map[string]cachedAvatarBitmap{}
	avatarBitmapOrder []string
)

// AccountInitial returns the uppercase first rune of login, or "?" when empty.
func AccountInitial(login string) string {
	for _, r := range login {
		if unicode.IsSpace(r) {
			continue
		}
		return string(unicode.ToUpper(r))
	}
	return "?"
}

func decodeCachedAvatarBitmap(cacheKey string, rawBytes []byte) (*ui.Bitmap, bool) {
	if len(rawBytes) == 0 || !utf8.ValidString(cacheKey) {
		return nil, false
	}
	avatarBitmapMu.Lock()
	if cached, found := avatarBitmapCache[cacheKey]; found {
		avatarBitmapMu.Unlock()
		return cached.bmp, cached.ok
	}
	avatarBitmapMu.Unlock()

	bmp, err := ui.DecodeBitmapScaled(rawBytes, avatarDecodeMaxSide)
	entry := cachedAvatarBitmap{bmp: bmp, ok: err == nil && bmp != nil}

	avatarBitmapMu.Lock()
	if _, exists := avatarBitmapCache[cacheKey]; !exists {
		if len(avatarBitmapOrder) >= avatarCacheMaxItems {
			evict := avatarBitmapOrder[0]
			avatarBitmapOrder = avatarBitmapOrder[1:]
			delete(avatarBitmapCache, evict)
		}
		avatarBitmapOrder = append(avatarBitmapOrder, cacheKey)
	}
	avatarBitmapCache[cacheKey] = entry
	avatarBitmapMu.Unlock()
	return entry.bmp, entry.ok
}

// AccountAvatar renders a crisp circular account avatar with a subtle border,
// falling back to an initial-letter badge matching desktop cc-switch when absent.
func AccountAvatar(c *ui.Context, login, cacheKey string, rawBytes []byte, size float32) ui.Element {
	k := theme.Tokens(c)
	if bmp, ok := decodeCachedAvatarBitmap(cacheKey, rawBytes); ok {
		return ui.Box(c).
			Size(size, size).
			Radius(theme.RadiusFull).
			Clip().
			Background(k.Track).
			Border(1, k.CardBorder).
			Shrink(0).
			Children(func() {
				ui.Image(c, bmp).Size(size, size).Fit(ui.Cover)
			})
	}
	return ui.Box(c).
		Size(size, size).
		Radius(theme.RadiusFull).
		Background(k.Track).
		Border(1, k.CardBorder).
		Center().
		Shrink(0).
		Children(func() {
			theme.Text(c, theme.TextCaption, AccountInitial(login)).
				TextColor(k.Text).
				FontWeight(700).
				SingleLine()
		})
}
