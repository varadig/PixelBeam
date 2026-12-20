package fb

import (
	"image"
	"testing"
)

func BenchmarkUpdate640(b *testing.B) {
	r, err := newRenderer(xrgb(640, 480), image.Pt(320, 240), 0)
	if err != nil {
		b.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 320, 240))
	r.update(img)
	for b.Loop() {
		for i := 0; i < 20*320*4; i++ {
			img.Pix[100*img.Stride+i]++
		}
		r.update(img)
	}
}
