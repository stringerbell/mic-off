//go:build darwin

package flash

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa
#include <stdlib.h>

void micoff_flash_show(int muted, const char *label, double hold, double fade);
*/
import "C"

import "unsafe"

// Show flashes the badge on the screen the pointer is on. It returns at
// once; the process must be running the Cocoa main loop (the tray does).
func Show(muted bool) {
	label := C.CString(Label(muted))
	defer C.free(unsafe.Pointer(label))
	m := C.int(0)
	if muted {
		m = 1
	}
	C.micoff_flash_show(m, label, C.double(Hold.Seconds()), C.double(Fade.Seconds()))
}
