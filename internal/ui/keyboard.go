package ui

// Key is an editing key of a keyboard.
type Key int

const (
	KeyLeft Key = iota
	KeyRight
	KeyHome
	KeyEnd
	KeyTab
	KeyBackspace
	KeyDelete
	KeyEnter
	KeyEscape
)

// typer is a screen that takes text from a keyboard.
type typer interface {
	typed(a *App, r rune)
	edit(a *App, k Key)
}

// Typing reports whether the keyboard writes text instead of pressing buttons.
func (a *App) Typing() bool {
	_, ok := a.top().(typer)
	return ok && !a.now.Before(a.splashUntil)
}

func (a *App) Type(r rune) {
	if t, ok := a.top().(typer); ok {
		t.typed(a, r)
		a.dirty = true
	}
}

func (a *App) Key(k Key) {
	if t, ok := a.top().(typer); ok {
		t.edit(a, k)
		a.dirty = true
	}
}
