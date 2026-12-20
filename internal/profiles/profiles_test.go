package profiles

import (
	"io/fs"
	"testing"

	profiledata "pixelbeam/profiles"
)

func TestBuiltinProfilesAreValid(t *testing.T) {
	s := Builtin()
	for kind, loaded := range map[string]int{"os": len(s.OS), "device": len(s.Device)} {
		files, _ := fs.Glob(profiledata.FS, kind+"/*.json")
		if len(files) == 0 || len(files) != loaded {
			t.Errorf("%s: %d files, %d distinct ids", kind, len(files), loaded)
		}
	}
}

func TestValidateRejects(t *testing.T) {
	for _, bad := range []string{
		`{"id":"a","name":"b"}`,
		`{"id":"a","name":"b","paths":{"romRoots":"x","dataDir":"d"}}`,
		`{"id":"a","name":"b","paths":{"romRoots":[],"dataDir":"d"},"match":{"all":[{}]}}`,
		`{"id":"a","name":"b","paths":{"romRoots":[],"dataDir":"d"},"match":{"all":[{"nope":1}]}}`,
	} {
		if Validate("os", []byte(bad)) == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}
