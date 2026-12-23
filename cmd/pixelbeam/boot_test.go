package main

import "testing"

func TestWithStart(t *testing.T) {
	const cmd = `"/opt/pixelbeam/pixelbeam" --daemon-start`
	for name, c := range map[string]struct{ in, on, off string }{
		"before ES": {
			"#!/bin/bash\nemulationstation #auto\n",
			"#!/bin/bash\n" + cmd + " # pixelbeam\nemulationstation #auto\n",
			"#!/bin/bash\nemulationstation #auto\n",
		},
		"comment is not ES": {
			"# emulationstation below\nfoo\nemulationstation\n",
			"# emulationstation below\nfoo\n" + cmd + " # pixelbeam\nemulationstation\n",
			"# emulationstation below\nfoo\nemulationstation\n",
		},
		"no ES": {"foo\n", "foo\n" + cmd + " # pixelbeam\n", "foo\n"},
		"empty": {"", cmd + " # pixelbeam\n", ""},
	} {
		on := withStart(c.in, cmd, true)
		if on != c.on {
			t.Fatalf("%s on: %q", name, on)
		}
		if again := withStart(on, cmd, true); again != on {
			t.Fatalf("%s twice: %q", name, again)
		}
		if off := withStart(on, cmd, false); off != c.off {
			t.Fatalf("%s off: %q", name, off)
		}
	}
}
