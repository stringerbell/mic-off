//go:build darwin

package watchdog

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"time"
)

// NativeSampler uses /usr/bin/sample (part of macOS) to record what every
// thread of this process is doing, which is what shows a spinning or
// blocked main thread inside AppKit.
func NativeSampler() Sampler { return sampleSelf(3) }

func sampleSelf(seconds int) Sampler {
	return func(path string) error {
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(seconds)*time.Second+30*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "/usr/bin/sample",
			strconv.Itoa(os.Getpid()), strconv.Itoa(seconds), "-file", path).CombinedOutput()
		if err != nil {
			return fmt.Errorf("sample: %v: %s", err, out)
		}
		return nil
	}
}
