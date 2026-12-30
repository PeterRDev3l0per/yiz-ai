package statusline

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/PeterRDev3l0per/yiz-ai/internal/components/filemerge"
)

// Command is what Claude Code runs to draw the line.
const Command = "yiz-ai statusline"

// Claude Code redraws on every answer; this keeps the reset times right while
// the session is idle.
const refreshSeconds = 60

// Compaction points, as a percentage of a one million token window, which is
// what the current models have. Claude Code accepts no less than 100,000
// tokens and caps the value at the window of the model.
const (
	MinCompactPercent = 10
	MaxCompactPercent = 100
	tokensPerPercent  = 10_000
)

// Install adds the status line to a Claude Code settings document. A status
// line that is not ours belongs to the user and stays; kept reports that.
func Install(raw []byte) (updated []byte, changed, kept bool, err error) {
	settings, err := decode(raw)
	if err != nil {
		return nil, false, false, err
	}
	if current, exists := settings["statusLine"]; exists {
		return raw, false, !ours(current), nil
	}
	settings["statusLine"] = map[string]any{"type": "command", "command": Command, "refreshInterval": refreshSeconds}
	updated, err = encode(settings)
	return updated, true, false, err
}

// Remove takes the status line back only when it is ours.
func Remove(raw []byte) ([]byte, bool, error) {
	settings, err := decode(raw)
	if err != nil {
		return nil, false, err
	}
	if !ours(settings["statusLine"]) {
		return raw, false, nil
	}
	delete(settings, "statusLine")
	updated, err := encode(settings)
	return updated, true, err
}

func ours(value any) bool {
	line, _ := value.(map[string]any)
	return line["command"] == Command
}

// CompactPercent reads the compaction point; zero means the automatic one of
// Claude Code, which Anthropic tunes for each model.
func CompactPercent(raw []byte) (int, error) {
	settings, err := decode(raw)
	if err != nil {
		return 0, err
	}
	tokens, _ := settings["autoCompactWindow"].(float64)
	if number, ok := settings["autoCompactWindow"].(json.Number); ok {
		tokens, _ = number.Float64()
	}
	return int(tokens / tokensPerPercent), nil
}

// SetCompactPercent writes the compaction point for every model. Points saved
// for one model win over the general one in Claude Code, so they are replaced
// too; the rest of what is saved for that model stays.
func SetCompactPercent(raw []byte, percent int) ([]byte, bool, error) {
	if percent != 0 && (percent < MinCompactPercent || percent > MaxCompactPercent) {
		return nil, false, fmt.Errorf("el punto para compactar va de %d a %d, o auto", MinCompactPercent, MaxCompactPercent)
	}
	settings, err := decode(raw)
	if err != nil {
		return nil, false, err
	}
	before, err := encode(settings)
	if err != nil {
		return nil, false, err
	}
	if percent == 0 {
		delete(settings, "autoCompactWindow")
	} else {
		settings["autoCompactWindow"] = percent * tokensPerPercent
	}
	if models, ok := settings["modelSettings"].(map[string]any); ok {
		for name, value := range models {
			model, ok := value.(map[string]any)
			if !ok {
				continue
			}
			delete(model, "autoCompactWindow")
			if len(model) == 0 {
				delete(models, name)
			}
		}
		if len(models) == 0 {
			delete(settings, "modelSettings")
		}
	}
	updated, err := encode(settings)
	if err != nil {
		return nil, false, err
	}
	return updated, string(updated) != string(before), nil
}

// Edit applies one of the changes above to a settings file and keeps its mode.
func Edit(path string, change func([]byte) ([]byte, bool, error)) (bool, error) {
	mode := os.FileMode(0o600)
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	if info, statErr := os.Stat(path); statErr == nil {
		mode = info.Mode().Perm()
	}
	updated, changed, err := change(raw)
	if err != nil || !changed {
		return false, err
	}
	_, err = filemerge.WriteFileAtomic(path, updated, mode)
	return err == nil, err
}

func decode(raw []byte) (map[string]any, error) {
	if len(raw) == 0 {
		return map[string]any{}, nil
	}
	return filemerge.UnmarshalJSONObject(raw)
}

func encode(settings map[string]any) ([]byte, error) {
	updated, err := json.MarshalIndent(settings, "", "  ")
	return append(updated, '\n'), err
}
