package grilltui_test

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/creack/pty"
	"github.com/mattn/go-runewidth"
)

var grillTUIBinary string

// terminalWaitTimeout bounds every wait for an observable PTY condition. Waits return as soon as
// the condition holds, so the bound only costs time when a test is already failing. It must cover
// the slowest legitimate case: under -race, opening an 8 MiB Worksheet validates the primary and
// backup and rebuilds a stale backup before the first frame, which takes about 3.4 s on an idle
// host and over 5 s when the CPU is contended.
const terminalWaitTimeout = 30 * time.Second

const exactAnswerListFixture = "998. alpha\n1000. first 界\n      second line"

var completeHelpBindingDescriptions = []string{
	"Move: ↑/↓, j/k, Ctrl-N/Ctrl-P", "Next: Space",
	"Rebase: ←/→", "Jump: gg/G", "Slots: O/o insert; D delete",
	"Presets: r/R recommended; y yes; n/N no", "Choices: 1–5; a–e; A/B",
	"Explain: x", "Custom: i inline; E external editor",
	"Insert Mode: Enter commit+next; Esc save+stay", "Ctrl-J", "hard newline",
	"Correct: Backspace/Delete clear; u undo", "Mouse: click/wheel; Choose before copy: s/Ctrl-S/C/Y",
	"Reset: Ctrl-R twice within two seconds", "Help: ?; Quit: q, Ctrl-Q, Ctrl-C",
}

func TestMain(m *testing.M) {
	if selected := os.Getenv("GRILL_TUI_TEST_BINARY"); selected != "" {
		absolute, err := filepath.Abs(selected)
		if err != nil {
			fmt.Fprintf(os.Stderr, "resolve test binary: %v\n", err)
			os.Exit(1)
		}
		grillTUIBinary = absolute
		os.Exit(m.Run())
	}
	tempDir, err := os.MkdirTemp("", "grill-tui-tests-")
	if err != nil {
		panic(err)
	}

	grillTUIBinary = filepath.Join(tempDir, "grill-tui")
	build := exec.Command("go", "build", "-o", grillTUIBinary, "./cmd/grill-tui")
	if output, err := build.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build grill-tui: %v\n%s", err, output)
		os.Exit(1)
	}

	exitCode := m.Run()
	if err := os.RemoveAll(tempDir); err != nil {
		fmt.Fprintf(os.Stderr, "remove test binaries: %v\n", err)
		if exitCode == 0 {
			exitCode = 1
		}
	}
	os.Exit(exitCode)
}

func TestPositiveArgumentCreatesAndRendersWorksheet(t *testing.T) {
	workingDir := t.TempDir()
	terminal := startTerminal(t, workingDir, "41")

	terminal.send(t, "q")
	terminal.waitForExit(t)
	screen := cleanTerminalOutput(terminal.output.String())
	answerSlots := answerSlotLinePattern.FindAllStringSubmatch(screen, -1)
	if len(answerSlots) != 10 {
		t.Fatalf("screen contains %d rendered Answer Slots, want 10:\n%s", len(answerSlots), screen)
	}
	for index, answerSlot := range answerSlots {
		if want := fmt.Sprintf("%d", 41+index); answerSlot[1] != want {
			t.Fatalf("rendered Answer Slot %d has number %s, want %s:\n%s", index, answerSlot[1], want, screen)
		}
	}
	for _, text := range []string{"Grill TUI", "Worksheet", "No.", "Answer", "> 41", "q", "quit"} {
		if !strings.Contains(screen, text) {
			t.Fatalf("screen does not contain %q:\n%s", text, screen)
		}
	}

	stateInfo, err := os.Stat(worksheetDatabasePath(workingDir, "untitled"))
	if err != nil {
		t.Fatalf("stat created Worksheet: %v", err)
	}
	if !stateInfo.Mode().IsRegular() {
		t.Fatalf("Worksheet state is not a regular file: %s", stateInfo.Mode())
	}
}

func assertFilePermissions(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	if permissions := info.Mode().Perm(); permissions != want {
		t.Fatalf("%s permissions = %o, want %o", path, permissions, want)
	}
}

func TestWorksheetAllowsOnlyOneWriterProcess(t *testing.T) {
	workingDir := t.TempDir()
	owner := startTerminal(t, workingDir, "70")
	primaryPath := worksheetDatabasePath(workingDir, "untitled")
	beforeCompetitor, err := os.ReadFile(primaryPath)
	if err != nil {
		t.Fatalf("read primary before competing process: %v", err)
	}

	output := runCLIExpectFailure(t, workingDir, "99")
	for _, want := range []string{"already open", "another process"} {
		if !strings.Contains(output, want) {
			t.Fatalf("competing-process diagnostic does not contain %q:\n%s", want, output)
		}
	}
	assertFileContents(t, primaryPath, beforeCompetitor)
	assertFilePermissions(t, filepath.Join(workingDir, ".grill-data", "untitled", "worksheet.lock"), 0o600)

	owner.send(t, "r")
	screen := owner.waitForSelection(t, 71)
	if !strings.Contains(screen, "  70 │ recommended") {
		t.Fatalf("lock owner could not continue mutating its Worksheet:\n%s", screen)
	}
	owner.send(t, "q")
	owner.waitForExit(t)

	resumed := startTerminal(t, workingDir, "71")
	screen = resumed.waitForSelection(t, 71)
	if !strings.Contains(screen, "  70 │ recommended") {
		t.Fatalf("Worksheet was damaged by competing process:\n%s", screen)
	}
	resumed.send(t, "q")
	resumed.waitForExit(t)
}

func TestResetRequiresConfirmationAndReturnsToStartingPrompt(t *testing.T) {
	workingDir := t.TempDir()
	terminal := startTerminal(t, workingDir, "70")
	terminal.send(t, "r")
	terminal.waitForSelection(t, 71)
	primaryPath := worksheetDatabasePath(workingDir, "untitled")

	terminal.send(t, "\x12")
	screen := terminal.waitFor(t, "Reset armed")
	if !strings.Contains(screen, "press Ctrl-R again within 2 seconds") {
		t.Fatalf("reset confirmation guidance is incomplete:\n%s", screen)
	}
	if _, err := os.Stat(primaryPath); err != nil {
		t.Fatalf("first reset key changed primary state: %v", err)
	}

	terminal.send(t, "\x12")
	screen = terminal.waitFor(t, "Worksheet reset")
	if !strings.Contains(screen, "Starting number:") {
		t.Fatalf("confirmed reset did not return to starting-number prompt:\n%s", screen)
	}
	if _, err := os.Stat(primaryPath); !os.IsNotExist(err) {
		t.Fatalf("confirmed reset left %s behind; stat error = %v", primaryPath, err)
	}
	terminal.send(t, "q")
	terminal.waitForExit(t)

	restarted := startTerminal(t, workingDir)
	screen = restarted.waitFor(t, "Starting number:")
	if strings.Contains(screen, "70 Answer") || strings.Contains(screen, "recommended") {
		t.Fatalf("post-reset restart resumed discarded Worksheet data:\n%s", screen)
	}
	restarted.send(t, "90\r")
	restarted.waitForSelection(t, 90)
	restarted.send(t, "q")
	restarted.waitForExit(t)
}

