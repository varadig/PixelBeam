package input

import (
	"slices"
	"testing"
	"time"
)

func TestRepeat(t *testing.T) {
	var r Repeater
	t0 := time.Unix(0, 0)
	held := Held{Down: true, A: true}
	for _, c := range []struct {
		ms   int
		want []Button
	}{{0, []Button{Down, A}}, {200, nil}, {300, []Button{Down}}, {340, nil}, {380, []Button{Down}}} {
		if got := r.Update(held, t0.Add(time.Duration(c.ms)*time.Millisecond)); !slices.Equal(got, c.want) {
			t.Errorf("%d ms: %v", c.ms, got)
		}
	}
}
