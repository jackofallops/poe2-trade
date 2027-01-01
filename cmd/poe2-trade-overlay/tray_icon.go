package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
)

// makeTrayIconPNG renders a crisp 36x36 PoE2-inspired diamond-orb PNG in pure Go.
// If template is true, it renders monochrome black-on-transparent for macOS menu bar
// template icons (which macOS automatically adapts to Light and Dark Mode).
func makeTrayIconPNG(template bool) []byte {
	const size = 36
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	cx, cy := float64(size-1)/2.0, float64(size-1)/2.0

	gold := color.NRGBA{R: 224, G: 184, B: 108, A: 255}
	obsidian := color.NRGBA{R: 18, G: 15, B: 17, A: 255}
	crimson := color.NRGBA{R: 158, G: 42, B: 30, A: 255}
	mono := color.NRGBA{R: 0, G: 0, B: 0, A: 255}

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			dx := float64(x) - cx
			dy := float64(y) - cy
			r := math.Hypot(dx, dy)
			diamond := math.Abs(dx) + math.Abs(dy)

			if template {
				// Outer ring (r in [12.5, 15.5]) + inner diamond (diamond <= 8.5) with hollow center (r > 2.8)
				if (r >= 12.2 && r <= 15.4) || (diamond <= 8.6 && r >= 2.8) {
					img.SetNRGBA(x, y, mono)
				}
				continue
			}

			// Color icon for Windows / Linux trays: obsidian disc, gold ring, crimson interior, gold diamond.
			switch {
			case r > 16.2:
				// transparent
			case r >= 13.5:
				img.SetNRGBA(x, y, gold)
			case diamond <= 8.2 && r >= 2.8:
				img.SetNRGBA(x, y, gold)
			case r <= 10.5 && r >= 2.8:
				img.SetNRGBA(x, y, crimson)
			default:
				img.SetNRGBA(x, y, obsidian)
			}
		}
	}

	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}
