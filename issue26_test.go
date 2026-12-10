package grilltui_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mattn/go-runewidth"
)

func TestNormalCopyKeysRequireChoosingAnswers(t *testing.T) {
	for _, key := range []string{"s", "\x13", "C", "Y"} {
		t.Run(fmt.Sprintf("key-%q", key), func(t *testing.T) {
			dir, fixture := t.TempDir(), t.TempDir()
			installCopyAnswerListFixture(t, dir)
			capture := filepath.Join(fixture, "clipboard")
			if err := os.WriteFile(capture, []byte("keep this"), 0o600); err != nil {
				t.Fatal(err)
			}
			writeEditorFixture(t, filepath.Join(fixture, "wl-copy"), "#!/bin/sh\n/bin/cat > \"$CAPTURE\"\n")
			terminal := startTerminalWithEnvironment(t, dir, environmentOverrides{values: map[string]string{
				"PATH": fixture, "WAYLAND_DISPLAY": "test", "CAPTURE": capture,
			}}, "998")
			mark := len(terminal.output.String())
			terminal.send(t, key)
			screen := terminal.waitForAfter(t, mark, "Mode")
			if !strings.Contains(screen, "Choose Mode · Chosen: 0") {
				t.Fatalf("Normal Mode copy must enter Choose Mode before copying:\n%s", screen)
			}
			terminal.waitForSelection(t, 998)
			assertFileContents(t, capture, []byte("keep this"))
			terminal.send(t, " ")
			terminal.waitFor(t, "Chosen: 1")
			terminal.send(t, key)
			terminal.waitFor(t, "Answer List copied using wl-copy")
			assertFileContents(t, capture, []byte("998. alpha"))
			terminal.send(t, "\x1b")
			terminal.waitFor(t, "Normal Mode")
			terminal.send(t, key)
			terminal.waitFor(t, "Choose Mode · Chosen: 0")
			assertFileContents(t, capture, []byte("998. alpha"))
			terminal.send(t, "q")
			terminal.waitForExit(t)
		})
	}
}

func TestChooseCopyOnlyRepeatedAndNewAnswers(t *testing.T) {
	for _, key := range []string{"s", "\x13", "C", "Y"} {
		t.Run(fmt.Sprintf("copy-%q", key), func(t *testing.T) {
			dir, fixture := t.TempDir(), t.TempDir()
			capture := filepath.Join(fixture, "clipboard")
			writeEditorFixture(t, filepath.Join(fixture, "wl-copy"), "#!/bin/sh\n/bin/cat > \"$CAPTURE\"\n")
			terminal := startTerminalWithEnvironment(t, dir, environmentOverrides{values: map[string]string{
				"PATH": fixture, "WAYLAND_DISPLAY": "test", "CAPTURE": capture,
			}}, "1")
			terminal.send(t, "rynx12345ab")
			terminal.waitForSelection(t, 12)
			terminal.send(t, "ggjji")
			terminal.waitFor(t, "Insert Mode — Answer Slot 3")
			terminal.send(t, "\x15\x1b[200~rephrased 界\nsecond line\x1b[201~\x1b")
			terminal.waitFor(t, "Custom Answer committed")
			terminal.send(t, "v j jj f")
			terminal.waitForSelection(t, 11)
			terminal.waitFor(t, "Chosen: 6")
			terminal.send(t, key)
			terminal.waitFor(t, "Answer List copied using wl-copy")
			const want = "3. rephrased 界\n   second line\n5. 1\n8. 4\n9. 5\n10. a\n11. b"
			assertFileContents(t, capture, []byte(want))
			terminal.waitFor(t, "Choose Mode · Chosen: 6")
			terminal.waitForSelection(t, 11)
			// Copy is repeatable; leaving the mode requires choosing again.
			terminal.send(t, "f")
			terminal.waitFor(t, "Chosen through Answer Slot 11")
			mark := len(terminal.output.String())
			terminal.send(t, key)
			terminal.waitForAfter(t, mark, "Answer List copied using wl-copy")
			assertFileContents(t, capture, []byte(want))
			terminal.send(t, "\x1b")
			terminal.waitFor(t, "Normal Mode")
			terminal.send(t, "s")
			terminal.waitFor(t, "Choose Mode · Chosen: 0")
			assertFileContents(t, capture, []byte(want))
			terminal.send(t, "q")
			terminal.waitForExit(t)
		})
	}
}

