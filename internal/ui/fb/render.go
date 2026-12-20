// Package fb shows the logical screen on a Linux framebuffer.
package fb

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"

	"pixelbeam/internal/detect"
)

// renderer scales the logical image by a whole factor, centres and rotates it
// into one page of framebuffer pixels.
type renderer struct {
	info  detect.Framebuffer
	src   image.Point
	size  int // bytes per pixel
	frame []byte
	index []int32    // source pixel of each screen pixel, -1 for the border
	span  [][2]int32 // source rows shown on each screen row, empty for the border
	prev  []byte
	pixel []uint32 // prev in the framebuffer's format
}

func newRenderer(info detect.Framebuffer, src image.Point, rotation int) (*renderer, error) {
	if info.BPP != 16 && info.BPP != 24 && info.BPP != 32 {
		return nil, fmt.Errorf("unsupported framebuffer depth: %d bpp", info.BPP)
	}
	w, h := int(info.Width), int(info.Height)
	r := &renderer{info: info, src: src, size: int(info.BPP / 8)}
	if w == 0 || h == 0 || int(info.Stride) < w*r.size {
		return nil, fmt.Errorf("implausible framebuffer: %dx%d, stride %d", w, h, info.Stride)
	}
	// The size of the screen as the user sees it.
	lw, lh := w, h
	switch rotation {
	case 0, 180:
	case 90, 270:
		lw, lh = h, w
	default:
		return nil, fmt.Errorf("unsupported rotation: %d", rotation)
	}
	scale := max(1, min(lw/src.X, lh/src.Y))
	left, top := (lw-src.X*scale)/2, (lh-src.Y*scale)/2

	r.frame = make([]byte, int(info.Stride)*h)
	r.index = make([]int32, w*h)
	r.span = make([][2]int32, h)
	for y := range h {
		r.span[y] = [2]int32{int32(src.Y), -1}
		for x := range w {
			u, v := x, y
			switch rotation {
			case 90:
				u, v = y, w-1-x
			case 180:
				u, v = w-1-x, h-1-y
			case 270:
				u, v = h-1-y, x
			}
			i := int32(-1)
			if u >= left && u < left+src.X*scale && v >= top && v < top+src.Y*scale {
				i = int32((v-top)/scale*src.X + (u-left)/scale)
				row := i / int32(src.X)
				r.span[y][0], r.span[y][1] = min(r.span[y][0], row), max(r.span[y][1], row)
			}
			r.index[y*w+x] = i
		}
	}
	return r, nil
}

// update converts img and returns the screen rows that changed.
func (r *renderer) update(img *image.RGBA) []int {
	first := r.prev == nil
	if first {
		r.prev = make([]byte, len(img.Pix))
		r.pixel = make([]uint32, r.src.X*r.src.Y)
	}
	channel := func(v byte, f detect.Bitfield) uint32 { return uint32(v) >> (8 - f.Length) << f.Offset }
	alpha := uint32(1<<r.info.Alpha.Length-1) << r.info.Alpha.Offset
	row := r.src.X * 4
	changed := make([]bool, r.src.Y)
	for y := range r.src.Y {
		a, b := img.Pix[y*img.Stride:y*img.Stride+row], r.prev[y*row:(y+1)*row]
		if first || !bytes.Equal(a, b) {
			changed[y] = true
			copy(b, a)
			for x := range r.src.X {
				p := b[x*4:]
				r.pixel[y*r.src.X+x] = alpha | channel(p[0], r.info.Red) | channel(p[1], r.info.Green) | channel(p[2], r.info.Blue)
			}
		}
	}

	// changes[i] counts the changed source rows above row i.
	changes := make([]int32, r.src.Y+1)
	for y, c := range changed {
		changes[y+1] = changes[y]
		if c {
			changes[y+1]++
		}
	}
	w := int(r.info.Width)
	var out []int
	var buf [4]byte
	for y := range int(r.info.Height) {
		lo, hi := r.span[y][0], r.span[y][1]
		if !first && (hi < lo || changes[hi+1] == changes[lo]) {
			continue
		}
		index := r.index[y*w : (y+1)*w]
		out = append(out, y)
		line := r.frame[y*int(r.info.Stride):]
		switch r.size {
		case 4:
			for x, i := range index {
				c := alpha
				if i >= 0 {
					c = r.pixel[i]
				}
				binary.LittleEndian.PutUint32(line[x*4:], c)
			}
		case 2:
			for x, i := range index {
				c := alpha
				if i >= 0 {
					c = r.pixel[i]
				}
				binary.LittleEndian.PutUint16(line[x*2:], uint16(c))
			}
		default:
			for x, i := range index {
				c := alpha
				if i >= 0 {
					c = r.pixel[i]
				}
				binary.LittleEndian.PutUint32(buf[:], c)
				copy(line[x*r.size:(x+1)*r.size], buf[:])
			}
		}
	}
	return out
}
