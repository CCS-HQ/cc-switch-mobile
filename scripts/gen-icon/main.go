// Generates resources/icon-foreground.png (432x432) from resources/icon.png
// (copied from D:/Projects/cc-switch/src-tauri/icons/icon.png), centering the
// non-transparent emblem inside the Android Adaptive Icon safe zone.
package main

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

func main() {
	srcPath := filepath.Join("resources", "icon.png")
	f, err := os.Open(srcPath)
	if err != nil {
		panic(err)
	}
	srcImg, err := png.Decode(f)
	f.Close()
	if err != nil {
		panic(err)
	}

	bounds := srcImg.Bounds()
	minX, minY := bounds.Max.X, bounds.Max.Y
	maxX, maxY := bounds.Min.X, bounds.Min.Y
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			_, _, _, a := srcImg.At(x, y).RGBA()
			if a > 0x0800 {
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	if maxX < minX || maxY < minY {
		minX, minY, maxX, maxY = bounds.Min.X, bounds.Min.Y, bounds.Max.X-1, bounds.Max.Y-1
	}

	cropW := maxX - minX + 1
	cropH := maxY - minY + 1
	cropMax := cropW
	if cropH > cropMax {
		cropMax = cropH
	}

	// Render into 432x432 canvas with emblem occupying ~60% (258px) safe zone.
	const dstSize = 432
	const targetSpan = 258.0
	scale := float64(cropMax) / targetSpan
	srcCenterX := float64(minX) + float64(cropW)/2.0
	srcCenterY := float64(minY) + float64(cropH)/2.0
	dstCenter := float64(dstSize) / 2.0

	dst := image.NewNRGBA(image.Rect(0, 0, dstSize, dstSize))
	// 4x4 supersampled box filter per output pixel for crisp anti-aliased edges.
	const samples = 4
	invSamples := 1.0 / float64(samples*samples)

	for dy := 0; dy < dstSize; dy++ {
		for dx := 0; dx < dstSize; dx++ {
			var sumR, sumG, sumB, sumA float64
			for sy := 0; sy < samples; sy++ {
				py := float64(dy) + (float64(sy)+0.5)/float64(samples)
				srcY := srcCenterY + (py-dstCenter)*scale
				for sx := 0; sx < samples; sx++ {
					px := float64(dx) + (float64(sx)+0.5)/float64(samples)
					srcX := srcCenterX + (px-dstCenter)*scale
					r, g, b, a := sampleBilinear(srcImg, bounds, srcX, srcY)
					// Premultiply by alpha so transparent pixels don't bleed gray/black fringes.
					sumR += r * a
					sumG += g * a
					sumB += b * a
					sumA += a
				}
			}
			avgA := sumA * invSamples
			if avgA <= 1e-6 {
				continue
			}
			outR := clampU8(sumR * invSamples / avgA * 255.0)
			outG := clampU8(sumG * invSamples / avgA * 255.0)
			outB := clampU8(sumB * invSamples / avgA * 255.0)
			outA := clampU8(avgA * 255.0)
			dst.SetNRGBA(dx, dy, color.NRGBA{R: outR, G: outG, B: outB, A: outA})
		}
	}

	outPath := filepath.Join("resources", "icon-foreground.png")
	outF, err := os.Create(outPath)
	if err != nil {
		panic(err)
	}
	defer outF.Close()
	if err := png.Encode(outF, dst); err != nil {
		panic(err)
	}
}

func sampleBilinear(img image.Image, b image.Rectangle, x, y float64) (r, g, bl, a float64) {
	if x < float64(b.Min.X) || y < float64(b.Min.Y) || x >= float64(b.Max.X) || y >= float64(b.Max.Y) {
		return 0, 0, 0, 0
	}
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	x1 := x0 + 1
	y1 := y0 + 1
	if x1 >= b.Max.X {
		x1 = b.Max.X - 1
	}
	if y1 >= b.Max.Y {
		y1 = b.Max.Y - 1
	}
	fx := x - float64(x0)
	fy := y - float64(y0)

	pix := func(px, py int) (pr, pg, pb, pa float64) {
		c := color.NRGBAModel.Convert(img.At(px, py)).(color.NRGBA)
		return float64(c.R) / 255.0, float64(c.G) / 255.0, float64(c.B) / 255.0, float64(c.A) / 255.0
	}
	r00, g00, b00, a00 := pix(x0, y0)
	r10, g10, b10, a10 := pix(x1, y0)
	r01, g01, b01, a01 := pix(x0, y1)
	r11, g11, b11, a11 := pix(x1, y1)

	lerp := func(u, v, t float64) float64 { return u + (v-u)*t }
	a = lerp(lerp(a00, a10, fx), lerp(a01, a11, fx), fy)
	if a <= 1e-6 {
		return 0, 0, 0, 0
	}
	pm := func(c00, p00, c10, p10, c01, p01, c11, p11 float64) float64 {
		top := lerp(c00*p00, c10*p10, fx)
		bot := lerp(c01*p01, c11*p11, fx)
		return lerp(top, bot, fy) / a
	}
	r = pm(r00, a00, r10, a10, r01, a01, r11, a11)
	g = pm(g00, a00, g10, a10, g01, a01, g11, a11)
	bl = pm(b00, a00, b10, a10, b01, a01, b11, a11)
	return r, g, bl, a
}

func clampU8(v float64) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(math.Round(v))
}
