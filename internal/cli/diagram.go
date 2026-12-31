package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/diagrams"
)

const diagramUsage = `uso: yiz-ai diagrama <archivo.json> [salida.html] [--svg]
     yiz-ai diagrama guia [tipo]
     yiz-ai diagrama codigo [carpeta] [salida.html]

Dibuja la página del diagrama, sin internet. Con --svg deja también la imagen en claro y en oscuro.
La guía de cada tipo trae un ejemplo pequeño y sus reglas.
Con codigo dibuja solo cómo se conecta el código del proyecto, en un mapa y en un árbol 3D.`

// RunDiagram draws a diagram from its file, or explains how to write one.
func RunDiagram(args []string, stdout io.Writer) error {
	images := slices.Contains(args, "--svg")
	rest := slices.DeleteFunc(slices.Clone(args), func(arg string) bool { return arg == "--svg" })
	switch {
	case hasHelp(rest):
		fmt.Fprintln(stdout, diagramUsage)
		return nil
	case len(rest) > 0 && (rest[0] == "guia" || rest[0] == "guía") && len(rest) < 3 && !images:
		return diagramGuide(rest[1:], stdout)
	case slices.ContainsFunc(rest, func(arg string) bool { return strings.HasPrefix(arg, "-") }):
		return errors.New(diagramUsage)
	case len(rest) > 0 && (rest[0] == "codigo" || rest[0] == "código"):
		if images || len(rest) > 3 {
			return errors.New(diagramUsage)
		}
		return diagramCode(rest[1:], stdout)
	case len(rest) == 0 || len(rest) > 2:
		return errors.New(diagramUsage)
	}
	input := rest[0]
	output := strings.TrimSuffix(input, filepath.Ext(input)) + ".html"
	if len(rest) == 2 {
		output = rest[1]
	}
	if !strings.EqualFold(filepath.Ext(output), ".html") {
		return fmt.Errorf("la salida termina en .html: yiz-ai diagrama %s %s.html", input, strings.TrimSuffix(output, filepath.Ext(output)))
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	made, err := diagrams.Draw(context.Background(), home, input, output, images)
	var problem diagrams.Problem
	switch {
	case errors.As(err, &problem):
		return fmt.Errorf("el diagrama no se dibujó:\n%s\nCorrige el archivo y repite: yiz-ai diagrama %s", problem.Text, strings.Join(args, " "))
	case errors.Is(err, diagrams.ErrNoNode):
		return fmt.Errorf("%w. Los diagramas necesitan Node %d o posterior (https://nodejs.org); instálalo y repite: yiz-ai diagrama %s", err, diagrams.MinNode, strings.Join(args, " "))
	case err != nil:
		return err
	}
	for _, path := range made {
		fmt.Fprintln(stdout, "Listo:", path)
	}
	return nil
}

func diagramGuide(names []string, stdout io.Writer) error {
	if len(names) == 0 {
		fmt.Fprintln(stdout, "Tipos de diagrama (yiz-ai diagrama guia <tipo>):")
		for _, kind := range diagrams.Kinds {
			fmt.Fprintf(stdout, "  %-13s %-13s %s\n", kind.Name, kind.Spanish, kind.Use)
		}
		return nil
	}
	kind, ok := diagrams.Find(names[0])
	if !ok {
		return fmt.Errorf("no hay diagramas de tipo %q; los que hay: yiz-ai diagrama guia", names[0])
	}
	text, err := diagrams.Guide(kind)
	if err != nil {
		return err
	}
	fmt.Fprint(stdout, text)
	return nil
}
