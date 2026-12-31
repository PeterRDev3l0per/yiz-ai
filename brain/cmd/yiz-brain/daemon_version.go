package main

import (
	"fmt"
	"strings"

	"golang.org/x/mod/semver"
)

func normalizeDaemonRelease(value string) string {
	return strings.TrimPrefix(semver.Canonical("v"+strings.TrimPrefix(strings.TrimSpace(value), "v")), "v")
}

// daemonVersionStatus reports release skew, never process identity or restart
// authority. Build metadata is not part of a semantic release comparison.
func daemonVersionStatus(server, installed string) string {
	server, installed = normalizeDaemonRelease(server), normalizeDaemonRelease(installed)
	known := server != "" && installed != ""
	if server == "" {
		server = "unknown"
	}
	if installed == "" {
		installed = "unknown"
	}
	result := fmt.Sprintf("Versiones: servicio %s; programa instalado %s\n", server, installed)
	if !known {
		return result + "No se pudieron comparar.\n"
	}
	if server != installed {
		result += "Falta reiniciar: el servicio y el programa instalado son de versiones distintas. Reinícialo como lo encendiste; `yiz-brain restart` solo reinicia el que se encendió con `yiz-brain run -d`.\n"
	}
	return result
}
