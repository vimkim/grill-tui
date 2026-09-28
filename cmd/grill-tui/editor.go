package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Bubbles v2.2.1 has a fixed logical-line limit. Refuse excess input atomically.
const maximumEditorLines = 10000

func editorLimitError() error {
	return fmt.Errorf("Insert Mode supports at most %d lines; use the external editor for larger answers", maximumEditorLines)
}

func editorText(text string) string { return strings.ReplaceAll(text, "\r\n", "\n") }

func insertedLines(text string) int {
	text = editorText(text)
	return strings.Count(text, "\n") + strings.Count(text, "\r")
}

// answerEditor owns widget behavior; Worksheet actions see only a draft and commands.
type answerEditor struct {
	input          textarea.Model
	plainCursor    bool
	cursorVisible  bool
	cursorToken    uint64
	refusedAnswer  string
	refusal        string
	originalAnswer string
	seededValue    string
}

type editorCursorTick struct{ token uint64 }

func (editor answerEditor) blink() tea.Cmd {
	token := editor.cursorToken
	return tea.Tick(500*time.Millisecond, func(time.Time) tea.Msg { return editorCursorTick{token: token} })
}

func newAnswerEditor(useColor bool) answerEditor {
	input := textarea.New()
	input.ShowLineNumbers = false
	input.Prompt = ""
	input.CharLimit, input.MaxHeight, input.MaxWidth = 0, 0, 0
	input.KeyMap.InsertNewline.SetEnabled(false)
	input.KeyMap.Paste.SetEnabled(false)
	input.KeyMap.DeleteCharacterBackward.SetEnabled(false)
	// This release has no editor selection or separate undo history.
	input.KeyMap.SelectCharacterForward.SetEnabled(false)
	input.KeyMap.SelectCharacterBackward.SetEnabled(false)
	input.KeyMap.SelectWordForward.SetEnabled(false)
	input.KeyMap.SelectWordBackward.SetEnabled(false)
	input.KeyMap.SelectLineUp.SetEnabled(false)
	input.KeyMap.SelectLineDown.SetEnabled(false)
	input.KeyMap.SelectAll.SetEnabled(false)
	input.KeyMap.CopySelection.SetEnabled(false)
	if !useColor {
		input.SetStyles(textarea.Styles{Cursor: textarea.CursorStyle{Shape: tea.CursorBar, Blink: true}})
	}
	term := os.Getenv("TERM")
	input.SetVirtualCursor(term == "" || term == "dumb" || term == "unknown")
	if term == "dumb" {
		input.SetVirtualCursor(false)
	}
	return answerEditor{input: input, plainCursor: term == "dumb"}
}

func (editor *answerEditor) open(answer string) (tea.Cmd, error) {
	editor.refusal = ""
	if insertedLines(answer)+1 > maximumEditorLines {
		editor.refusedAnswer = answer
		editor.refusal = editorLimitError().Error()
		return nil, editorLimitError()
	}
	editor.input.SetValue(editorText(answer))
	editor.originalAnswer = answer
	editor.seededValue = editor.input.Value()
	editor.input.MoveToEnd()
	command := editor.input.Focus()
	// SetValue/MoveToEnd change the draft; Update refreshes the viewport at that cursor.
	var viewportCommand tea.Cmd
	editor.input, viewportCommand = editor.input.Update(nil)
	command = tea.Batch(command, viewportCommand)
	if editor.plainCursor {
		editor.cursorVisible = true
		editor.cursorToken++
		return tea.Batch(command, editor.blink()), nil
	}
	return command, nil
}

func (editor answerEditor) notice(answer, externalBinding string) string {
	if editor.refusal == "" || editor.refusedAnswer != answer {
		return ""
	}
	return fmt.Sprintf("%s\nSaved answer remains complete; press %s for the external editor.", editor.refusal, externalBinding)
}

func (editor answerEditor) draft() string {
	value := editor.input.Value()
	if value == editor.seededValue {
		return editor.originalAnswer
	}
	return value
}

func (editor *answerEditor) finish() {
	editor.input.Blur()
	editor.cursorToken++
}

func (editor *answerEditor) resize(width, height int) {
	editor.input.SetWidth(width)
	editor.input.SetHeight(height)
}

func (editor *answerEditor) update(message tea.Msg) (tea.Cmd, error) {
	switch input := message.(type) {
	case tea.PasteMsg:
		input.Content = editorText(input.Content)
		message = input
	case tea.KeyPressMsg:
		input.Text = editorText(input.Text)
		message = input
	}
	var text string
	switch message := message.(type) {
	case tea.PasteMsg:
		text = message.Content
	case tea.KeyPressMsg:
		text = message.Text
	}
	if editor.input.LineCount()+insertedLines(text) > maximumEditorLines {
		return nil, editorLimitError()
	}
	if tick, ok := message.(editorCursorTick); ok {
		if tick.token != editor.cursorToken || !editor.input.Focused() {
			return nil, nil
		}
		editor.cursorVisible = !editor.cursorVisible
		return editor.blink(), nil
	}
	var command tea.Cmd
	editor.input, command = editor.input.Update(message)
	if editor.plainCursor {
		if _, pressed := message.(tea.KeyPressMsg); pressed {
			editor.cursorVisible = true
			editor.cursorToken++
			command = tea.Batch(command, editor.blink())
		}
	}
	return command, nil
}

func (editor *answerEditor) insert(text string) (tea.Cmd, error) {
	if editor.input.LineCount()+insertedLines(text) > maximumEditorLines {
		return nil, editorLimitError()
	}
	editor.input.InsertString(text)
	return editor.update(nil)
}

func (editor *answerEditor) backspace() tea.Cmd {
	editor.input.KeyMap.DeleteCharacterBackward = key.NewBinding(key.WithKeys("backspace"))
	command, _ := editor.update(tea.KeyPressMsg(tea.Key{Code: tea.KeyBackspace}))
	editor.input.KeyMap.DeleteCharacterBackward.SetEnabled(false)
	return command
}

func (editor answerEditor) view() string {
	view := editor.input.View()
	if !editor.plainCursor || !editor.cursorVisible {
		return view
	}
	cursor := editor.input.Cursor()
	if cursor == nil {
		return view
	}
	lines := strings.Split(view, "\n")
	y, x := cursor.Position.Y, cursor.Position.X
	if y >= 0 && y < len(lines) {
		lines[y] = ansi.Truncate(ansi.Truncate(lines[y], x, "")+"|"+ansi.TruncateLeft(lines[y], x+1, ""), editor.input.Width(), "")
	}
	return strings.Join(lines, "\n")
}
func (editor answerEditor) cursor() *tea.Cursor {
	if editor.plainCursor {
		return nil
	}
	return editor.input.Cursor()
}
