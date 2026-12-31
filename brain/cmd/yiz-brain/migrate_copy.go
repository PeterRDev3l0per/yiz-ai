package main

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/store"
)

const migrateCopyUsage = "Uso: yiz-brain migrate-copy --data-dir <carpeta-de-origen> --output-dir <carpeta-nueva> --confirm-quiescent --json [--catalog-diagnostics=v3.4.0]\n"

// Parse all flags before reading any source or resolving default configuration.
func runMigrateCopy(args []string, stdout, stderr io.Writer) int {
	fail := func(code int, e error) int {
		_, _ = fmt.Fprintf(stderr, "yiz-brain migrate-copy: %v\n", e)
		return code
	}
	if len(args) == 1 && args[0] == "--help" {
		_, _ = fmt.Fprint(stdout, migrateCopyUsage)
		return 0
	}
	seen := map[string]bool{}
	var source, output string
	for i := 0; i < len(args); i++ {
		flag := args[i]
		if seen[flag] {
			return fail(2, fmt.Errorf("opción repetida %s", flag))
		}
		seen[flag] = true
		switch flag {
		case "--data-dir", "--output-dir":
			if i+1 == len(args) || strings.HasPrefix(args[i+1], "--") {
				return fail(2, fmt.Errorf("falta el valor de %s", flag))
			}
			i++
			if !filepath.IsAbs(args[i]) {
				return fail(2, fmt.Errorf("%s debe ser una ruta absoluta", flag))
			}
			if flag == "--data-dir" {
				source = args[i]
			} else {
				output = args[i]
			}
		case "--confirm-quiescent", "--json", "--catalog-diagnostics=v3.4.0":
		default:
			return fail(2, fmt.Errorf("opción desconocida %s", flag))
		}
	}
	for _, flag := range []string{"--data-dir", "--output-dir", "--confirm-quiescent", "--json"} {
		if !seen[flag] {
			return fail(2, fmt.Errorf("falta %s", flag))
		}
	}
	migrate := store.MigrateCopy
	if seen["--catalog-diagnostics=v3.4.0"] {
		migrate = store.MigrateCopyWithV340Diagnostics
	}
	result, e := migrate(source, output, true)
	if e != nil {
		return fail(1, e)
	}
	if e = json.NewEncoder(stdout).Encode(result); e != nil {
		return fail(1, e)
	}
	return 0
}
