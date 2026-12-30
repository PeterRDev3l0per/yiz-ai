package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/guard"
)

const guardUsage = "uso: yiz-ai guardia [on|off|status]"

// These end the program with an error after the report is written.
var (
	errCommitStopped = errors.New("el guardia detuvo el commit; corrige y revisa otra vez con: yiz-ai guardia")
	// refusal:by-design world-action: the report above names each correction; the continuation is a git command, not one of this program.
	errPushStopped = errors.New("el guardia detuvo el envío y no se subió nada; corrige y repite con: git push")
)

// RunGuard checks the staged changes, or turns the guard on or off here.
func RunGuard(args []string, stdout io.Writer) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	// Git runs this one from the pre-push hook, with the branches on stdin.
	if len(args) > 1 && args[0] == "push" {
		result, err := guard.RunPush(cwd, args[1], os.Stdin)
		if err != nil {
			return err
		}
		return writeGuardReport(stdout, result)
	}
	action := ""
	if len(args) > 1 {
		return errors.New(guardUsage)
	} else if len(args) == 1 {
		action = args[0]
	}
	switch action {
	case "":
		result, err := guard.Run(cwd, stdout)
		if err != nil {
			return err
		}
		return writeGuardReport(stdout, result)
	case "on":
		status, err := guard.Enable(cwd)
		if err != nil {
			return err
		}
		var b strings.Builder
		b.WriteString("El guardia está activo en este proyecto. Antes de cada commit y de cada push busca contraseñas y archivos privados. Antes de cada commit también corre:\n")
		writeGuardChecks(&b, status.Checks)
		if status.Created {
			b.WriteString("Puedes cambiar esa lista en " + guard.ConfigPath + "; guárdala en git para que viaje con el proyecto.\n")
		}
		_, err = io.WriteString(stdout, b.String())
		return err
	case "off":
		if err := guard.Disable(cwd); err != nil {
			return err
		}
		_, err = fmt.Fprintln(stdout, "El guardia quedó apagado en este proyecto. Para encenderlo: yiz-ai guardia on")
		return err
	case "status":
		status, err := guard.Inspect(cwd)
		if err != nil {
			return err
		}
		if status.Partial {
			_, err = fmt.Fprintln(stdout, "El guardia está incompleto en este proyecto: falta la revisión de los commits o la de los push. Para completarlo: yiz-ai guardia on")
			return err
		}
		if !status.On {
			_, err = fmt.Fprintln(stdout, "El guardia está apagado en este proyecto. Para encenderlo: yiz-ai guardia on")
			return err
		}
		var b strings.Builder
		b.WriteString("El guardia está activo en este proyecto y corre:\n")
		writeGuardChecks(&b, status.Checks)
		_, err = io.WriteString(stdout, b.String())
		return err
	}
	return errors.New(guardUsage)
}

func writeGuardChecks(b *strings.Builder, checks []guard.Check) {
	if len(checks) == 0 {
		b.WriteString("  (todavía no hay pruebas en este proyecto; cuando las haya, las correrá)\n")
	}
	for _, check := range checks {
		fmt.Fprintf(b, "  %s: %s\n", check.Name, check.Run)
	}
}

func writeGuardReport(w io.Writer, result guard.Result) error {
	var b strings.Builder
	switch {
	case result.Empty:
		b.WriteString("guardia: no hay cambios listos para commit.\n")
	case len(result.Problems) > 0:
		stopped := "el commit"
		if result.Push {
			stopped = "el envío"
		}
		fmt.Fprintf(&b, "\nguardia: %s se detuvo. Problemas: %d\n", stopped, len(result.Problems))
		failed := false
		for i, problem := range result.Problems {
			fmt.Fprintf(&b, "\n%d. %s", i+1, problem.What)
			if problem.Where != "" {
				b.WriteString(" en " + problem.Where)
			}
			b.WriteString("\n")
			for _, line := range problem.Output {
				failed = true
				b.WriteString("   | " + line + "\n")
			}
			b.WriteString("   " + problem.Fix + "\n")
		}
		if failed {
			b.WriteString("\nSalida completa: " + result.Log + "\n")
		}
	case result.Push:
		b.WriteString("guardia: no encontré secretos en lo que vas a subir.\n")
	case result.Known:
		b.WriteString("guardia: todo en orden; este mismo contenido ya había pasado las pruebas.\n")
	case len(result.Passed) > 0:
		b.WriteString("guardia: todo en orden. " + strings.Join(result.Passed, ", ") + "\n")
	default:
		b.WriteString("guardia: todo en orden. Este cambio no tiene pruebas que correr.\n")
	}
	if result.Mixed {
		b.WriteString("guardia: las pruebas también vieron cambios que no van en este commit.\n")
	}
	if _, err := io.WriteString(w, b.String()); err != nil {
		return err
	}
	if len(result.Problems) > 0 {
		if result.Push {
			return errPushStopped
		}
		return errCommitStopped
	}
	return nil
}
