// Package logfile opens mic-off.log so that it survives restarts. The log is
// the first thing to look at after the app misbehaved and had to be killed,
// so it is appended to rather than truncated; a size cap with one backup
// keeps it from growing without bound.
package logfile

import (
	"os"
	"path/filepath"
)

// MaxBytes is the size at which the log is rotated on the next start.
const MaxBytes = 1 << 20

// Open returns path opened for appending. If the existing file has reached
// maxBytes it is first moved to path+".1", replacing any older backup.
func Open(path string, maxBytes int64) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	if st, err := os.Stat(path); err == nil && st.Size() >= maxBytes {
		if err := os.Rename(path, path+".1"); err != nil {
			os.Remove(path) // a log that cannot be rotated must still not grow forever
		}
	}
	return os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
}
