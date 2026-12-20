// Package transfer downloads games from peers, one at a time.
package transfer

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sync"
	"time"

	"pixelbeam/internal/library"
)

type State int

const (
	Waiting State = iota
	Running
	Done
	Skipped
	Failed
	Canceled
)

// errCanceled tells a cancel by the user from the app shutting down.
var errCanceled = errors.New("canceled")

func (s State) String() string {
	return [...]string{"waiting", "running", "done", "skipped", "failed", "canceled"}[s]
}

type Source struct {
	URL   string // http://ip:port
	PIN   string
	Saves bool // take the saves of the game too
}

type Decision int

const (
	Skip Decision = iota
	Overwrite
	Rename
)

// Conflict is a local file with the same name but another size.
type Conflict struct {
	Game      library.Game
	Path      string
	Have, New int64
}

type Item struct {
	ID      int
	Game    library.Game
	State   State
	Done    int64
	Total   int64
	Speed   float64 // bytes per second over the last two seconds
	ETA     time.Duration
	Dir     string
	Warning string
	Err     string
	Renamed bool // kept beside another game of the same name
	// SaveNote tells what became of the saves: "", SavesCopying, SavesCopied,
	// SavesKept or an error.
	SaveNote string
	source   Source
	stop     context.CancelCauseFunc // set while running
}

type Options struct {
	Target  func(system string) (dir, warning string, err error)
	Free    func(dir string) (uint64, error)
	Verify  func() bool             // nil: off
	Decide  func(Conflict) Decision // nil: skip
	Backoff []time.Duration         // one retry per entry
	Idle    time.Duration           // a silent connection is dropped after this
}

type Queue struct {
	Changed chan struct{} // receives after any change
	o       Options
	client  *http.Client
	wake    chan struct{}

	mu    sync.Mutex
	items []*Item
}

func New(o Options) *Queue {
	if o.Backoff == nil {
		o.Backoff = []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}
	}
	if o.Idle == 0 {
		o.Idle = 20 * time.Second
	}
	return &Queue{Changed: make(chan struct{}, 1), o: o, client: &http.Client{}, wake: make(chan struct{}, 1)}
}

func signal(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default:
	}
}

// Add queues a game; one already waiting or running is not queued twice.
func (q *Queue) Add(src Source, g library.Game) int {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, it := range q.items {
		if it.Game.ID == g.ID && it.source.URL == src.URL && it.State <= Running {
			return it.ID
		}
	}
	var total int64
	for _, f := range g.Files {
		total += f.Size
	}
	it := &Item{ID: len(q.items) + 1, Game: g, Total: total, source: src}
	q.items = append(q.items, it)
	signal(q.wake)
	signal(q.Changed)
	return it.ID
}

const (
	SavesCopying = "copying"
	SavesCopied  = "copied"
	SavesKept    = "kept"
)

// Source is where the item comes from.
func (it Item) Source() Source { return it.source }

func (q *Queue) SetSaveNote(id int, note string) {
	q.update(id, func(it *Item) { it.SaveNote = note })
}

// Retry puts a failed or skipped item back in the queue.
func (q *Queue) Retry(id int) {
	q.update(id, func(it *Item) {
		if it.State == Failed || it.State == Skipped || it.State == Canceled {
			it.State, it.Err = Waiting, ""
		}
	})
	signal(q.wake)
}

// Cancel drops a waiting item and stops a running one, which changes its state
// only once it has cleaned up.
func (q *Queue) Cancel(id int) {
	q.update(id, cancel)
}

// CancelAll cancels everything waiting or running.
func (q *Queue) CancelAll() {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, it := range q.items {
		cancel(it)
	}
	signal(q.Changed)
}

func cancel(it *Item) {
	switch {
	case it.State == Waiting:
		it.State = Canceled
	case it.State == Running && it.stop != nil:
		it.stop(errCanceled)
	}
}

func (q *Queue) Items() []Item {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make([]Item, len(q.items))
	for i, it := range q.items {
		out[i] = *it
	}
	return out
}

func (q *Queue) update(id int, f func(*Item)) {
	q.mu.Lock()
	defer q.mu.Unlock()
	i := slices.IndexFunc(q.items, func(it *Item) bool { return it.ID == id })
	if i >= 0 {
		f(q.items[i])
		signal(q.Changed)
	}
}

func (q *Queue) next(ctx context.Context) (context.Context, Item, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, it := range q.items {
		if it.State == Waiting {
			it.State = Running
			ctx, it.stop = context.WithCancelCause(ctx)
			signal(q.Changed)
			return ctx, *it, true
		}
	}
	return ctx, Item{}, false
}

// Run works through the queue until ctx is done.
func (q *Queue) Run(ctx context.Context) {
	for ctx.Err() == nil {
		run, it, ok := q.next(ctx)
		if !ok {
			select {
			case <-ctx.Done():
			case <-q.wake:
			}
			continue
		}
		state, err := q.download(run, it)
		q.update(it.ID, func(it *Item) {
			if state != Done && context.Cause(run) == errCanceled {
				state, err = Canceled, nil
			}
			it.stop(nil)
			it.stop = nil
			it.State, it.Speed, it.ETA = state, 0, 0
			if err != nil && !errors.Is(err, context.Canceled) {
				it.Err = err.Error()
			}
		})
	}
}
