package grilltui_test

import (
	"bytes"
	"fmt"
	"github.com/mattn/go-runewidth"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestResponsiveLedgerHeaderAndRegions(t *testing.T) {
	terminal := startTerminal(t, t.TempDir(), "--name", "responsive", "12")
	terminal.resize(t, 80, 24)
	screen := terminal.waitFor(t, "Selected Answer 12 (full):")
	for _, text := range []string{"Worksheet Name: responsive", "Range: 12-21", "Answered: 0", "Last Answered Number: none", "Normal Mode", "Actions:"} {
		if !strings.Contains(screen, text) {
			t.Fatalf("responsive ledger lacks %q:\n%s", text, screen)
		}
	}
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

// Observe terminal text and public storage; no widget/model internals enter these tests.
func TestResponsiveLedgerCapacityAndRegionOrder(t *testing.T) {
	terminal := startTerminal(t, t.TempDir(), "1")
	terminal.send(t, strings.Repeat("r", 40))
	terminal.waitForSelection(t, 41)
	rows := []int{}
	for _, size := range []struct{ width, height uint16 }{{80, 24}, {120, 36}, {160, 45}, {50, 15}} {
		mark := len(terminal.output.String())
		terminal.resize(t, size.width, size.height)
		// The pre-resize View may be repainted first; only the new size's frame satisfies the layout.
		screen := terminal.waitForScreenAfter(t, mark, func(screen string) error {
			return ledgerLayoutProblem(screen, int(size.width), int(size.height))
		})
		slots := regexp.MustCompile(`(?m)^ *[ >] [0-9]+ │`).FindAllString(screen, -1)
		rows = append(rows, len(slots))
	}
	if rows[0] < 9 || rows[0] > 11 || !(rows[1] > rows[0] && rows[2] > rows[1] && rows[3] < rows[0]) {
		t.Fatalf("row capacity trend: %v", rows)
	}
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

// ledgerLayoutProblem reports how screen fails the responsive layout for a width×height terminal
// with Answer Slot 41 selected, or nil when it satisfies it.
func ledgerLayoutProblem(screen string, width, height int) error {
	if !strings.Contains(screen, "Selected Answer 41 (full):") {
		return fmt.Errorf("preview of Answer Slot 41 missing at %dx%d", width, height)
	}
	if !strings.Contains(screen, "> 41 │") {
		return fmt.Errorf("selection hidden at %dx%d", width, height)
	}
	lines := strings.Split(screen, "\n")
	if len(lines) > height {
		return fmt.Errorf("overflow at %dx%d: %d rows", width, height, len(lines))
	}
	for _, line := range lines {
		if runewidth.StringWidth(line) > width {
			return fmt.Errorf("width overflow at %dx%d: %q", width, height, line)
		}
	}
	ledger := strings.Index(screen, "No. │")
	preview := strings.Index(screen, "Selected Answer")
	status := strings.Index(screen, "Status:")
	actions := strings.Index(screen, "Actions:")
	if !(ledger < preview && preview < status && status < actions) {
		return fmt.Errorf("region order at %dx%d", width, height)
	}
	if width == 160 && (!strings.HasPrefix(lines[0], strings.Repeat(" ", 20)) || runewidth.StringWidth(strings.TrimSpace(lines[0])) > 120) {
		return fmt.Errorf("wide content is not centered and capped at %dx%d", width, height)
	}
	return nil
}

func TestResponsiveHelpEveryGroupReachableAtMinimum(t *testing.T) {
	dir := t.TempDir()
	terminal := startTerminal(t, dir, "5")
	terminal.send(t, "r")
	terminal.waitForSelection(t, 6)
	terminal.resize(t, 50, 15)
	terminal.waitFor(t, "Selected Answer 6 (full):")
	terminal.send(t, "?")
	screen := terminal.waitFor(t, "Complete Help")
	all := screen
	for page := 0; page < 4; page++ {
		terminal.send(t, "\x1b[6~")
		time.Sleep(50 * time.Millisecond)
		all += "\n" + cleanTerminalOutput(terminal.output.String())
	}
	for _, group := range []string{"Navigation", "Answering", "Editing", "Structure", "Output", "Worksheet", "Ctrl-W", "Prompt quit:"} {
		if !strings.Contains(strings.ReplaceAll(all, "\n", ""), group) {
			t.Fatalf("help lacks reachable %q:\n%s", group, all)
		}
	}
	terminal.send(t, "?")
	terminal.waitForSelection(t, 6)
	assertPublicAnswers(t, worksheetDatabasePath(dir, "untitled"), map[int]string{5: "recommended"})
	terminal.send(t, "u")
	terminal.waitFor(t, "Undid Answer Slot 5")
	assertPublicAnswers(t, worksheetDatabasePath(dir, "untitled"), map[int]string{})
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestResponsivePreviewBoundedAndScrollable(t *testing.T) {
	dir := t.TempDir()
	answer := ""
	for i := 1; i <= 35; i++ {
		answer += fmt.Sprintf("preview-line-%02d\n", i)
	}
	editor := writeEditorFixture(t, filepath.Join(t.TempDir(), "editor"), "#!/bin/sh\ncat > \"$1\" <<'ANSWER'\n"+answer+"ANSWER\n")
	terminal := startTerminalWithEnvironment(t, dir, environmentOverrides{values: map[string]string{"VISUAL": editor}}, "5")
	terminal.send(t, "E")
	terminal.waitForSelection(t, 6)
	terminal.send(t, "k")
	terminal.waitForSelection(t, 5)
	mark := len(terminal.output.String())
	terminal.resize(t, 80, 24)
	screen := terminal.waitForAfter(t, mark, "Selected Answer 5 (full):")
	if strings.Contains(screen, "preview-line-35") || !strings.Contains(screen, "Actions:") || len(strings.Split(screen, "\n")) > 24 {
		t.Fatalf("unbounded preview:\n%s", screen)
	}
	for i := 0; i < 12; i++ {
		terminal.send(t, "\x1b[6~")
		time.Sleep(25 * time.Millisecond)
	}
	screen = terminal.waitFor(t, "preview-line-35")
	if !strings.Contains(screen, "> 5 │") || !strings.Contains(screen, "Status:") {
		t.Fatalf("scroll lost surrounding regions:\n%s", screen)
	}
	assertPublicAnswers(t, worksheetDatabasePath(dir, "untitled"), map[int]string{5: answer})
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestResponsiveResizePreservesDraftUndoAndPersistence(t *testing.T) {
	dir := t.TempDir()
	terminal := startTerminal(t, dir, "30")
	terminal.send(t, "r")
	terminal.waitForSelection(t, 31)
	terminal.send(t, "k")
	terminal.waitForSelection(t, 30)
	terminal.send(t, "i")
	terminal.waitFor(t, "Insert Mode — Answer Slot 30")
	terminal.send(t, "\x15draft界\x0asecond")
	terminal.waitFor(t, "draft界\nsecond")
	path := worksheetDatabasePath(dir, "untitled")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range []struct{ width, height uint16 }{{160, 45}, {50, 15}, {40, 10}, {120, 36}, {80, 24}} {
		mark := len(terminal.output.String())
		terminal.resize(t, size.width, size.height)
		if size.width < 50 {
			terminal.waitForAfter(t, mark, "draft retained")
		} else {
			terminal.waitForAfter(t, mark, "Insert Mode — Answer Slot 30")
		}
		after, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(before, after) {
			t.Fatal("resize saved Worksheet data")
		}
	}
	terminal.send(t, "\x1b")
	terminal.waitFor(t, "Custom Answer committed")
	assertPublicAnswers(t, path, map[int]string{30: "draft界\nsecond"})
	terminal.send(t, "u")
	terminal.waitFor(t, "Undid Answer Slot 30")
	assertPublicAnswers(t, path, map[int]string{30: "recommended"})
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestResponsiveTinyInsertSafeFinishAndQuit(t *testing.T) {
	for _, key := range []string{"\x1b", "\r", "\x11", "\x03"} {
		t.Run(fmt.Sprintf("%q", key), func(t *testing.T) {
			dir := t.TempDir()
			terminal := startTerminal(t, dir, "30")
			terminal.send(t, "i")
			terminal.waitFor(t, "Insert Mode — Answer Slot 30")
			terminal.send(t, "draft")
			terminal.waitFor(t, "draft")
			mark := len(terminal.output.String())
			terminal.resize(t, 40, 10)
			terminal.waitForAfter(t, mark, "draft retained")
			terminal.send(t, key)
			if key == "\x11" || key == "\x03" {
				terminal.waitForExit(t)
			} else {
				terminal.waitFor(t, "Custom Answer committed")
				terminal.send(t, "q")
				terminal.waitForExit(t)
			}
			assertPublicAnswers(t, worksheetDatabasePath(dir, "untitled"), map[int]string{30: "draft"})
		})
	}
}

func TestResponsiveCenteredMouseAndCursorCoordinates(t *testing.T) {
	terminal := startTerminalWithEnvironment(t, t.TempDir(), environmentOverrides{values: map[string]string{"TERM": "xterm-256color"}}, "5")
	mark := len(terminal.output.String())
	terminal.resize(t, 160, 45)
	terminal.waitForAfter(t, mark, "Selected Answer 5 (full):")
	terminal.send(t, sgrMousePress(5, 7, 0))
	time.Sleep(40 * time.Millisecond)
	terminal.waitForSelection(t, 5)
	terminal.send(t, sgrMousePress(30, 7, 0))
	terminal.waitForSelection(t, 6)
	terminal.send(t, sgrMousePress(30, 38, 0))
	time.Sleep(40 * time.Millisecond)
	terminal.waitForSelection(t, 6)
	mark = len(terminal.output.String())
	terminal.send(t, "i")
	terminal.waitForAfter(t, mark, "Insert Mode — Answer Slot 6")
	terminal.send(t, "cursor")
	terminal.waitFor(t, "cursor")
	raw := terminal.output.StringFrom(mark)
	positions := regexp.MustCompile(`\x1b\[([0-9]+);([0-9]+)H`).FindAllStringSubmatch(raw, -1)
	if len(positions) == 0 {
		t.Fatalf("no real cursor coordinates: %q", raw)
	}
	last := positions[len(positions)-1]
	y, _ := strconv.Atoi(last[1])
	x, _ := strconv.Atoi(last[2])
	if x < 25 || x > 136 || y < 20 || y > 42 {
		t.Fatalf("cursor outside centered editor: x%d y%d", x, y)
	}
	terminal.send(t, "\x1b")
	terminal.waitFor(t, "Custom Answer committed")
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func collectCompleteHelp(t *testing.T, terminal *testTerminal, mark int) string {
	t.Helper()
	screen := terminal.waitForAfter(t, mark, "Complete Help")
	all := screen
	for page := 0; page < 4; page++ {
		mark = len(terminal.output.String())
		terminal.send(t, "\x1b[6~")
		time.Sleep(35 * time.Millisecond)
		if len(terminal.output.String()) > mark {
			all += "\n" + cleanTerminalOutput(terminal.output.String())
		}
	}
	terminal.send(t, "\x1b[H")
	time.Sleep(35 * time.Millisecond)
	return all
}

func TestResponsiveMinimumInsertKeepsEditorAndSafeActions(t *testing.T) {
	terminal := startTerminal(t, t.TempDir(), "30")
	terminal.resize(t, 50, 15)
	terminal.waitFor(t, "Selected Answer 30 (full):")
	terminal.send(t, "i")
	terminal.waitFor(t, "Insert Mode — Answer Slot 30")
	terminal.send(t, "typed q")
	screen := terminal.waitFor(t, "typed q")
	assertInsertPanelFits(t, screen, 50, 15)
	for _, text := range []string{"Enter commit+next", "Esc save+stay", "Ctrl-J newline", "Ctrl-Q save+quit"} {
		if !strings.Contains(screen, text) {
			t.Fatalf("minimum Insert missing %q:\n%s", text, screen)
		}
	}
	terminal.send(t, "\x11")
	terminal.waitForExit(t)
}

func TestResponsiveConfiguredPreviewHelpAndSaveQuit(t *testing.T) {
	dir := t.TempDir()
	configHome := t.TempDir()
	writeConfigFixture(t, configHome, "[keymap]\npreview_down = [\"f2\"]\n[keymap.help_view]\npage_down = [\"f3\"]\nclose = [\"v\"]\nquit = [\"f4\"]\n[keymap.insert]\nsave_quit = [\"f5\"]\n")
	terminal := startTerminalWithEnvironment(t, dir, environmentOverrides{values: map[string]string{"XDG_CONFIG_HOME": configHome}}, "30")
	terminal.resize(t, 50, 15)
	terminal.waitFor(t, "Selected Answer 30 (full):")
	terminal.send(t, "i")
	terminal.waitFor(t, "Insert Mode — Answer Slot 30")
	terminal.send(t, "\x1b[200~one\ntwo\nthree\nfour\nfive\nsix\x1b[201~\x1b")
	terminal.waitFor(t, "Custom Answer committed")
	terminal.send(t, "\x1bOQ")
	terminal.waitFor(t, "three\nfour")
	terminal.send(t, "?")
	terminal.waitFor(t, "Complete Help")
	terminal.send(t, "\x1bOR")
	terminal.waitFor(t, "Save+quit: F5")
	terminal.send(t, "v")
	terminal.waitForSelection(t, 30)
	terminal.send(t, "i")
	terminal.waitFor(t, "Insert Mode — Answer Slot 30")
	terminal.send(t, "q\x1b[15~")
	terminal.waitForExit(t)
	assertPublicAnswers(t, worksheetDatabasePath(dir, "untitled"), map[int]string{30: "one\ntwo\nthree\nfour\nfive\nsixq"})
}

func TestResponsiveActionsRejectConflicts(t *testing.T) {
	for _, config := range []string{"[keymap]\npreview_down = [\"r\"]\n", "[keymap.help_view]\npage_down = [\"?\"]\n", "[keymap.insert]\nsave_quit = [\"esc\"]\n"} {
		dir := t.TempDir()
		configHome := t.TempDir()
		writeConfigFixture(t, configHome, config)
		result := runCLI(t, dir, environmentOverrides{values: map[string]string{"XDG_CONFIG_HOME": configHome}}, "5")
		if result.err == nil || !strings.Contains(result.stderr, "conflicts") {
			t.Fatalf("conflict accepted: %s; %s", config, result.stderr)
		}
	}
	defaults := runCLI(t, t.TempDir(), environmentOverrides{}, "config", "defaults")
	for _, key := range []string{"preview_down", "preview_up", "[keymap.help_view]", "save_quit"} {
		if !strings.Contains(defaults.stdout, key) {
			t.Fatalf("defaults missing %q", key)
		}
	}
}

func TestResponsiveTinySaveQuitFailureKeepsDraftForResizeAndRetry(t *testing.T) {
	dir := t.TempDir()
	terminal := startTerminal(t, dir, "30")
	terminal.send(t, "i")
	terminal.waitFor(t, "Insert Mode — Answer Slot 30")
	terminal.send(t, "recoverable q")
	terminal.waitFor(t, "recoverable q")
	path := worksheetDatabasePath(dir, "untitled")
	directory := filepath.Dir(path)
	preserved := directory + "-preserved"
	if err := os.Rename(directory, preserved); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(directory, []byte("unavailable"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := os.Stat(preserved); err == nil {
			_ = os.Remove(directory)
			_ = os.Rename(preserved, directory)
		}
	})
	mark := len(terminal.output.String())
	terminal.resize(t, 40, 10)
	terminal.waitForAfter(t, mark, "draft retained")
	terminal.send(t, "\x11")
	terminal.waitFor(t, "Could not save Worksheet")
	select {
	case err := <-terminal.done:
		t.Fatalf("failed save quit exited: %v", err)
	default:
	}
	mark = len(terminal.output.String())
	terminal.resize(t, 80, 24)
	screen := terminal.waitForAfter(t, mark, "Insert Mode — Answer Slot 30")
	if !strings.Contains(screen, "recoverable q") {
		t.Fatalf("failed quit lost draft:\n%s", screen)
	}
	if err := os.Remove(directory); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(preserved, directory); err != nil {
		t.Fatal(err)
	}
	terminal.send(t, "\x11")
	terminal.waitForExit(t)
	assertPublicAnswers(t, path, map[int]string{30: "recoverable q"})
}

func TestResponsiveLargeHeaderAndTinyModeQuitLabels(t *testing.T) {
	name := strings.Repeat("n", 64)
	terminal := startTerminal(t, t.TempDir(), "--name", name, "9223372036854775798")
	mark := len(terminal.output.String())
	terminal.resize(t, 80, 24)
	screen := terminal.waitForAfter(t, mark, "Worksheet Name: "+name)
	for _, text := range []string{"Range: 9223372036854775798-9223372036854775807", "Answered: 0", "Last Answered Number: none", "> 9223372036854775798 │", "Actions:"} {
		if !strings.Contains(screen, text) {
			t.Fatalf("large header missing %q:\n%s", text, screen)
		}
	}
	mark = len(terminal.output.String())
	terminal.resize(t, 50, 15)
	screen = terminal.waitForAfter(t, mark, "Last Answered Number: none")
	for _, text := range []string{"Range: 9223372036854775798-9223372036854775807", "Answered: 0", "Worksheet Name: n", "Status:", "Actions:"} {
		if !strings.Contains(screen, text) {
			t.Fatalf("narrow large header missing %q:\n%s", text, screen)
		}
	}
	terminal.send(t, "q")
	terminal.waitForExit(t)
	for _, mode := range []string{"prompt", "help"} {
		t.Run(mode, func(t *testing.T) {
			configHome := t.TempDir()
			writeConfigFixture(t, configHome, "[keymap.prompt]\nquit = [\"v\"]\n[keymap.help_view]\nquit = [\"f4\"]\n")
			args := []string{}
			if mode == "help" {
				args = []string{"5"}
			}
			terminal := startTerminalWithEnvironment(t, t.TempDir(), environmentOverrides{values: map[string]string{"XDG_CONFIG_HOME": configHome}}, args...)
			if mode == "help" {
				terminal.send(t, "?")
				terminal.waitFor(t, "Complete Help")
			}
			mark := len(terminal.output.String())
			terminal.resize(t, 40, 10)
			label, key := "v quit", "v"
			if mode == "help" {
				label, key = "F4 quit", "\x1bOS"
			}
			terminal.waitForAfter(t, mark, label)
			terminal.send(t, key)
			terminal.waitForExit(t)
		})
	}
}

func TestResponsiveBoundaryWheelDoesNotSaveOrConsumeUndo(t *testing.T) {
	dir := t.TempDir()
	terminal := startTerminal(t, dir, "1")
	terminal.send(t, "r")
	terminal.waitForSelection(t, 2)
	terminal.send(t, "gg")
	terminal.waitForSelection(t, 1)
	database := openWorksheetDatabaseReadOnly(t, worksheetDatabasePath(dir, "untitled"))
	for _, boundary := range []struct{ number, button int }{{1, 64}, {10, 65}} {
		if boundary.number == 10 {
			terminal.send(t, strings.Repeat("j", 9))
			terminal.waitForSelection(t, 10)
		}
		var before, after string
		if err := database.QueryRow("SELECT updated_at FROM worksheet_info").Scan(&before); err != nil {
			t.Fatal(err)
		}
		terminal.send(t, sgrMousePress(10, 6, boundary.button))
		time.Sleep(70 * time.Millisecond)
		terminal.waitForSelection(t, boundary.number)
		if err := database.QueryRow("SELECT updated_at FROM worksheet_info").Scan(&after); err != nil {
			t.Fatal(err)
		}
		if after != before {
			t.Fatalf("wheel at boundary%d saved an unchanged Worksheet: %s -> %s", boundary.number, before, after)
		}
	}
	terminal.send(t, "u")
	terminal.waitFor(t, "Undid Answer Slot 1")
	assertPublicAnswers(t, worksheetDatabasePath(dir, "untitled"), map[int]string{})
	terminal.send(t, "q")
	terminal.waitForExit(t)
}
