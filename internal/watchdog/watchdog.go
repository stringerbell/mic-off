// Package watchdog notices when mic-off itself is misbehaving: the UI thread
// has stopped answering ("Not Responding") or the process keeps a CPU core
// busy. Either way it writes a report (see WriteReport) while the evidence
// still exists, so there is something to read after the app was killed.
//
// The logic here is platform-neutral and driven by Check; how to reach the
// UI thread and how to read the CPU time are injected.
package watchdog

import (
	"fmt"
	"sync/atomic"
	"time"
)

// Config tunes the checks. Zero fields take the values from Defaults.
type Config struct {
	Interval  time.Duration // how often Check is called by Run
	HangAfter time.Duration // an unanswered UI ping this old is a hang
	CPULimit  float64       // fraction of one core that counts as busy
	CPUWindow time.Duration // how long it must stay busy before reporting
	ReportGap time.Duration // minimum time between two written reports
}

// Defaults is what the tray app runs with. mic-off normally uses well under
// 1% of a core, so a sustained 80% is never legitimate.
var Defaults = Config{
	Interval:  5 * time.Second,
	HangAfter: 10 * time.Second,
	CPULimit:  0.8,
	CPUWindow: 30 * time.Second,
	ReportGap: 10 * time.Minute,
}

// Deps are the platform hooks. Ping and CPUTime may be nil, which disables
// the corresponding check.
type Deps struct {
	// Ping asks the UI thread to call ack as soon as it gets around to it.
	// It must not block.
	Ping func(ack func())
	// CPUTime is the CPU time this process has consumed so far.
	CPUTime func() (time.Duration, error)
	// Report is called once per incident, from the watchdog's goroutine.
	Report func(reason string)
	Logf   func(format string, args ...any)
}

type ping struct {
	sent  time.Time
	acked atomic.Bool
}

// Watchdog is not safe for concurrent use; call Check from one goroutine.
type Watchdog struct {
	cfg Config
	d   Deps

	last time.Time // previous Check

	ping *ping
	hung bool // the current ping has already been reported

	cpuLast      time.Duration
	cpuKnown     bool
	busySince    time.Time
	busyReported bool

	lastReport time.Time
}

func New(cfg Config, d Deps) *Watchdog {
	if cfg.Interval <= 0 {
		cfg.Interval = Defaults.Interval
	}
	if cfg.HangAfter <= 0 {
		cfg.HangAfter = Defaults.HangAfter
	}
	if cfg.CPULimit <= 0 {
		cfg.CPULimit = Defaults.CPULimit
	}
	if cfg.CPUWindow <= 0 {
		cfg.CPUWindow = Defaults.CPUWindow
	}
	if cfg.ReportGap <= 0 {
		cfg.ReportGap = Defaults.ReportGap
	}
	if d.Logf == nil {
		d.Logf = func(string, ...any) {}
	}
	if d.Report == nil {
		d.Report = func(string) {}
	}
	return &Watchdog{cfg: cfg, d: d}
}

// Run calls Check every Interval until stop is closed.
func (w *Watchdog) Run(stop <-chan struct{}) {
	t := time.NewTicker(w.cfg.Interval)
	defer t.Stop()
	w.Check(time.Now())
	for {
		select {
		case now := <-t.C:
			w.Check(now)
		case <-stop:
			return
		}
	}
}

// Check performs one round of checks. now must not go backwards.
func (w *Watchdog) Check(now time.Time) {
	// A gap far longer than the interval means the whole process was not
	// running (system sleep, SIGSTOP). That is not a hang, and CPU time
	// spread over it says nothing, so start over. The wall clock is compared
	// because the monotonic clock stops during sleep on some systems.
	if !w.last.IsZero() {
		if gap := now.Round(0).Sub(w.last.Round(0)); gap > 3*w.cfg.Interval {
			w.d.Logf("watchdog: not scheduled for %s (system sleep?)", gap.Round(time.Second))
			w.ping, w.hung = nil, false
			w.cpuKnown = false
			w.busySince, w.busyReported = time.Time{}, false
		}
	}
	w.checkUI(now)
	w.checkCPU(now)
	w.last = now
}

func (w *Watchdog) checkUI(now time.Time) {
	if w.d.Ping == nil {
		return
	}
	if p := w.ping; p != nil {
		age := now.Sub(p.sent)
		if !p.acked.Load() {
			if age >= w.cfg.HangAfter && !w.hung {
				w.hung = true
				w.report(now, fmt.Sprintf("the UI thread has not responded for %s", age.Round(time.Second)))
			}
			return // keep waiting for this ping
		}
		if w.hung {
			w.d.Logf("watchdog: the UI thread is responding again (was stuck for up to %s)", age.Round(time.Second))
			w.hung = false
		}
	}
	p := &ping{sent: now}
	w.ping = p
	w.d.Ping(func() { p.acked.Store(true) })
}

func (w *Watchdog) checkCPU(now time.Time) {
	if w.d.CPUTime == nil {
		return
	}
	cpu, err := w.d.CPUTime()
	if err != nil {
		return
	}
	known, prev := w.cpuKnown, w.cpuLast
	w.cpuKnown, w.cpuLast = true, cpu
	elapsed := now.Sub(w.last)
	if !known || elapsed <= 0 {
		return
	}
	usage := float64(cpu-prev) / float64(elapsed)
	if usage < w.cfg.CPULimit {
		if w.busyReported {
			w.d.Logf("watchdog: CPU use is back to normal")
		}
		w.busySince, w.busyReported = time.Time{}, false
		return
	}
	if w.busySince.IsZero() {
		w.busySince = w.last
	}
	if busy := now.Sub(w.busySince); busy >= w.cfg.CPUWindow && !w.busyReported {
		w.busyReported = true
		w.report(now, fmt.Sprintf("using %.0f%% of a CPU core for %s", usage*100, busy.Round(time.Second)))
	}
}

// report logs every incident but writes a full report at most once per
// ReportGap, so a flapping problem cannot fill the disk.
func (w *Watchdog) report(now time.Time, reason string) {
	if !w.lastReport.IsZero() && now.Sub(w.lastReport) < w.cfg.ReportGap {
		w.d.Logf("watchdog: %s (no new report: one was written %s ago)", reason, now.Sub(w.lastReport).Round(time.Second))
		return
	}
	w.lastReport = now
	w.d.Logf("watchdog: %s", reason)
	w.d.Report(reason)
}
