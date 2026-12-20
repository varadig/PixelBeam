package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"log"

	"golang.org/x/image/draw"
)

var iconSizes = []int{16, 32, 48, 256}

// syso is a COFF object with the icon as a Windows resource; the Go linker picks
// it up from the folder of the command.
func syso(src image.Image, machine, relocType uint16) []byte {
	le := binary.LittleEndian
	n := len(iconSizes)
	blobs := make([][]byte, n+1)
	group := []byte{0, 0, 1, 0, byte(n), 0}
	for i, s := range iconSizes {
		img := image.NewRGBA(image.Rect(0, 0, s, s))
		draw.CatmullRom.Scale(img, img.Bounds(), src, src.Bounds(), draw.Src, nil)
		var b bytes.Buffer
		if err := png.Encode(&b, img); err != nil {
			log.Fatal(err)
		}
		blobs[i] = b.Bytes()
		// A size of 256 is written as 0.
		group = append(group, byte(s), byte(s), 0, 0, 1, 0, 32, 0)
		group = le.AppendUint32(group, uint32(b.Len()))
		group = le.AppendUint16(group, uint16(i+1))
	}
	blobs[n] = group

	// The tree is type, id, language: root, two types, one language folder and
	// one data entry per resource, then the data.
	const header, entry, subdir = 16, 8, 1 << 31
	icons := header + 2*entry
	groups := icons + header + n*entry
	langs := groups + header + entry
	entries := langs + (n+1)*(header+entry)
	data := entries + (n+1)*16

	var sec []byte
	dir := func(count int) {
		sec = append(sec, make([]byte, 14)...)
		sec = le.AppendUint16(sec, uint16(count))
	}
	add := func(id, offset int) {
		sec = le.AppendUint32(le.AppendUint32(sec, uint32(id)), uint32(offset))
	}
	dir(2)
	add(3, icons|subdir)   // RT_ICON
	add(14, groups|subdir) // RT_GROUP_ICON
	dir(n)
	for i := range n {
		add(i+1, (langs+i*(header+entry))|subdir)
	}
	dir(1)
	add(1, (langs+n*(header+entry))|subdir)
	for i := range n + 1 {
		dir(1)
		add(0x409, entries+i*16)
	}
	offset := data
	for _, b := range blobs {
		sec = le.AppendUint32(le.AppendUint32(sec, uint32(offset)), uint32(len(b)))
		sec = append(sec, make([]byte, 8)...)
		offset += (len(b) + 7) &^ 7
	}
	for _, b := range blobs {
		sec = append(sec, b...)
		sec = append(sec, make([]byte, (8-len(b)%8)%8)...)
	}

	const fileHeader, sectionHeader, reloc = 20, 40, 10
	raw := fileHeader + sectionHeader
	relocs := raw + len(sec)
	symbols := relocs + (n+1)*reloc

	out := le.AppendUint16(nil, machine)
	out = le.AppendUint16(out, 1) // sections
	out = le.AppendUint32(out, 0)
	out = le.AppendUint32(out, uint32(symbols))
	out = le.AppendUint32(out, 1) // symbols
	out = le.AppendUint32(out, 0)
	out = append(out, ".rsrc\x00\x00\x00"...)
	out = append(out, make([]byte, 8)...)
	out = le.AppendUint32(out, uint32(len(sec)))
	out = le.AppendUint32(out, uint32(raw))
	out = le.AppendUint32(out, uint32(relocs))
	out = le.AppendUint32(out, 0)
	out = le.AppendUint16(out, uint16(n+1))
	out = le.AppendUint16(out, 0)
	out = le.AppendUint32(out, 0x40000040) // initialised data, readable
	out = append(out, sec...)
	// The data entries hold addresses, which only the linker knows.
	for i := range n + 1 {
		out = le.AppendUint32(out, uint32(entries+i*16))
		out = le.AppendUint32(out, 0)
		out = le.AppendUint16(out, relocType)
	}
	out = append(out, ".rsrc\x00\x00\x00"...)
	out = le.AppendUint32(out, 0)
	out = le.AppendUint16(out, 1) // section number
	out = le.AppendUint16(out, 0)
	out = append(out, 3, 0)        // static, no auxiliary records
	return le.AppendUint32(out, 4) // empty string table
}
