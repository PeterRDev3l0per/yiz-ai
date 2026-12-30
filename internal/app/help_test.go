package app

import (
	"bytes"
	"strings"
	"testing"
)

func TestHelpContainsAllCommands(t *testing.T) {
	var buf bytes.Buffer
	printHelp(&buf, "v1.0.0-test")
	output := buf.String()

	commands := []string{"install", "uninstall", "sync", "update", "upgrade", "restore", "version"}
	for _, cmd := range commands {
		if !strings.Contains(output, cmd) {
			t.Errorf("help output missing command %q", cmd)
		}
	}
}

func TestHelpDoesNotAdvertiseNativeSDDCommands(t *testing.T) {
	var buf bytes.Buffer
	printHelp(&buf, "v1.0.0-test")
	for _, command := range []string{"sdd-status", "sdd-continue", "sdd-attempt"} {
		t.Run(command, func(t *testing.T) {
			if strings.Contains(buf.String(), command) {
				t.Errorf("help still advertises %q", command)
			}
		})
	}
}

// TestHelpAdvertisesNoRetiredWorkCommands keeps help and dispatch aligned: the
// retired remote control-plane commands no longer dispatch, so help must not
// advertise any of them.
func TestHelpAdvertisesNoRetiredWorkCommands(t *testing.T) {
	var buf bytes.Buffer
	printHelp(&buf, "v1.0.0-test")
	output := buf.String()

	for _, cmd := range []string{
		"work-capabilities", "work-start", "work-route", "work-advance",
		"work-verification-decide", "work-reconcile", "work-status", "work-transition",
		"WORK CONTRACT COMPATIBILITY",
	} {
		if strings.Contains(output, cmd) {
			t.Errorf("help output still advertises retired command surface %q", cmd)
		}
	}
}

func TestHelpDescribesGGAProviderPreservation(t *testing.T) {
	var buf bytes.Buffer
	printHelp(&buf, "test")
	for _, phrase := range []string{"preserves existing literal providers", "initializes only from mapped agents", "leave config unchanged with guidance"} {
		if !strings.Contains(buf.String(), phrase) {
			t.Errorf("help missing GGA guidance %q", phrase)
		}
	}
}

func TestHelpContainsVersion(t *testing.T) {
	var buf bytes.Buffer
	printHelp(&buf, "v1.2.3")
	if !strings.Contains(buf.String(), "v1.2.3") {
		t.Error("help output should contain the version string")
	}
}

func TestHelpRejectsStaleMutableAndMandatoryReviewWording(t *testing.T) {
	var buf bytes.Buffer
	printHelp(&buf, "v1.0.0-test")
	output := buf.String()
	for _, stale := range []string{
		"build a target and append to the review store",
		"Append a lifecycle step",
		"Export the validated full chain as a portable content-addressed bundle",
		"--bundle <path> --policy <path> --ledger <path> --evidence <path>",
		"Canonical empty ledger bytes",
		"review finalize",
		"retry-final-verification",
		"capture-evidence",
	} {
		if strings.Contains(output, stale) {
			t.Fatalf("help output retains stale review contract %q:\n%s", stale, output)
		}
	}
}

func TestHelpCommandsHeadingIsAligned(t *testing.T) {
	var buf bytes.Buffer
	printHelp(&buf, "v1.2.3")
	if !strings.Contains(buf.String(), "\nCOMMANDS\n  install") {
		t.Fatalf("help output has inconsistent command indentation:\n%s", buf.String())
	}
}

func TestHelpDoesNotAdvertiseRetiredVerifyValidator(t *testing.T) {
	var output bytes.Buffer
	printHelp(&output, "test")
	if strings.Contains(output.String(), "sdd-verify-validate") {
		t.Fatal("help advertises retired report admission")
	}
}
