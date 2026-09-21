//go:build darwin

#include "_cgo_export.h"
#import <Foundation/Foundation.h>

// Queues a block on the main dispatch queue, which AppKit drains from the
// main run loop (including while a menu or modal window is open). If the
// main thread is stuck the block simply never runs.
void micoff_watchdog_ping(uint64_t id) {
	dispatch_async(dispatch_get_main_queue(), ^{
		micoffWatchdogAck(id);
	});
}
