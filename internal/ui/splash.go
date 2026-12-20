package ui

import (
	"bytes"
	"image"
	"image/png"
	"sync"
	"time"

	"golang.org/x/image/draw"

	"pixelbeam/internal/ui/gfx"
	"pixelbeam/packaging/art"
)

const SplashTime = 2500 * time.Millisecond

// SplashImage is the cover art at the size of the logical screen.
var SplashImage = sync.OnceValue(func() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, gfx.Width, gfx.Height))
	cover, err := png.Decode(bytes.NewReader(art.Cover))
	if err != nil {
		panic(err) // embedded at build time
	}
	draw.NearestNeighbor.Scale(img, img.Bounds(), cover, cover.Bounds(), draw.Src, nil)
	return img
})

// Splash shows the cover instead of the interface, and ignores input, until then.
func (a *App) Splash(until time.Time) { a.splashUntil = until }
