package cli

import (
	"errors"
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/guard"
)

func TestGuardReportTellsHowToCorrectAndStopsTheCommit(t *testing.T) {
	var b strings.Builder
	err := writeGuardReport(&b, guard.Result{Log: "/r/.git/yiz-ai/guardia.log", Problems: []guard.Problem{
		{What: "Archivo privado", Where: ".env", Fix: "Sácalo."},
		{What: "Pruebas: falló (código 1)", Fix: "Corrige y repite con: npm test", Output: []string{"esperaba 2"}},
	}})
	if !errors.Is(err, errCommitStopped) {
		t.Fatalf("err = %v", err)
	}
	want := "\nguardia: el commit se detuvo. Problemas: 2\n\n1. Archivo privado en .env\n   Sácalo.\n\n2. Pruebas: falló (código 1)\n   | esperaba 2\n   Corrige y repite con: npm test\n\nSalida completa: /r/.git/yiz-ai/guardia.log\n"
	if b.String() != want {
		t.Fatalf("report =\n%s\nwant\n%s", b.String(), want)
	}
	b.Reset()
	if err := writeGuardReport(&b, guard.Result{Passed: []string{"Pruebas (2s)"}, Mixed: true}); err != nil || !strings.Contains(b.String(), "todo en orden. Pruebas (2s)") || !strings.Contains(b.String(), "no van en este commit") {
		t.Fatalf("report = %q, %v", b.String(), err)
	}
}
