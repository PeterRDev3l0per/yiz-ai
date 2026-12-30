package command

import (
	"strings"
	"testing"
	"time"
)

// The hook has a time limit, and a line that passes it would not be judged.
func TestFromWindowsIsFastWithLongLines(t *testing.T) {
	started := time.Now()
	for _, part := range []string{"cmd /c ", "start ", "powershell -c ", "(", "$(", `"`, "'", "{", "@(", "gc a,", `$a="$a$a";`, "$a=$a,$a;", "iex '", "| gc "} {
		line := "$a='x','y';" + strings.Repeat(part, 100_000/len(part))
		FromWindows(line, false)
		FromWindows(line, true)
		if took := time.Since(started); took > 20*time.Second {
			t.Fatalf("%q repeated: %s", part, took)
		}
	}
}
