package watchdog

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

const (
	reportPrefix = "mic-off-hang-"
	// keepReports is how many incidents stay on disk.
	keepReports = 5
)

// Sampler captures the native stacks of this process into path. Go's own
// stack dump cannot show a UI thread that is spinning inside the OS toolkit;
// the platform's sampler can. It is nil where there is none.
type Sampler func(path string) error

// WriteReport records an incident in dir: every goroutine's stack and, when
// sample is not nil, the native stacks in a second file. It returns the
// files written. Older incidents beyond keepReports are deleted.
func WriteReport(dir, reason string, now time.Time, sample Sampler) ([]string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	base := filepath.Join(dir, reportPrefix+now.Format("20060102-150405"))

	buf := make([]byte, 1<<20)
	buf = buf[:runtime.Stack(buf, true)]
	head := fmt.Sprintf("mic-off watchdog report\ntime:   %s\nreason: %s\npid:    %d\n\n",
		now.Format(time.RFC3339), reason, os.Getpid())
	goPath := base + ".txt"
	if err := os.WriteFile(goPath, append([]byte(head), buf...), 0o644); err != nil {
		return nil, err
	}
	files := []string{goPath}

	var sampleErr error
	if sample != nil {
		nativePath := base + "-native.txt"
		if sampleErr = sample(nativePath); sampleErr == nil {
			files = append(files, nativePath)
		}
	}
	prune(dir)
	return files, sampleErr
}

// prune deletes all but the newest keepReports incidents. The timestamp in
// the name sorts chronologically, and an incident's files share it.
func prune(dir string) {
	names, _ := filepath.Glob(filepath.Join(dir, reportPrefix+"*"))
	stamps := map[string]bool{}
	for _, n := range names {
		stamps[stamp(n)] = true
	}
	var order []string
	for s := range stamps {
		order = append(order, s)
	}
	sort.Strings(order)
	if len(order) <= keepReports {
		return
	}
	drop := map[string]bool{}
	for _, s := range order[:len(order)-keepReports] {
		drop[s] = true
	}
	for _, n := range names {
		if drop[stamp(n)] {
			os.Remove(n)
		}
	}
}

// stamp extracts "20060102-150405" from a report file name.
func stamp(path string) string {
	s := strings.TrimPrefix(filepath.Base(path), reportPrefix)
	if len(s) > 15 {
		s = s[:15]
	}
	return s
}
