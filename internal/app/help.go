package app

import (
	"fmt"
	"io"
)

func printHelp(w io.Writer, version string) {
	fmt.Fprintf(w, `yiz-ai %s: tu arnés de desarrollo con IA

USO
  yiz-ai                     Abre el instalador con menús
  yiz-ai <comando> [opciones]

COMANDOS
  install      Instala y configura
  uninstall    Quita lo que instaló yiz-ai
  sync         Vuelve a aplicar lo que elegiste al instalar
  update       Busca versiones nuevas de las herramientas
  upgrade      Las instala
  restore      Regresa a un respaldo
  doctor       Revisa que todo esté en su lugar
  compact [auto|10-100]
               Muestra o cambia cuándo se compacta la conversación
  panel [on|off|status]
               Abre tu panel en vivo, lo enciende o lo apaga
  codegraph init --cwd <proyecto>
               Crea el mapa del código de un proyecto
  skill-registry refresh [--force] [--quiet] [--no-gitignore] [--cwd <proyecto>]
               Actualiza el índice de skills del proyecto
  skill-registry list [--json] [--cwd <proyecto>]
               Lista esas skills sin escribir nada
  version      Muestra la versión

OPCIONES
  --help, -h   Muestra esta ayuda; en install y sync, la de ese comando

Documentación: https://github.com/PeterRDev3l0per/yiz-ai
`, version)
}
