// Package flash briefly shows a large badge in the middle of the screen when
// the microphone changes state, so the hotkey can be trusted without
// looking for the small menu bar / tray icon.
package flash

import (
	"sync"
	"time"
)

// How long the badge stays fully visible, and how long it takes to fade.
const (
	Hold = 900 * time.Millisecond
	Fade = 300 * time.Millisecond
)

// Label is the caption under the microphone.
func Label(muted bool) string {
	if muted {
		return "Muted"
	}
	return "Live"
}

// Gate decides which state reports deserve a flash: every change after the
// first report. The first one is the state the app found at launch, not
// something that just happened.
type Gate struct {
	// Show displays the badge; the package's Show when nil.
	Show func(muted bool)

	mu    sync.Mutex
	known bool
	last  bool
}

// State records the microphone state and flashes it if it changed and
// enabled is true. Changes are tracked while disabled too, so switching the
// flash back on does not replay a stale one.
func (g *Gate) State(muted, enabled bool) {
	g.mu.Lock()
	changed := g.known && muted != g.last
	g.known, g.last = true, muted
	g.mu.Unlock()
	if !changed || !enabled {
		return
	}
	if g.Show != nil {
		g.Show(muted)
		return
	}
	Show(muted)
}
