//go:build !darwin && !windows

package flash

// Show is a no-op off macOS and Windows.
func Show(muted bool) {}
