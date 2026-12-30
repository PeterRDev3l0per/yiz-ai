package cli

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/PeterRDev3l0per/yiz-ai/internal/agents/claude"
	"github.com/PeterRDev3l0per/yiz-ai/internal/components/statusline"
	"github.com/PeterRDev3l0per/yiz-ai/internal/panel"
	"github.com/PeterRDev3l0per/yiz-ai/internal/state"
)

// maxStatusInput bounds what is read from Claude Code; its data is a few
// kilobytes.
const maxStatusInput = 1 << 20

// RunStatusLine draws the line for the data Claude Code sends. It never fails:
// an error here would be shown in every session.
func RunStatusLine(stdin io.Reader, stdout io.Writer, version string) error {
	raw, _ := io.ReadAll(io.LimitReader(stdin, maxStatusInput))
	width, _ := strconv.Atoi(os.Getenv("COLUMNS"))
	ready := false
	home, err := os.UserHomeDir()
	if err == nil {
		_, err = os.Stat(state.Path(home))
		ready = err == nil
	}
	if _, err := fmt.Fprintln(stdout, statusline.Render(raw, ready, width, time.Now())); err != nil {
		return err
	}
	// The line is already on screen: the panel never delays or breaks it.
	if ready {
		_ = panel.SaveStatus(home, raw, time.Now())
		panel.Check(home, version, time.Now())
	}
	return nil
}

// RunCompact shows or changes the point where Claude Code compacts.
func RunCompact(args []string, stdout io.Writer) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	path := claude.NewAdapter().SettingsPath(home)
	switch {
	case len(args) == 0:
		raw, err := os.ReadFile(path)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		percent, err := statusline.CompactPercent(raw)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(stdout, "Se compacta: "+CompactLabel(percent))
		return err
	case len(args) > 1:
		return fmt.Errorf("uso: yiz-ai compact [auto|%d-%d]", statusline.MinCompactPercent, statusline.MaxCompactPercent)
	}
	percent := 0
	if value := strings.TrimSuffix(args[0], "%"); value != "auto" {
		if percent, err = strconv.Atoi(value); err != nil || percent == 0 {
			return fmt.Errorf("uso: yiz-ai compact [auto|%d-%d]", statusline.MinCompactPercent, statusline.MaxCompactPercent)
		}
	}
	if err := SetCompactPercent(home, percent); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "Listo. Se compacta: %s. Aplica en las sesiones nuevas.\n", CompactLabel(percent))
	return err
}

// SetCompactPercent saves the compaction point; zero is the automatic one.
func SetCompactPercent(home string, percent int) error {
	_, err := statusline.Edit(claude.NewAdapter().SettingsPath(home), func(raw []byte) ([]byte, bool, error) {
		return statusline.SetCompactPercent(raw, percent)
	})
	return err
}

// CompactLabel names a compaction point.
func CompactLabel(percent int) string {
	if percent == 0 {
		return "automático, el recomendado para cada modelo"
	}
	return fmt.Sprintf("al %d%% (%d mil tokens en modelos de 1 millón)", percent, percent*10)
}
