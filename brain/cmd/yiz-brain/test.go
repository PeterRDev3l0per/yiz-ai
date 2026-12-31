package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/selftest"
)

const (
	testExitSuccess = 0
	testExitUsage   = 1
	testExitFailure = 2
)

var runSelfTest = selftest.Run

// cmdTest runs the local, isolated binary self-test command. It intentionally
// takes explicit arguments so main can dispatch it before configuration setup.
func cmdTest(args []string) int {
	options, jsonOutput, help, err := parseTestArgs(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n\n", err)
		printTestUsage()
		return testExitUsage
	}
	if help {
		printTestUsage()
		return testExitSuccess
	}

	report := runSelfTest(options)
	if jsonOutput {
		if err := json.NewEncoder(os.Stdout).Encode(report); err != nil {
			fmt.Fprintf(os.Stderr, "error: escribir el resultado en JSON: %v\n", err)
			return testExitFailure
		}
	} else {
		printTestReport(report)
	}
	if report.Passed {
		return testExitSuccess
	}
	return testExitFailure
}

func parseTestArgs(args []string) (selftest.Options, bool, bool, error) {
	options := selftest.Options{Suite: selftest.SuiteAll}
	jsonOutput := false
	help := false
	suiteSeen := false

	for _, arg := range args {
		switch arg {
		case "--quick":
			options.Quick = true
		case "--json":
			jsonOutput = true
		case "--help", "-h", "help":
			help = true
		default:
			if strings.HasPrefix(arg, "-") {
				return selftest.Options{}, false, false, fmt.Errorf("opción de test desconocida %q", arg)
			}
			if suiteSeen {
				return selftest.Options{}, false, false, fmt.Errorf("elige un solo grupo de pruebas")
			}
			suite := strings.ToLower(strings.TrimSpace(arg))
			switch suite {
			case selftest.SuiteAll, selftest.SuiteReliability, selftest.SuitePerformance:
				options.Suite = suite
				suiteSeen = true
			default:
				return selftest.Options{}, false, false, fmt.Errorf("grupo de pruebas desconocido %q", arg)
			}
		}
	}
	return options, jsonOutput, help, nil
}

func printTestUsage() {
	fmt.Println("uso: yiz-brain test [reliability|performance] [--quick] [--json]")
	fmt.Println()
	fmt.Println("Prueba la memoria en tu equipo, aislada de tus datos.")
	fmt.Println("Sin indicar un grupo, ejecuta reliability y performance. --quick hace una prueba corta.")
	fmt.Println("--json escribe el resultado en el formato yiz-brain-self-test/v1.")
	fmt.Println("Usa una carpeta temporal nueva y nunca lee tus datos.")
}

func printTestReport(report selftest.Report) {
	mode := "full"
	if report.Quick {
		mode = "quick"
	}
	fmt.Printf("Prueba de yiz-brain (grupo %s, modo %s)\n", report.Suite, mode)
	for _, scenario := range report.Scenarios {
		status := "PASS"
		if !scenario.Passed {
			status = "FAIL"
		}
		fmt.Printf("%s  %s/%s  %dms", status, scenario.Suite, scenario.Name, scenario.DurationMS)
		if operations, ok := scenario.Metrics["operations"]; ok {
			fmt.Printf("  %.0f operaciones", operations)
		}
		if throughput, ok := scenario.Metrics["throughput_ops_per_second"]; ok {
			fmt.Printf("  %.1f ops/s", throughput)
		}
		if scenario.Error != "" {
			fmt.Printf("  %s", scenario.Error)
		}
		fmt.Println()
	}
	status := "PASS"
	if !report.Passed {
		status = "FAIL"
	}
	fmt.Printf("Resultado: %s (%dms)\n", status, report.DurationMS)
}
