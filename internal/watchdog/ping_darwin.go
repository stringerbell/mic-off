//go:build darwin

package watchdog

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation
#include <stdint.h>

void micoff_watchdog_ping(uint64_t id);
*/
import "C"

import "sync"

var (
	pingMu  sync.Mutex
	pingID  uint64
	pingAck = map[uint64]func(){}
)

// MainThreadPing returns the Ping hook for the UI thread. The process must
// be running the Cocoa main loop (the tray does that).
func MainThreadPing() func(ack func()) {
	return func(ack func()) {
		pingMu.Lock()
		pingID++
		id := pingID
		// A hung UI thread never acks; keep only the newest few so the map
		// cannot grow while it stays hung.
		for old := range pingAck {
			if old+8 < id {
				delete(pingAck, old)
			}
		}
		pingAck[id] = ack
		pingMu.Unlock()
		C.micoff_watchdog_ping(C.uint64_t(id))
	}
}

//export micoffWatchdogAck
func micoffWatchdogAck(id C.uint64_t) {
	pingMu.Lock()
	ack := pingAck[uint64(id)]
	delete(pingAck, uint64(id))
	pingMu.Unlock()
	if ack != nil {
		ack()
	}
}
