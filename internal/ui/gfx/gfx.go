// Package gfx draws on the 320×240 logical screen.
package gfx

import (
	"image"
	"image/color"
	"image/draw"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const (
	Width  = 320
	Height = 240
)

var (
	Background = color.RGBA{0x12, 0x14, 0x1a, 0xff}
	Panel      = color.RGBA{0x1e, 0x22, 0x2c, 0xff}
	Foreground = color.RGBA{0xe6, 0xe8, 0xee, 0xff}
	Muted      = color.RGBA{0x8a, 0x91, 0xa3, 0xff}
	Accent     = color.RGBA{0xf2, 0xa9, 0x3b, 0xff}
	Selection  = color.RGBA{0x2f, 0x37, 0x4a, 0xff}
	Good       = color.RGBA{0x5c, 0xc9, 0x7a, 0xff}
	Bad        = color.RGBA{0xe5, 0x62, 0x5e, 0xff}
)

type Font int

const (
	Regular Font = iota // 13 px, list rows
	Small               // 11 px, details
	Bold                // 13 px, titles
)

type Icon int

const (
	NoIcon Icon = iota
	Folder
	Check
	Download
	Warning
	Device
	Upload
	Box
	BoxOn
	BoxPart
)

const IconSize = 9

var icons = map[Icon][IconSize]string{
	Box:      {"#########", "#.......#", "#.......#", "#.......#", "#.......#", "#.......#", "#.......#", "#.......#", "#########"},
	BoxOn:    {"#########", "#.......#", "#.....#.#", "#....##.#", "#.#.##..#", "#.###...#", "#..#....#", "#.......#", "#########"},
	BoxPart:  {"#########", "#.......#", "#.......#", "#.#####.#", "#.#####.#", "#.#####.#", "#.......#", "#.......#", "#########"},
	Folder:   {".........", "###......", "#########", "#.......#", "#.......#", "#.......#", "#.......#", "#########", "........."},
	Check:    {".........", "........#", ".......##", "......##.", "#....##..", "##..##...", ".####....", "..##.....", "........."},
	Download: {"...###...", "...###...", "...###...", "#######..", ".#####...", "..###....", "...#.....", "#########", "........."},
	Warning:  {"....#....", "...###...", "...#.#...", "..##.##..", "..##.##..", ".###.###.", ".#######.", "####.####", "#########"},
	Upload:   {"...#.....", "..###....", ".#####...", "#######..", "..###....", "..###....", "..###....", "#########", "........."},
	Device:   {".#######.", ".#.....#.", ".#.....#.", ".#.....#.", ".#######.", ".#..#..#.", ".#.###.#.", ".#..#..#.", ".#######."},
}

// Canvas is what the screens draw with.
type Canvas interface {
	Fill(x, y, w, h int, c color.RGBA)
	// Text draws s with its top left corner at x, y, clipped to width; offset
	// shifts it left for scrolling.
	Text(x, y, width, offset int, s string, f Font, c color.RGBA)
	TextWidth(s string, f Font) int
	Icon(x, y int, i Icon, c color.RGBA)
	// Picture covers the screen with an image of its size.
	Picture(img image.Image)
}

type glyph struct {
	mask    *image.Alpha
	offset  image.Point
	advance int
}

type face struct {
	f      font.Face
	ascent int
	glyphs map[rune]glyph
}

var (
	once  sync.Once
	faces [3]*face
)

// The glyphs are rasterised once: doing it per frame is too slow on a Pi Zero.
func loadFaces() {
	for i, s := range []struct {
		ttf  []byte
		size float64
	}{{goregular.TTF, 13}, {goregular.TTF, 11}, {gobold.TTF, 13}} {
		parsed, err := opentype.Parse(s.ttf)
		if err != nil {
			panic(err)
		}
		f, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: s.size, DPI: 72, Hinting: font.HintingFull})
		if err != nil {
			panic(err)
		}
		faces[i] = &face{f: f, ascent: f.Metrics().Ascent.Ceil(), glyphs: map[rune]glyph{}}
		for r := ' '; r <= '~'; r++ {
			faces[i].glyph(r)
		}
		for _, r := range "áéíóöőúüűÁÉÍÓÖŐÚÜŰ·–…" {
			faces[i].glyph(r)
		}
	}
}

func (f *face) glyph(r rune) glyph {
	if g, ok := f.glyphs[r]; ok {
		return g
	}
	var g glyph
	dr, mask, at, advance, ok := f.f.Glyph(fixed.Point26_6{}, r)
	if ok {
		// The face reuses the mask buffer, so copy it.
		m := image.NewAlpha(image.Rect(0, 0, dr.Dx(), dr.Dy()))
		draw.Draw(m, m.Bounds(), mask, at, draw.Src)
		g = glyph{m, dr.Min, advance.Round()}
	} else if r != '?' {
		g = f.glyph('?')
	}
	f.glyphs[r] = g
	return g
}

// Image is a Canvas backed by an RGBA image.
type Image struct{ *image.RGBA }

func New() *Image {
	once.Do(loadFaces)
	return &Image{image.NewRGBA(image.Rect(0, 0, Width, Height))}
}

func (m *Image) Picture(img image.Image) {
	draw.Draw(m.RGBA, m.Bounds(), img, image.Point{}, draw.Src)
}

func (m *Image) Fill(x, y, w, h int, c color.RGBA) {
	draw.Draw(m.RGBA, image.Rect(x, y, x+w, y+h), image.NewUniform(c), image.Point{}, draw.Src)
}

func (m *Image) TextWidth(s string, f Font) int {
	n := 0
	for _, r := range s {
		n += faces[f].glyph(r).advance
	}
	return n
}

func (m *Image) Text(x, y, width, offset int, s string, f Font, c color.RGBA) {
	face := faces[f]
	clip, ok := m.SubImage(image.Rect(x, y-2, x+width, y+18)).(*image.RGBA)
	if !ok {
		return
	}
	src := image.NewUniform(c)
	pen := x - offset
	for _, r := range s {
		g := face.glyph(r)
		if pen >= x+width {
			break
		}
		if g.mask != nil && pen+g.advance > x {
			at := image.Pt(pen, y+face.ascent).Add(g.offset)
			draw.DrawMask(clip, g.mask.Bounds().Add(at), src, image.Point{}, g.mask, image.Point{}, draw.Over)
		}
		pen += g.advance
	}
}

func (m *Image) Icon(x, y int, i Icon, c color.RGBA) {
	for dy, row := range icons[i] {
		for dx, p := range row {
			if p == '#' {
				m.SetRGBA(x+dx, y+dy, c)
			}
		}
	}
}
