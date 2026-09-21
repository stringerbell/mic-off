package watchdog

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWriteReportRecordsReasonAndGoroutineStacks(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "mic-off")
	now := time.Date(2026, 9, 21, 3, 4, 5, 0, time.UTC)
	files, err := WriteReport(dir, "the UI thread has not responded for 10s", now, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || filepath.Base(files[0]) != "mic-off-hang-20260921-030405.txt" {
		t.Fatalf("files %v", files)
	}
	b, _ := os.ReadFile(files[0])
	for _, want := range []string{"reason: the UI thread has not responded for 10s", "goroutine ", "TestWriteReportRecordsReasonAndGoroutineStacks"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("report lacks %q", want)
		}
	}
}

func TestWriteReportAddsTheNativeSampleAndSurvivesItsFailure(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 9, 21, 3, 4, 5, 0, time.UTC)
	files, err := WriteReport(dir, "r", now, func(path string) error {
		return os.WriteFile(path, []byte("Call graph:"), 0o644)
	})
	if err != nil || len(files) != 2 || filepath.Base(files[1]) != "mic-off-hang-20260921-030405-native.txt" {
		t.Fatalf("files %v err %v", files, err)
	}

	files, err = WriteReport(dir, "r", now.Add(time.Second), func(string) error { return errors.New("no sampler") })
	if err == nil || len(files) != 1 {
		t.Fatalf("a failed sample should be reported but keep the Go stacks: files %v err %v", files, err)
	}
}

func TestWriteReportKeepsOnlyTheNewestIncidents(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "mic-off.log"), []byte("keep me"), 0o644)
	start := time.Date(2026, 9, 21, 3, 0, 0, 0, time.UTC)
	sample := func(path string) error { return os.WriteFile(path, nil, 0o644) }
	for i := 0; i < keepReports+3; i++ {
		if _, err := WriteReport(dir, "r", start.Add(time.Duration(i)*time.Minute), sample); err != nil {
			t.Fatal(err)
		}
	}
	names, _ := filepath.Glob(filepath.Join(dir, reportPrefix+"*"))
	if len(names) != keepReports*2 {
		t.Fatalf("%d report files, want %d: %v", len(names), keepReports*2, names)
	}
	if _, err := os.Stat(filepath.Join(dir, "mic-off-hang-20260921-030000.txt")); err == nil {
		t.Fatal("oldest incident was not pruned")
	}
	if _, err := os.Stat(filepath.Join(dir, "mic-off-hang-20260921-030700-native.txt")); err != nil {
		t.Fatal("newest incident is missing")
	}
	if _, err := os.Stat(filepath.Join(dir, "mic-off.log")); err != nil {
		t.Fatal("pruning touched the log")
	}
}
