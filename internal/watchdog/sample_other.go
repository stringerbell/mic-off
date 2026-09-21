//go:build !darwin

package watchdog

// NativeSampler is nil where no system sampler is available.
func NativeSampler() Sampler { return nil }
