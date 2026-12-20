package systems

import "testing"

func TestLookup(t *testing.T) {
	platform := map[string][]string{"arcade": {"fba"}, "sms": {"My Folder"}}
	for folder, want := range map[string]string{
		"snes": "snes", "Super_Famicom": "snes", "SFC": "snes",
		"Sega Genesis": "md", "Sega - Genesis": "md", "megadrive": "md",
		"Sony - PS1": "psx", "Nintendo - GBA": "gba", "Atari - 2600": "atari2600",
		"Commodore - Amiga": "amiga", "Sony - PSP": "psp", "TIC80": "tic80", "PICO-8": "pico8",
		"my-folder": "sms", "fba": "arcade",
		"Saját játékok": "unknown:Saját játékok",
	} {
		if got := Lookup(platform, folder); got != want {
			t.Errorf("Lookup(%q) = %q, want %q", folder, got, want)
		}
	}
}

func TestDefaultFolder(t *testing.T) {
	for _, c := range []struct{ id, want string }{
		{"md", "Sega Genesis"}, {"psx", "psx"}, {"unknown:Homebrew", "Homebrew"},
	} {
		if got := DefaultFolder(map[string][]string{"md": {"Sega Genesis"}}, c.id); got != c.want {
			t.Errorf("%s: %q", c.id, got)
		}
	}
}
