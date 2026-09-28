package grilltui_test

import (
	"fmt"
	"github.com/mattn/go-runewidth"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestInsertUnchangedFinishPreservesMeaningfulUndo(t *testing.T) {
	workingDir := t.TempDir()
	terminal := startTerminal(t, workingDir, "30")
	terminal.send(t, "r")
	terminal.waitForSelection(t, 31)
	terminal.send(t, "k")
	terminal.waitForSelection(t, 30)
	terminal.send(t, "i")
	terminal.waitFor(t, "Insert Mode — Answer Slot 30")
	terminal.send(t, "\x1b")
	terminal.waitFor(t, "Custom Answer committed")
	assertPublicAnswers(t, worksheetDatabasePath(workingDir, "untitled"), map[int]string{30: "recommended"})
	terminal.send(t, "u")
	terminal.waitFor(t, "Undid Answer Slot 30")
	assertPublicAnswers(t, worksheetDatabasePath(workingDir, "untitled"), map[int]string{})
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestInsertEditorFitsAndReflowsAfterResize(t *testing.T) {
	workingDir := t.TempDir()
	terminal := startTerminal(t, workingDir, "30")
	terminal.resize(t, 80, 24)
	terminal.waitFor(t, "Selected Answer 30 (full):")
	terminal.send(t, "i")
	terminal.waitFor(t, "Insert Mode — Answer Slot 30")
	draft := strings.Repeat("word ", 35) + "界tail"
	terminal.send(t, draft)
	screen := terminal.waitFor(t, "界tail")
	assertInsertPanelFits(t, screen, 80, 24)
	mark := len(terminal.output.String())
	terminal.resize(t, 60, 18)
	screen = terminal.waitForAfter(t, mark, "界tail")
	assertInsertPanelFits(t, screen, 60, 18)
	terminal.send(t, "\x1b")
	terminal.waitFor(t, "Custom Answer committed")
	assertPublicAnswers(t, worksheetDatabasePath(workingDir, "untitled"), map[int]string{30: draft})
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func assertInsertPanelFits(t *testing.T, screen string, width, height int) {
	t.Helper()
	lines := strings.Split(strings.TrimRight(screen, "\n"), "\n")
	if len(lines) > height || !strings.Contains(screen, "Actions:") || !strings.Contains(screen, "> 30 │") {
		t.Fatalf("Insert Mode does not fit %dx%d with selection and actions: %d rows\n%s", width, height, len(lines), screen)
	}
	for _, line := range lines {
		if runewidth.StringWidth(line) > width {
			t.Fatalf("Insert Mode exceeds %d cells: %q", width, line)
		}
	}
}

func TestInsertUnicodeCursorDeletionAndHomeEnd(t *testing.T) {
	workingDir := t.TempDir()
	terminal := startTerminal(t, workingDir, "30")
	terminal.send(t, "i")
	terminal.waitFor(t, "Insert Mode — Answer Slot 30")
	terminal.send(t, "A界🙂B")
	terminal.waitFor(t, "A界🙂B")
	terminal.send(t, "\x1b[D\x1b[D\x7f\x1b[3~한\x1b[H^\x1b[F!\x1b")
	terminal.waitFor(t, "Custom Answer committed")
	assertPublicAnswers(t, worksheetDatabasePath(workingDir, "untitled"), map[int]string{30: "^A한B!"})
	terminal.send(t, "u")
	terminal.waitFor(t, "Undid Answer Slot 30")
	assertPublicAnswers(t, worksheetDatabasePath(workingDir, "untitled"), map[int]string{})
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestInsertRemappedAndUnboundBackspace(t *testing.T) {
	for _, test := range []struct{ name, config, keys, want string }{
		{"remapped", "[keymap.insert]\nbackspace = [\"ctrl+x\"]\n", "A界B\x7f\x18\x1b", "A界"},
		{"unbound", "[keymap.insert]\nbackspace = []\n", "A界B\x7f\x08\x1b", "A界B"},
	} {
		t.Run(test.name, func(t *testing.T) {
			workingDir, configHome := t.TempDir(), t.TempDir()
			writeConfigFixture(t, configHome, test.config)
			terminal := startTerminalWithEnvironment(t, workingDir, environmentOverrides{values: map[string]string{"XDG_CONFIG_HOME": configHome}}, "30")
			terminal.send(t, "i")
			terminal.waitFor(t, "Insert Mode — Answer Slot 30")
			terminal.send(t, test.keys)
			terminal.waitFor(t, "Custom Answer committed")
			assertPublicAnswers(t, worksheetDatabasePath(workingDir, "untitled"), map[int]string{30: test.want})
			terminal.send(t, "q")
			terminal.waitForExit(t)
		})
	}
}

func TestInsertLineDocumentAndWordMotionWithCtrlW(t *testing.T) {
	workingDir := t.TempDir()
	terminal := startTerminal(t, workingDir, "30")
	terminal.send(t, "i")
	terminal.waitFor(t, "Insert Mode — Answer Slot 30")
	terminal.send(t, "\x1b[200~first 界\nsecond 🙂\nthird word\x1b[201~")
	terminal.waitFor(t, "third word")
	terminal.send(t, "\x1b[1;5H^\x1b[BA\x1b[A\x1b[F!\x1b[1;5F$\x1b[1;5D#\x1b[1;5C%\x17\x1b")
	terminal.waitFor(t, "Custom Answer committed")
	assertPublicAnswers(t, worksheetDatabasePath(workingDir, "untitled"), map[int]string{30: "^first 界!\nsAecond 🙂\nthird "})
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestInsertDisplaysRealCursorOrVisibleVirtualFallbackWithoutColor(t *testing.T) {
	for _, term := range []string{"xterm-256color", "dumb", "unknown"} {
		t.Run(term, func(t *testing.T) {
			terminal := startTerminalWithEnvironment(t, t.TempDir(), environmentOverrides{values: map[string]string{"TERM": term, "NO_COLOR": "1"}}, "30")
			mark := len(terminal.output.String())
			terminal.send(t, "i")
			terminal.waitForAfter(t, mark, "Insert Mode — Answer Slot 30")
			deadline := time.Now().Add(time.Second)
			raw := ""
			for time.Now().Before(deadline) {
				raw = terminal.output.StringFrom(mark)
				if term == "xterm-256color" && strings.Contains(raw, "\x1b[?25h") && strings.Contains(raw, "\x1b[5 q") {
					break
				}
				if term == "dumb" && strings.Contains(cleanTerminalOutput(terminal.output.String()), "\n|\n") {
					break
				}
				if term == "unknown" && regexp.MustCompile(`\x1b\[[0-9;]*7[0-9;]*m`).MatchString(raw) {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			if term == "xterm-256color" {
				if !strings.Contains(raw, "\x1b[?25h") || !strings.Contains(raw, "\x1b[5 q") {
					t.Fatalf("real blinking insertion cursor missing: %q", raw)
				}
			} else if term == "dumb" {
				if !strings.Contains(cleanTerminalOutput(terminal.output.String()), "\n|\n") {
					t.Fatalf("visible plain cursor fallback missing: %q", raw)
				}
			} else if !regexp.MustCompile(`\x1b\[[0-9;]*7[0-9;]*m`).MatchString(raw) {
				t.Fatalf("visible reverse-video cursor fallback missing: %q", raw)
			}
			if sgrColorPattern.MatchString(raw) {
				t.Fatalf("Insert Mode emitted color with NO_COLOR: %q", raw)
			}
			terminal.send(t, "\x1b")
			terminal.waitFor(t, "Custom Answer committed")
			terminal.send(t, "q")
			terminal.waitForExit(t)
		})
	}
}

func TestInsertHardNewlineBindingsStoreParagraphs(t *testing.T) {
	for _, test := range []struct{ name, key string }{
		{"Ctrl-J fallback", "\x0a"}, {"Alt-Enter", "\x1b\r"}, {"Ctrl-Enter CSI-u", "\x1b[13;5u"},
	} {
		t.Run(test.name, func(t *testing.T) {
			workingDir := t.TempDir()
			terminal := startTerminal(t, workingDir, "30")
			terminal.send(t, "i")
			terminal.waitFor(t, "Insert Mode — Answer Slot 30")
			terminal.send(t, "first"+test.key+"second\x1b")
			terminal.waitFor(t, "Custom Answer committed")
			assertPublicAnswers(t, worksheetDatabasePath(workingDir, "untitled"), map[int]string{30: "first\nsecond"})
			terminal.send(t, "q")
			terminal.waitForExit(t)
		})
	}
}

func TestInsertLongMultilineDraftScrollsAndSurvivesRestart(t *testing.T) {
	workingDir := t.TempDir()
	terminal := startTerminal(t, workingDir, "30")
	terminal.resize(t, 80, 24)
	terminal.waitFor(t, "Selected Answer 30 (full):")
	terminal.send(t, "i")
	terminal.waitFor(t, "Insert Mode — Answer Slot 30")
	lines := make([]string, 120)
	for i := range lines {
		lines[i] = fmt.Sprintf("line-%03d 界 %s", i, strings.Repeat("word ", 6))
	}
	draft := strings.Join(lines, "\n")
	terminal.send(t, "\x1b[200~"+draft+"\x1b[201~")
	screen := terminal.waitFor(t, "line-119")
	if strings.Contains(screen, "line-000") {
		t.Fatalf("editor did not scroll to cursor:\n%s", screen)
	}
	assertInsertPanelFits(t, screen, 80, 24)
	terminal.send(t, "\x1b[1;5H")
	screen = terminal.waitFor(t, "line-000")
	if strings.Contains(screen, "line-119") {
		t.Fatalf("document-start cursor did not reveal first line:\n%s", screen)
	}
	terminal.send(t, "\x1b[1;5F")
	terminal.waitFor(t, "line-119")
	mark := len(terminal.output.String())
	terminal.resize(t, 60, 18)
	screen = terminal.waitForAfter(t, mark, "line-119")
	assertInsertPanelFits(t, screen, 60, 18)
	terminal.send(t, "\x1b")
	terminal.waitFor(t, "Selected Answer 30 (full):")
	assertPublicAnswers(t, worksheetDatabasePath(workingDir, "untitled"), map[int]string{30: draft})
	terminal.send(t, "q")
	terminal.waitForExit(t)

	resumed := startTerminal(t, workingDir, "30")
	resumed.send(t, "i")
	resumed.waitFor(t, "line-119")
	resumed.send(t, "\x1b")
	resumed.waitFor(t, "Selected Answer 30 (full):")
	assertPublicAnswers(t, worksheetDatabasePath(workingDir, "untitled"), map[int]string{30: draft})
	resumed.send(t, "q")
	resumed.waitForExit(t)
}

func TestInsertEmptyFinishClearsAndUndoRestoresCompleteAnswer(t *testing.T) {
	workingDir := t.TempDir()
	terminal := startTerminal(t, workingDir, "30")
	terminal.send(t, "i")
	terminal.waitFor(t, "Insert Mode — Answer Slot 30")
	terminal.send(t, "first\x0asecond\x1b")
	terminal.waitFor(t, "Custom Answer committed")
	assertPublicAnswers(t, worksheetDatabasePath(workingDir, "untitled"), map[int]string{30: "first\nsecond"})
	terminal.send(t, "i")
	terminal.waitFor(t, "Insert Mode — Answer Slot 30")
	terminal.send(t, "\x1b[1;5H\x0b\x1b[3~\x0b\x1b")
	terminal.waitFor(t, "Selected Answer 30 (full):\n(empty)")
	assertPublicAnswers(t, worksheetDatabasePath(workingDir, "untitled"), map[int]string{})
	// Finishing an unchanged empty draft must not consume the clear's undo.
	terminal.send(t, "i")
	terminal.waitFor(t, "Insert Mode — Answer Slot 30")
	terminal.send(t, "\x1b")
	terminal.waitFor(t, "Selected Answer 30 (full):\n(empty)")
	terminal.send(t, "u")
	terminal.waitFor(t, "Undid Answer Slot 30")
	assertPublicAnswers(t, worksheetDatabasePath(workingDir, "untitled"), map[int]string{30: "first\nsecond"})
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestInsertOverflowingPastePreservesWholeDraft(t *testing.T) {
	workingDir := t.TempDir()
	terminal := startTerminal(t, workingDir, "30")
	terminal.send(t, "i")
	terminal.waitFor(t, "Insert Mode — Answer Slot 30")
	terminal.send(t, "kept")
	terminal.waitFor(t, "kept")
	terminal.send(t, "\x1b[200~"+strings.Repeat("\nx", 10000)+"\x1b[201~")
	terminal.waitFor(t, "Insert Mode supports at most 10000 lines")
	// Commit through Enter to observe exactly what the executable saved, independent of wrapping.
	terminal.send(t, "\r")
	terminal.waitForSelection(t, 31)
	database := openWorksheetDatabaseReadOnly(t, worksheetDatabasePath(workingDir, "untitled"))
	var answer string
	if err := database.QueryRow("SELECT answer FROM answered_questions WHERE question_number=30").Scan(&answer); err != nil {
		t.Fatal(err)
	}
	if answer != "kept" {
		t.Fatalf("overflow changed draft: saved %d bytes / %d lines, want intact 4-byte draft", len(answer), strings.Count(answer, "\n")+1)
	}
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestInsertOversizedStoredAnswerRefusesWithoutLosingBytes(t *testing.T) {
	workingDir, fixtureDir := t.TempDir(), t.TempDir()
	original := strings.Repeat("x\n", 10000) + "tail"
	originalPath := filepath.Join(fixtureDir, "original.txt")
	if err := os.WriteFile(originalPath, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	editor := writeEditorFixture(t, filepath.Join(fixtureDir, "editor"), "#!/bin/sh\ncp \"$OVERSIZED_ANSWER\" \"$1\"\n")
	terminal := startTerminalWithEnvironment(t, workingDir, environmentOverrides{values: map[string]string{"VISUAL": editor, "OVERSIZED_ANSWER": originalPath}}, "30")
	terminal.send(t, "E")
	terminal.waitForSelection(t, 31)
	terminal.send(t, "k")
	terminal.waitForSelection(t, 30)
	terminal.send(t, "i")
	screen := terminal.waitFor(t, "Insert Mode supports at most 10000 lines")
	if strings.Contains(screen, "Insert Mode — Answer Slot") {
		t.Fatalf("oversized answer opened truncated editor:\n%s", screen)
	}
	database := openWorksheetDatabaseReadOnly(t, worksheetDatabasePath(workingDir, "untitled"))
	var answer string
	if err := database.QueryRow("SELECT answer FROM answered_questions WHERE question_number=30").Scan(&answer); err != nil {
		t.Fatal(err)
	}
	if answer != original {
		t.Fatalf("opening large answer changed saved bytes: %d, want %d", len(answer), len(original))
	}
	terminal.send(t, "u")
	terminal.waitFor(t, "Undid Answer Slot 30")
	assertPublicAnswers(t, worksheetDatabasePath(workingDir, "untitled"), map[int]string{})
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestInsertNewlineAtWidgetLimitPreservesWholeDraft(t *testing.T) {
	workingDir := t.TempDir()
	terminal := startTerminal(t, workingDir, "30")
	terminal.send(t, "i")
	terminal.waitFor(t, "Insert Mode — Answer Slot 30")
	draft := strings.Repeat("x\n", 9999) + "end"
	terminal.send(t, "\x1b[200~"+draft+"\x1b[201~")
	terminal.waitFor(t, "end")
	terminal.send(t, "\x0a")
	terminal.waitFor(t, "Insert Mode supports at most 10000 lines")
	terminal.send(t, "\r")
	terminal.waitForSelection(t, 31)
	database := openWorksheetDatabaseReadOnly(t, worksheetDatabasePath(workingDir, "untitled"))
	var answer string
	if err := database.QueryRow("SELECT answer FROM answered_questions WHERE question_number=30").Scan(&answer); err != nil {
		t.Fatal(err)
	}
	if answer != draft {
		t.Fatalf("refused newline changed %d-byte draft: saved %d bytes", len(draft), len(answer))
	}
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestInsertNewlineScrollsImmediatelyWithoutAnotherCharacter(t *testing.T) {
	terminal := startTerminal(t, t.TempDir(), "30")
	terminal.send(t, "i")
	terminal.waitFor(t, "Insert Mode — Answer Slot 30")
	terminal.send(t, "\x1b[200~one\ntwo\nthree\nfour\nfive\nsix\nseven\neight\nnine\nten\x1b[201~")
	terminal.waitFor(t, "ten")
	terminal.send(t, "\x0a")
	deadline := time.Now().Add(time.Second)
	screen := ""
	for time.Now().Before(deadline) {
		screen = cleanTerminalOutput(terminal.output.String())
		if !strings.Contains(screen, "\none\n") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if strings.Contains(screen, "\none\n") {
		t.Fatalf("new hard line did not scroll the editor to its cursor:\n%s", screen)
	}
	terminal.send(t, "\x1b")
	terminal.waitFor(t, "Custom Answer committed")
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestInsertUntouchedExternalAnswerPreservesOriginalWhitespaceBytes(t *testing.T) {
	workingDir := t.TempDir()
	editor := writeEditorFixture(t, filepath.Join(t.TempDir(), "editor"), "#!/bin/sh\nprintf 'first\\r\\n\\tsecond' > \"$1\"\n")
	terminal := startTerminalWithEnvironment(t, workingDir, environmentOverrides{values: map[string]string{"VISUAL": editor}}, "30")
	terminal.send(t, "E")
	terminal.waitForSelection(t, 31)
	terminal.send(t, "k")
	terminal.waitForSelection(t, 30)
	terminal.send(t, "i")
	terminal.waitFor(t, "Insert Mode — Answer Slot 30")
	terminal.send(t, "\x1b")
	terminal.waitFor(t, "Custom Answer committed")
	assertPublicAnswers(t, worksheetDatabasePath(workingDir, "untitled"), map[int]string{30: "first\r\n\tsecond"})
	terminal.send(t, "u")
	terminal.waitFor(t, "Undid Answer Slot 30")
	assertPublicAnswers(t, worksheetDatabasePath(workingDir, "untitled"), map[int]string{})
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestInsertWindowsMultilinePasteKeepsParagraphs(t *testing.T) {
	workingDir := t.TempDir()
	terminal := startTerminal(t, workingDir, "30")
	terminal.send(t, "i")
	terminal.waitFor(t, "Insert Mode — Answer Slot 30")
	terminal.send(t, "\x1b[200~first\r\n\tsecond\x1b[201~\r")
	terminal.waitForSelection(t, 31)
	assertPublicAnswers(t, worksheetDatabasePath(workingDir, "untitled"), map[int]string{30: "first\n    second"})
	terminal.send(t, "q")
	terminal.waitForExit(t)
}

func TestInsertFailedCommitPreservesEditableDraftAndCanRetry(t *testing.T) {
	for _, finish := range []struct {
		name, key string
		advances  bool
	}{{"Esc", "\x1b", false}, {"Enter", "\r", true}} {
		t.Run(finish.name, func(t *testing.T) {
			workingDir := t.TempDir()
			terminal := startTerminal(t, workingDir, "30")
			terminal.send(t, "r")
			terminal.waitForSelection(t, 31)
			terminal.send(t, "k")
			terminal.waitForSelection(t, 30)
			terminal.send(t, "i")
			terminal.waitFor(t, "Insert Mode — Answer Slot 30")
			terminal.send(t, "\x15first\x0asecond")
			terminal.waitFor(t, "first\nsecond")
			databasePath := worksheetDatabasePath(workingDir, "untitled")
			before, err := os.ReadFile(databasePath)
			if err != nil {
				t.Fatal(err)
			}
			directory := filepath.Dir(databasePath)
			preserved := directory + "-preserved"
			if err := os.Rename(directory, preserved); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(directory, []byte("save unavailable"), 0600); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if _, err := os.Stat(preserved); err == nil {
					_ = os.Remove(directory)
					_ = os.Rename(preserved, directory)
				}
			})
			mark := len(terminal.output.String())
			terminal.send(t, finish.key)
			screen := terminal.waitForAfter(t, mark, "Could not save Worksheet")
			if !strings.Contains(screen, "Insert Mode — Answer Slot 30") || !strings.Contains(screen, "first\nsecond") {
				t.Fatalf("failed %s discarded the editable draft:\n%s", finish.name, screen)
			}
			if err := os.Remove(directory); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(preserved, directory); err != nil {
				t.Fatal(err)
			}
			assertFileContents(t, databasePath, before)
			terminal.send(t, " retry"+finish.key)
			if finish.advances {
				terminal.waitForSelection(t, 31)
			} else {
				terminal.waitFor(t, "Custom Answer committed")
			}
			assertPublicAnswers(t, databasePath, map[int]string{30: "first\nsecond retry"})
			terminal.send(t, "u")
			terminal.waitFor(t, "Undid Answer Slot 30")
			assertPublicAnswers(t, databasePath, map[int]string{30: "recommended"})
			terminal.send(t, "q")
			terminal.waitForExit(t)
		})
	}
}

func TestMinimumHeightHelpCanCloseAndQuitWithoutChangingAnswers(t *testing.T) {
	workingDir := t.TempDir()
	terminal := startTerminal(t, workingDir, "5")
	terminal.send(t, "r")
	terminal.waitForSelection(t, 6)
	terminal.resize(t, 50, 15)
	terminal.waitFor(t, "Selected Answer 6 (full):")
	terminal.send(t, "?")
	terminal.waitFor(t, "Complete Help")
	terminal.send(t, "?")
	terminal.waitFor(t, "Selected Answer 6 (full):")
	assertPublicAnswers(t, worksheetDatabasePath(workingDir, "untitled"), map[int]string{5: "recommended"})
	terminal.send(t, "?")
	terminal.waitFor(t, "Complete Help")
	terminal.send(t, "q")
	terminal.waitForExit(t)
	assertPublicAnswers(t, worksheetDatabasePath(workingDir, "untitled"), map[int]string{5: "recommended"})
}
