package detect

import "fmt"

// testPattern renders red/green/blue vertical bars, a white frame and a small
// square in the top left corner (to tell the rotation).
func testPattern(fb Framebuffer) ([]byte, error) {
	w, h, size, stride := int(fb.Width), int(fb.Height), int(fb.BPP/8), int(fb.Stride)
	if fb.BPP != 16 && fb.BPP != 24 && fb.BPP != 32 {
		return nil, fmt.Errorf("unsupported bpp %d", fb.BPP)
	}
	channel := func(b Bitfield, on bool) uint32 {
		if !on {
			return 0
		}
		return (1<<b.Length - 1) << b.Offset
	}
	color := func(r, g, b bool) uint32 {
		return channel(fb.Red, r) | channel(fb.Green, g) | channel(fb.Blue, b) | channel(fb.Alpha, true)
	}
	bars := []uint32{color(true, false, false), color(false, true, false), color(false, false, true)}
	white := color(true, true, true)
	const border = 4
	square := min(w, h) / 8

	out := make([]byte, stride*h)
	for y := range h {
		for x := range w {
			c := bars[x*3/w]
			if x < border || y < border || x >= w-border || y >= h-border ||
				(x >= 2*border && x < 2*border+square && y >= 2*border && y < 2*border+square) {
				c = white
			}
			o := y*stride + x*size
			for i := range size {
				out[o+i] = byte(c >> (8 * i))
			}
		}
	}
	return out, nil
}