func TestAnyOtherKeyDisarmsResetAndStillPerformsItsAction(t *testing.T) {
	workingDir := t.TempDir()
	terminal := startTerminal(t, workingDir, "70")
	terminal.send(t, "j")
	terminal.waitForSelection(t, 71)

	terminal.send(t, "\x12")
	terminal.waitFor(t, "Reset armed")
	terminal.send(t, "j")
	terminal.waitForSelection(t, 72)

	terminal.send(t, "\x12")
	time.Sleep(100 * time.Millisecond)
	if _, err := os.Stat(worksheetDatabasePath(workingDir, "untitled")); err != nil {
		t.Fatalf("single Ctrl-R after cancellation reset the Worksheet: %v", err)
	}
	terminal.send(t, "j")
	terminal.waitForSelection(t, 73)
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestResetConfirmationExpiresAfterTwoSeconds(t *testing.T) {
	workingDir := t.TempDir()
	terminal := startTerminal(t, workingDir, "70")
	terminal.send(t, "j")
	terminal.waitForSelection(t, 71)

	terminal.send(t, "\x12")
	terminal.waitFor(t, "Reset armed")
	terminal.waitFor(t, "Reset disarmed after 2 seconds")

	terminal.send(t, "\x12")
	time.Sleep(100 * time.Millisecond)
	if _, err := os.Stat(worksheetDatabasePath(workingDir, "untitled")); err != nil {
		t.Fatalf("Ctrl-R after expiration reset the Worksheet: %v", err)
	}
	terminal.send(t, "j")
	terminal.waitForSelection(t, 72)
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestResetCannotConfirmAfterDeadlineWhenProcessWasSuspended(t *testing.T) {
	workingDir := t.TempDir()
	terminal := startTerminal(t, workingDir, "70")
	terminal.send(t, "\x12")
	terminal.waitFor(t, "Reset armed")
	if err := terminal.cmd.Process.Signal(os.Signal(syscall.SIGSTOP)); err != nil {
		t.Fatalf("suspend grill-tui: %v", err)
	}
	time.Sleep(2100 * time.Millisecond)
	terminal.send(t, "\x12")
	if err := terminal.cmd.Process.Signal(os.Signal(syscall.SIGCONT)); err != nil {
		t.Fatalf("resume grill-tui: %v", err)
	}
	time.Sleep(100 * time.Millisecond)
	if _, err := os.Stat(worksheetDatabasePath(workingDir, "untitled")); err != nil {
		t.Fatalf("Ctrl-R after the deadline reset the Worksheet: %v", err)
	}
	terminal.send(t, "j")
	terminal.waitForSelection(t, 71)
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func runCLIExpectFailure(t *testing.T, workingDir string, args ...string) string {
	t.Helper()
	command := exec.Command(grillTUIBinary, args...)
	command.Dir = workingDir
	command.Env = overriddenEnvironment(t, environmentOverrides{})
	output, err := command.CombinedOutput()
	if err == nil {
		t.Fatalf("grill-tui unexpectedly succeeded; output:\n%s", output)
	}
	return cleanTerminalOutput(string(output))
}

func assertFileContents(t *testing.T, path string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s changed\nwant: %q\ngot: %q", path, want, got)
	}
}

type worksheetDocument struct {
	SchemaVersion int `json:"schema_version"`
	Slots         []struct {
		Number int    `json:"number"`
		Answer string `json:"answer"`
	} `json:"slots"`
	Selected int `json:"selected"`
	Viewport int `json:"viewport"`
}

func TestPromptRejectsNonPositiveInputThenCreatesWorksheet(t *testing.T) {
	workingDir := t.TempDir()
	terminal := startTerminal(t, workingDir)

	prompt := terminal.waitFor(t, "Starting number:")
	if !strings.Contains(prompt, "positive") {
		t.Fatalf("prompt does not ask for a positive starting number:\n%s", prompt)
	}

	terminal.send(t, "0\r")
	feedback := terminal.waitFor(t, "must be a positive integer")
	if !strings.Contains(feedback, "Try again") {
		t.Fatalf("invalid-input feedback is not actionable:\n%s", feedback)
	}

	terminal.send(t, "7\r")
	worksheet := terminal.waitFor(t, "10 Answer Slots")
	if !strings.Contains(worksheet, "> 7") || !strings.Contains(worksheet, "16") {
		t.Fatalf("created Worksheet does not show slots 7 through 16:\n%s", worksheet)
	}
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestPromptRejectsStartThatCannotFitTenConsecutiveSlots(t *testing.T) {
	maxInt := int(^uint(0) >> 1)
	tests := []struct {
		name  string
		input string
	}{
		{name: "largest int", input: fmt.Sprintf("%d", maxInt)},
		{name: "larger than int", input: "9999999999999999999999999999999999999999"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			terminal := startTerminal(t, t.TempDir())
			terminal.send(t, test.input+"\r")
			feedback := terminal.waitFor(t, "too large")
			if !strings.Contains(feedback, "ten consecutive Answer Slots") || !strings.Contains(feedback, "Try again") {
				t.Fatalf("overflow feedback is not actionable:\n%s", feedback)
			}
			terminal.send(t, "q")
			terminal.waitForExit(t)
		})
	}
}

func TestExistingWorksheetUsesSuppliedStartWithoutReplacingItsRange(t *testing.T) {
	workingDir := t.TempDir()
	firstRun := startTerminal(t, workingDir, "22")
	firstRun.send(t, "q")
	firstRun.waitForExit(t)

	resumed := startTerminal(t, workingDir, "99")
	screen := resumed.waitForSelection(t, 99)
	if strings.Contains(screen, "Last answered:") {
		t.Fatalf("supplied start showed the resume prompt:\n%s", screen)
	}
	resumed.send(t, "q")
	resumed.waitForExit(t)

	database := openWorksheetDatabaseReadOnly(t, worksheetDatabasePath(workingDir, "untitled"))
	var firstNumber, lastNumber int
	if err := database.QueryRow("SELECT first_number, last_number FROM worksheet_info").Scan(&firstNumber, &lastNumber); err != nil {
		t.Fatalf("query resumed Worksheet range: %v", err)
	}
	if firstNumber != 22 || lastNumber != 99 {
		t.Fatalf("resumed Worksheet range = %d-%d, want 22-99", firstNumber, lastNumber)
	}
}

func TestDefaultQuitBindingsExit(t *testing.T) {
	tests := []struct {
		name string
		key  string
	}{
		{name: "q", key: "q"},
		{name: "Ctrl-Q", key: "\x11"},
		{name: "Ctrl-C", key: "\x03"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			terminal := startTerminal(t, t.TempDir(), "5")
			terminal.send(t, test.key)
			terminal.waitForExit(t)
		})
	}
}

func TestConfiguredBindingsDriveActionsAndEffectiveHelp(t *testing.T) {
	configHome := t.TempDir()
	writeConfigFixture(t, configHome, "[keymap]\nchoose_mode = []\nmove_down = [\"z\", \"v\"]\n")
	terminal := startTerminalWithEnvironment(t, t.TempDir(), environmentOverrides{values: map[string]string{
		"XDG_CONFIG_HOME": configHome,
	}}, "5")

	terminal.send(t, "j")
	time.Sleep(50 * time.Millisecond)
	beforeRemappedKey := cleanTerminalOutput(terminal.output.String())
	selections := selectedAnswerSlotPattern.FindAllStringSubmatch(beforeRemappedKey, -1)
	if selections[len(selections)-1][1] != "5" {
		t.Fatalf("removed j binding moved the selection:\n%s", beforeRemappedKey)
	}
	terminal.send(t, "z")
	terminal.waitForSelection(t, 6)
	terminal.send(t, "v")
	worksheet := terminal.waitForSelection(t, 7)
	if !strings.Contains(worksheet, "z/v/↑/k/Ctrl-P move") {
		t.Fatalf("compact help does not reflect the effective movement bindings:\n%s", worksheet)
	}

	mark := len(terminal.output.String())
	terminal.send(t, "?")
	help := collectCompleteHelp(t, terminal, mark)
	if !strings.Contains(help, "Move down: z/v; up: ↑/k/Ctrl-P") {
		t.Fatalf("complete help does not reflect the effective movement bindings:\n%s", help)
	}
	if strings.Contains(help, "↓/j/Ctrl-N") {
		t.Fatalf("complete help still claims removed movement bindings are active:\n%s", help)
	}
	mark = len(terminal.output.String())
	terminal.send(t, "?")
	terminal.waitForAfter(t, mark, "Selected Answer 7 (full):")
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestConfigDefaultsPrintsTheCompleteAuthoritativeKeymap(t *testing.T) {
	result := runCLI(t, t.TempDir(), environmentOverrides{values: map[string]string{
		"XDG_CONFIG_HOME": t.TempDir(),
	}}, "config", "defaults")
	if result.err != nil {
		t.Fatalf("config defaults failed: %v\nstderr: %s", result.err, result.stderr)
	}
	if result.stderr != "" {
		t.Fatalf("config defaults wrote stderr: %q", result.stderr)
	}
	for _, line := range []string{
		"[keymap]",
		`move_down = ["down", "j", "ctrl+n"]`,
		`move_up = ["up", "k", "ctrl+p"]`,
		`skip = ["space"]`,
		`recommended = ["r", "R"]`,
		`yes = ["y"]`,
		`no = ["n", "N"]`,
		`choice_1 = ["1"]`, `choice_2 = ["2"]`, `choice_3 = ["3"]`, `choice_4 = ["4"]`, `choice_5 = ["5"]`,
		`rebase_down = ["left"]`, `rebase_up = ["right"]`, `jump_last = ["G"]`,
		`insert_above = ["O"]`, `insert_below = ["o"]`, `delete_slot = ["D"]`,
		`choice_a = ["a"]`, `choice_b = ["b"]`, `choice_c = ["c"]`, `choice_d = ["d"]`, `choice_e = ["e"]`,
		`choice_upper_a = ["A"]`, `choice_upper_b = ["B"]`,
		`explain = ["x"]`, `inline = ["i"]`, `external = ["E"]`, `clear = ["backspace", "delete"]`, `undo = ["u"]`,
		`copy = ["s", "ctrl+s", "C", "Y"]`, `reset = ["ctrl+r"]`, `help = ["?"]`, `quit = ["q", "ctrl+q", "ctrl+c"]`,
	} {
		if !strings.Contains(result.stdout, line+"\n") && result.stdout != line+"\n" {
			t.Fatalf("config defaults is missing %q:\n%s", line, result.stdout)
		}
	}
}

func TestConfigurationErrorsAreStrictAndActionable(t *testing.T) {
	tests := []struct {
		name       string
		contents   string
		wantDetail string
	}{
		{name: "unknown top-level option", contents: "mystery = true\n", wantDetail: "unknown option(s): mystery"},
		{name: "unknown action", contents: "[keymap]\nmystery = [\"z\"]\n", wantDetail: "unknown option keymap.mystery"},
		{name: "invalid key name", contents: "[keymap]\nmove_down = [\"ctrl+banana\"]\n", wantDetail: `keymap.move_down: invalid key name "ctrl+banana"`},
		{name: "conflicting bindings", contents: "[keymap]\nmove_down = [\"k\"]\n", wantDetail: `binding "k" conflicts between move_down and move_up`},
		{name: "terminal alias conflict", contents: "[keymap]\nmove_down = [\"ctrl+i\"]\nmove_up = [\"tab\"]\n", wantDetail: `binding "tab" conflicts between move_down and move_up`},
		{name: "duplicate definition", contents: "[keymap]\nmove_down = [\"z\"]\nmove_down = [\"v\"]\n", wantDetail: "duplicate option keymap.move_down"},
		{name: "invalid value type", contents: "[keymap]\nmove_down = \"z\"\n", wantDetail: "incompatible types"},
		{name: "unreachable action", contents: "[keymap]\nquit = []\n", wantDetail: "keymap.quit must contain at least one key binding"},
		{name: "Ctrl-S-only copy", contents: "[keymap]\ncopy = [\"ctrl+s\"]\n", wantDetail: "must include a binding other than ctrl+s"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			workingDir := t.TempDir()
			configHome := t.TempDir()
			writeConfigFixture(t, configHome, test.contents)
			result := runCLI(t, workingDir, environmentOverrides{values: map[string]string{
				"XDG_CONFIG_HOME": configHome,
			}}, "5")
			if result.err == nil || !strings.Contains(result.stderr, test.wantDetail) {
				t.Fatalf("invalid configuration error = %v, stderr = %q; want detail %q", result.err, result.stderr, test.wantDetail)
			}
			if _, err := os.Stat(filepath.Join(workingDir, ".grill-data")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("invalid configuration partially created Worksheet state: %v", err)
			}
		})
	}
}

func TestOptionalActionCanBeUnbound(t *testing.T) {
	configHome := t.TempDir()
	writeConfigFixture(t, configHome, "[keymap]\nexternal = []\n")
	terminal := startTerminalWithEnvironment(t, t.TempDir(), environmentOverrides{values: map[string]string{
		"XDG_CONFIG_HOME": configHome,
	}}, "5")

	terminal.send(t, "E")
	time.Sleep(50 * time.Millisecond)
	mark := len(terminal.output.String())
	terminal.send(t, "?")
	help := terminal.waitForAfter(t, mark, "Complete Help")
	if !strings.Contains(help, "Custom: i inline; (unbound) external editor") {
		t.Fatalf("complete help does not identify the unbound optional action:\n%s", help)
	}
	mark = len(terminal.output.String())
	terminal.send(t, "?")
	terminal.waitForAfter(t, mark, "Selected Answer 5 (full):")
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestUnreadableConfigurationProducesAnActionableDiagnostic(t *testing.T) {
	configHome := t.TempDir()
	configPath := filepath.Join(configHome, "grill-tui", "config.toml")
	if err := os.MkdirAll(configPath, 0o700); err != nil {
		t.Fatalf("create unreadable configuration fixture: %v", err)
	}
	result := runCLI(t, t.TempDir(), environmentOverrides{values: map[string]string{
		"XDG_CONFIG_HOME": configHome,
	}}, "5")
	if result.err == nil || !strings.Contains(result.stderr, "read configuration") || !strings.Contains(result.stderr, configPath) {
		t.Fatalf("unreadable configuration error = %v, stderr = %q", result.err, result.stderr)
	}
}

func TestConfigInstallIsSafeAndForcePreservesATimestampedBackup(t *testing.T) {
	configHome := t.TempDir()
	overrides := environmentOverrides{values: map[string]string{"XDG_CONFIG_HOME": configHome}}
	defaults := runCLI(t, t.TempDir(), overrides, "config", "defaults")
	if defaults.err != nil {
		t.Fatalf("read authoritative defaults: %v", defaults.err)
	}
	installed := runCLI(t, t.TempDir(), overrides, "config", "install")
	if installed.err != nil {
		t.Fatalf("config install failed: %v\nstderr: %s", installed.err, installed.stderr)
	}
	configPath := filepath.Join(configHome, "grill-tui", "config.toml")
	assertFileContentsAndMode(t, configPath, defaults.stdout, 0o600)

	refused := runCLI(t, t.TempDir(), overrides, "config", "install")
	if refused.err == nil || !strings.Contains(refused.stderr, "already exists") || !strings.Contains(refused.stderr, "--force") {
		t.Fatalf("second config install error = %v, stderr = %q", refused.err, refused.stderr)
	}
	assertFileContentsAndMode(t, configPath, defaults.stdout, 0o600)

	const previous = "[keymap]\nquit = [\"q\"]\n"
	if err := os.WriteFile(configPath, []byte(previous), 0o600); err != nil {
		t.Fatalf("replace configuration fixture: %v", err)
	}
	forced := runCLI(t, t.TempDir(), overrides, "config", "install", "--force")
	if forced.err != nil {
		t.Fatalf("config install --force failed: %v\nstderr: %s", forced.err, forced.stderr)
	}
	assertFileContentsAndMode(t, configPath, defaults.stdout, 0o600)
	backups, err := filepath.Glob(configPath + ".backup-*")
	if err != nil || len(backups) != 1 {
		t.Fatalf("timestamped configuration backups = %v, err = %v; want one", backups, err)
	}
	assertFileContentsAndMode(t, backups[0], previous, 0o600)
}

func TestConfiguredQuitCanRemoveCtrlCButCannotRemoveEveryBinding(t *testing.T) {
	configHome := t.TempDir()
	writeConfigFixture(t, configHome, "[keymap]\nquit = [\"q\"]\n")
	terminal := startTerminalWithEnvironment(t, t.TempDir(), environmentOverrides{values: map[string]string{
		"XDG_CONFIG_HOME": configHome,
	}}, "5")

	terminal.send(t, "\x03")
	time.Sleep(50 * time.Millisecond)
	select {
	case err := <-terminal.done:
		t.Fatalf("Ctrl-C exited after it was removed from quit bindings: %v", err)
	default:
	}
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestRemappedPresetBindingsKeepTheirActionSemantics(t *testing.T) {
	configHome := t.TempDir()
	writeConfigFixture(t, configHome, `[keymap]
choose_mode = []
recommended = ["z"]
choice_upper_a = ["v"]
explain = ["h"]
`)
	terminal := startTerminalWithEnvironment(t, t.TempDir(), environmentOverrides{values: map[string]string{
		"XDG_CONFIG_HOME": configHome,
	}}, "10")

	for _, step := range []struct {
		key    string
		number int
		answer string
	}{
		{key: "z", number: 10, answer: "recommended"},
		{key: "v", number: 11, answer: "A"},
		{key: "h", number: 12, answer: "explain further"},
	} {
		terminal.send(t, step.key)
		screen := terminal.waitForSelection(t, step.number+1)
		if answer := latestRenderedAnswer(t, screen, step.number); answer != step.answer {
			t.Fatalf("remapped %q committed %q, want %q:\n%s", step.key, answer, step.answer, screen)
		}
	}
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestRemappedResetBindingControlsConfirmationAndHelp(t *testing.T) {
	configHome := t.TempDir()
	writeConfigFixture(t, configHome, "[keymap]\nreset = [\"z\"]\n")
	workingDir := t.TempDir()
	terminal := startTerminalWithEnvironment(t, workingDir, environmentOverrides{values: map[string]string{
		"XDG_CONFIG_HOME": configHome,
	}}, "70")

	terminal.send(t, "\x12")
	time.Sleep(50 * time.Millisecond)
	if _, err := os.Stat(worksheetDatabasePath(workingDir, "untitled")); err != nil {
		t.Fatalf("removed Ctrl-R reset binding changed the Worksheet: %v", err)
	}
	terminal.send(t, "z")
	armed := terminal.waitFor(t, "Reset armed")
	if !strings.Contains(armed, "press z again within 2 seconds") || strings.Contains(armed, "press Ctrl-R again") {
		t.Fatalf("reset status does not reflect the effective binding:\n%s", armed)
	}
	mark := len(terminal.output.String())
	terminal.send(t, "?")
	help := collectCompleteHelp(t, terminal, mark)
	if !strings.Contains(help, "Reset: z twice within two seconds") || strings.Contains(help, "Reset: Ctrl-R") {
		t.Fatalf("complete help does not reflect the effective reset binding:\n%s", help)
	}
	terminal.send(t, "?")
	terminal.waitFor(t, "Reset disarmed; Worksheet unchanged")
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestInlineCustomAnswerAcceptsQuitBindingsAsText(t *testing.T) {
	tests := []struct {
		name       string
		config     string
		answer     string
		normalQuit string
	}{
		{name: "default printable quit", answer: "question", normalQuit: "q"},
		{name: "remapped printable quit", config: "[keymap]\nquit = [\"z\"]\n", answer: "pizza", normalQuit: "z"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			configHome := t.TempDir()
			if test.config != "" {
				writeConfigFixture(t, configHome, test.config)
			}
			terminal := startTerminalWithEnvironment(t, t.TempDir(), environmentOverrides{values: map[string]string{
				"XDG_CONFIG_HOME": configHome,
			}}, "30")
			terminal.send(t, "i")
			terminal.waitFor(t, "Insert Mode — Answer Slot 30")
			terminal.send(t, test.answer+"\r")
			screen := terminal.waitForSelection(t, 31)
			if answer := latestRenderedAnswer(t, screen, 30); answer != test.answer {
				t.Fatalf("inline answer = %q, want %q:\n%s", answer, test.answer, screen)
			}
			terminal.send(t, test.normalQuit)
			terminal.waitForExit(t)
		})
	}
}

func TestTerminalModesAreEnabledAndRestored(t *testing.T) {
	terminal := startTerminal(t, t.TempDir(), "5")

	started := terminal.output.String()
	for _, sequence := range []string{"\x1b[?1049h", "\x1b[?1002h", "\x1b[?1006h"} {
		if !strings.Contains(started, sequence) {
			t.Fatalf("startup output does not enable terminal mode %q: %q", sequence, started)
		}
	}

	terminal.send(t, "q")
	terminal.waitForExit(t)
	finished := terminal.output.String()
	for _, sequence := range []string{"\x1b[?1049l", "\x1b[?1002l", "\x1b[?1006l"} {
		if !strings.Contains(finished, sequence) {
			t.Fatalf("exit output does not restore terminal mode %q: %q", sequence, finished)
		}
	}
}

func TestResizeShowsSmallTerminalStateAndRestoresWorksheet(t *testing.T) {
	workingDir := t.TempDir()
	terminal := startTerminal(t, workingDir, "5")
	for number := 6; number <= 14; number++ {
		terminal.send(t, "j")
		terminal.waitForSelection(t, number)
	}

	mark := len(terminal.output.String())
	terminal.resize(t, 40, 10)
	small := terminal.waitForAfter(t, mark, "Terminal too small")
	for _, text := range []string{"40×10", "Selected Answer Slot 14", "Worksheet data is safe", "resize"} {
		if !strings.Contains(small, text) {
			t.Fatalf("small-terminal state does not contain %q:\n%s", text, small)
		}
	}
	smallLines := strings.Split(strings.TrimSpace(small), "\n")
	if len(smallLines) > 10 {
		t.Fatalf("small-terminal state uses %d rows, want at most 10:\n%s", len(smallLines), small)
	}
	for _, line := range smallLines {
		if width := runewidth.StringWidth(line); width > 40 {
			t.Fatalf("small-terminal state rendered a %d-cell line %q:\n%s", width, line, small)
		}
	}

	mark = len(terminal.output.String())
	terminal.resize(t, 80, 24)
	restored := terminal.waitForAfter(t, mark, "Selected Answer 14 (full):")
	if !strings.Contains(restored, "> 14 │") {
		t.Fatalf("resized Worksheet did not keep the selected Answer Slot visible:\n%s", restored)
	}

	terminal.send(t, "q")
	terminal.waitForExit(t)
	resumed := startTerminal(t, workingDir, "14")
	resumed.waitForSelection(t, 14)
	resumed.send(t, "q")
	resumed.waitForExit(t)
}

func TestSmallTerminalStateDoesNotAcceptHiddenPromptInput(t *testing.T) {
	terminal := startTerminal(t, t.TempDir())
	mark := len(terminal.output.String())
	terminal.resize(t, 40, 10)
	small := terminal.waitForAfter(t, mark, "Terminal too small")
	if !strings.Contains(small, "No Worksheet has been created yet") {
		t.Fatalf("small-terminal prompt state does not explain that no data exists:\n%s", small)
	}

	terminal.send(t, "7\r")
	time.Sleep(50 * time.Millisecond)
	mark = len(terminal.output.String())
	terminal.resize(t, 80, 24)
	prompt := terminal.waitForAfter(t, mark, "Starting number:")
	if strings.Contains(prompt, "10 Answer Slots") || !strings.Contains(prompt, "Starting number:\n") {
		t.Fatalf("hidden input changed the starting-number prompt:\n%s", prompt)
	}

	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestResizeReflowsViewportAroundSelectedAnswerSlot(t *testing.T) {
	terminal := startTerminal(t, t.TempDir(), "5")
	for number := 6; number <= 14; number++ {
		terminal.send(t, "j")
		terminal.waitForSelection(t, number)
	}

	mark := len(terminal.output.String())
	terminal.resize(t, 80, 16)
	compact := terminal.waitForAfter(t, mark, "Selected Answer 14 (full):")
	assertVisibleAnswerSlotRange(t, compact, 12, 14)

	mark = len(terminal.output.String())
	terminal.resize(t, 80, 24)
	expanded := terminal.waitForAfter(t, mark, "Selected Answer 14 (full):")
	assertVisibleAnswerSlotRange(t, expanded, 5, 14)

	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestCompactHeightKeepsSelectionVisibleAcrossNavigationCommitAndUndo(t *testing.T) {
	terminal := startTerminal(t, t.TempDir(), "5")
	terminal.resize(t, 80, 16)
	terminal.waitFor(t, "Selected Answer 5 (full):")

	for selected := 6; selected <= 8; selected++ {
		terminal.send(t, "j")
		terminal.waitForSelection(t, selected)
	}
	mark := len(terminal.output.String())
	terminal.send(t, "j")
	terminal.waitForAfter(t, mark, "Selected Answer 9 (full):")
	mark = len(terminal.output.String())
	terminal.send(t, "?")
	terminal.waitForAfter(t, mark, "Move: ↑/↓, j/k, Ctrl-N/Ctrl-P")
	mark = len(terminal.output.String())
	terminal.send(t, "?")
	navigated := terminal.waitForAfter(t, mark, "Selected Answer 9 (full):")
	assertVisibleAnswerSlotRange(t, navigated, 7, 9)

	terminal.send(t, "i")
	terminal.waitFor(t, "Insert Mode — Answer Slot 9")
	mark = len(terminal.output.String())
	terminal.send(t, "compact answer\r")
	terminal.waitForAfter(t, mark, "Selected Answer 10 (full):")
	mark = len(terminal.output.String())
	terminal.send(t, "?")
	terminal.waitForAfter(t, mark, "Move: ↑/↓, j/k, Ctrl-N/Ctrl-P")
	mark = len(terminal.output.String())
	terminal.send(t, "?")
	committed := terminal.waitForAfter(t, mark, "Selected Answer 10 (full):")
	assertVisibleAnswerSlotRange(t, committed, 8, 10)

	mark = len(terminal.output.String())
	terminal.send(t, "u")
	terminal.waitForAfter(t, mark, "Undid Answer Slot 9")
	mark = len(terminal.output.String())
	terminal.send(t, "?")
	terminal.waitForAfter(t, mark, "Move: ↑/↓, j/k, Ctrl-N/Ctrl-P")
	mark = len(terminal.output.String())
	terminal.send(t, "?")
	undone := terminal.waitForAfter(t, mark, "Undid Answer Slot 9")
	if !strings.Contains(undone, "> 9 │") {
		t.Fatalf("undo selection not visible:\n%s", undone)
	}

	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestInsertFinishAfterCompactResizeKeepsSelectionVisible(t *testing.T) {
	terminal := startTerminal(t, t.TempDir(), "5")
	terminal.resize(t, 80, 17)
	terminal.waitFor(t, "Selected Answer 5 (full):")
	for selected := 6; selected <= 9; selected++ {
		terminal.send(t, "j")
		terminal.waitForSelection(t, selected)
	}

	terminal.send(t, "i")
	terminal.waitFor(t, "Insert Mode — Answer Slot 9")
	mark := len(terminal.output.String())
	terminal.resize(t, 80, 16)
	terminal.waitForAfter(t, mark, "Insert Mode — Answer Slot 9")
	terminal.send(t, "\x1b")
	terminal.waitFor(t, "Custom Answer committed")

	mark = len(terminal.output.String())
	terminal.send(t, "?")
	terminal.waitForAfter(t, mark, "Move: ↑/↓, j/k, Ctrl-N/Ctrl-P")
	mark = len(terminal.output.String())
	terminal.send(t, "?")
	worksheet := terminal.waitForAfter(t, mark, "Custom Answer committed")
	if !strings.Contains(worksheet, "> 9 │") {
		t.Fatalf("finish selection not visible:\n%s", worksheet)
	}

	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestCompactHeightKeepsBoundedPreviewAndActions(t *testing.T) {
	editor := writeEditorFixture(t, filepath.Join(t.TempDir(), "multiline-editor"), `#!/bin/sh
printf 'first line\nsecond line\nthird line' > "$1"
`)
	terminal := startTerminalWithEnvironment(t, t.TempDir(), environmentOverrides{
		values:  map[string]string{"VISUAL": editor},
		removed: []string{"EDITOR"},
	}, "5")
	terminal.send(t, "E")
	terminal.waitForSelection(t, 6)
	terminal.send(t, "k")
	terminal.waitForSelection(t, 5)

	mark := len(terminal.output.String())
	terminal.resize(t, 50, 16)
	compact := terminal.waitForAfter(t, mark, "Selected Answer 5 (full):")
	assertVisibleAnswerSlotRange(t, compact, 5, 7)
	for _, line := range []string{"first line", "second line"} {
		if !strings.Contains(compact, line) {
			t.Fatalf("compact layout lost preview line %q:\n%s", line, compact)
		}
	}

	terminal.send(t, "\x1b[6~")
	terminal.waitFor(t, "third line")
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestSupportedWidthReflowsLongContentWithoutLosingPreview(t *testing.T) {
	workingDir := t.TempDir()
	longAnswer := "wide " + strings.Repeat("界", 30)
	installWorksheetFixture(t, workingDir, filepath.Join("testdata", "long-answer-worksheet.json"))
	terminal := startTerminal(t, workingDir, "20")

	mark := len(terminal.output.String())
	terminal.resize(t, 50, 24)
	narrow := terminal.waitForAfter(t, mark, "Selected Answer 20 (full):")
	for _, line := range strings.Split(narrow, "\n") {
		if width := runewidth.StringWidth(line); width > 50 {
			t.Fatalf("50-column layout rendered a %d-cell line %q:\n%s", width, line, narrow)
		}
	}
	previewAndBelow := strings.SplitN(narrow, "Selected Answer 20 (full):\n", 2)
	if len(previewAndBelow) != 2 || !strings.Contains(strings.ReplaceAll(previewAndBelow[1], "\n", ""), longAnswer) {
		t.Fatalf("width reflow lost part of the full selected-answer preview:\n%s", narrow)
	}

	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestMouseClickSelectsAnswerSlotAndPersistsSelection(t *testing.T) {
	workingDir := t.TempDir()
	terminal := startTerminal(t, workingDir, "5")

	terminal.send(t, sgrMousePress(10, 9, 0))
	terminal.waitForSelection(t, 8)
	terminal.send(t, "q")
	terminal.waitForExit(t)

	resumed := startTerminal(t, workingDir, "8")
	resumed.waitForSelection(t, 8)
	resumed.send(t, "q")
	resumed.waitForExit(t)
}

func TestMouseClickSelectsVisibleAnswerSlotAtCompactHeight(t *testing.T) {
	terminal := startTerminal(t, t.TempDir(), "5")
	terminal.resize(t, 80, 16)
	terminal.waitFor(t, "Selected Answer 5 (full):")
	for selected := 6; selected <= 8; selected++ {
		terminal.send(t, "j")
		terminal.waitForSelection(t, selected)
	}

	terminal.send(t, sgrMousePress(10, 6, 0))
	terminal.waitForSelection(t, 6)

	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestCompactMouseSelectionRevealsSlotWithMultilinePreview(t *testing.T) {
	editor := writeEditorFixture(t, filepath.Join(t.TempDir(), "mouse-preview-editor"), `#!/bin/sh
printf 'first line\nsecond line\nthird line' > "$1"
`)
	terminal := startTerminalWithEnvironment(t, t.TempDir(), environmentOverrides{
		values:  map[string]string{"VISUAL": editor},
		removed: []string{"EDITOR"},
	}, "5")
	for selected := 6; selected <= 8; selected++ {
		terminal.send(t, "j")
		terminal.waitForSelection(t, selected)
	}
	terminal.send(t, "E")
	terminal.waitForSelection(t, 9)
	for selected := 8; selected >= 5; selected-- {
		terminal.send(t, "k")
		terminal.waitForSelection(t, selected)
	}

	terminal.resize(t, 80, 18)
	terminal.waitFor(t, "Selected Answer 5 (full):")
	terminal.send(t, sgrMousePress(10, 9, 0))
	terminal.waitForSelection(t, 8)

	mark := len(terminal.output.String())
	terminal.send(t, "?")
	terminal.waitForAfter(t, mark, "Move: ↑/↓, j/k, Ctrl-N/Ctrl-P")
	mark = len(terminal.output.String())
	terminal.send(t, "?")
	worksheet := terminal.waitForAfter(t, mark, "Selected Answer 8 (full):")
	assertVisibleAnswerSlotRange(t, worksheet, 5, 9)

	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestMouseWheelKeepsSelectedSlotVisible(t *testing.T) {
	terminal := startTerminal(t, t.TempDir(), "5")
	for selected := 6; selected <= 15; selected++ {
		terminal.send(t, "r")
		terminal.waitForSelection(t, selected)
	}

	mark := len(terminal.output.String())
	terminal.send(t, sgrMousePress(10, 10, 64))
	scrolledUp := terminal.waitForAfter(t, mark, "Worksheet scrolled")
	assertVisibleAnswerSlotRange(t, scrolledUp, 5, 15)
	if !strings.Contains(scrolledUp, "> 12 │") {
		t.Fatal("wheel did not reveal moved selection")
	}

	mark = len(terminal.output.String())
	terminal.send(t, sgrMousePress(10, 10, 65))
	scrolledDown := terminal.waitForAfter(t, mark, "> 15 │")
	assertVisibleAnswerSlotRange(t, scrolledDown, 5, 15)

	terminal.send(t, "k")
	terminal.waitForSelection(t, 14)
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestHelpOverlayListsEveryCurrentBindingAndLeavesWorksheetUnchanged(t *testing.T) {
	workingDir := t.TempDir()
	terminal := startTerminal(t, workingDir, "5")
	terminal.send(t, "j")
	terminal.waitForSelection(t, 6)

	mark := len(terminal.output.String())
	terminal.send(t, "?")
	help := collectCompleteHelp(t, terminal, mark)
	for _, text := range completeHelpBindingDescriptions {
		if !strings.Contains(strings.ReplaceAll(help, "\n", ""), text) {
			t.Fatalf("complete help does not contain %q:\n%s", text, help)
		}
	}
	if strings.Contains(help, "layout variant") || strings.Contains(help, "[/]") {
		t.Fatalf("complete help exposes prototype-only layout bindings:\n%s", help)
	}

	terminal.send(t, "r")
	time.Sleep(50 * time.Millisecond)
	mark = len(terminal.output.String())
	terminal.send(t, "?")
	worksheet := terminal.waitForAfter(t, mark, "Selected Answer 6 (full):")
	if !regexp.MustCompile(`(?m)^> 6 │ *$`).MatchString(worksheet) {
		t.Fatalf("closing help did not return to the unchanged Worksheet:\n%s", worksheet)
	}
	if !strings.Contains(worksheet, "? help") || !strings.Contains(worksheet, "Status:") {
		t.Fatalf("normal view is missing compact help or status:\n%s", worksheet)
	}

	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestCompleteHelpWrapsAtMinimumSupportedWidth(t *testing.T) {
	terminal := startTerminal(t, t.TempDir(), "5")
	terminal.resize(t, 50, 36)
	terminal.waitFor(t, "Selected Answer 5 (full):")

	mark := len(terminal.output.String())
	terminal.send(t, "?")
	help := collectCompleteHelp(t, terminal, mark)
	for _, line := range strings.Split(help, "\n") {
		if width := runewidth.StringWidth(line); width > 50 {
			t.Fatalf("minimum-size help rendered a %d-cell line %q:\n%s", width, line, help)
		}
	}
	for _, text := range completeHelpBindingDescriptions {
		if !strings.Contains(strings.ReplaceAll(help, "\n", ""), text) {
			t.Fatalf("minimum-size help does not contain %q:\n%s", text, help)
		}
	}

	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestNoColorDisablesPresentationColorWithoutRemovingCues(t *testing.T) {
	colored := startTerminalWithEnv(t, t.TempDir(), []string{"NO_COLOR="}, "5")
	if !sgrColorPattern.MatchString(colored.output.String()) {
		t.Fatalf("normal presentation did not use color for emphasis: %q", colored.output.String())
	}
	colored.send(t, "q")
	colored.waitForExit(t)

	colorFree := startTerminal(t, t.TempDir(), "5")
	raw := colorFree.output.String()
	if sgrColorPattern.MatchString(raw) {
		t.Fatalf("NO_COLOR presentation contains color styling: %q", raw)
	}
	screen := cleanTerminalOutput(raw)
	for _, cue := range []string{"> 5 │", "Selected Answer 5", "Status: Worksheet ready", "? help"} {
		if !strings.Contains(screen, cue) {
			t.Fatalf("NO_COLOR presentation lost %q cue:\n%s", cue, screen)
		}
	}
	colorFree.send(t, "q")
	colorFree.waitForExit(t)
}

func sgrMousePress(x, y, button int) string {
	return fmt.Sprintf("\x1b[<%d;%d;%dM", button, x, y)
}

func TestJKMovesSelectionAndStopsAtWorksheetBoundaries(t *testing.T) {
	workingDir := t.TempDir()
	terminal := startTerminal(t, workingDir, "5")

	terminal.send(t, "j")
	terminal.waitForSelection(t, 6)
	terminal.send(t, "k")
	terminal.waitForSelection(t, 5)

	terminal.send(t, "k")
	time.Sleep(50 * time.Millisecond)
	terminal.send(t, "j")
	terminal.waitForSelection(t, 6)
	for number := 7; number <= 14; number++ {
		terminal.send(t, "j")
		terminal.waitForSelection(t, number)
	}
	terminal.send(t, "j")
	time.Sleep(50 * time.Millisecond)
	terminal.send(t, "k")
	terminal.waitForSelection(t, 13)

	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestDefaultNavigationFamiliesMoveSelection(t *testing.T) {
	tests := []struct {
		name     string
		next     string
		previous string
	}{
		{name: "arrow keys", next: "\x1b[B", previous: "\x1b[A"},
		{name: "control keys", next: "\x0e", previous: "\x10"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			terminal := startTerminal(t, t.TempDir(), "8")
			terminal.send(t, test.next)
			terminal.waitForSelection(t, 9)
			terminal.send(t, test.previous)
			terminal.waitForSelection(t, 8)
			terminal.send(t, "q")
			terminal.waitForExit(t)
		})
	}
}

func TestSpaceClearsAdvancesAndGrowsWorksheet(t *testing.T) {
	workingDir := t.TempDir()
	terminal := startTerminal(t, workingDir, "8")

	terminal.send(t, "r")
	terminal.waitForSelection(t, 9)
	terminal.send(t, "k")
	terminal.waitForSelection(t, 8)
	terminal.send(t, " ")
	terminal.waitForSelection(t, 9)
	for number := 10; number <= 17; number++ {
		terminal.send(t, "j")
		terminal.waitForSelection(t, number)
	}
	terminal.send(t, " ")
	terminal.waitForSelection(t, 18)
	terminal.send(t, "q")
	terminal.waitForExit(t)

	resumed := startTerminal(t, workingDir, "17")
	resumed.waitForSelection(t, 17)
	resumed.send(t, "q")
	resumed.waitForExit(t)
	screen := cleanTerminalOutput(resumed.output.String())
	if !strings.Contains(screen, "11 Answer Slots") {
		t.Fatalf("Space at the final Answer Slot did not append a slot:\n%s", screen)
	}
	if !regexp.MustCompile(`(?m)^> 17 │ *$`).MatchString(screen) {
		t.Fatalf("reopening did not select the requested empty Answer Slot:\n%s", screen)
	}
	if strings.Contains(screen, "8 │ recommended") {
		t.Fatalf("Space did not clear the existing answer:\n%s", screen)
	}
}

func TestPresetAnswerFamiliesCommitExactValuesAndAutoAdvance(t *testing.T) {
	tests := []struct {
		name   string
		key    string
		answer string
	}{
		{name: "lowercase recommended", key: "r", answer: "recommended"},
		{name: "uppercase recommended", key: "R", answer: "recommended"},
		{name: "lowercase yes", key: "y", answer: "yes"},
		{name: "lowercase no", key: "n", answer: "no"},
		{name: "uppercase no", key: "N", answer: "no"},
		{name: "digit 1", key: "1", answer: "1"},
		{name: "digit 2", key: "2", answer: "2"},
		{name: "digit 3", key: "3", answer: "3"},
		{name: "digit 4", key: "4", answer: "4"},
		{name: "digit 5", key: "5", answer: "5"},
		{name: "lowercase a", key: "a", answer: "a"},
		{name: "lowercase b", key: "b", answer: "b"},
		{name: "lowercase c", key: "c", answer: "c"},
		{name: "lowercase d", key: "d", answer: "d"},
		{name: "lowercase e", key: "e", answer: "e"},
		{name: "uppercase A", key: "A", answer: "A"},
		{name: "uppercase B", key: "B", answer: "B"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			terminal := startTerminal(t, t.TempDir(), "30")
			terminal.send(t, test.key)
			screen := terminal.waitForSelection(t, 31)
			want := fmt.Sprintf("  30 │ %s", test.answer)
			if !strings.Contains(screen, want) {
				t.Fatalf("Preset Answer %q was not rendered exactly; want line containing %q:\n%s", test.key, want, screen)
			}
			terminal.send(t, "q")
			terminal.waitForExit(t)
		})
	}
}

func TestXCommitsExplainFurtherAndAutoAdvances(t *testing.T) {
	terminal := startTerminal(t, t.TempDir(), "30")
	terminal.send(t, "x")
	screen := terminal.waitForSelection(t, 31)
	if !strings.Contains(screen, "  30 │ explain further") {
		t.Fatalf("x did not commit the exact elaboration request:\n%s", screen)
	}
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestInlineCustomAnswerIsSeededAndEscapeCommitsWithoutAdvancing(t *testing.T) {
	terminal := startTerminal(t, t.TempDir(), "30")
	terminal.send(t, "r")
	terminal.waitForSelection(t, 31)
	terminal.send(t, "k")
	terminal.waitForSelection(t, 30)

	terminal.send(t, "i")
	editing := terminal.waitFor(t, "Insert Mode — Answer Slot 30\nrecommended")
	if !strings.Contains(editing, "Enter commit+next · Esc save+stay") {
		t.Fatalf("inline editing help is missing:\n%s", editing)
	}
	terminal.send(t, " replacement")
	terminal.waitFor(t, "recommended replacement")
	terminal.send(t, "\x1b")
	screen := terminal.waitFor(t, "Custom Answer committed")
	if !strings.Contains(screen, "> 30 │ recommended replacement") {
		t.Fatalf("finishing inline editing did not commit the Answer Slot in place:\n%s", screen)
	}
	if !strings.Contains(screen, "Selected Answer 30 (full):\nrecommended replacement") {
		t.Fatalf("finishing inline editing did not update the selected-answer preview:\n%s", screen)
	}

	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestNormalModeEscapeIsInertAndPreservesAnswer(t *testing.T) {
	workingDir := t.TempDir()
	terminal := startTerminal(t, workingDir, "30")
	terminal.send(t, "r")
	terminal.waitForSelection(t, 31)
	terminal.send(t, "k")
	terminal.waitForSelection(t, 30)

	terminal.send(t, "\x1b")
	time.Sleep(100 * time.Millisecond)
	terminal.send(t, "q")
	terminal.waitForExit(t)

	resumed := startTerminal(t, workingDir, "30")
	screen := resumed.waitForSelection(t, 30)
	if answer := latestRenderedAnswer(t, screen, 30); answer != "recommended" {
		t.Fatalf("Normal Mode Esc changed Answer Slot 30 to %q:\n%s", answer, screen)
	}
	resumed.send(t, "q")
	resumed.waitForExit(t)
}

func TestUndoWithNoCommittedMutationLeavesWorksheetUnchanged(t *testing.T) {
	terminal := startTerminal(t, t.TempDir(), "30")
	terminal.send(t, "j")
	terminal.waitForSelection(t, 31)

	terminal.send(t, "u")
	screen := terminal.waitFor(t, "Nothing to undo")
	if answer := latestRenderedAnswer(t, screen, 31); answer != "" {
		t.Fatalf("empty undo changed Answer Slot 31 to %q:\n%s", answer, screen)
	}
	if selections := selectedAnswerSlotPattern.FindAllStringSubmatch(screen, -1); selections[len(selections)-1][1] != "31" {
		t.Fatalf("empty undo moved selection away from Answer Slot 31:\n%s", screen)
	}
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestUndoPresetCommitAfterNavigationAndRestartRestoresAffectedSlot(t *testing.T) {
	workingDir := t.TempDir()
	terminal := startTerminal(t, workingDir, "30")
	terminal.send(t, "r")
	terminal.waitForSelection(t, 31)
	terminal.send(t, "j")
	terminal.waitForSelection(t, 32)
	terminal.send(t, "q")
	terminal.waitForExit(t)

	resumed := startTerminal(t, workingDir, "32")
	resumed.waitForSelection(t, 32)
	assertUndoRestoresAnswer(t, resumed, 30, "")

	resumed.send(t, "u")
	resumed.waitFor(t, "Nothing to undo")
	resumed.send(t, "q")
	resumed.waitForExit(t)
}

func TestUndoInlineCommitRestoresAffectedSlot(t *testing.T) {
	terminal := startTerminal(t, t.TempDir(), "30")
	terminal.send(t, "i")
	terminal.waitFor(t, "Insert Mode — Answer Slot 30")
	terminal.send(t, "custom answer\r")
	terminal.waitForSelection(t, 31)

	assertUndoRestoresAnswer(t, terminal, 30, "")
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestUndoExternalEditorCommitRestoresAffectedSlot(t *testing.T) {
	workingDir := t.TempDir()
	editor := writeEditorFixture(t, filepath.Join(t.TempDir(), "editor"), `#!/bin/sh
printf 'external 한글\nsecond 界 line' > "$1"
`)
	terminal := startTerminalWithEnvironment(t, workingDir, environmentOverrides{
		values:  map[string]string{"VISUAL": editor},
		removed: []string{"EDITOR"},
	}, "30")
	seed := "original 界\nanswer"
	terminal.send(t, "i")
	terminal.waitFor(t, "Insert Mode — Answer Slot 30")
	terminal.send(t, "\x1b[200~"+seed+"\x1b[201~")
	terminal.send(t, "\x1b")
	terminal.waitFor(t, "Custom Answer committed")
	terminal.send(t, "E")
	terminal.waitForSelection(t, 31)
	assertPublicAnswers(t, worksheetDatabasePath(workingDir, "untitled"), map[int]string{30: "external 한글\nsecond 界 line"})

	terminal.send(t, "u")
	terminal.waitFor(t, "Undid Answer Slot 30")
	terminal.waitForSelection(t, 30)
	assertPublicAnswers(t, worksheetDatabasePath(workingDir, "untitled"), map[int]string{30: seed})
	terminal.send(t, "u")
	terminal.waitFor(t, "Nothing to undo")
	terminal.send(t, "q")
	terminal.waitForExit(t)
	assertPublicAnswers(t, worksheetDatabasePath(workingDir, "untitled"), map[int]string{30: seed})
}

func TestUnchangedExternalEditorPreservesSelectionAndPriorUndo(t *testing.T) {
	for _, selected := range []int{30, 31, 39} {
		t.Run(fmt.Sprintf("selected-%d", selected), func(t *testing.T) {
			workingDir := t.TempDir()
			editor := writeEditorFixture(t, filepath.Join(t.TempDir(), "unchanged-editor"), "#!/bin/sh\nexit 0\n")
			terminal := startTerminalWithEnvironment(t, workingDir, environmentOverrides{
				values:  map[string]string{"VISUAL": editor},
				removed: []string{"EDITOR"},
			}, "30")
			answer := "한글 界\nsecond line\n"
			terminal.send(t, "i")
			terminal.waitFor(t, "Insert Mode — Answer Slot 30")
			terminal.send(t, "\x1b[200~"+answer+"\x1b[201~")
			terminal.send(t, "\r")
			terminal.waitForSelection(t, 31)
			if selected == 30 {
				terminal.send(t, "k")
			} else {
				for number := 32; number <= selected; number++ {
					terminal.send(t, "j")
					terminal.waitForSelection(t, number)
				}
			}
			terminal.waitForSelection(t, selected)
			terminal.send(t, "E")
			terminal.waitFor(t, "External editor unchanged; Answer Slot unchanged")
			terminal.waitForSelection(t, selected)
			assertPublicAnswers(t, worksheetDatabasePath(workingDir, "untitled"), map[int]string{30: answer})
			assertUndoRestoresAnswer(t, terminal, 30, "")
			terminal.send(t, "q")
			terminal.waitForExit(t)
			assertPublicAnswers(t, worksheetDatabasePath(workingDir, "untitled"), map[int]string{})
		})
	}
}

func TestUndoClearRestoresClearedAnswer(t *testing.T) {
	terminal := startTerminal(t, t.TempDir(), "30")
	terminal.send(t, "r")
	terminal.waitForSelection(t, 31)
	terminal.send(t, "k")
	terminal.waitForSelection(t, 30)
	terminal.send(t, "\x7f")
	terminal.waitFor(t, "Answer Slot 30 cleared")

	assertUndoRestoresAnswer(t, terminal, 30, "recommended")
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestClearingEmptySlotDoesNotReplaceAvailableUndo(t *testing.T) {
	terminal := startTerminal(t, t.TempDir(), "30")
	terminal.send(t, "r")
	terminal.waitForSelection(t, 31)

	terminal.send(t, "\x7f")
	terminal.waitFor(t, "Answer Slot 31 is already empty")
	assertUndoRestoresAnswer(t, terminal, 30, "")
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestUndoReplacementRestoresPreviousAnswer(t *testing.T) {
	terminal := startTerminal(t, t.TempDir(), "30")
	terminal.send(t, "r")
	terminal.waitForSelection(t, 31)
	terminal.send(t, "k")
	terminal.waitForSelection(t, 30)
	terminal.send(t, "y")
	terminal.waitForSelection(t, 31)

	assertUndoRestoresAnswer(t, terminal, 30, "recommended")
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestUndoFinalSlotCommitRemovesAppendedSlot(t *testing.T) {
	workingDir := t.TempDir()
	terminal := startTerminal(t, workingDir, "30")
	for selected := 31; selected <= 39; selected++ {
		terminal.send(t, "j")
		terminal.waitForSelection(t, selected)
	}
	terminal.send(t, "r")
	terminal.waitForSelection(t, 40)
	terminal.waitFor(t, "11 Answer Slots")

	terminal.send(t, "u")
	terminal.waitFor(t, "Undid Answer Slot 39")
	terminal.send(t, "q")
	terminal.waitForExit(t)

	resumed := startTerminal(t, workingDir, "39")
	screen := resumed.waitForSelection(t, 39)
	if !strings.Contains(screen, "10 Answer Slots") {
		t.Fatalf("undo did not remove the appended Answer Slot:\n%s", screen)
	}
	if answer := latestRenderedAnswer(t, screen, 39); answer != "" {
		t.Fatalf("undo restored Answer Slot 39 to %q, want empty:\n%s", answer, screen)
	}
	resumed.send(t, "u")
	resumed.waitFor(t, "Nothing to undo")
	resumed.send(t, "q")
	resumed.waitForExit(t)
}

func TestInlineCustomAnswerCommitAutoAdvancesGrowsAndSurvivesResume(t *testing.T) {
	workingDir := t.TempDir()
	terminal := startTerminal(t, workingDir, "90")
	for selected := 91; selected <= 99; selected++ {
		terminal.send(t, "j")
		terminal.waitForSelection(t, selected)
	}

	terminal.send(t, "i")
	terminal.waitFor(t, "Insert Mode — Answer Slot 99")
	terminal.send(t, "short custom answer\r")
	screen := terminal.waitForSelection(t, 100)
	if !strings.Contains(screen, "11 Answer Slots") || !strings.Contains(screen, "  99 │ short custom answer") {
		t.Fatalf("inline commit did not grow the Worksheet with the exact answer:\n%s", screen)
	}
	terminal.send(t, "q")
	terminal.waitForExit(t)

	resumed := startTerminal(t, workingDir, "100")
	resumed.waitForSelection(t, 100)
	resumed.send(t, "k")
	screen = resumed.waitFor(t, "Selected Answer 99 (full):\nshort custom answer")
	if !strings.Contains(screen, "> 99 │ short custom answer") {
		t.Fatalf("resumed Worksheet lost the inline Custom Answer:\n%s", screen)
	}
	resumed.send(t, "q")
	resumed.waitForExit(t)
}

func TestInsertBracketedPastePreservesLiteralMultilineText(t *testing.T) {
	workingDir := t.TempDir()
	terminal := startTerminal(t, workingDir, "70")
	terminal.send(t, "i")
	terminal.waitFor(t, "Insert Mode — Answer Slot 70")
	draft := "first 界\nq i r D O\nlast line"
	terminal.send(t, "\x1b[200~"+draft+"\x1b[201~")
	terminal.waitFor(t, "first 界\nq i r D O\nlast line")
	terminal.send(t, "\r")
	terminal.waitForSelection(t, 71)
	assertPublicAnswers(t, worksheetDatabasePath(workingDir, "untitled"), map[int]string{70: draft})
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestVisualEditorWithSpacesReceivesSeedAndCommitsMultilineCustomAnswer(t *testing.T) {
	workingDir := t.TempDir()
	fixtureDir := t.TempDir()
	seedCapture := filepath.Join(fixtureDir, "seed capture.txt")
	draftCapture := filepath.Join(fixtureDir, "draft path.txt")
	visual := writeEditorFixture(t, filepath.Join(fixtureDir, "visual editor with spaces"), `#!/bin/sh
cp -p "$1" "$SEED_CAPTURE"
printf '%s' "$1" > "$DRAFT_CAPTURE"
printf 'first line\nsecond 界 line' > "$1"
`)
	editor := writeEditorFixture(t, filepath.Join(fixtureDir, "fallback-editor"), `#!/bin/sh
printf 'wrong editor' > "$1"
`)

	terminal := startTerminalWithEnvironment(t, workingDir, environmentOverrides{values: map[string]string{
		"VISUAL":        visual,
		"EDITOR":        editor,
		"SEED_CAPTURE":  seedCapture,
		"DRAFT_CAPTURE": draftCapture,
	}}, "30")
	terminal.send(t, "i")
	terminal.waitFor(t, "Insert Mode — Answer Slot 30")
	seededAnswer := "\nseeded 한글 🧑‍💻\n\nlast line\n"
	terminal.send(t, "\x1b[200~"+seededAnswer+"\x1b[201~")
	terminal.send(t, "\r")
	terminal.waitForSelection(t, 31)
	terminal.send(t, "k")
	terminal.waitForSelection(t, 30)

	terminal.send(t, "E")
	screen := terminal.waitForSelection(t, 31)
	if !strings.Contains(screen, "  30 │ first line second 界 line") {
		t.Fatalf("external-editor answer was not compact in the grid:\n%s", screen)
	}
	seed, err := os.ReadFile(seedCapture)
	if err != nil {
		t.Fatalf("read editor seed capture: %v", err)
	}
	if string(seed) != seededAnswer {
		t.Fatalf("editor draft seed = %q, want %q", seed, seededAnswer)
	}
	assertFilePermissions(t, seedCapture, 0o600)
	draftPath, err := os.ReadFile(draftCapture)
	if err != nil {
		t.Fatalf("read external draft path: %v", err)
	}
	if _, err := os.Stat(string(draftPath)); !os.IsNotExist(err) {
		t.Fatalf("external draft was not removed after editor completion: %v", err)
	}
	terminal.send(t, "k")
	screen = terminal.waitFor(t, "Selected Answer 30 (full):\nfirst line\nsecond 界 line")
	if strings.Contains(screen, "wrong editor") {
		t.Fatalf("$EDITOR ran even though $VISUAL was configured:\n%s", screen)
	}
	terminal.send(t, "i")
	screen = terminal.waitFor(t, "Insert Mode — Answer Slot 30\nfirst line\nsecond 界 line")
	terminal.send(t, "\x1b")
	terminal.waitFor(t, "Custom Answer committed")
	terminal.send(t, "q")
	terminal.waitForExit(t)

	resumed := startTerminal(t, workingDir, "30")
	screen = resumed.waitFor(t, "Selected Answer 30 (full):\nfirst line\nsecond 界 line")
	if !strings.Contains(screen, "> 30 │ first line second 界 line") {
		t.Fatalf("multiline Custom Answer did not survive resume:\n%s", screen)
	}
	resumed.send(t, "q")
	resumed.waitForExit(t)
}

func TestEditorFallbackCommitsAtFinalSlotAndGrowsWorksheet(t *testing.T) {
	workingDir := t.TempDir()
	editor := writeEditorFixture(t, filepath.Join(t.TempDir(), "editor"), `#!/bin/sh
printf 'grown\nanswer' > "$1"
`)
	terminal := startTerminalWithEnvironment(t, workingDir, environmentOverrides{
		values:  map[string]string{"EDITOR": editor},
		removed: []string{"VISUAL"},
	}, "40")
	for selected := 41; selected <= 49; selected++ {
		terminal.send(t, "j")
		terminal.waitForSelection(t, selected)
	}

	terminal.send(t, "E")
	screen := terminal.waitForSelection(t, 50)
	if !strings.Contains(screen, "11 Answer Slots") || !strings.Contains(screen, "  49 │ grown answer") {
		t.Fatalf("$EDITOR fallback did not commit and grow the Worksheet:\n%s", screen)
	}
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestExternalEditorErrorsAreActionableAndLeaveAnswerUnchanged(t *testing.T) {
	fixtureDir := t.TempDir()
	nonzero := writeEditorFixture(t, filepath.Join(fixtureDir, "nonzero-editor"), "#!/bin/sh\nexit 23\n")
	removesDraft := writeEditorFixture(t, filepath.Join(fixtureDir, "remove-draft-editor"), "#!/bin/sh\nrm -- \"$1\"\n")
	tests := []struct {
		name   string
		env    environmentOverrides
		status string
	}{
		{
			name:   "missing configuration",
			env:    environmentOverrides{removed: []string{"VISUAL", "EDITOR"}},
			status: "set $VISUAL or $EDITOR to an executable path",
		},
		{
			name: "launch failure",
			env: environmentOverrides{
				values:  map[string]string{"VISUAL": filepath.Join(fixtureDir, "missing-editor")},
				removed: []string{"EDITOR"},
			},
			status: "External editor failed; Answer Slot unchanged",
		},
		{
			name: "non-zero exit",
			env: environmentOverrides{
				values:  map[string]string{"VISUAL": nonzero},
				removed: []string{"EDITOR"},
			},
			status: "exit status 23",
		},
		{
			name: "read failure",
			env: environmentOverrides{
				values:  map[string]string{"VISUAL": removesDraft},
				removed: []string{"EDITOR"},
			},
			status: "read saved draft",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			workingDir := t.TempDir()
			terminal := startTerminalWithEnvironment(t, workingDir, test.env, "60")
			terminal.send(t, "r")
			terminal.waitForSelection(t, 61)
			terminal.send(t, "k")
			terminal.waitForSelection(t, 60)

			terminal.send(t, "E")
			screen := terminal.waitFor(t, test.status)
			if !strings.Contains(screen, "> 60 │ recommended") || !strings.Contains(screen, "Selected Answer 60 (full):\nrecommended") {
				t.Fatalf("editor error changed the selected Answer Slot:\n%s", screen)
			}
			assertPublicAnswers(t, worksheetDatabasePath(workingDir, "untitled"), map[int]string{60: "recommended"})
			assertUndoRestoresAnswer(t, terminal, 60, "")
			terminal.send(t, "q")
			terminal.waitForExit(t)
			assertPublicAnswers(t, worksheetDatabasePath(workingDir, "untitled"), map[int]string{})
		})
	}
}

func writeEditorFixture(t *testing.T, path, source string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(source), 0o700); err != nil {
		t.Fatalf("write editor fixture: %v", err)
	}
	return path
}

func writeConfigFixture(t *testing.T, configHome, contents string) string {
	t.Helper()
	configDirectory := filepath.Join(configHome, "grill-tui")
	if err := os.MkdirAll(configDirectory, 0o700); err != nil {
		t.Fatalf("create configuration fixture directory: %v", err)
	}
	configPath := filepath.Join(configDirectory, "config.toml")
	if err := os.WriteFile(configPath, []byte(contents), 0o600); err != nil {
		t.Fatalf("write configuration fixture: %v", err)
	}
	return configPath
}

func TestFinalPresetCommitGrowsAndScrollsWorksheetAndResumeRestoresPosition(t *testing.T) {
	workingDir := t.TempDir()
	terminal := startTerminal(t, workingDir, "1")

	for selected := 2; selected <= 11; selected++ {
		terminal.send(t, "r")
		terminal.waitForSelection(t, selected)
	}

	terminal.waitFor(t, "11 Answer Slots")
	terminal.send(t, "q")
	terminal.waitForExit(t)

	resumedAtEnd := startTerminal(t, workingDir, "11")
	resumedAtEnd.waitForSelection(t, 11)
	screen := resumedAtEnd.waitFor(t, "Selected Answer 11 (full):")
	assertVisibleAnswerSlotRange(t, screen, 1, 11)
	for number := 2; number <= 10; number++ {
		if !strings.Contains(screen, fmt.Sprintf("  %d │ recommended", number)) {
			t.Fatalf("resumed Worksheet lost Preset Answer %d:\n%s", number, screen)
		}
	}
	if !regexp.MustCompile(`(?m)^> 11 │ *$`).MatchString(screen) {
		t.Fatalf("grown Answer Slot is not selected and empty after resume:\n%s", screen)
	}

	for selected := 10; selected >= 1; selected-- {
		resumedAtEnd.send(t, "k")
		resumedAtEnd.waitForSelection(t, selected)
	}
	resumedAtEnd.send(t, "q")
	resumedAtEnd.waitForExit(t)

	resumedAtStart := startTerminal(t, workingDir, "1")
	resumedAtStart.waitForSelection(t, 1)
	screen = resumedAtStart.waitFor(t, "Selected Answer 1 (full):")
	assertVisibleAnswerSlotRange(t, screen, 1, 11)
	for number := 1; number <= 10; number++ {
		if !strings.Contains(screen, fmt.Sprintf("%d │ recommended", number)) {
			t.Fatalf("resumed Worksheet lost Preset Answer %d:\n%s", number, screen)
		}
	}
	for selected := 2; selected <= 11; selected++ {
		resumedAtStart.send(t, "j")
		resumedAtStart.waitForSelection(t, selected)
	}
	resumedAtStart.send(t, "q")
	resumedAtStart.waitForExit(t)

	resumedAfterNavigation := startTerminal(t, workingDir, "11")
	resumedAfterNavigation.waitForSelection(t, 11)
	screen = resumedAfterNavigation.waitFor(t, "Selected Answer 11 (full):")
	if !strings.Contains(screen, "11 Answer Slots") {
		t.Fatalf("navigation grew the Worksheet instead of preserving 11 slots:\n%s", screen)
	}
	assertVisibleAnswerSlotRange(t, screen, 1, 11)
	resumedAfterNavigation.send(t, "q")
	resumedAfterNavigation.waitForExit(t)
}

func assertVisibleAnswerSlotRange(t *testing.T, screen string, first, last int) {
	t.Helper()
	slots := answerSlotLinePattern.FindAllStringSubmatch(screen, -1)
	if len(slots) != last-first+1 || slots[0][1] != fmt.Sprintf("%d", first) || slots[len(slots)-1][1] != fmt.Sprintf("%d", last) {
		t.Fatalf("visible Answer Slots do not span %d through %d:\n%s", first, last, screen)
	}
}

func latestRenderedAnswer(t *testing.T, screen string, number int) string {
	t.Helper()
	pattern := regexp.MustCompile(fmt.Sprintf(`(?m)^[ >] %d │(.*)$`, number))
	matches := pattern.FindAllStringSubmatch(screen, -1)
	if len(matches) == 0 {
		t.Fatalf("Answer Slot %d is missing from rendered output:\n%s", number, screen)
	}
	return strings.TrimPrefix(matches[len(matches)-1][1], " ")
}

func assertUndoRestoresAnswer(t *testing.T, terminal *testTerminal, number int, wantAnswer string) {
	t.Helper()
	terminal.send(t, "u")
	screen := terminal.waitFor(t, fmt.Sprintf("Undid Answer Slot %d", number))
	if answer := latestRenderedAnswer(t, screen, number); answer != wantAnswer {
		t.Fatalf("undo restored Answer Slot %d to %q, want %q:\n%s", number, answer, wantAnswer, screen)
	}
	selections := selectedAnswerSlotPattern.FindAllStringSubmatch(screen, -1)
	if selections[len(selections)-1][1] != fmt.Sprintf("%d", number) {
		t.Fatalf("undo did not return selection to Answer Slot %d:\n%s", number, screen)
	}
}

func TestLongAnswerUsesLedgerWidthAndFullPreview(t *testing.T) {
	workingDir := t.TempDir()
	longAnswer := "wide " + strings.Repeat("界", 30)
	installWorksheetFixture(t, workingDir, filepath.Join("testdata", "long-answer-worksheet.json"))

	terminal := startTerminal(t, workingDir, "20")
	screen := terminal.waitFor(t, longAnswer)
	terminal.send(t, "q")
	terminal.waitForExit(t)

	gridAnswerPattern := regexp.MustCompile(`(?m)^> 20 │ (.*)$`)
	match := gridAnswerPattern.FindStringSubmatch(screen)
	if len(match) != 2 {
		t.Fatalf("selected Answer Slot is missing from grid:\n%s", screen)
	}
	if match[1] != longAnswer {
		t.Fatalf("readable ledger shortened fitting answer: %q", match[1])
	}
	if width := runewidth.StringWidth(match[1]); width > 93 {
		t.Fatalf("grid answer display width = %d, want at most 93: %q", width, match[1])
	}
	preview := "Selected Answer 20 (full):\n" + longAnswer
	if !strings.Contains(screen, preview) {
		t.Fatalf("full selected answer preview is missing; want %q:\n%s", preview, screen)
	}
}

func TestCopyAliasesSendCanonicalAnswerList(t *testing.T) {
	for _, key := range []string{"s", "\x13", "C", "Y"} {
		t.Run(fmt.Sprintf("key-%q", key), func(t *testing.T) {
			workingDir := t.TempDir()
			installCopyAnswerListFixture(t, workingDir)
			fixtureDir := t.TempDir()
			capturePath := filepath.Join(fixtureDir, "clipboard")
			writeEditorFixture(t, filepath.Join(fixtureDir, "wl-copy"), "#!/bin/sh\n/bin/cat > \"$CAPTURE\"\n")

			terminal := startTerminalWithEnvironment(t, workingDir, environmentOverrides{values: map[string]string{
				"PATH":            fixtureDir,
				"WAYLAND_DISPLAY": "wayland-test",
				"CAPTURE":         capturePath,
			}}, "998")
			copyAndExit(t, terminal, key, "Answer List copied")

			copied, err := os.ReadFile(capturePath)
			if err != nil {
				t.Fatalf("read Wayland clipboard capture: %v", err)
			}
			if string(copied) != exactAnswerListFixture {
				t.Fatalf("copied Answer List = %q, want %q", copied, exactAnswerListFixture)
			}
			if result := runCLI(t, workingDir, environmentOverrides{}, "result", "--answers"); result.err != nil || result.stderr != "" || result.stdout != string(copied) {
				t.Fatalf("result --answers = %#v, want exact copied Answer List", result)
			}
		})
	}
}

func TestCopyWithNoAnswersLeavesClipboardUnchanged(t *testing.T) {
	fixtureDir := t.TempDir()
	capturePath := filepath.Join(fixtureDir, "clipboard")
	if err := os.WriteFile(capturePath, []byte("keep this"), 0o600); err != nil {
		t.Fatalf("seed clipboard capture: %v", err)
	}
	writeEditorFixture(t, filepath.Join(fixtureDir, "wl-copy"), "#!/bin/sh\n/bin/cat > \"$CAPTURE\"\n")

	terminal := startTerminalWithEnvironment(t, t.TempDir(), environmentOverrides{values: map[string]string{
		"PATH":            fixtureDir,
		"WAYLAND_DISPLAY": "wayland-test",
		"CAPTURE":         capturePath,
	}}, "20")
	copyAndExit(t, terminal, "s", "No answers to copy; clipboard unchanged")

	copied, err := os.ReadFile(capturePath)
	if err != nil {
		t.Fatalf("read clipboard capture: %v", err)
	}
	if string(copied) != "keep this" {
		t.Fatalf("clipboard changed to %q, want existing content preserved", copied)
	}
}

func TestWSLClipboardTakesPrecedenceAndReceivesUTF16LEWithCRLF(t *testing.T) {
	workingDir := t.TempDir()
	installCopyAnswerListFixture(t, workingDir)
	fixtureDir := t.TempDir()
	clipCapture := filepath.Join(fixtureDir, "clip-capture")
	waylandCapture := filepath.Join(fixtureDir, "wayland-capture")
	writeEditorFixture(t, filepath.Join(fixtureDir, "clip.exe"), "#!/bin/sh\n/bin/cat > \"$CLIP_CAPTURE\"\n")
	writeEditorFixture(t, filepath.Join(fixtureDir, "wl-copy"), "#!/bin/sh\n/bin/cat > \"$WAYLAND_CAPTURE\"\n")

	terminal := startTerminalWithEnvironment(t, workingDir, environmentOverrides{values: map[string]string{
		"PATH":            fixtureDir,
		"WSL_DISTRO_NAME": "Test Linux",
		"WAYLAND_DISPLAY": "wayland-test",
		"CLIP_CAPTURE":    clipCapture,
		"WAYLAND_CAPTURE": waylandCapture,
	}}, "998")
	copyAndExit(t, terminal, "s", "Answer List copied using clip.exe")

	copied, err := os.ReadFile(clipCapture)
	if err != nil {
		t.Fatalf("read WSL clipboard capture: %v", err)
	}
	wantText := "998. alpha\r\n1000. first 界\r\n      second line"
	codeUnits := utf16.Encode([]rune(wantText))
	want := make([]byte, len(codeUnits)*2)
	for index, codeUnit := range codeUnits {
		binary.LittleEndian.PutUint16(want[index*2:], codeUnit)
	}
	if !bytes.Equal(copied, want) {
		t.Fatalf("clip.exe stdin bytes = %x, want UTF-16LE bytes %x", copied, want)
	}
	if _, err := os.Stat(waylandCapture); !os.IsNotExist(err) {
		t.Fatalf("wl-copy ran despite WSL precedence; stat error = %v", err)
	}
}

func TestClipboardFailureFallsBackToNextEnvironmentBackend(t *testing.T) {
	workingDir := t.TempDir()
	installCopyAnswerListFixture(t, workingDir)
	fixtureDir := t.TempDir()
	waylandCapture := filepath.Join(fixtureDir, "wayland-capture")
	writeEditorFixture(t, filepath.Join(fixtureDir, "clip.exe"), "#!/bin/sh\nexit 23\n")
	writeEditorFixture(t, filepath.Join(fixtureDir, "wl-copy"), "#!/bin/sh\n/bin/cat > \"$WAYLAND_CAPTURE\"\n")

	terminal := startTerminalWithEnvironment(t, workingDir, environmentOverrides{values: map[string]string{
		"PATH":            fixtureDir,
		"WSL_DISTRO_NAME": "Test Linux",
		"WAYLAND_DISPLAY": "wayland-test",
		"WAYLAND_CAPTURE": waylandCapture,
	}}, "998")
	copyAndExit(t, terminal, "s", "Answer List copied using wl-copy")

	copied, err := os.ReadFile(waylandCapture)
	if err != nil {
		t.Fatalf("read Wayland fallback capture: %v", err)
	}
	if string(copied) != exactAnswerListFixture {
		t.Fatalf("Wayland fallback received %q", copied)
	}
}

func TestClipboardLaunchFailureFallsBackToNextEnvironmentBackend(t *testing.T) {
	workingDir := t.TempDir()
	installCopyAnswerListFixture(t, workingDir)
	fixtureDir := t.TempDir()
	xclipCapture := filepath.Join(fixtureDir, "xclip-capture")
	writeEditorFixture(t, filepath.Join(fixtureDir, "wl-copy"), "not an executable format\n")
	writeEditorFixture(t, filepath.Join(fixtureDir, "xclip"), "#!/bin/sh\n/bin/cat > \"$XCLIP_CAPTURE\"\n")

	terminal := startTerminalWithEnvironment(t, workingDir, environmentOverrides{
		values: map[string]string{
			"PATH":            fixtureDir,
			"WAYLAND_DISPLAY": "wayland-test",
			"DISPLAY":         ":99",
			"XCLIP_CAPTURE":   xclipCapture,
		},
		removed: []string{"WSL_DISTRO_NAME", "WSL_INTEROP"},
	}, "998")
	copyAndExit(t, terminal, "s", "Answer List copied using xclip")

	copied, err := os.ReadFile(xclipCapture)
	if err != nil {
		t.Fatalf("read X11 fallback capture: %v", err)
	}
	if string(copied) != exactAnswerListFixture {
		t.Fatalf("xclip received %q", copied)
	}
}

func TestClipboardWriteFailureFallsBackToNextEnvironmentBackend(t *testing.T) {
	workingDir := t.TempDir()
	largeAnswer := strings.Repeat("a", 1<<20)
	installWorksheetThroughCLI(t, workingDir, 1, map[int]string{1: largeAnswer}, 2)

	fixtureDir := t.TempDir()
	xclipCapture := filepath.Join(fixtureDir, "xclip-capture")
	writeEditorFixture(t, filepath.Join(fixtureDir, "wl-copy"), "#!/bin/sh\nexec 0<&-\n/bin/sleep 0.2\n")
	writeEditorFixture(t, filepath.Join(fixtureDir, "xclip"), "#!/bin/sh\n/bin/cat > \"$XCLIP_CAPTURE\"\n")

	terminal := startTerminalWithEnvironment(t, workingDir, environmentOverrides{
		values: map[string]string{
			"PATH":            fixtureDir,
			"WAYLAND_DISPLAY": "wayland-test",
			"DISPLAY":         ":99",
			"XCLIP_CAPTURE":   xclipCapture,
		},
		removed: []string{"WSL_DISTRO_NAME", "WSL_INTEROP"},
	}, "2")
	copyAndExit(t, terminal, "s", "Answer List copied using xclip")

	copied, err := os.ReadFile(xclipCapture)
	if err != nil {
		t.Fatalf("read X11 fallback capture: %v", err)
	}
	want := "1. " + largeAnswer
	if string(copied) != want {
		t.Fatalf("xclip received %d bytes, want %d", len(copied), len(want))
	}
}

func TestX11ClipboardPrefersXclipWithClipboardSelection(t *testing.T) {
	workingDir := t.TempDir()
	installCopyAnswerListFixture(t, workingDir)
	fixtureDir := t.TempDir()
	xclipCapture := filepath.Join(fixtureDir, "xclip-capture")
	argsCapture := filepath.Join(fixtureDir, "args-capture")
	xselCapture := filepath.Join(fixtureDir, "xsel-capture")
	writeEditorFixture(t, filepath.Join(fixtureDir, "xclip"), "#!/bin/sh\nprintf '%s' \"$*\" > \"$ARGS_CAPTURE\"\n/bin/cat > \"$XCLIP_CAPTURE\"\n")
	writeEditorFixture(t, filepath.Join(fixtureDir, "xsel"), "#!/bin/sh\n/bin/cat > \"$XSEL_CAPTURE\"\n")

	terminal := startTerminalWithEnvironment(t, workingDir, environmentOverrides{
		values: map[string]string{
			"PATH":          fixtureDir,
			"DISPLAY":       ":99",
			"XCLIP_CAPTURE": xclipCapture,
			"ARGS_CAPTURE":  argsCapture,
			"XSEL_CAPTURE":  xselCapture,
		},
		removed: []string{"WSL_DISTRO_NAME", "WSL_INTEROP", "WAYLAND_DISPLAY"},
	}, "998")
	copyAndExit(t, terminal, "s", "Answer List copied using xclip")

	copied, err := os.ReadFile(xclipCapture)
	if err != nil {
		t.Fatalf("read xclip capture: %v", err)
	}
	if string(copied) != exactAnswerListFixture {
		t.Fatalf("xclip received %q", copied)
	}
	args, err := os.ReadFile(argsCapture)
	if err != nil {
		t.Fatalf("read xclip args: %v", err)
	}
	if string(args) != "-selection clipboard" {
		t.Fatalf("xclip args = %q, want %q", args, "-selection clipboard")
	}
	if _, err := os.Stat(xselCapture); !os.IsNotExist(err) {
		t.Fatalf("xsel ran despite xclip precedence; stat error = %v", err)
	}
}

func TestX11ClipboardFallsBackFromXclipToXsel(t *testing.T) {
	workingDir := t.TempDir()
	installCopyAnswerListFixture(t, workingDir)
	fixtureDir := t.TempDir()
	xselCapture := filepath.Join(fixtureDir, "xsel-capture")
	argsCapture := filepath.Join(fixtureDir, "args-capture")
	writeEditorFixture(t, filepath.Join(fixtureDir, "xclip"), "#!/bin/sh\nexit 17\n")
	writeEditorFixture(t, filepath.Join(fixtureDir, "xsel"), "#!/bin/sh\nprintf '%s' \"$*\" > \"$ARGS_CAPTURE\"\n/bin/cat > \"$XSEL_CAPTURE\"\n")

	terminal := startTerminalWithEnvironment(t, workingDir, environmentOverrides{
		values: map[string]string{
			"PATH":         fixtureDir,
			"DISPLAY":      ":99",
			"XSEL_CAPTURE": xselCapture,
			"ARGS_CAPTURE": argsCapture,
		},
		removed: []string{"WSL_DISTRO_NAME", "WSL_INTEROP", "WAYLAND_DISPLAY"},
	}, "998")
	copyAndExit(t, terminal, "s", "Answer List copied using xsel")

	copied, err := os.ReadFile(xselCapture)
	if err != nil {
		t.Fatalf("read xsel capture: %v", err)
	}
	if string(copied) != exactAnswerListFixture {
		t.Fatalf("xsel received %q", copied)
	}
	args, err := os.ReadFile(argsCapture)
	if err != nil {
		t.Fatalf("read xsel args: %v", err)
	}
	if string(args) != "--clipboard --input" {
		t.Fatalf("xsel args = %q, want %q", args, "--clipboard --input")
	}
}

func TestClipboardFallsBackToOSC52(t *testing.T) {
	workingDir := t.TempDir()
	installCopyAnswerListFixture(t, workingDir)
	terminal := startTerminalWithEnvironment(t, workingDir, environmentOverrides{
		values: map[string]string{"PATH": t.TempDir()},
		removed: []string{
			"WSL_DISTRO_NAME", "WSL_INTEROP", "WAYLAND_DISPLAY", "DISPLAY",
		},
	}, "998")

	copyAndExit(t, terminal, "s", "Answer List copied using OSC 52")

	wantSequence := "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(exactAnswerListFixture)) + "\a"
	if output := terminal.output.String(); !strings.Contains(output, wantSequence) {
		t.Fatalf("terminal output does not contain exact OSC 52 sequence %q; output: %q", wantSequence, output)
	}
}

func TestWaylandClipboardTakesPrecedenceOverX11(t *testing.T) {
	workingDir := t.TempDir()
	installCopyAnswerListFixture(t, workingDir)
	fixtureDir := t.TempDir()
	waylandCapture := filepath.Join(fixtureDir, "wayland-capture")
	xclipCapture := filepath.Join(fixtureDir, "xclip-capture")
	writeEditorFixture(t, filepath.Join(fixtureDir, "wl-copy"), "#!/bin/sh\n/bin/cat > \"$WAYLAND_CAPTURE\"\n")
	writeEditorFixture(t, filepath.Join(fixtureDir, "xclip"), "#!/bin/sh\n/bin/cat > \"$XCLIP_CAPTURE\"\n")

	terminal := startTerminalWithEnvironment(t, workingDir, environmentOverrides{
		values: map[string]string{
			"PATH":            fixtureDir,
			"WAYLAND_DISPLAY": "wayland-test",
			"DISPLAY":         ":99",
			"WAYLAND_CAPTURE": waylandCapture,
			"XCLIP_CAPTURE":   xclipCapture,
		},
		removed: []string{"WSL_DISTRO_NAME", "WSL_INTEROP"},
	}, "998")
	copyAndExit(t, terminal, "s", "Answer List copied using wl-copy")

	if _, err := os.Stat(waylandCapture); err != nil {
		t.Fatalf("Wayland clipboard did not run: %v", err)
	}
	if _, err := os.Stat(xclipCapture); !os.IsNotExist(err) {
		t.Fatalf("xclip ran despite Wayland precedence; stat error = %v", err)
	}
}

func TestCopyFailureIsActionableAndLeavesWorksheetUnchanged(t *testing.T) {
	workingDir := t.TempDir()
	installCopyAnswerListFixture(t, workingDir)
	statePath := worksheetDatabasePath(workingDir, "untitled")
	before := runCLI(t, workingDir, environmentOverrides{}, "result", "--answers")
	if before.err != nil {
		t.Fatalf("read Worksheet before failed copy: %#v", before)
	}
	fixtureDir := t.TempDir()
	for _, executable := range []string{"wl-copy", "xclip", "xsel"} {
		writeEditorFixture(t, filepath.Join(fixtureDir, executable), "#!/bin/sh\nexit 19\n")
	}

	terminal := startTerminalWithEnvironment(t, workingDir, environmentOverrides{
		values: map[string]string{
			"PATH":            fixtureDir,
			"TERM":            "dumb",
			"WAYLAND_DISPLAY": "wayland-test",
			"DISPLAY":         ":99",
		},
		removed: []string{"WSL_DISTRO_NAME", "WSL_INTEROP"},
	}, "998")
	terminal.send(t, "v ")
	terminal.waitFor(t, "Chosen: 1")
	terminal.send(t, "s")
	screen := terminal.waitFor(t, "Could not copy Answer List: all backends failed")
	if !strings.Contains(screen, "check clipboard tools or OSC 52 support") {
		t.Fatalf("failed-copy status is not actionable:\n%s", screen)
	}
	terminal.waitForSelection(t, 999)
	after := runCLI(t, workingDir, environmentOverrides{}, "result", "--answers")
	if after.err != nil || after.stderr != "" || after.stdout != before.stdout {
		t.Fatalf("failed copy changed Answer List\nbefore: %#v\nafter: %#v", before, after)
	}
	terminal.send(t, "\x1b")
	terminal.waitFor(t, "Normal Mode")
	assertUndoRestoresAnswer(t, terminal, 1000, "")
	terminal.send(t, "q")
	terminal.waitForExit(t)
	assertPublicAnswers(t, statePath, map[int]string{998: "alpha"})
}

func installCopyAnswerListFixture(t *testing.T, workingDir string) {
	t.Helper()
	installWorksheetFixture(t, workingDir, filepath.Join("testdata", "copy-answer-list-worksheet.json"))
}

func copyAndExit(t *testing.T, terminal *testTerminal, key, status string) string {
	t.Helper()
	terminal.send(t, "vggf")
	terminal.waitFor(t, "Choose Mode")
	terminal.send(t, key)
	screen := terminal.waitFor(t, status)
	terminal.send(t, "q")
	terminal.waitForExit(t)
	return screen
}

func installWorksheetFixture(t *testing.T, workingDir, fixturePath string) {
	t.Helper()
	fixture, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("read Worksheet fixture: %v", err)
	}
	var document worksheetDocument
	if err := json.Unmarshal(fixture, &document); err != nil {
		t.Fatalf("decode Worksheet fixture: %v", err)
	}
	if len(document.Slots) == 0 || document.Selected < 0 || document.Selected >= len(document.Slots) {
		t.Fatalf("invalid Worksheet fixture: %#v", document)
	}
	answers := make(map[int]string)
	for _, slot := range document.Slots {
		if slot.Answer != "" {
			answers[slot.Number] = slot.Answer
		}
	}
	installWorksheetThroughCLI(t, workingDir, document.Slots[0].Number, answers, document.Slots[document.Selected].Number)
}

func installWorksheetThroughCLI(t *testing.T, workingDir string, firstNumber int, answers map[int]string, selectedNumber int) {
	t.Helper()
	fixtureDirectory := t.TempDir()
	editorPath := filepath.Join(fixtureDirectory, "fixture-editor")
	writeEditorFixture(t, editorPath, `#!/bin/sh
set -eu
index_file="$FIXTURE_EDITOR_DIRECTORY/index"
index=0
if [ -f "$index_file" ]; then
    IFS= read -r index < "$index_file"
fi
/bin/cat "$FIXTURE_EDITOR_DIRECTORY/answer-$index" > "$1"
index=$((index + 1))
printf '%s\n' "$index" > "$index_file"
`)
	numbers := make([]int, 0, len(answers))
	for number := range answers {
		numbers = append(numbers, number)
	}
	slices.Sort(numbers)
	for index, number := range numbers {
		if err := os.WriteFile(filepath.Join(fixtureDirectory, fmt.Sprintf("answer-%d", index)), []byte(answers[number]), 0o600); err != nil {
			t.Fatalf("write Answer Slot fixture %d: %v", number, err)
		}
	}
	terminal := startTerminalWithEnvironment(t, workingDir, environmentOverrides{values: map[string]string{
		"VISUAL":                   editorPath,
		"FIXTURE_EDITOR_DIRECTORY": fixtureDirectory,
	}}, strconv.Itoa(firstNumber))
	currentNumber := firstNumber
	for _, number := range numbers {
		for currentNumber < number {
			terminal.send(t, "j")
			currentNumber++
			terminal.waitForSelection(t, currentNumber)
		}
		terminal.send(t, "E")
		currentNumber = number + 1
		terminal.waitForSelection(t, currentNumber)
	}
	for currentNumber > selectedNumber {
		terminal.send(t, "k")
		currentNumber--
		terminal.waitForSelection(t, currentNumber)
	}
	for currentNumber < selectedNumber {
		terminal.send(t, "j")
		currentNumber++
		terminal.waitForSelection(t, currentNumber)
	}
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

type testTerminal struct {
	cmd    *exec.Cmd
	pty    *os.File
	output synchronizedBuffer
	done   chan error
}

type synchronizedBuffer struct {
	mutex  sync.Mutex
	buffer bytes.Buffer
}

func (buffer *synchronizedBuffer) Write(data []byte) (int, error) {
	buffer.mutex.Lock()
	defer buffer.mutex.Unlock()
	return buffer.buffer.Write(data)
}

func (buffer *synchronizedBuffer) String() string {
	buffer.mutex.Lock()
	defer buffer.mutex.Unlock()
	return buffer.buffer.String()
}

func (buffer *synchronizedBuffer) StringFrom(offset int) string {
	buffer.mutex.Lock()
	defer buffer.mutex.Unlock()
	contents := buffer.buffer.String()
	if offset > len(contents) {
		return ""
	}
	return contents[offset:]
}

func startTerminal(t *testing.T, workingDir string, args ...string) *testTerminal {
	return startTerminalWithEnvironment(t, workingDir, environmentOverrides{}, args...)
}

type environmentOverrides struct {
	values  map[string]string
	removed []string
}

type commandResult struct {
	stdout string
	stderr string
	err    error
}

func runCLI(t *testing.T, workingDir string, overrides environmentOverrides, args ...string) commandResult {
	t.Helper()
	command := exec.Command(grillTUIBinary, args...)
	command.Dir = workingDir
	command.Env = overriddenEnvironment(t, overrides)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err := command.Run()
	return commandResult{stdout: stdout.String(), stderr: stderr.String(), err: err}
}

func assertFileContentsAndMode(t *testing.T, path, wantContents string, wantMode os.FileMode) {
	t.Helper()
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if string(contents) != wantContents {
		t.Fatalf("%s contents = %q, want %q", path, contents, wantContents)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	if info.Mode().Perm() != wantMode {
		t.Fatalf("%s mode = %04o, want %04o", path, info.Mode().Perm(), wantMode)
	}
}

func startTerminalWithEnvironment(t *testing.T, workingDir string, overrides environmentOverrides, args ...string) *testTerminal {
	t.Helper()
	cmd := exec.Command(grillTUIBinary, args...)
	cmd.Dir = workingDir
	cmd.Env = overriddenEnvironment(t, overrides)

	ptyFile, err := pty.Start(cmd)
	if err != nil {
		t.Fatalf("start grill-tui in PTY: %v", err)
	}
	if err := pty.Setsize(ptyFile, &pty.Winsize{Rows: 30, Cols: 100}); err != nil {
		_ = ptyFile.Close()
		t.Fatalf("size PTY: %v", err)
	}

	terminal := &testTerminal{cmd: cmd, pty: ptyFile, done: make(chan error, 1)}
	t.Cleanup(func() {
		_ = terminal.pty.Close()
		if terminal.cmd.Process != nil {
			_ = terminal.cmd.Process.Kill()
		}
	})
	go func() {
		_, _ = io.Copy(&terminal.output, ptyFile)
	}()
	go func() { terminal.done <- cmd.Wait() }()
	deadline := time.Now().Add(terminalWaitTimeout)
	repliedToBackgroundQuery := false
	repliedToForegroundQuery := false
	cursorReplies := 0
	for time.Now().Before(deadline) {
		output := terminal.output.String()
		if !repliedToBackgroundQuery && strings.Contains(output, "\x1b]11;?") {
			_, _ = ptyFile.WriteString("\x1b]11;rgb:0000/0000/0000\x1b\\")
			repliedToBackgroundQuery = true
		}
		if !repliedToForegroundQuery && strings.Contains(output, "\x1b]10;?") {
			_, _ = ptyFile.WriteString("\x1b]10;rgb:ffff/ffff/ffff\x1b\\")
			repliedToForegroundQuery = true
		}
		for cursorReplies < strings.Count(output, "\x1b[6n") {
			_, _ = ptyFile.WriteString("\x1b[1;1R")
			cursorReplies++
		}
		if strings.Contains(cleanTerminalOutput(output), "Grill TUI") {
			return terminal
		}
		select {
		case err := <-terminal.done:
			t.Fatalf("grill-tui exited before its initial screen: %v; output: %q", err, output)
		default:
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("grill-tui did not render its initial screen; output: %q", terminal.output.String())
	return terminal
}

func overriddenEnvironment(t *testing.T, overrides environmentOverrides) []string {
	t.Helper()
	environment := make(map[string]string)
	for _, entry := range os.Environ() {
		name, value, found := strings.Cut(entry, "=")
		if found {
			environment[name] = value
		}
	}
	for _, name := range overrides.removed {
		delete(environment, name)
	}
	for name, value := range overrides.values {
		environment[name] = value
	}
	if _, overridden := overrides.values["XDG_CONFIG_HOME"]; !overridden {
		environment["XDG_CONFIG_HOME"] = t.TempDir()
	}
	if _, overridden := overrides.values["TERM"]; !overridden {
		environment["TERM"] = "xterm-256color"
	}
	if _, overridden := overrides.values["NO_COLOR"]; !overridden {
		environment["NO_COLOR"] = "1"
	}
	configured := make([]string, 0, len(environment))
	for name, value := range environment {
		configured = append(configured, name+"="+value)
	}
	return configured
}

func startTerminalWithEnv(t *testing.T, workingDir string, environment []string, args ...string) *testTerminal {
	t.Helper()
	values := make(map[string]string, len(environment))
	for _, entry := range environment {
		name, value, found := strings.Cut(entry, "=")
		if !found {
			t.Fatalf("environment override %q is not NAME=value", entry)
		}
		values[name] = value
	}
	return startTerminalWithEnvironment(t, workingDir, environmentOverrides{values: values}, args...)
}

func (terminal *testTerminal) send(t *testing.T, input string) {
	t.Helper()
	if _, err := terminal.pty.WriteString(input); err != nil {
		t.Fatalf("send %q: %v", input, err)
	}
}

func (terminal *testTerminal) resize(t *testing.T, width, height uint16) {
	t.Helper()
	if err := pty.Setsize(terminal.pty, &pty.Winsize{Rows: height, Cols: width}); err != nil {
		t.Fatalf("resize PTY to %d×%d: %v", width, height, err)
	}
}

func (terminal *testTerminal) waitForAfter(t *testing.T, offset int, text string) string {
	t.Helper()
	return terminal.waitForScreenAfter(t, offset, func(screen string) error {
		if !strings.Contains(screen, text) {
			return fmt.Errorf("screen lacks %q", text)
		}
		return nil
	})
}

// waitForScreenAfter waits until output written after offset has settled into a screen that
// check accepts. Use it when the awaited text also appears in a frame that does not yet reflect
// the input: on resize, Bubble Tea clears and may repaint the previous View before Update
// renders the new size, so a resize test must wait for the layout it asserts.
func (terminal *testTerminal) waitForScreenAfter(t *testing.T, offset int, check func(screen string) error) string {
	t.Helper()
	deadline := time.Now().Add(terminalWaitTimeout)
	lastLength := -1
	stableSince := time.Now()
	problem := errors.New("no output after the offset")
	for time.Now().Before(deadline) {
		raw := terminal.output.String()
		if len(raw) != lastLength {
			lastLength = len(raw)
			stableSince = time.Now()
		}
		output := cleanTerminalOutput(raw)
		if len(raw) > offset && time.Since(stableSince) >= 20*time.Millisecond {
			if problem = check(output); problem == nil {
				return output
			}
		}
		select {
		case err := <-terminal.done:
			t.Fatalf("grill-tui exited before an accepted screen (%v): %v; output:\n%s", problem, err, output)
		default:
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for an accepted screen: %v; output:\n%s", problem, cleanTerminalOutput(terminal.output.StringFrom(offset)))
	return ""
}

func (terminal *testTerminal) waitFor(t *testing.T, text string) string {
	t.Helper()
	return terminal.waitForAfter(t, 0, text)
}

func (terminal *testTerminal) waitForSelection(t *testing.T, number int) string {
	t.Helper()
	want := fmt.Sprintf("%d", number)
	deadline := time.Now().Add(terminalWaitTimeout)
	lastLength := -1
	stableSince := time.Now()
	for time.Now().Before(deadline) {
		raw := terminal.output.String()
		if len(raw) != lastLength {
			lastLength = len(raw)
			stableSince = time.Now()
		}
		output := cleanTerminalOutput(raw)
		selections := selectedAnswerSlotPattern.FindAllStringSubmatch(output, -1)
		if time.Since(stableSince) >= 20*time.Millisecond && len(selections) > 0 && selections[len(selections)-1][1] == want {
			return output
		}
		select {
		case err := <-terminal.done:
			t.Fatalf("grill-tui exited before selecting Answer Slot %s: %v; output:\n%s", want, err, output)
		default:
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for selected Answer Slot %s; output:\n%s", want, cleanTerminalOutput(terminal.output.String()))
	return ""
}

func (terminal *testTerminal) waitForExit(t *testing.T) {
	t.Helper()
	select {
	case err := <-terminal.done:
		if err != nil {
			t.Fatalf("grill-tui exited with error: %v; output:\n%s", err, cleanTerminalOutput(terminal.output.String()))
		}
	case <-time.After(terminalWaitTimeout):
		t.Fatalf("timed out waiting for grill-tui to exit; output:\n%s", cleanTerminalOutput(terminal.output.String()))
	}
}

var ansiSequence = regexp.MustCompile(`\x1b(?:\[[0-?]*[ -/]*[@-~]|\][^\x07]*(?:\x07|\x1b\\)|[()][0-2A-Z])`)
var sgrColorPattern = regexp.MustCompile(`\x1b\[(?:3[0-7]|38;)[0-9;]*m`)
var answerSlotLinePattern = regexp.MustCompile(`(?m)^ *[ >] ([0-9]+) │`)
var selectedAnswerSlotPattern = regexp.MustCompile(`(?m)^ *> ([0-9]+) │`)

// The renderer repaints a line whose content moved right by erasing from the line start to the
// cursor (EL 1). Captured from a 120→160 column resize: the stale frame's left cells must not
// survive under the recentered frame.
func TestCleanTerminalOutputErasesFromLineStart(t *testing.T) {
	stale := "\x1b[H\x1b[2J\x1b[5GGrill TUI — Worksheet · Normal Mode\n\x1b[5GActions: q quit"
	recentered := "\x1b[1;24H\x1b[1K Grill TUI — Worksheet · Normal Mode\x1b[2;24H\x1b[1K Actions: q quit"
	want := strings.Repeat(" ", 24) + "Grill TUI — Worksheet · Normal Mode\n" + strings.Repeat(" ", 24) + "Actions: q quit"
	if got := cleanTerminalOutput(stale + recentered); got != want {
		t.Fatalf("EL 1 left stale cells:\n got %q\nwant %q", got, want)
	}
}

func TestCleanTerminalOutputErasesFromScreenStart(t *testing.T) {
	got := cleanTerminalOutput("\x1b[Hfirst\r\nsecond line\r\nthird\x1b[2;3H\x1b[1J")
	if want := "\n   ond line\nthird"; got != want {
		t.Fatalf("ED 1 left stale cells: got %q, want %q", got, want)
	}
}

func cleanTerminalOutput(output string) string {
	if !strings.Contains(output, "\x1b[") {
		return strings.ReplaceAll(output, "\r", "")
	}
	const rows, columns = 200, 240
	screen := make([][]string, rows)
	blank := func(cells []string) {
		for index := range cells {
			cells[index] = " "
		}
	}
	for row := range screen {
		screen[row] = make([]string, columns)
		blank(screen[row])
	}
	row, column, savedRow, savedColumn := 0, 0, 0, 0
	scrollTop, scrollBottom := 0, rows-1
	scrollUp := func() {
		copy(screen[scrollTop:scrollBottom], screen[scrollTop+1:scrollBottom+1])
		screen[scrollBottom] = make([]string, columns)
		blank(screen[scrollBottom])
	}
	scrollDown := func() {
		copy(screen[scrollTop+1:scrollBottom+1], screen[scrollTop:scrollBottom])
		screen[scrollTop] = make([]string, columns)
		blank(screen[scrollTop])
	}
	var lastAlternate [][]string
	clearScreen := func() {
		for y := range screen {
			blank(screen[y])
		}
		row, column = 0, 0
	}
	parameters := func(sequence string) []int {
		sequence = strings.TrimLeft(sequence, "?><")
		if sequence == "" {
			return nil
		}
		parts := strings.Split(sequence, ";")
		values := make([]int, len(parts))
		for index, part := range parts {
			values[index], _ = strconv.Atoi(part)
		}
		return values
	}
	parameter := func(values []int, index, fallback int) int {
		if index >= len(values) || values[index] == 0 {
			return fallback
		}
		return values[index]
	}
	cloneScreen := func() [][]string {
		cloned := make([][]string, len(screen))
		for index := range screen {
			cloned[index] = append([]string(nil), screen[index]...)
		}
		return cloned
	}

	for index := 0; index < len(output); {
		if output[index] == '\x1b' {
			if index+1 >= len(output) {
				break
			}
			switch output[index+1] {
			case '[':
				end := index + 2
				for end < len(output) && (output[end] < 0x40 || output[end] > 0x7e) {
					end++
				}
				if end >= len(output) {
					index = len(output)
					continue
				}
				final := output[end]
				rawParameters := output[index+2 : end]
				values := parameters(rawParameters)
				switch final {
				case 'S':
					for count := 0; count < min(parameter(values, 0, 1), scrollBottom-scrollTop+1); count++ {
						scrollUp()
					}
				case 'T':
					for count := 0; count < min(parameter(values, 0, 1), scrollBottom-scrollTop+1); count++ {
						scrollDown()
					}
				case 'r':
					scrollTop = max(0, min(rows-1, parameter(values, 0, 1)-1))
					scrollBottom = max(scrollTop, min(rows-1, parameter(values, 1, rows)-1))
					row, column = 0, 0
				case 'H', 'f':
					row = parameter(values, 0, 1) - 1
					column = parameter(values, 1, 1) - 1
				case 'd':
					row = parameter(values, 0, 1) - 1
				case 'G':
					column = parameter(values, 0, 1) - 1
				case 'A':
					row -= parameter(values, 0, 1)
				case 'B':
					row += parameter(values, 0, 1)
				case 'C':
					column += parameter(values, 0, 1)
				case 'D':
					column -= parameter(values, 0, 1)
				case 'E':
					row += parameter(values, 0, 1)
					column = 0
				case 'F':
					row -= parameter(values, 0, 1)
					column = 0
				case 'J':
					switch parameter(values, 0, 0) {
					case 0:
						if row >= 0 && row < rows {
							blank(screen[row][max(0, column):])
							for y := row + 1; y < rows; y++ {
								blank(screen[y])
							}
						}
					case 1:
						for y := 0; y < row; y++ {
							blank(screen[y])
						}
						if row >= 0 && row < rows {
							blank(screen[row][:min(columns, column+1)])
						}
					case 2:
						clearScreen()
					}
				case 'M':
					if row >= 0 && row < rows {
						count := min(parameter(values, 0, 1), rows-row)
						copy(screen[row:], screen[row+count:])
						for y := rows - count; y < rows; y++ {
							screen[y] = make([]string, columns)
							blank(screen[y])
						}
					}
				case 'L':
					if row >= 0 && row < rows {
						count := min(parameter(values, 0, 1), rows-row)
						copy(screen[row+count:], screen[row:rows-count])
						for y := row; y < row+count; y++ {
							screen[y] = make([]string, columns)
							blank(screen[y])
						}
					}
				case 'K':
					if row >= 0 && row < rows {
						mode := parameter(values, 0, 0)
						if mode == 0 {
							blank(screen[row][max(0, column):])
						} else if mode == 1 {
							blank(screen[row][:min(columns, column+1)])
						} else if mode == 2 {
							blank(screen[row])
						}
					}
				case 's':
					savedRow, savedColumn = row, column
				case 'u':
					if rawParameters == "?" {
						break
					}
					row, column = savedRow, savedColumn
				case 'P':
					if row >= 0 && row < rows && column >= 0 && column < columns {
						count := min(parameter(values, 0, 1), columns-column)
						copy(screen[row][column:], screen[row][column+count:])
						blank(screen[row][columns-count:])
					}
				case 'X':
					if row >= 0 && row < rows && column >= 0 && column < columns {
						count := min(parameter(values, 0, 1), columns-column)
						blank(screen[row][column : column+count])
					}
				case 'h':
					if strings.Contains(rawParameters, "?1049") {
						lastAlternate = nil
						clearScreen()
					}
				case 'l':
					if strings.Contains(rawParameters, "?1049") {
						lastAlternate = cloneScreen()
					}
				}
				row = max(0, min(row, rows-1))
				column = max(0, min(column, columns-1))
				index = end + 1
				continue
			case ']':
				end := index + 2
				for end < len(output) && output[end] != '\a' && !(output[end] == '\x1b' && end+1 < len(output) && output[end+1] == '\\') {
					end++
				}
				if end < len(output) && output[end] == '\x1b' {
					end++
				}
				index = min(end+1, len(output))
				continue
			case 'M':
				if row == scrollTop {
					scrollDown()
				} else {
					row = max(0, row-1)
				}
			case 'D':
				if row == scrollBottom {
					scrollUp()
				} else {
					row = min(rows-1, row+1)
				}
			case '7':
				savedRow, savedColumn = row, column
			case '8':
				row, column = savedRow, savedColumn
			}
			index += 2
			continue
		}
		switch output[index] {
		case '\r':
			column = 0
			index++
			continue
		case '\n':
			if row == scrollBottom {
				scrollUp()
			} else {
				row = min(row+1, rows-1)
			}
			index++
			continue
		case '\t':
			column = min(columns-1, (column/8+1)*8)
			index++
			continue
		case '\b':
			column = max(0, column-1)
			index++
			continue
		}
		r, size := utf8.DecodeRuneInString(output[index:])
		if r == utf8.RuneError && size == 0 {
			break
		}
		if !unicode.IsControl(r) && row >= 0 && row < rows && column >= 0 && column < columns {
			width := max(0, runewidth.RuneWidth(r))
			if width == 0 && column > 0 {
				screen[row][column-1] += string(r)
			} else {
				screen[row][column] = string(r)
				for offset := 1; offset < width && column+offset < columns; offset++ {
					screen[row][column+offset] = "\x00"
				}
				column = min(columns-1, column+max(1, width))
			}
		}
		index += size
	}
	if lastAlternate != nil {
		screen = lastAlternate
	}
	lines := make([]string, len(screen))
	for index, cells := range screen {
		lines[index] = strings.TrimRight(strings.ReplaceAll(strings.Join(cells, ""), "\x00", ""), " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}
