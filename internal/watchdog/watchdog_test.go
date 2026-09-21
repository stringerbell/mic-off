package watchdog

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// rig drives a Watchdog with a fake clock, UI thread and CPU counter.
type rig struct {
	w       *Watchdog
	now     time.Time
	uiAlive bool          // whether pings are answered
	pending []func()      // acks of pings sent while the UI was stuck
	cpu     time.Duration // total CPU time consumed
	load    float64       // fraction of a core used while time advances
	reports []string
	logs    []string
}

func newRig() *rig {
	r := &rig{now: time.Date(2026, 9, 21, 3, 0, 0, 0, time.UTC), uiAlive: true}
	r.w = New(Config{
		Interval:  5 * time.Second,
		HangAfter: 10 * time.Second,
		CPULimit:  0.8,
		CPUWindow: 30 * time.Second,
		ReportGap: 10 * time.Minute,
	}, Deps{
		Ping: func(ack func()) {
			if r.uiAlive {
				ack()
			} else {
				r.pending = append(r.pending, ack)
			}
		},
		CPUTime: func() (time.Duration, error) { return r.cpu, nil },
		Report:  func(reason string) { r.reports = append(r.reports, reason) },
		Logf:    func(f string, a ...any) { r.logs = append(r.logs, fmt.Sprintf(f, a...)) },
	})
	return r
}

// tick advances the clock in Interval steps, checking after each.
func (r *rig) tick(n int) {
	for i := 0; i < n; i++ {
		r.now = r.now.Add(5 * time.Second)
		r.cpu += time.Duration(r.load * float64(5*time.Second))
		r.w.Check(r.now)
	}
}

// uiRecovers answers every ping the stuck UI thread had queued.
func (r *rig) uiRecovers() {
	r.uiAlive = true
	for _, ack := range r.pending {
		ack()
	}
	r.pending = nil
}

func (r *rig) logged(sub string) bool {
	for _, l := range r.logs {
		if strings.Contains(l, sub) {
			return true
		}
	}
	return false
}

func TestHealthyProcessIsNeverReported(t *testing.T) {
	r := newRig()
	r.load = 0.01
	r.w.Check(r.now)
	r.tick(1000)
	if len(r.reports) != 0 || len(r.logs) != 0 {
		t.Fatalf("reports %v logs %v", r.reports, r.logs)
	}
}

func TestStuckUIThreadIsReportedOnce(t *testing.T) {
	r := newRig()
	r.w.Check(r.now)
	r.tick(3)
	r.uiAlive = false
	r.tick(1) // the ping that will never be answered goes out
	r.tick(1) // 5s old: not yet
	if len(r.reports) != 0 {
		t.Fatalf("reported too early: %v", r.reports)
	}
	r.tick(1) // 10s old
	if len(r.reports) != 1 || !strings.Contains(r.reports[0], "UI thread has not responded for 10s") {
		t.Fatalf("reports %v", r.reports)
	}
	r.tick(100) // stays stuck: still one report, and no ping pile-up
	if len(r.reports) != 1 {
		t.Fatalf("reports %v", r.reports)
	}
	if len(r.pending) != 1 {
		t.Fatalf("%d pings queued on a stuck UI thread, want 1", len(r.pending))
	}
}

func TestUIRecoveryIsLoggedAndASecondHangWithinTheGapIsOnlyLogged(t *testing.T) {
	r := newRig()
	r.w.Check(r.now)
	r.uiAlive = false
	r.tick(3)
	if len(r.reports) != 1 {
		t.Fatalf("reports %v", r.reports)
	}
	r.uiRecovers()
	r.tick(1)
	if !r.logged("responding again") {
		t.Fatalf("recovery not logged: %v", r.logs)
	}

	r.uiAlive = false
	r.tick(3)
	if len(r.reports) != 1 {
		t.Fatalf("second report inside ReportGap: %v", r.reports)
	}
	if !r.logged("no new report") {
		t.Fatalf("second hang not logged: %v", r.logs)
	}

	r.uiRecovers()
	r.tick(200) // well past ReportGap
	r.uiAlive = false
	r.tick(3)
	if len(r.reports) != 2 {
		t.Fatalf("hang after ReportGap not reported: %v", r.reports)
	}
}

func TestSustainedCPUIsReportedOnceAndShortBurstsAreNot(t *testing.T) {
	r := newRig()
	r.w.Check(r.now)
	r.load = 1.0
	r.tick(5) // 25s busy: under the window
	if len(r.reports) != 0 {
		t.Fatalf("burst reported: %v", r.reports)
	}
	r.load = 0
	r.tick(2)
	r.load = 1.0
	r.tick(5) // busy again, but the window restarted
	if len(r.reports) != 0 {
		t.Fatalf("two bursts reported as sustained: %v", r.reports)
	}
	r.tick(1) // 30s
	if len(r.reports) != 1 || !strings.Contains(r.reports[0], "100% of a CPU core for 30s") {
		t.Fatalf("reports %v", r.reports)
	}
	r.tick(50)
	if len(r.reports) != 1 {
		t.Fatalf("reports %v", r.reports)
	}
	r.load = 0
	r.tick(1)
	if !r.logged("back to normal") {
		t.Fatalf("logs %v", r.logs)
	}
}

// A sleeping laptop must not look like a hang: the ping sent before the lid
// closed is hours old on wake, and CPU time is meaningless across the gap.
func TestSystemSleepIsLoggedNotReported(t *testing.T) {
	r := newRig()
	r.w.Check(r.now)
	r.load = 1.0
	r.tick(4) // busy right before sleep, but not yet for a whole window
	r.uiAlive = false
	r.tick(1) // ping outstanding when the lid closes

	r.now = r.now.Add(8 * time.Hour)
	r.uiRecovers()
	r.load = 0
	r.w.Check(r.now)
	r.tick(10)
	if len(r.reports) != 0 {
		t.Fatalf("sleep reported as an incident: %v", r.reports)
	}
	if !r.logged("not scheduled for 8h0m0s (system sleep?)") {
		t.Fatalf("logs %v", r.logs)
	}
}

func TestNilHooksDisableTheirChecks(t *testing.T) {
	var reports []string
	w := New(Config{}, Deps{Report: func(s string) { reports = append(reports, s) }})
	now := time.Now()
	for i := 0; i < 20; i++ {
		now = now.Add(5 * time.Second)
		w.Check(now)
	}
	if len(reports) != 0 {
		t.Fatalf("reports %v", reports)
	}
}
