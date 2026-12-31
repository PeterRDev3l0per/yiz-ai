package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/PeterRDev3l0per/yiz-ai/internal/doctor"
	"github.com/PeterRDev3l0per/yiz-ai/internal/panel"
	"github.com/PeterRDev3l0per/yiz-ai/internal/state"
)

const panelUsage = "uso: yiz-ai panel [on|off|status|url|serve]"

// RunPanel opens the panel, turns it on or off, or serves it.
func RunPanel(args []string, version string, stdout io.Writer) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	if len(args) == 2 && args[0] == "aviso" {
		return noteAntigravityTurn(home, args[1], os.Stdin, stdout)
	}
	action := "open"
	if len(args) > 1 {
		return errors.New(panelUsage)
	} else if len(args) == 1 {
		action = args[0]
	}
	switch action {
	case "serve":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return panel.Serve(ctx, home, version)
	case "off":
		if err := panel.Disable(home); err != nil {
			return err
		}
		_, err = fmt.Fprintln(stdout, "El panel quedó apagado. Para encenderlo: yiz-ai panel on")
		return err
	case "status":
		if running, up := panel.Running(); up {
			_, err = fmt.Fprintf(stdout, "El panel está encendido (%s).\n", running)
		} else {
			_, err = fmt.Fprintln(stdout, "El panel está apagado. Para encenderlo: yiz-ai panel on")
		}
		return err
	case "open", "on", "url":
	default:
		return errors.New(panelUsage)
	}

	program, err := installedProgram()
	if err != nil {
		return err
	}
	err = panel.Enable(home, program, version)
	tied := errors.Is(err, panel.ErrTied)
	if err != nil && !tied {
		return err
	}
	if !waitForPanel(version) {
		return errors.New("el panel no arrancó. Revisa: yiz-ai panel serve")
	}
	switch action {
	case "on":
		_, err = fmt.Fprintln(stdout, "El panel está encendido. Ábrelo con: yiz-ai panel")
	case "url":
		url, failed := panel.URL(home)
		if failed != nil {
			return failed
		}
		_, err = fmt.Fprintln(stdout, url)
	default:
		if url, opened, failed := panel.Open(home); failed != nil {
			return failed
		} else if !opened {
			_, err = fmt.Fprintf(stdout, "Abre esta dirección en tu navegador:\n%s\n", url)
		} else {
			_, err = fmt.Fprintf(stdout, "Panel abierto. Guárdalo en favoritos: %s\n", panel.Address())
		}
	}
	if err == nil && tied {
		_, err = fmt.Fprintln(stdout, "Ojo: el programa que ejecutó este comando puede cerrar el panel al terminar. Si no abre, ejecuta tú en PowerShell: yiz-ai panel")
	}
	return err
}

// noteAntigravityTurn is run by the hooks of Antigravity, which wait for the
// answer. A notice that cannot be saved never stops it.
func noteAntigravityTurn(home, state string, stdin io.Reader, stdout io.Writer) error {
	var event panel.AntigravityEvent
	if json.NewDecoder(io.LimitReader(stdin, 16<<20)).Decode(&event) == nil {
		_ = panel.SaveAntigravityTurn(home, event, state == "trabaja", time.Now())
	}
	_, err := fmt.Fprintln(stdout, "{}")
	return err
}

// StartPanel turns the panel on at the end of an install. Tests replace it: they
// must never start a program or a service.
var StartPanel = func(home, version string) error {
	if os.Getenv("YIZ_AI_HOME") != "" { // an isolated run leaves nothing behind
		return nil
	}
	program, err := installedProgram()
	if err != nil {
		return err
	}
	if err := panel.EnableByDefault(home, program, version); !errors.Is(err, panel.ErrTied) {
		return err
	}
	return nil
}

// RemovePanelIfUnused takes the panel away once no agent uses yiz-ai.
func RemovePanelIfUnused(home string) error {
	if s, err := state.Read(home); err == nil && len(s.InstalledAgents) > 0 {
		return nil
	}
	return panel.Remove(home)
}

func checkPanel(home string) CheckResult {
	result := CheckResult{Name: doctor.CheckPanel, Status: CheckStatusPass, Detail: "El panel está encendido"}
	if !panel.Enabled(home) {
		result.Detail = "El panel está apagado. Para encenderlo: yiz-ai panel on"
	} else if _, up := panel.Running(); !up {
		result.Status, result.Detail = CheckStatusWarn, "El panel debería estar encendido y no responde"
		result.Remedy = doctor.NewRemedy(doctor.RemedyStartPanel, "Ejecuta 'yiz-ai panel on'")
	}
	return result
}

// installedProgram is the file that runs now. An upgrade replaces it in place.
func installedProgram() (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.Abs(self)
}

func waitForPanel(version string) bool {
	for range 50 {
		if running, up := panel.Running(); up && running == version {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}
