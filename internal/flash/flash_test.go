package flash

import (
	"reflect"
	"testing"

	"micoff/internal/icon"
)

func TestGateFlashesChangesButNotTheStateFoundAtLaunch(t *testing.T) {
	var shown []bool
	g := &Gate{Show: func(m bool) { shown = append(shown, m) }}
	g.State(true, true) // launch with the mic already muted: nothing happened
	if len(shown) != 0 {
		t.Fatalf("the first report must not flash, got %v", shown)
	}
	g.State(false, true)
	g.State(false, true) // repeated report of the same state
	g.State(true, true)
	if want := []bool{false, true}; !reflect.DeepEqual(shown, want) {
		t.Fatalf("flashes %v, want %v", shown, want)
	}
}

func TestGateDisabledStaysQuietButKeepsTrack(t *testing.T) {
	var shown []bool
	g := &Gate{Show: func(m bool) { shown = append(shown, m) }}
	g.State(false, false)
	g.State(true, false) // changed while switched off
	if len(shown) != 0 {
		t.Fatalf("disabled gate flashed %v", shown)
	}
	g.State(true, true) // switched on, nothing new: no stale flash
	if len(shown) != 0 {
		t.Fatalf("stale flash after enabling: %v", shown)
	}
	g.State(false, true)
	if want := []bool{false}; !reflect.DeepEqual(shown, want) {
		t.Fatalf("flashes %v, want %v", shown, want)
	}
}

func TestLabel(t *testing.T) {
	if Label(true) != "Muted" || Label(false) != "Live" {
		t.Fatalf("labels %q / %q", Label(true), Label(false))
	}
}

func TestComposeIsPremultipliedBGRA(t *testing.T) {
	const size = 100
	at := func(pix []byte, x, y int) [4]byte { return [4]byte(pix[4*(y*size+x):]) }

	live := make([]byte, 4*size*size)
	Compose(live, size, false, nil)
	muted := make([]byte, 4*size*size)
	Compose(muted, size, true, nil)

	if c := at(live, 0, 0); c != [4]byte{} {
		t.Errorf("corner should be fully transparent, got %v", c)
	}
	for i := 0; i < size*size; i++ {
		p := live[4*i : 4*i+4]
		if p[0] > p[3] || p[1] > p[3] || p[2] > p[3] {
			t.Fatalf("pixel %d = %v is not premultiplied", i, p)
		}
	}
	// Translucent dark background near the left edge.
	if c := at(live, 5, 50); c[3] < 150 || c[3] > 250 || c[2] > 60 {
		t.Errorf("background pixel = %v, want dark and translucent", c)
	}
	// The mic body is opaque white in both states.
	if c := at(live, 50, 30); c != [4]byte{255, 255, 255, 255} {
		t.Errorf("mic body pixel = %v, want opaque white", c)
	}
	// The slash is red, which in BGRA order is the third byte; only when muted.
	sx, sy := 35, 26
	if c := at(muted, sx, sy); c[2] < 200 || c[0] > 100 || c[3] != 255 {
		t.Errorf("slash pixel = %v, want red (B G R A)", c)
	}
	if at(live, sx, sy) == at(muted, sx, sy) {
		t.Error("live badge should have no slash")
	}
}

func TestComposePaintsTheCaptionMaskInWhite(t *testing.T) {
	const size = 100
	plain := make([]byte, 4*size*size)
	Compose(plain, size, true, nil)

	// A caption pixel in the band the badge leaves empty.
	i := (int(size*icon.BadgeLabelTop)+8)*size + size/2
	mask := make([]byte, size*size)
	mask[i] = 255
	mask[i+1] = 128
	got := make([]byte, 4*size*size)
	Compose(got, size, true, mask)

	if c := [4]byte(got[4*i:]); c != [4]byte{255, 255, 255, 255} {
		t.Errorf("fully covered pixel = %v, want opaque white", c)
	}
	half, before := got[4*(i+1):4*(i+1)+4], plain[4*(i+1):4*(i+1)+4]
	for ch := range half {
		if half[ch] <= before[ch] || half[ch] == 255 {
			t.Errorf("half covered channel %d = %d, want between %d and 255", ch, half[ch], before[ch])
		}
	}
	got[4*i], got[4*i+1], got[4*i+2], got[4*i+3] = plain[4*i], plain[4*i+1], plain[4*i+2], plain[4*i+3]
	copy(got[4*(i+1):4*(i+1)+4], before)
	if !reflect.DeepEqual(got, plain) {
		t.Error("pixels outside the mask must be untouched")
	}

	// A mask of the wrong size is ignored rather than read out of bounds.
	Compose(got, size, true, make([]byte, 7))
	if !reflect.DeepEqual(got, plain) {
		t.Error("a wrong-sized mask must draw no caption")
	}
}
