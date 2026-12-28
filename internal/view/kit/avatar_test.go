package kit

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestAccountInitial(t *testing.T) {
	cases := map[string]string{
		"jason@studio.dev": "J",
		"  alice":          "A",
		"138****8820":      "1",
		"开发者":             "开",
		"":                 "?",
		"   ":              "?",
	}
	for in, want := range cases {
		if got := AccountInitial(in); got != want {
			t.Errorf("AccountInitial(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDecodeCachedAvatarBitmap(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.SetNRGBA(0, 0, color.NRGBA{191, 74, 32, 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	bmp1, ok1 := decodeCachedAvatarBitmap("test-valid-png", buf.Bytes())
	if !ok1 || bmp1 == nil {
		t.Fatal("expected valid PNG to decode")
	}
	bmp2, ok2 := decodeCachedAvatarBitmap("test-valid-png", buf.Bytes())
	if !ok2 || bmp2 != bmp1 {
		t.Fatal("expected cached bitmap pointer reuse")
	}

	bmpBad, okBad := decodeCachedAvatarBitmap("test-bad-bytes", []byte("not-an-image"))
	if okBad || bmpBad != nil {
		t.Fatal("expected corrupt bytes to fail gracefully")
	}
}
