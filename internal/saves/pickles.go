package saves

// muOS's own runtime keeps the saves below <pickles>/{sram,state}/<core>, in
// folders that mirror the ROM folders. A state is the core's data behind a
// header, and is listed in the game's states.ini.

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"pixelbeam/internal/library"
)

const (
	pklHeader = 32
	// Marks the Core of a file of that runtime; the others are RetroArch's.
	pkl = "@"
)

var pklMagic = []byte("PKST\x01\x00\x00\x00")

// A muOS slot and what RetroArch calls the same thing.
var slots = map[string]string{
	".state": "quicksave.state", ".state.png": "quicksave.png",
	".state.auto": "autosave.state", ".state.auto.png": "autosave.png",
}

type pickles struct{ root string }

// libs and files read through l: a card holds thousands of games.
func (p pickles) libs(l listing, kind string) (out []string) {
	for _, e := range l.read(filepath.Join(p.root, kind)) {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out
}

// rel is where the ROM is below its root.
func rel(g library.Game) string {
	return filepath.Join(g.Folder, filepath.FromSlash(path.Dir(g.Files[0].Path)))
}

func (p pickles) stateDir(lib string, g library.Game) string {
	return filepath.Join(p.root, "state", lib, rel(g), Name(g))
}

func (p pickles) files(g library.Game, l listing) []located {
	var out []located
	for _, lib := range p.libs(l, "sram") {
		for _, f := range match(l, filepath.Join(p.root, "sram", lib, rel(g)), pkl+lib, Name(g)) {
			if strings.EqualFold(f.Suffix, ".srm") {
				out = append(out, f)
			}
		}
	}
	for _, lib := range p.libs(l, "state") {
		name := Name(g)
		if !slices.ContainsFunc(l.read(filepath.Join(p.root, "state", lib, rel(g))), func(e os.DirEntry) bool { return strings.EqualFold(e.Name(), name) }) {
			continue
		}
		for suffix, file := range slots {
			path := filepath.Join(p.stateDir(lib, g), file)
			info, err := os.Stat(path)
			if err != nil || !info.Mode().IsRegular() || info.Size() > MaxSize {
				continue
			}
			f := located{File: File{pkl + lib, suffix, info.Size(), info.ModTime().Unix()}, path: path}
			if strings.HasSuffix(file, ".state") {
				if !wrapped(path) {
					continue
				}
				f.wrapped, f.Size = true, info.Size()-pklHeader
			}
			out = append(out, f)
		}
	}
	return out
}

// lib picks the core a file from elsewhere is for: the sender's, else the one
// this game uses, else the one the games of its folder use. "" is none.
func (p pickles) lib(g library.Game, sender string, have []located) string {
	uses := func(lib string) int {
		n := 0
		for _, kind := range []string{"state", "sram"} {
			entries, _ := os.ReadDir(filepath.Join(p.root, kind, lib, g.Folder))
			n += len(entries)
		}
		return n
	}
	if lib, ok := strings.CutPrefix(sender, pkl); ok && safe(lib) && uses(lib) > 0 {
		return lib
	}
	for _, f := range have {
		if lib, ok := strings.CutPrefix(f.Core, pkl); ok {
			return lib
		}
	}
	best, count := "", 0
	for _, kind := range []string{"state", "sram"} {
		for _, lib := range p.libs(listing{}, kind) {
			if n := uses(lib); n > count {
				best, count = lib, n
			}
		}
	}
	return best
}

// dest returns "" for a file the runtime has no place for.
func (p pickles) dest(g library.Game, f File, have []located) string {
	if p.root == "" || (f.Core != "" && !strings.HasPrefix(f.Core, pkl)) {
		return ""
	}
	file, isSlot := slots[strings.ToLower(f.Suffix)]
	sram := strings.EqualFold(f.Suffix, ".srm")
	lib := p.lib(g, f.Core, have)
	switch {
	case lib == "" || (!isSlot && !sram):
		return ""
	case sram:
		return filepath.Join(p.root, "sram", lib, rel(g), Name(g)+".srm")
	}
	return filepath.Join(p.stateDir(lib, g), file)
}

func (p pickles) isState(dest string) bool {
	return p.root != "" && strings.HasPrefix(dest, filepath.Join(p.root, "state")+string(filepath.Separator)) && strings.HasSuffix(dest, ".state")
}

func wrapped(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	head := make([]byte, pklHeader)
	_, err = io.ReadFull(f, head)
	return err == nil && bytes.HasPrefix(head, pklMagic)
}

// wrap turns a state file, RetroArch's compressed one too, into muOS's.
func wrap(file string) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if data, err = rawState(data); err != nil {
		return err
	}
	head := make([]byte, pklHeader)
	copy(head, pklMagic)
	binary.LittleEndian.PutUint32(head[8:], uint32(len(data)))
	binary.LittleEndian.PutUint32(head[16:], crc32.ChecksumIEEE(data))
	return os.WriteFile(file, append(head, data...), 0o644)
}

