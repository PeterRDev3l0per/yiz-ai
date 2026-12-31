package cli

import (
	"flag"
	"io"
	"testing"
)

// The texts come from the flag package itself: if Go changes one, this fails
// instead of showing it in English.
func TestFlagErrorsAreInSpanish(t *testing.T) {
	for _, test := range []struct{ arg, want string }{
		{"--nada", "no existe la opción -nada"},
		{"--name", "falta el valor de la opción -name"},
		{"--yes=quizá", `la opción -yes solo acepta true o false, no "quizá"`},
		{"--count=dos", `el valor "dos" no sirve para la opción -count`},
		{"---yes", "la opción ---yes está mal escrita"},
	} {
		fs := flag.NewFlagSet("prueba", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		fs.String("name", "", "")
		fs.Bool("yes", false, "")
		fs.Int("count", 0, "")
		if err := fs.Parse([]string{test.arg}); err == nil || spanishFlagError(err).Error() != test.want {
			t.Errorf("%s: %v, want %q", test.arg, err, test.want)
		}
	}
	if spanishFlagError(flag.ErrHelp) != flag.ErrHelp {
		t.Error("a help request must pass through")
	}
}
