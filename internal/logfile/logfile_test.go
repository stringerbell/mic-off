package logfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Regression: the log used to be truncated on every start, so restarting a
// hung app destroyed the only record of what it had been doing.
func TestOpenKeepsWhatThePreviousRunLogged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "mic-off.log")
	for _, line := range []string{"first run\n", "second run\n"} {
		f, err := Open(path, MaxBytes)
		if err != nil {
			t.Fatal(err)
		}
		f.WriteString(line)
		f.Close()
	}
	if got := read(t, path); got != "first run\nsecond run\n" {
		t.Fatalf("log = %q", got)
	}
}

func TestOpenRotatesAFullLogToOneBackup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mic-off.log")
	os.WriteFile(path+".1", []byte("ancient"), 0o644)
	os.WriteFile(path, []byte(strings.Repeat("x", 100)), 0o644)

	f, err := Open(path, 100)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("new")
	f.Close()

	if got := read(t, path); got != "new" {
		t.Fatalf("log = %q", got)
	}
	if got := read(t, path+".1"); got != strings.Repeat("x", 100) {
		t.Fatalf("backup = %q", got)
	}
}

func TestOpenDoesNotRotateBelowTheCap(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mic-off.log")
	os.WriteFile(path, []byte("small"), 0o644)
	f, err := Open(path, 100)
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	if _, err := os.Stat(path + ".1"); err == nil {
		t.Fatal("rotated a log that was under the cap")
	}
}
