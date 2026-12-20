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
)

func (s State) String() string {
	return [...]string{"waiting", "running", "done", "skipped", "failed"}[s]
}

type Source struct {
	URL string // http://ip:port
	PIN string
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
	source  Source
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

// Retry puts a failed or skipped item back in the queue.
func (q *Queue) Retry(id int) {
	q.update(id, func(it *Item) {
		if it.State == Failed || it.State == Skipped {
			it.State, it.Err = Waiting, ""
		}
	})
	signal(q.wake)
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

func (q *Queue) next() (Item, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, it := range q.items {
		if it.State == Waiting {
			it.State = Running
			signal(q.Changed)
			return *it, true
		}
	}
	return Item{}, false
}

// Run works through the queue until ctx is done.
func (q *Queue) Run(ctx context.Context) {
	for ctx.Err() == nil {
		it, ok := q.next()
		if !ok {
			select {
			case <-ctx.Done():
			case <-q.wake:
			}
			continue
		}
		state, err := q.download(ctx, it)
		q.update(it.ID, func(it *Item) {
			it.State, it.Speed, it.ETA = state, 0, 0
			if err != nil && !errors.Is(err, context.Canceled) {
				it.Err = err.Error()
			}
		})
	}
}
