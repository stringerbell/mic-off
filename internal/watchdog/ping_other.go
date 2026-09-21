//go:build !darwin

package watchdog

// MainThreadPing is nil where the UI thread cannot be pinged; the watchdog
// then only watches CPU use.
func MainThreadPing() func(ack func()) { return nil }
