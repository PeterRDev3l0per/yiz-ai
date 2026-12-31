package main

import (
	"fmt"

	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/daemon"
)

// listenerConflict observes the selected port without adopting or signaling its
// owner. Health metadata and an OS-reported owner PID are diagnostic snapshots;
// only the existing pidfile/start-token checks authorize stopping a daemon.
func listenerConflict(port int) error {
	return listenerConflictForProbe(port, daemonStatusProbe(port))
}

func listenerConflictForProbe(port int, probe daemon.ProbeResult) error {
	if probe.Status == daemon.StatusNotRunning {
		return nil
	}
	kind := "un programa desconocido"
	if probe.Status == daemon.StatusRunning && probe.Service == "yiz-brain" {
		kind = "un yiz-brain que no abrió este servicio"
	}
	owner := "pid desconocido"
	if pid := daemon.ListenerOwnerPID(port); pid > 0 {
		owner = fmt.Sprintf("pid %d", pid)
	}
	return fmt.Errorf("%s usa el puerto %d (%s); no se toca. Revisa qué programa es y ciérralo a mano si corresponde", kind, port, owner)
}

func daemonStatusPort(record daemon.PidRecord) int {
	port, _ := resolveRestartPort(nil, record)
	return port
}

func listenerObservation(port int, probe daemon.ProbeResult) string {
	if err := listenerConflictForProbe(port, probe); err != nil {
		return err.Error()
	}
	return fmt.Sprintf("nadie respondió en el puerto %d", port)
}
