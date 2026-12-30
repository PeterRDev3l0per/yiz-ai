package main

import (
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/daemon"
)

const (
	daemonProbeRunning     = daemon.StatusRunning
	daemonProbeNotRunning  = daemon.StatusNotRunning
	daemonProbeUnreachable = daemon.StatusUnreachable
)

// daemonProbeResult captures the outcome of a single probe.
type daemonProbeResult = daemon.ProbeResult

const defaultDaemonProbePort = 7447

// daemonProbeTimeout is a var (not const) so tests can shorten it when
// exercising the "server accepts but never replies" path.
var daemonProbeTimeout = time.Second

// resolveDaemonProbePort mirrors the port resolution used by cmdServe so the
// probe targets the same address the user's serve process is bound to.
func resolveDaemonProbePort() int {
	if p := strings.TrimSpace(os.Getenv("YIZ_BRAIN_PORT")); p != "" {
		if n, err := strconv.Atoi(p); err == nil && n > 0 && n < 65536 {
			return n
		}
	}
	return defaultDaemonProbePort
}
