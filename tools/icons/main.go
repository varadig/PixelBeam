// Command icons draws the application's icon and cover art.
package main

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log"
	"os"
	"path/filepath"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

var (
	back   = color.RGBA{0x12, 0x14, 0x1a, 0xff}
	body   = color.RGBA{0xe6, 0xe8, 0xee, 0xff}
	screen = color.RGBA{0x2f, 0x37, 0x4a, 0xff}
	accent = color.RGBA{0xf2, 0xa9, 0x3b, 0xff}
)

// Two handhelds with a beam of pixels between their screens, on a 32×32 grid.
var art = []string{
	"................................",
	"................................",
	"................................",
	"................................",
	"................................",
	"................................",
	"................................",
	"................................",
	".#########............#########.",
	"###########..........###########",
	"##sssssss##..........##sssssss##",
	"##sssssss##AAAA......##sssssss##",
	"##sssssss##AAAA.AA.A.##sssssss##",
	"##sssssss##AAAA.AA...##sssssss##",
	"##sssssss##AAAA......##sssssss##",
	"##sssssss##..........##sssssss##",
	"###########..........###########",
	"###########..........###########",
	"###s###s###..........###s###s###",
	"##sss######..........##sss######",
	"###s##s####..........###s##s####",
	"###########..........###########",
	"###########..........###########",
	".#########............#########.",
	"................................",
	"................................",
	"................................",
	"................................",
	"................................",
	"................................",
	"................................",
	"................................",
}

func paint(img *image.RGBA, at image.Point, cell int, colors map[byte]color.RGBA) {
	for y, row := range art {
		for x := range len(row) {
			if c, ok := colors[row[x]]; ok {
				r := image.Rect(x*cell, y*cell, (x+1)*cell, (y+1)*cell).Add(at)
				draw.Draw(img, r, image.NewUniform(c), image.Point{}, draw.Src)
			}
		}
	}
}

// tile is the coloured art on a rounded dark square.
func tile(size, cell int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	radius := size / 8
	for y := range size {
		for x := range size {
			dx, dy := max(radius-x, x-(size-1-radius), 0), max(radius-y, y-(size-1-radius), 0)
			if dx*dx+dy*dy <= radius*radius {
				img.SetRGBA(x, y, back)
			}
		}
	}
	at := (size - 32*cell) / 2
	paint(img, image.Pt(at, at), cell, map[byte]color.RGBA{'#': body, 's': screen, 'A': accent})
	return img
}

// The glyph has its own grid: scaled down from 32×32 the details fall apart.
var small = []string{
	"........................",
	"........................",
	"........................",
	"........................",
	"........................",
	".######..........######.",
	"########........########",
	"#......#........#......#",
	"#......####.....#......#",
	"#......####.##..#......#",
	"#......####.##.##......#",
	"########........########",
	"##.#####........##.#####",
	"#...##.#........#...##.#",
	"##.#####........##.#####",
	"########........########",
	"########........########",
	".######..........######.",
	"........................",
	"........................",
	"........................",
	"........................",
	"........................",
	"........................",
}

// glyph is white on transparent, 24×24: themes tint it themselves.
func glyph() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 24, 24))
	for y, row := range small {
		for x := range len(row) {
			if row[x] == '#' {
				img.SetRGBA(x, y, color.RGBA{0xff, 0xff, 0xff, 0xff})
			}
		}
	}
	return img
}

func title(img *image.RGBA, text string, size float64, baseline int) {
	parsed, err := opentype.Parse(gobold.TTF)
	if err != nil {
		log.Fatal(err)
	}
	face, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		log.Fatal(err)
	}
	d := font.Drawer{Dst: img, Src: image.NewUniform(accent), Face: face}
	d.Dot = fixed.P((img.Bounds().Dx()-d.MeasureString(text).Ceil())/2, baseline)
	d.DrawString(text)
}

func cover(w, h, cell int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(back), image.Point{}, draw.Src)
	paint(img, image.Pt((w-32*cell)/2, (h-32*cell)/2-h/12), cell, map[byte]color.RGBA{'#': body, 's': screen, 'A': accent})
	title(img, "PixelBeam", float64(w)/10, h-h/9)
	return img
}

func main() {
	dir := "packaging/art"
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	for name, img := range map[string]*image.RGBA{
		"glyph.png": glyph(),
		"grid.png":  tile(128, 3),
		"box.png":   tile(256, 7),
		"cover.png": cover(640, 480, 10),
	} {
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			log.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			log.Fatal(err)
		}
		if err := f.Close(); err != nil {
			log.Fatal(err)
		}
	}
	for file, m := range map[string][2]uint16{"rsrc_windows_amd64.syso": {0x8664, 3}, "rsrc_windows_386.syso": {0x14c, 7}} {
		if err := os.WriteFile(filepath.Join("cmd/pixelbeam", file), syso(tile(256, 8), m[0], m[1]), 0o644); err != nil {
			log.Fatal(err)
		}
	}
}
