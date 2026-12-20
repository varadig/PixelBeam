package library

import (
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	cueFile  = regexp.MustCompile(`(?im)^\s*FILE\s+(?:"([^"]+)"|(\S+))`)
	gdiTrack = regexp.MustCompile(`(?m)^[ \t]*\d+[ \t]+\d+[ \t]+\d+[ \t]+\d+[ \t]+(?:"([^"]+)"|(\S+))`)
)

// references returns the file names a disc sheet or playlist points to,
// relative to its own folder.
func (f *folder) references(rel string) []string {
	ext := strings.ToLower(path.Ext(rel))
	var re *regexp.Regexp
	switch ext {
	case ".ccd":
		base := strings.TrimSuffix(path.Base(rel), path.Ext(rel))
		return []string{base + ".img", base + ".sub"}
	case ".cue":
		re = cueFile
	case ".gdi":
		re = gdiTrack
	case ".m3u":
	default:
		return nil
	}
	file, err := os.Open(filepath.Join(f.dir, filepath.FromSlash(rel)))
	if err != nil {
		return nil
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 1<<20))
	if err != nil {
		return nil
	}
	text := strings.TrimPrefix(string(data), "\ufeff")

	var refs []string
	if re == nil {
		for _, line := range strings.Split(text, "\n") {
			if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
				refs = append(refs, line)
			}
		}
	} else {
		for _, m := range re.FindAllStringSubmatch(text, -1) {
			refs = append(refs, m[1]+m[2])
		}
	}
	for i, r := range refs {
		refs[i] = strings.ReplaceAll(r, `\`, "/")
	}
	return refs
}
