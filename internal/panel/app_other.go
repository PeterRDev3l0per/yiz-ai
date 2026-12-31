//go:build !linux && !windows

package panel

// findApp has no answer here, so silence decides when a session is over.
var findApp = func() int { return 0 }
