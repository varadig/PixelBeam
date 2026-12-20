// Package input defines the logical buttons and their auto repeat.
package input

import "time"

type Button int

const (
	Up Button = iota
	Down
	Left
	Right
	A
	B
	X
	Y
	L
	R
	Start
	Select
	Count
)

const (
	repeatDelay = 300 * time.Millisecond
	repeatEvery = 80 * time.Millisecond
)

// Held is the set of buttons that are down.
type Held [Count]bool

// Repeater turns held buttons into presses.
type Repeater struct {
	held Held
	next [Count]time.Time
}

// Update returns the presses due now. Only movement and paging repeat.
func (r *Repeater) Update(held Held, now time.Time) []Button {
	var out []Button
	for b := range Count {
		switch {
		case !held[b]:
		case !r.held[b]:
			out = append(out, b)
			r.next[b] = now.Add(repeatDelay)
		case (b <= Right || b == L || b == R) && !now.Before(r.next[b]):
			out = append(out, b)
			r.next[b] = now.Add(repeatEvery)
		}
	}
	r.held = held
	return out
}
