package grilltui_test

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
)

func TestBlankCustomAnswerKeepsAnsweredCueWithoutColor(t *testing.T) {
	for _, answer := range []string{"\n\n", "   "} {
		t.Run(fmt.Sprintf("answer-%q", answer), func(t *testing.T) {
			dir := t.TempDir()
			terminal := startTerminalWithEnvironment(t, dir, environmentOverrides{
				values: map[string]string{"NO_COLOR": "1"},
			}, "30")
			terminal.send(t, "i")
			terminal.waitFor(t, "Insert Mode — Answer Slot 30")
			terminal.send(t, "\x1b[200~"+answer+"\x1b[201~")
			terminal.send(t, "\r")
			terminal.waitForSelection(t, 31)
			assertPublicAnswers(t, worksheetDatabasePath(dir, "untitled"), map[int]string{30: answer})
			terminal.send(t, "k")
			terminal.waitForSelection(t, 30)
			screen := terminal.waitFor(t, "Selected Answer 30 (full):")
			row := regexp.MustCompile(`(?m)^ *> 30\b[^\n]*$`).FindString(screen)
			if !strings.Contains(row, "(answered, blank)") {
				t.Fatalf("nonempty blank Custom answer looks unanswered without color: %q\n%s", row, screen)
			}
			terminal.send(t, "j")
			terminal.waitForSelection(t, 31)
			screen = terminal.waitFor(t, "Selected Answer 31 (full):")
			row = regexp.MustCompile(`(?m)^ *> 31\b[^\n]*$`).FindString(screen)
			if strings.Contains(row, "answered, blank") {
				t.Fatalf("unanswered slot acquired an answered cue: %q", row)
			}
			terminal.send(t, "u")
			terminal.waitFor(t, "Undid Answer Slot 30")
			assertPublicAnswers(t, worksheetDatabasePath(dir, "untitled"), map[int]string{})
			terminal.send(t, "q")
			terminal.waitForExit(t)
		})
	}
}