func TestChooseConfiguredActionsAndSequences(t *testing.T) {
	dir, configHome := t.TempDir(), t.TempDir()
	writeConfigFixture(t, configHome, "[input]\nsequence_timeout_ms = 100\n[keymap]\nchoose_mode = [\"zz\"]\n[keymap.choose]\ntoggle = [\"v\"]\nforward = [\"ff\"]\nclose = [\"enter\"]\nmove_down = [\"z\"]\ncopy = [\"s\"]\n")
	terminal := startTerminalWithEnvironment(t, dir, environmentOverrides{values: map[string]string{"XDG_CONFIG_HOME": configHome}}, "5")
	terminal.send(t, "rrrggzz")
	terminal.waitFor(t, "Choose Mode · Chosen: 0")
	terminal.send(t, "v")
	terminal.waitForSelection(t, 6)
	terminal.waitFor(t, "Chosen: 1")
	terminal.send(t, "f")
	terminal.waitFor(t, "Pending input: f")
	terminal.waitFor(t, "Sequence expired")
	terminal.send(t, "fz")
	terminal.waitForSelection(t, 7)
	terminal.send(t, "ff")
	terminal.waitFor(t, "Chosen: 2")
	terminal.send(t, "\r")
	terminal.waitFor(t, "Normal Mode")
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestChooseConfigurationValidation(t *testing.T) {
	for _, test := range []struct{ name, config, detail string }{
		{"table type", "[keymap]\nchoose = []\n", "keymap.choose must be a table"},
		{"unknown action", "[keymap.choose]\nwat = [\"z\"]\n", "unknown option keymap.choose.wat"},
		{"wrong type", "[keymap.choose]\ntoggle = true\n", "expected an array"},
		{"invalid key", "[keymap.choose]\ntoggle = [\"ctrl+banana\"]\n", "invalid key name"},
		{"conflict", "[keymap.choose]\ntoggle = [\"f\"]\n", "conflicts"},
		{"prefix conflict", "[keymap.choose]\ntoggle = [\"fj\"]\n", "conflicts"},
		{"no close", "[keymap.choose]\nclose = []\n", "at least one key binding"},
		{"no quit", "[keymap.choose]\nquit = []\n", "at least one key binding"},
		{"no copy", "[keymap.choose]\ncopy = []\n", "at least one key binding"},
		{"intercepted copy", "[keymap.choose]\ncopy = [\"ctrl+s\"]\n", "other than ctrl+s"},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir, configHome := t.TempDir(), t.TempDir()
			writeConfigFixture(t, configHome, test.config)
			result := runCLI(t, dir, environmentOverrides{values: map[string]string{"XDG_CONFIG_HOME": configHome}}, "5")
			if result.err == nil || !strings.Contains(result.stderr, test.detail) {
				t.Fatalf("invalid Choose configuration = %#v, want %q", result, test.detail)
			}
			assertPathDoesNotExist(t, filepath.Join(dir, ".grill-data"))
		})
	}
}

