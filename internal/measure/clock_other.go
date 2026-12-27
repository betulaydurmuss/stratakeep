//go:build !windows

package measure

import "time"

var start = time.Now()

// Clock returns the time since some moment in the past.
func Clock() time.Duration { return time.Since(start) }
