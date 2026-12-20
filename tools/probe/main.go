// Command probe records what a target device actually looks like (phase 0).
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"pixelbeam/internal/detect"
)

func main() {
	fbtest := flag.Bool("fbtest", false, "print framebuffer info and draw a test pattern for 3 s")
	input := flag.Bool("input", false, "list input devices and print raw events")
	seconds := flag.Int("seconds", 20, "duration of -input")
	mapping := flag.Bool("map", false, "ask for the buttons one by one and save keymap-<host>.json")
	fbdev := flag.String("fb", "/dev/fb0", "framebuffer device for -fbtest")
	out := flag.String("out", ".", "directory of the facts file")
	flag.Parse()

	var err error
	switch {
	case *fbtest:
		var fb detect.Framebuffer
		fb, err = detect.FBTest(*fbdev, 3*time.Second)
		if fb.Device != "" {
			data, _ := json.MarshalIndent(fb, "", "  ")
			fmt.Println(string(data))
		}
	case *input:
		err = detect.InputTest(os.Stdout, time.Duration(*seconds)*time.Second)
	case *mapping:
		err = saveKeymap(*out)
	default:
		err = save(*out)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "probe:", err)
		os.Exit(1)
	}
}

func save(dir string) error {
	f := detect.Collect()
	if err := writeJSON(dir, "facts", f.Hostname, f); err != nil {
		return err
	}
	for _, e := range f.Errors {
		fmt.Println("warning:", e)
	}
	return nil
}

func saveKeymap(dir string) error {
	keys, err := detect.MapInput(os.Stdout, 15*time.Second)
	if err != nil {
		return err
	}
	host, err := os.Hostname()
	if err != nil {
		return err
	}
	return writeJSON(dir, "keymap", host, keys)
}

func writeJSON(dir, kind, host string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	host = regexp.MustCompile(`[^A-Za-z0-9._-]+`).ReplaceAllString(host, "_")
	name := filepath.Join(dir, fmt.Sprintf("%s-%s-%s.json", kind, host, time.Now().Format("2006-01-02")))
	if err := os.WriteFile(name, append(data, '\n'), 0o644); err != nil {
		return err
	}
	fmt.Println("saved:", name)
	return nil
}