func TestChooseOnlyBlankSlotsLeaveClipboardUnchanged(t *testing.T) {
	dir, fixture := t.TempDir(), t.TempDir()
	capture := filepath.Join(fixture, "clipboard")
	if err := os.WriteFile(capture, []byte("keep this"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeEditorFixture(t, filepath.Join(fixture, "wl-copy"), "#!/bin/sh\n/bin/cat > \"$CAPTURE\"\n")
	terminal := startTerminalWithEnvironment(t, dir, environmentOverrides{values: map[string]string{
		"PATH": fixture, "WAYLAND_DISPLAY": "test", "CAPTURE": capture,
	}}, "5")
	terminal.send(t, "r")
	terminal.waitForSelection(t, 6)
	terminal.send(t, "v s")
	terminal.waitFor(t, "No answers to copy; clipboard unchanged")
	terminal.waitFor(t, "Chosen: 1")
	terminal.waitForSelection(t, 7)
	assertFileContents(t, capture, []byte("keep this"))
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestChooseDefaultsAndIndependentModes(t *testing.T) {
	dir, configHome := t.TempDir(), t.TempDir()
	defaults := runCLI(t, dir, environmentOverrides{}, "config", "defaults")
	if defaults.err != nil || !strings.Contains(defaults.stdout, "choose_mode = [\"v\"]") || !strings.Contains(defaults.stdout, "[keymap.choose]") {
		t.Fatalf("Choose defaults missing: %#v", defaults)
	}
	writeConfigFixture(t, configHome, defaults.stdout)
	terminal := startTerminalWithEnvironment(t, dir, environmentOverrides{values: map[string]string{"XDG_CONFIG_HOME": configHome}}, "5")
	terminal.send(t, "i")
	terminal.waitFor(t, "Insert Mode — Answer Slot 5")
	terminal.send(t, "space v f")
	terminal.waitFor(t, "space v f")
	terminal.send(t, "\x1b")
	terminal.waitFor(t, "Custom Answer committed")
	terminal.send(t, "v ")
	terminal.waitFor(t, "Chosen: 1")
	assertPublicAnswers(t, worksheetDatabasePath(dir, "untitled"), map[int]string{5: "space v f"})
	terminal.send(t, "\x1b")
	terminal.waitFor(t, "Normal Mode")
	terminal.send(t, "k ")
	terminal.waitFor(t, "Answer Slot 5 cleared and advanced")
	assertPublicAnswers(t, worksheetDatabasePath(dir, "untitled"), map[int]string{})
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestChooseRemappedPreviewHintsAndScrolling(t *testing.T) {
	dir, configHome := t.TempDir(), t.TempDir()
	writeConfigFixture(t, configHome, "[keymap.choose]\npreview_up = [\"ctrl+b\"]\npreview_down = [\"ctrl+f\"]\n")
	terminal := startTerminalWithEnvironment(t, dir, environmentOverrides{values: map[string]string{"XDG_CONFIG_HOME": configHome}}, "5")
	terminal.resize(t, 80, 24)
	terminal.waitForSelection(t, 5)
	terminal.send(t, "i")
	terminal.waitFor(t, "Insert Mode — Answer Slot 5")
	lines := make([]string, 20)
	for index := range lines {
		lines[index] = fmt.Sprintf("preview-%02d", index+1)
	}
	answer := strings.Join(lines, "\n")
	terminal.send(t, "\x1b[200~"+answer+"\x1b[201~")
	terminal.send(t, "\x1b")
	terminal.waitFor(t, "Custom Answer committed")
	terminal.send(t, "v")
	screen := terminal.waitFor(t, "Choose Mode")
	if !strings.Contains(screen, "Ctrl-B/Ctrl-F preview") {
		t.Fatalf("hint does not show effective Choose preview bindings:\n%s", screen)
	}
	mark := len(terminal.output.String())
	terminal.send(t, "\x06")
	terminal.waitForAfter(t, mark, "lines 4-6/20")
	mark = len(terminal.output.String())
	terminal.send(t, "\x02")
	terminal.waitForAfter(t, mark, "lines 1-3/20")
	terminal.waitForSelection(t, 5)
	assertPublicAnswers(t, worksheetDatabasePath(dir, "untitled"), map[int]string{5: answer})
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestChooseRepeatedQuestionsAndForwardRange(t *testing.T) {
	dir := t.TempDir()
	terminal := startTerminal(t, dir, "1")
	terminal.send(t, strings.Repeat("r", 11))
	terminal.waitForSelection(t, 12)
	terminal.send(t, "ggjj")
	terminal.waitForSelection(t, 3)
	want := observeWorksheet(t, dir, "untitled")
	terminal.send(t, "v")
	terminal.waitFor(t, "Choose Mode")
	terminal.send(t, " ")
	terminal.waitForSelection(t, 4)
	terminal.send(t, "j ")
	terminal.waitForSelection(t, 6)
	terminal.send(t, "jj ")
	screen := terminal.waitForSelection(t, 9)
	if !strings.Contains(screen, "Chosen: 3") {
		t.Fatalf("missing chosen count after Q8:\n%s", screen)
	}
	terminal.send(t, "f")
	screen = terminal.waitForSelection(t, 11)
	if !strings.Contains(screen, "Chosen: 6") || !strings.Contains(screen, "> 11 │ [x]") {
		t.Fatalf("f did not add Q9–Q11 and land on Q11:\n%s", screen)
	}
	if got := observeWorksheet(t, dir, "untitled"); !reflect.DeepEqual(got, want) {
		t.Fatalf("choosing changed public Worksheet state: got %#v, want %#v", got, want)
	}
	terminal.send(t, "\x1b")
	terminal.waitFor(t, "Normal Mode")
	terminal.send(t, "u")
	terminal.waitFor(t, "Undid Answer Slot 11")
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestChooseEmptyCopyGapsToggleBoundaryAndRestart(t *testing.T) {
	dir, fixture := t.TempDir(), t.TempDir()
	capture := filepath.Join(fixture, "clipboard")
	if err := os.WriteFile(capture, []byte("keep this"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeEditorFixture(t, filepath.Join(fixture, "wl-copy"), "#!/bin/sh\n/bin/cat > \"$CAPTURE\"\n")
	environment := environmentOverrides{values: map[string]string{"PATH": fixture, "WAYLAND_DISPLAY": "test", "CAPTURE": capture}}
	terminal := startTerminalWithEnvironment(t, dir, environment, "10")
	terminal.send(t, "rjjxggv")
	terminal.waitFor(t, "Choose Mode · Chosen: 0")
	terminal.send(t, "s")
	terminal.waitFor(t, "No answers to copy; clipboard unchanged")
	assertFileContents(t, capture, []byte("keep this"))
	terminal.send(t, "f")
	terminal.waitForSelection(t, 13)
	terminal.waitFor(t, "Chosen: 4")
	terminal.send(t, "gg ") // Remove Q10; Q11 and Q12 are chosen blanks.
	terminal.waitForSelection(t, 11)
	terminal.waitFor(t, "Chosen: 3")
	terminal.send(t, "s")
	terminal.waitFor(t, "Answer List copied using wl-copy")
	assertFileContents(t, capture, []byte("13. explain further"))
	terminal.send(t, "G"+strings.Repeat("j", 6)+" ")
	terminal.waitForSelection(t, 19)
	terminal.waitFor(t, "Chosen: 4")
	terminal.send(t, "f")
	terminal.waitFor(t, "No forward answered range")
	assertObservedWorksheet(t, observeWorksheet(t, dir, "untitled"), 10, 19, 13, "10=recommended,13=explain further")
	terminal.send(t, "\x1b")
	terminal.waitFor(t, "Normal Mode")
	terminal.send(t, "v")
	terminal.waitFor(t, "Chosen: 0")
	terminal.send(t, "q")
	terminal.waitForExit(t)
	restarted := startTerminalWithEnvironment(t, dir, environment, "13")
	restarted.send(t, "v")
	restarted.waitFor(t, "Chosen: 0")
	restarted.send(t, "\x1b")
	restarted.waitFor(t, "Normal Mode")
	restarted.send(t, "u")
	restarted.waitFor(t, "Undid Answer Slot 13")
	assertPublicAnswers(t, worksheetDatabasePath(dir, "untitled"), map[int]string{10: "recommended"})
	restarted.send(t, "q")
	restarted.waitForExit(t)

	empty := startTerminal(t, t.TempDir(), "5")
	empty.send(t, "jvf")
	empty.waitFor(t, "No forward answered range")
	empty.waitForSelection(t, 6)
	empty.send(t, "G")
	empty.waitForSelection(t, 5)
	empty.send(t, "q")
	empty.waitForExit(t)
}

func TestChooseCopyFailureAndUnavailableMutationsPreserveUndo(t *testing.T) {
	dir, fixture := t.TempDir(), t.TempDir()
	writeEditorFixture(t, filepath.Join(fixture, "wl-copy"), "#!/bin/sh\nexit 19\n")
	terminal := startTerminalWithEnvironment(t, dir, environmentOverrides{
		values:  map[string]string{"PATH": fixture, "TERM": "dumb", "WAYLAND_DISPLAY": "test"},
		removed: []string{"DISPLAY", "WSL_DISTRO_NAME", "WSL_INTEROP"},
	}, "5")
	// Wait for each step's own frame: "rgg" ends where the Worksheet started,
	// so waiting only for Answer Slot 5 can match the initial frame while slow
	// durable saves are still in flight.
	terminal.send(t, "r")
	terminal.waitForSelection(t, 6)
	terminal.send(t, "gg")
	terminal.waitForSelection(t, 5)
	want := observeWorksheet(t, dir, "untitled")
	database := openWorksheetDatabaseReadOnly(t, worksheetDatabasePath(dir, "untitled"))
	defer database.Close()
	var before, after string
	if err := database.QueryRow("SELECT updated_at FROM worksheet_info").Scan(&before); err != nil {
		t.Fatal(err)
	}
	terminal.send(t, "v s")
	terminal.waitFor(t, "Could not copy Answer List: all backends failed")
	terminal.waitForSelection(t, 6)
	terminal.waitFor(t, "Chosen: 1")
	terminal.send(t, "ryn12345abxioODEu\x7f\x1b[3~\x1b[D\x1b[C\x12\x12")
	time.Sleep(50 * time.Millisecond)
	if got := observeWorksheet(t, dir, "untitled"); !reflect.DeepEqual(got, want) {
		t.Fatalf("Choose commands changed Worksheet: %#v, want %#v", got, want)
	}
	if err := database.QueryRow("SELECT updated_at FROM worksheet_info").Scan(&after); err != nil || after != before {
		t.Fatalf("choosing changed update metadata: %q -> %q (%v)", before, after, err)
	}
	terminal.send(t, "\x1b")
	terminal.waitFor(t, "Normal Mode")
	terminal.send(t, "u")
	terminal.waitFor(t, "Undid Answer Slot 5")
	assertPublicAnswers(t, worksheetDatabasePath(dir, "untitled"), map[int]string{})
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestChooseSparseRangeAndResizeHelpMouse(t *testing.T) {
	dir := t.TempDir()
	maximum := int(^uint(0) >> 1)
	seed := startTerminal(t, dir, strconv.Itoa(maximum-9))
	seed.send(t, "r")
	seed.waitForSelection(t, maximum-8)
	seed.send(t, "q")
	seed.waitForExit(t)
	terminal := startTerminal(t, dir, "1")
	terminal.send(t, "vf")
	terminal.waitForSelection(t, maximum-9)
	terminal.waitFor(t, "Chosen: "+strconv.Itoa(maximum-9))
	terminal.send(t, "gg")
	terminal.waitForSelection(t, 1)
	terminal.send(t, "j ") // Split the huge range at Q2, without materializing blanks.
	terminal.waitForSelection(t, 3)
	terminal.waitFor(t, "Chosen: "+strconv.Itoa(maximum-10))
	for _, size := range []struct{ width, height uint16 }{{80, 24}, {120, 36}, {160, 45}, {50, 15}} {
		mark := len(terminal.output.String())
		terminal.resize(t, size.width, size.height)
		screen := terminal.waitForAfter(t, mark, "Choose Mode")
		for _, text := range []string{"Chosen: " + strconv.Itoa(maximum-10), "> 3 │ [x]", "Actions:", "copy", "[x] chosen"} {
			if !strings.Contains(screen, text) {
				t.Fatalf("Choose layout lacks %q at %dx%d:\n%s", text, size.width, size.height, screen)
			}
		}
		for _, line := range strings.Split(screen, "\n") {
			if runewidth.StringWidth(line) > int(size.width) {
				t.Fatalf("Choose layout overflow: %q", line)
			}
		}
	}
	terminal.send(t, "?")
	terminal.waitFor(t, "Complete Help")
	terminal.send(t, "\x1b")
	terminal.waitFor(t, "Choose Mode")
	terminal.waitFor(t, "Chosen: "+strconv.Itoa(maximum-10))
	terminal.send(t, "gg")
	terminal.waitForSelection(t, 1)
	terminal.send(t, sgrMousePress(10, 7, 0))
	terminal.waitForSelection(t, 2)
	terminal.waitFor(t, "Chosen: "+strconv.Itoa(maximum-10))
	terminal.send(t, " ")
	terminal.waitForSelection(t, 3)
	terminal.waitFor(t, "Chosen: "+strconv.Itoa(maximum-9))
	mark := len(terminal.output.String())
	terminal.resize(t, 40, 10)
	terminal.waitForAfter(t, mark, "Choose Mode")
	terminal.waitFor(t, "Esc normal")
	terminal.send(t, "q")
	terminal.waitForExit(t)
	info, err := os.Stat(worksheetDatabasePath(dir, "untitled"))
	if err != nil || info.Size() > 1024*1024 {
		t.Fatalf("choosing materialized empty rows: %v, %v", info, err)
	}
}
