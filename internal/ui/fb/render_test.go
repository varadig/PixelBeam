package fb

import (
	"image"
	"image/color"
	"testing"

	"pixelbeam/internal/detect"
)

var red = color.RGBA{0xff, 0, 0, 0xff}

func xrgb(w, h int) detect.Framebuffer {
	return detect.Framebuffer{Width: uint32(w), Height: uint32(h), BPP: 32, Stride: uint32(w * 4),
		Red: detect.Bitfield{Offset: 16, Length: 8}, Green: detect.Bitfield{Offset: 8, Length: 8},
		Blue: detect.Bitfield{Offset: 0, Length: 8}, Alpha: detect.Bitfield{Offset: 24, Length: 8}}
}

// lit lists the screen pixels that show red.
func lit(r *renderer) []image.Point {
	var out []image.Point
	for y := range int(r.info.Height) {
		for x := range int(r.info.Width) {
			o := y*int(r.info.Stride) + x*r.size
			if r.frame[o+2] == 0xff && r.frame[o+1] == 0 {
				out = append(out, image.Pt(x, y))
			}
		}
	}
	return out
}

func TestScaleCentreRotate(t *testing.T) {
	// A 3×2 image with its top left pixel lit, on a screen with a border.
	for _, c := range []struct {
		rotation, w, h int
		first          image.Point
	}{
		{0, 8, 4, image.Pt(1, 0)},
		{180, 8, 4, image.Pt(5, 2)},
		{90, 4, 8, image.Pt(2, 1)},
		{270, 4, 8, image.Pt(0, 5)},
	} {
		img := image.NewRGBA(image.Rect(0, 0, 3, 2))
		img.SetRGBA(0, 0, red)
		r, err := newRenderer(xrgb(c.w, c.h), image.Pt(3, 2), c.rotation)
		if err != nil {
			t.Fatal(err)
		}
		r.update(img)
		got := lit(r)
		if len(got) != 4 || got[0] != c.first || got[3] != c.first.Add(image.Pt(1, 1)) {
			t.Errorf("rotation %d: %v", c.rotation, got)
		}
	}
}

func TestOnlyChangedRows(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	r, _ := newRenderer(xrgb(8, 8), image.Pt(4, 4), 0)
	if n := len(r.update(img)); n != 8 {
		t.Fatal("first frame", n)
	}
	if n := len(r.update(img)); n != 0 {
		t.Fatal("unchanged", n)
	}
	img.SetRGBA(2, 3, red)
	if got := r.update(img); len(got) != 2 || got[0] != 6 || got[1] != 7 {
		t.Fatal(got)
	}
}

func TestRGB565(t *testing.T) {
	info := detect.Framebuffer{Width: 1, Height: 1, BPP: 16, Stride: 2,
		Red: detect.Bitfield{Offset: 11, Length: 5}, Green: detect.Bitfield{Offset: 5, Length: 6}, Blue: detect.Bitfield{Length: 5}}
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.SetRGBA(0, 0, color.RGBA{0xff, 0x80, 0x08, 0xff})
	r, _ := newRenderer(info, image.Pt(1, 1), 0)
	r.update(img)
	if got := uint16(r.frame[0]) | uint16(r.frame[1])<<8; got != 31<<11|32<<5|1 {
		t.Fatalf("%04x", got)
	}
}