var errState = errors.New("unreadable save state")

// rawState removes RetroArch's compression (RZIP) and container (RASTATE).
func rawState(data []byte) ([]byte, error) {
	if bytes.HasPrefix(data, []byte("#RZIPv\x01#")) {
		if len(data) < 20 {
			return nil, errState
		}
		total := binary.LittleEndian.Uint64(data[12:])
		if total > MaxSize {
			return nil, errState
		}
		var out bytes.Buffer
		for rest := data[20:]; len(rest) > 0; {
			if len(rest) < 4 {
				return nil, errState
			}
			n := int(binary.LittleEndian.Uint32(rest))
			if n <= 0 || n > len(rest)-4 {
				return nil, errState
			}
			z, err := zlib.NewReader(bytes.NewReader(rest[4 : 4+n]))
			if err != nil {
				return nil, errState
			}
			if _, err := io.Copy(&out, io.LimitReader(z, int64(total)+1-int64(out.Len()))); err != nil {
				return nil, errState
			}
			rest = rest[4+n:]
		}
		if uint64(out.Len()) != total {
			return nil, errState
		}
		data = out.Bytes()
	}
	if !bytes.HasPrefix(data, []byte("RASTATE")) {
		return data, nil
	}
	for at := 8; at+8 <= len(data); {
		tag, n := string(data[at:at+4]), int(binary.LittleEndian.Uint32(data[at+4:]))
		at += 8
		if n < 0 || n > len(data)-at {
			break
		}
		if tag == "MEM " {
			return data[at : at+n], nil
		}
		at += (n + 7) &^ 7
	}
	return nil, errState
}

// sections reads a states.ini, keeping the order of its sections.
func sections(file string) (names []string, keys map[string]map[string]string) {
	keys = map[string]map[string]string{}
	data, _ := os.ReadFile(file)
	name := ""
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimRight(line, "\r")
		if s, ok := strings.CutPrefix(line, "["); ok {
			name = strings.TrimSuffix(s, "]")
			names = append(names, name)
			keys[name] = map[string]string{}
		} else if k, v, ok := strings.Cut(line, "="); ok && keys[name] != nil {
			keys[name][k] = v
		}
	}
	return names, keys
}

var iniKeys = []string{"name", "created", "crc", "core", "core_version", "disc_index", "disc_ejected", "disc_path"}

// list adds a written state to the game's states.ini, without which muOS does
// not offer it.
func (p pickles) list(g library.Game, dest string, mtime int64) error {
	dir := filepath.Dir(dest)
	ini := filepath.Join(dir, "states.ini")
	names, keys := sections(ini)
	slot := strings.TrimSuffix(filepath.Base(dest), ".state")
	entry := map[string]string{"disc_index": "-1", "disc_ejected": "0"}
	// The core and its version are this device's, as another state tells.
	lib := filepath.Join(p.root, "state", strings.Split(strings.TrimPrefix(dir, filepath.Join(p.root, "state")+string(filepath.Separator)), string(filepath.Separator))[0])
	others, _ := filepath.Glob(filepath.Join(escapeGlob(lib), "*", "*", "states.ini"))
	for _, file := range append([]string{ini}, others...) {
		order, found := sections(file)
		if len(order) == 0 {
			continue
		}
		for _, k := range []string{"core", "core_version"} {
			entry[k] = found[order[0]][k]
		}
		break
	}
	if len(names) > 0 {
		entry["crc"] = keys[names[0]]["crc"]
	} else {
		sum, err := romSum(filepath.Join(g.Dir, filepath.FromSlash(g.Files[0].Path)))
		if err != nil {
			return err
		}
		entry["crc"] = sum
	}
	at := time.Unix(mtime, 0)
	label := "Quick Save"
	if slot == "autosave" {
		label = "Auto Save"
	}
	entry["name"] = label + " - " + at.Format("2006-01-02 15:04")
	entry["created"] = fmt.Sprint(mtime)
	if keys[slot] == nil {
		names = append(names, slot)
	}
	keys[slot] = entry
	var out strings.Builder
	for i, name := range names {
		if i > 0 {
			out.WriteString("\n")
		}
		fmt.Fprintf(&out, "[%s]\n", name)
		for _, k := range iniKeys {
			fmt.Fprintf(&out, "%s=%s\n", k, keys[name][k])
		}
	}
	return os.WriteFile(ini, []byte(out.String()), 0o644)
}

func escapeGlob(s string) string {
	return strings.NewReplacer("*", "[*]", "?", "[?]", "[", "[[]").Replace(s)
}

func romSum(file string) (string, error) {
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := crc32.NewIEEE()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%08X", h.Sum32()), nil
}
