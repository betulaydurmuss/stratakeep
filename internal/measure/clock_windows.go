package measure

import (
	"syscall"
	"time"
	"unsafe"
)

// The clock of the time package moves in steps of half a millisecond here,
// which is longer than most reads take.
var (
	counter = syscall.NewLazyDLL("kernel32.dll").NewProc("QueryPerformanceCounter")
	second  = func() int64 {
		var n int64
		_, _, _ = syscall.NewLazyDLL("kernel32.dll").NewProc("QueryPerformanceFrequency").Call(uintptr(unsafe.Pointer(&n))) //nolint:gosec // the call fills n
		return max(n, 1)
	}()
)

// Clock returns the time since some moment in the past.
func Clock() time.Duration {
	var n int64
	_, _, _ = counter.Call(uintptr(unsafe.Pointer(&n))) //nolint:gosec // the call fills n
	return time.Duration(n/second)*time.Second + time.Duration(n%second*int64(time.Second)/second)
}
