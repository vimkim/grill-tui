package grilltui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The install recipe selects its installed executable; ordinary acceptance runs
// continue to exercise the fresh executable built by TestMain.
func TestInstalledWorksheetWorkflow(t *testing.T) {
	if selected := os.Getenv("GRILL_TUI_TEST_BINARY"); selected != "" {
		absolute, err := filepath.Abs(selected)
		if err != nil || grillTUIBinary != absolute {
			t.Fatalf("acceptance harness used %q instead of selected installed binary %q: %v", grillTUIBinary, absolute, err)
		}
	}
	workingDir, configHome := t.TempDir(), t.TempDir()
	fixture := t.TempDir()
	capture := filepath.Join(fixture, "clipboard")
	writeEditorFixture(t, filepath.Join(fixture, "wl-copy"), "#!/bin/sh\n/bin/cat > \"$CAPTURE\"\n")
	environment := environmentOverrides{values: map[string]string{
		"XDG_CONFIG_HOME": configHome, "PATH": fixture, "WAYLAND_DISPLAY": "test", "CAPTURE": capture,
	}}
	cli := func(args ...string) string {
		t.Helper()
		result := runCLI(t, workingDir, environment, args...)
		if result.err != nil || result.stderr != "" {
			t.Fatalf("installed command %q failed: %v; stderr: %s", args, result.err, result.stderr)
		}
		return result.stdout
	}
	if output := cli("list"); output != "NAME  RANGE  ANSWERED  LAST  UPDATED\n" {
		t.Fatalf("empty discovery = %q", output)
	}
	for _, args := range [][]string{{"help"}, {"help", "query"}, {"--help"}, {"version"}, {"--version"}, {"config", "defaults"}} {
		if output := cli(args...); strings.TrimSpace(output) == "" {
			t.Fatalf("informational command %q printed nothing", args)
		}
	}
	assertPathDoesNotExist(t, filepath.Join(workingDir, ".grill-data"))
	cli("config", "install")
	assertFilePermissions(t, filepath.Join(configHome, "grill-tui", "config.toml"), 0o600)

	terminal := startTerminalWithEnvironment(t, workingDir, environment, "--name", "release-smoke", "41")
	terminal.waitForSelection(t, 41)
	terminal.send(t, "r")
	terminal.waitForSelection(t, 42)
	terminal.send(t, "i")
	terminal.waitFor(t, "Insert Mode — Answer Slot 42")
	terminal.send(t, "\x1b[200~first 界\nsecond line\x1b[201~")
	terminal.waitFor(t, "second line")
	terminal.send(t, "\x1b")
	terminal.waitFor(t, "Custom Answer committed")
	terminal.waitForSelection(t, 42)
	terminal.send(t, "s ")
	terminal.waitForSelection(t, 43)
	terminal.waitFor(t, "Chosen: 1")
	assertPathDoesNotExist(t, capture)
	terminal.send(t, "s")
	terminal.waitFor(t, "Answer List copied using wl-copy")
	assertFileContents(t, capture, []byte("42. first 界\n    second line"))
	terminal.send(t, "\x1b")
	terminal.waitFor(t, "Normal Mode")

	const wantAnswers = "41. recommended\n42. first 界\n    second line"
	if output := cli("result", "--name", "release-smoke", "--answers"); output != wantAnswers {
		t.Fatalf("live named Answer List = %q, want %q", output, wantAnswers)
	}
	if output := cli("query", "42", "42", "--name", "release-smoke"); output != "42. first 界\n    second line" {
		t.Fatalf("inclusive query = %q", output)
	}
	if output := cli("query", "--name", "release-smoke", "1", "40"); output != "" {
		t.Fatalf("empty outside-range query = %q", output)
	}
	path := worksheetDatabasePath(workingDir, "release-smoke")
	if output := cli("result", "--name", "release-smoke"); output != path+"\n" {
		t.Fatalf("named database path = %q, want %q", output, path)
	}
	assertPublicAnswers(t, path, map[int]string{41: "recommended", 42: "first 界\nsecond line"})
	database := openWorksheetDatabaseReadOnly(t, path)
	var name string
	var first, last, lastAnswered, count int
	if err := database.QueryRow("SELECT worksheet_name, first_number, last_number, last_answered_number, answered_count FROM worksheet_info").Scan(&name, &first, &last, &lastAnswered, &count); err != nil {
		t.Fatalf("read live public Worksheet metadata: %v", err)
	}
	if name != "release-smoke" || first != 41 || last != 50 || lastAnswered != 42 || count != 2 {
		t.Fatalf("live public metadata = %q %d-%d last %d count %d", name, first, last, lastAnswered, count)
	}
	listed := strings.Split(strings.TrimSpace(cli("list")), "\n")
	if len(listed) != 2 || !strings.HasPrefix(strings.Join(strings.Fields(listed[1]), " "), "release-smoke 41-50 2 42 ") {
		t.Fatalf("named discovery = %q", listed)
	}
	terminal.send(t, "q")
	terminal.waitForExit(t)

	resumed := startTerminalWithEnvironment(t, workingDir, environment, "--name", "release-smoke")
	resumed.waitFor(t, "Last answered: 42. Start at [43]:")
	resumed.send(t, "\r")
	resumed.waitForSelection(t, 43)
	resumed.send(t, "q")
	resumed.waitForExit(t)
	if output := cli("result", "--name", "release-smoke", "--answers"); output != wantAnswers {
		t.Fatalf("persisted Answer List after resume = %q", output)
	}
}
