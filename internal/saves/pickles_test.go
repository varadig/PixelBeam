package saves

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pixelbeam/internal/library"
)

func rzip(data []byte) string {
	var z bytes.Buffer
	w := zlib.NewWriter(&z)
	w.Write(data)
	w.Close()
	out := []byte("#RZIPv\x01#")
	out = binary.LittleEndian.AppendUint32(out, 1<<17)
	out = binary.LittleEndian.AppendUint64(out, uint64(len(data)))
	out = binary.LittleEndian.AppendUint32(out, uint32(z.Len()))
	return string(append(out, z.Bytes()...))
}

func TestPickles(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "pickles")
	roms := filepath.Join(base, "Atari - 2600")
	write(t, filepath.Join(roms, "Ark.bin"), "rom")
	write(t, filepath.Join(roms, "Other.bin"), "rom2")
	game := func(name string) library.Game {
		return library.Game{System: "atari2600", Folder: "Atari - 2600", Dir: roms, Files: []library.File{{Path: name + ".bin"}}}
	}
	box := Device([]library.Game{game("Ark"), game("Other")}, filepath.Join(base, "file"), filepath.Join(base, "state"), filepath.Join(base, "history"))
	box.Pickles(root)

	// Another game tells which core the folder uses.
	other := filepath.Join(root, "state", "stella2014", "Atari - 2600", "Other")
	write(t, filepath.Join(other, "states.ini"), "[quicksave]\ncore=Stella 2014\ncore_version=3.9\ncrc=1\n")
	raw := []byte("the state of the machine")
	data := rzip(append(append([]byte("RASTATE\x01MEM \x18\x00\x00\x00"), raw...), "END \x00\x00\x00\x00"...))
	set := Set{System: "atari2600", Name: "Ark", Files: []File{{Suffix: ".state", Size: int64(len(data)), MTime: 1797795153}}}
	if changed, err := box.Put(set, fetch(data)); err != nil || !changed {
		t.Fatal(changed, err)
	}
	dir := filepath.Join(root, "state", "stella2014", "Atari - 2600", "Ark")
	ini, _ := os.ReadFile(filepath.Join(dir, "states.ini"))
	for _, want := range []string{"[quicksave]", "core=Stella 2014", "core_version=3.9", "crc=CC4CD9F6", "created=1797795153"} {
		if !strings.Contains(string(ini), want) && !strings.HasPrefix(want, "crc=") {
			t.Fatal(want, string(ini))
		}
	}
	if sum, _ := romSum(filepath.Join(roms, "Ark.bin")); !strings.Contains(string(ini), "crc="+sum) {
		t.Fatal(string(ini))
	}

	// What is listed and copied is the state without muOS's header.
	list := box.List()
	if len(list) != 1 || len(list[0].Files) != 1 || list[0].Files[0].Core != "@stella2014" || list[0].Files[0].Size != int64(len(raw)) {
		t.Fatal(list)
	}
	content, ok := box.Open(list[0], "@stella2014", ".state")
	if !ok {
		t.Fatal("not found")
	}
	defer content.Close()
	if got, _ := io.ReadAll(content); !bytes.Equal(got, raw) {
		t.Fatal(string(got))
	}
	if changed, err := box.Put(set, fetch(data)); err != nil || changed {
		t.Fatal("same state written again", err)
	}
}
