package ui

import (
	"testing"
	"time"
)

func TestMarqueeNeverMoved(t *testing.T) {
	start := time.Now()
	got := marquee(start.Sub(time.Time{}), 100)
	if took := time.Since(start); took > 100*time.Millisecond || got < 0 || got > 100 {
		t.Errorf("offset %d after %v", got, took)
	}
}
