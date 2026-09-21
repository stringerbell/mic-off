//go:build darwin

package watchdog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNativeSamplerCapturesThisProcess(t *testing.T) {
	if _, err := os.Stat("/usr/bin/sample"); err != nil {
		t.Skip("no /usr/bin/sample")
	}
	path := filepath.Join(t.TempDir(), "native.txt")
	if err := sampleSelf(1)(path); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), "Call graph:") {
		t.Fatalf("not a sample report: %.200s", b)
	}
}

// A test binary never runs the Cocoa main loop, which is exactly what a hung
// UI thread looks like: the ping must go out without blocking and stay
// unanswered.
func TestMainThreadPingDoesNotBlockWhenTheMainLoopIsNotRunning(t *testing.T) {
	acked := make(chan struct{}, 1)
	done := make(chan struct{})
	go func() {
		MainThreadPing()(func() { acked <- struct{}{} })
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("ping blocked")
	}
	select {
	case <-acked:
		t.Fatal("ack without a running main loop")
	case <-time.After(200 * time.Millisecond):
	}
}

func TestProcessCPUTimeAdvances(t *testing.T) {
	before, err := ProcessCPUTime()
	if err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(50 * time.Millisecond); time.Now().Before(deadline); {
	}
	after, _ := ProcessCPUTime()
	if after <= before {
		t.Fatalf("CPU time did not advance: %v -> %v", before, after)
	}
}
