package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/diagnostic"
	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/store"
)

type doctorRepairOptions struct {
	project, check                      string
	mode                                diagnostic.RepairMode
	replacementID, sourceID             string
	sourceSelected, replacementSelected bool
	help                                bool
}

// parseDoctorRepairArgs validates options without output, process exits or
// opening a store. Help short-circuits only when encountered as an argument.
func parseDoctorRepairArgs(args []string) (doctorRepairOptions, error) {
	var options doctorRepairOptions
	modeCount := 0
	identityFlags := false

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--replacement-id", "--source-id":
			if i+1 >= len(args) {
				return options, errors.New(args[i] + " necesita un valor")
			}
			identityFlags = true
			if args[i] == "--replacement-id" {
				options.replacementSelected = true
				options.replacementID = args[i+1]
			} else {
				options.sourceID = args[i+1]
				options.sourceSelected = true
			}
			i++
		case "--project":
			if i+1 >= len(args) {
				return options, errors.New("--project necesita un valor")
			}
			options.project = args[i+1]
			i++
		case "--check":
			if i+1 >= len(args) {
				return options, errors.New("--check necesita un valor")
			}
			options.check = args[i+1]
			i++
		case "--plan":
			options.mode = diagnostic.RepairModePlan
			modeCount++
		case "--dry-run":
			options.mode = diagnostic.RepairModeDryRun
			modeCount++
		case "--apply":
			options.mode = diagnostic.RepairModeApply
			modeCount++
		case "--help", "-h", "help":
			options.help = true
			return options, nil
		default:
			return options, fmt.Errorf("opción de doctor repair desconocida %q", args[i])
		}
	}

	options.project, _ = store.NormalizeProject(options.project)
	options.project = strings.TrimSpace(options.project)
	options.check = strings.TrimSpace(options.check)
	if options.project == "" && options.check != diagnostic.CheckSyncMutationRequiredFields && options.check != diagnostic.CheckOrphanedPendingRelations {
		return options, errors.New("falta --project")
	}
	if options.check == "" {
		return options, errors.New("falta --check")
	}
	if modeCount == 0 && options.check == diagnostic.CheckSyncMutationRequiredFields {
		options.mode = diagnostic.RepairModeDryRun
	} else if modeCount != 1 {
		return options, errors.New("indica --plan, --dry-run o --apply, solo uno")
	}
	if identityFlags && options.check != diagnostic.CheckInvalidSessionIdentity {
		return options, errors.New("--replacement-id y --source-id solo sirven con --check invalid_session_identity")
	}
	if options.sourceSelected && !options.replacementSelected {
		return options, errors.New("--source-id necesita --replacement-id")
	}
	if !diagnostic.IsRepairableCode(options.check) {
		if _, err := diagnostic.DefaultRegistry().Lookup(options.check); err == nil {
			return options, errors.New(options.check + " solo informa y no tiene reparación; ejecuta yiz-brain doctor --check " + options.check)
		}
		return options, errors.New("no hay reparación para " + options.check)
	}

	return options, nil
}
