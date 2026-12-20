// Package systems maps ROM folder names to canonical system ids.
package systems

import (
	"slices"
	"strings"
	"unicode"
)

type System struct {
	ID         string
	Name       string
	Folders    []string // the first one is the RetroPie name
	Extensions []string
}

func def(id, name, folders, ext string) System {
	return System{id, name, strings.Split(folders, ","), strings.Fields(ext)}
}

var table = []System{
	def("nes", "Nintendo NES", "nes,FC,Famicom,Nintendo NES", ".nes .fds .zip .7z"),
	def("fds", "Famicom Disk System", "fds", ".fds .nes .zip .7z"),
	def("snes", "Super Nintendo", "snes,SFC,Super Famicom", ".sfc .smc .fig .swc .mgd .bs .bin .zip .7z"),
	def("gb", "Game Boy", "gb,Game Boy", ".gb .zip .7z"),
	def("gbc", "Game Boy Color", "gbc,Game Boy Color", ".gbc .zip .7z"),
	def("gba", "Game Boy Advance", "gba,Game Boy Advance", ".gba .zip .7z"),
	def("n64", "Nintendo 64", "n64", ".n64 .z64 .v64 .zip"),
	def("md", "Mega Drive / Genesis", "megadrive,genesis,MD,Sega Genesis,Mega Drive", ".md .gen .bin .smd .sg .zip .7z"),
	def("sms", "Master System", "mastersystem,MS,SMS,Master System", ".sms .bin .zip .7z"),
	def("gg", "Game Gear", "gamegear,GG,Game Gear", ".gg .bin .sms .zip .7z"),
	def("sg1000", "SG-1000", "sg-1000", ".sg .bin .zip .7z"),
	def("sega32x", "Sega 32X", "sega32x,32X", ".32x .smd .bin .md .zip .7z"),
	def("segacd", "Sega CD", "segacd,Mega CD", ".cue .iso .chd .m3u"),
	def("dreamcast", "Dreamcast", "dreamcast,DC", ".gdi .cdi .chd .cue .m3u"),
	def("pce", "PC Engine", "pcengine,PCE,TG16", ".pce .cue .ccd .chd .zip .7z"),
	def("psx", "PlayStation", "psx,PS,PS1,PlayStation", ".cue .bin .chd .pbp .m3u .iso .img .ccd .mdf .cbn .toc .znx"),
	def("psp", "PlayStation Portable", "psp", ".iso .cso .pbp .chd"),
	def("arcade", "Arcade (FBNeo/MAME)", "arcade,fba,mame-libretro,mame-mame4all,FBNEO,MAME", ".zip .7z .chd"),
	def("neogeo", "Neo Geo", "neogeo", ".zip .7z .chd .cue"),
	def("ngp", "Neo Geo Pocket", "ngp,ngpc", ".ngp .ngc .zip .7z"),
	def("atari2600", "Atari 2600", "atari2600,A2600,ATARI", ".a26 .bin .rom .zip .7z .gz"),
	def("atari5200", "Atari 5200", "atari5200", ".a52 .bin .car .zip .7z"),
	def("atari7800", "Atari 7800", "atari7800", ".a78 .bin .zip .7z"),
	def("atari800", "Atari 800", "atari800", ".atr .atx .bas .bin .car .cas .com .rom .xex .xfd .zip .7z"),
	def("atarilynx", "Atari Lynx", "atarilynx,Lynx", ".lnx .zip .7z"),
	def("amiga", "Commodore Amiga", "amiga", ".adf .hdf .ipf .lha .m3u .cue .chd .zip .7z"),
	def("amstradcpc", "Amstrad CPC", "amstradcpc,CPC", ".cdt .cpc .cpr .dsk .m3u .tap .zip"),
	def("c64", "Commodore 64", "c64", ".crt .d64 .d71 .d80 .d81 .g64 .prg .m3u .t64 .tap .x64 .zip"),
	def("channelf", "Channel F", "channelf", ".bin .rom .zip .7z"),
	def("coleco", "ColecoVision", "coleco,ColecoVision", ".bin .col .rom .zip"),
	def("msx", "MSX", "msx", ".cas .rom .mx1 .mx2 .col .dsk .zip .m3u"),
	def("vectrex", "Vectrex", "vectrex", ".vec .gam .bin .zip .7z"),
	def("zxspectrum", "ZX Spectrum", "zxspectrum", ".sna .szx .z80 .tap .tzx .udi .mgt .img .trd .scl .dsk .rzx .zip .7z"),
	def("dos", "DOS", "dos,pc", ".zip .dosz .exe .bat .conf"),
	def("tic80", "TIC-80", "tic80", ".tic .zip"),
	def("pico8", "PICO-8", "pico8", ".p8 .png"),
}

const unknownPrefix = "unknown:"

func normalize(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

func find(folders map[string][]string, name string) (string, bool) {
	ids := make([]string, 0, len(folders))
	for id := range folders {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		for _, f := range folders[id] {
			if normalize(f) == name {
				return id, true
			}
		}
	}
	return "", false
}

// Lookup maps a folder name to a system id. The platform's own folders take
// precedence over the generic aliases. "Vendor - System" names are retried
// without the vendor.
func Lookup(platform map[string][]string, folder string) string {
	candidates := []string{folder}
	if _, rest, ok := strings.Cut(folder, " - "); ok {
		candidates = append(candidates, rest)
	}
	for _, c := range candidates {
		n := normalize(c)
		if id, ok := find(platform, n); ok {
			return id
		}
		for _, s := range table {
			if slices.ContainsFunc(s.Folders, func(f string) bool { return normalize(f) == n }) {
				return s.ID
			}
		}
	}
	return unknownPrefix + folder
}

func Get(id string) (System, bool) {
	i := slices.IndexFunc(table, func(s System) bool { return s.ID == id })
	if i < 0 {
		return System{ID: id, Name: strings.TrimPrefix(id, unknownPrefix)}, false
	}
	return table[i], true
}

// IDs lists the known systems.
func IDs() []string {
	out := make([]string, len(table))
	for i, s := range table {
		out[i] = s.ID
	}
	return out
}

// DefaultFolder is the folder to create for a system that has none locally. An
// unknown system can only go into a folder of the same name.
func DefaultFolder(platform map[string][]string, id string) string {
	if f := platform[id]; len(f) > 0 {
		return f[0]
	}
	if name, ok := strings.CutPrefix(id, unknownPrefix); ok {
		return name
	}
	s, _ := Get(id)
	if len(s.Folders) == 0 {
		return id
	}
	return s.Folders[0]
}
