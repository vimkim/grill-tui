package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mattn/go-runewidth"
)

const (
	mouseWheelStep = 3
	headingStyle   = "1;36"
	selectedStyle  = "1;33"
	statusStyle    = "36"
	warningStyle   = "1;31"
)

type terminalSize struct {
	width  int
	height int
}

var (
	defaultTerminalSize = terminalSize{width: 80, height: 24}
	minimumTerminalSize = terminalSize{width: 50, height: 15}
)

const resetConfirmationWindow = 2 * time.Second

type interactionMode uint8

const (
	normalMode interactionMode = iota
	startingNumberMode
	resumeNumberMode
	inlineAnswerMode
	promptBindingsMode
	helpBindingsMode
	chooseMode
)

type worksheetModel struct {
	worksheet     worksheet
	mode          interactionMode
	startInput    string
	editor        answerEditor
	status        string
	size          terminalSize
	helpOffset    int
	previewOffset int
	helpOpen      bool
	useColor      bool
	resetArmed    bool
	resetToken    uint64
	resetBy       time.Time
	keymap        keymap
	pendingKeys   []string
	sequenceToken uint64
	sequenceBy    time.Time
	chosen        chosenSlots
}

type externalEditorFinishedMsg struct {
	answer    string
	unchanged bool
	err       error
}

type resetExpiredMsg struct {
	token uint64
}

type sequenceExpiredMsg struct {
	token uint64
}

func (worksheetModel) Init() tea.Cmd {
	return nil
}

func (model worksheetModel) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	if copied, ok := message.(clipboardResultMsg); ok {
		if copied.empty {
			model.status = "No answers to copy; clipboard unchanged"
		} else if copied.err != nil {
			model.status = fmt.Sprintf("Could not copy Answer List: %v", copied.err)
		} else {
			model.status = fmt.Sprintf("Answer List copied using %s", copied.backend)
		}
		return model, nil
	}
	if expired, ok := message.(resetExpiredMsg); ok {
		if model.resetArmed && expired.token == model.resetToken {
			model.resetArmed = false
			model.resetBy = time.Time{}
			model.status = "Reset disarmed after 2 seconds; Worksheet unchanged"
		}
		return model, nil
	}
	if expired, ok := message.(sequenceExpiredMsg); ok {
		if len(model.pendingKeys) != 0 && expired.token == model.sequenceToken {
			model.clearSequence()
			model.status = "Sequence expired"
		}
		return model, nil
	}
	if finished, ok := message.(externalEditorFinishedMsg); ok {
		if finished.err != nil {
			model.status = fmt.Sprintf("External editor failed; Answer Slot unchanged: %v", finished.err)
			return model, nil
		}
		if finished.unchanged {
			model.status = "External editor unchanged; Answer Slot unchanged"
			return model, nil
		}
		return model.commitAnswer(finished.answer, "Custom Answer committed from external editor"), nil
	}
	if size, ok := message.(tea.WindowSizeMsg); ok {
		model.size = terminalSize{width: size.Width, height: size.Height}
		model.configureEditor()
		if model.mode != startingNumberMode && model.mode != resumeNumberMode && !model.terminalTooSmall() {
			model.worksheet.revealSelectionWithin(model.visibleAnswerSlots())
		}
		return model, nil
	}
	if paste, ok := message.(tea.PasteMsg); ok {
		if model.mode == inlineAnswerMode {
			return model.updateEditor(paste)
		}
		return model, nil
	}
	if mouse, ok := message.(tea.MouseMsg); ok {
		return model.handleMouse(mouse), nil
	}
	if key, ok := message.(tea.KeyPressMsg); ok {
		return model.handleKey(key)
	}
	if model.mode == inlineAnswerMode {
		return model.updateEditor(message)
	}
	return model, nil
}

func (model worksheetModel) handleKey(key tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if model.mode != inlineAnswerMode && len([]rune(key.Key().Text)) > 1 {
		var commands []tea.Cmd
		for _, character := range key.Key().Text {
			updated, command := model.handleKey(tea.KeyPressMsg(tea.Key{Code: character, Text: string(character)}))
			model = updated.(worksheetModel)
			if command != nil {
				commands = append(commands, command)
			}
		}
		return model, tea.Batch(commands...)
	}
	if model.mode == startingNumberMode || model.mode == resumeNumberMode {
		var action keyAction
		var waiting bool
		var command tea.Cmd
		model, action, _, waiting, command = model.resolveSequence(promptBindingsMode, keyStep(key))
		if waiting {
			return model, command
		}
		if action == actionPromptQuit {
			return model, tea.Quit
		}
		if model.terminalTooSmall() {
			return model, nil
		}
		if model.mode == startingNumberMode {
			return model.updateStartingNumber(key, action), nil
		}
		return model.updateResumeNumber(key, action), nil
	}
	if model.mode == inlineAnswerMode {
		updated, command := model.handleInlineStep(key)
		return updated, command
	}
	if model.helpOpen {
		return model.handleHelpStep(keyStep(key))
	}
	if model.mode == chooseMode {
		return model.handleChooseStep(keyStep(key))
	}
	updated, command := model.handleNormalStep(keyStep(key))
	return updated, command
}

func keyStep(key tea.KeyPressMsg) string {
	if key.String() == "space" {
		return " "
	}
	return key.String()
}

func (model worksheetModel) handleHelpStep(step string) (worksheetModel, tea.Cmd) {
	model, action, ok, waiting, command := model.resolveSequence(helpBindingsMode, step)
	if waiting {
		return model, command
	}
	if !ok {
		return model, nil
	}
	switch action {
	case actionHelpClose:
		model.helpOpen = false
	case actionHelpQuit:
		return model, tea.Quit
	case actionHelpDown:
		model.helpOffset++
	case actionHelpUp:
		model.helpOffset--
	case actionHelpPageDown:
		model.helpOffset += max(1, model.size.height-3)
	case actionHelpPageUp:
		model.helpOffset -= max(1, model.size.height-3)
	case actionHelpFirst:
		model.helpOffset = 0
	case actionHelpLast:
		model.helpOffset = len(model.helpLines())
	}
	model.clampHelpOffset()
	return model, nil
}

func (model worksheetModel) handleNormalStep(step string) (worksheetModel, tea.Cmd) {
	if model.resetArmed {
		candidate := append(append([]string(nil), model.pendingKeys...), step)
		if !model.keymap.mightMatchAction(actionReset, candidate) {
			model.resetArmed = false
			model.resetToken++
			model.resetBy = time.Time{}
			model.status = "Reset disarmed; Worksheet unchanged"
		}
	}
	model, action, hasAction, waiting, command := model.resolveSequence(normalMode, step)
	if waiting {
		return model, command
	}
	if model.terminalTooSmall() {
		if hasAction && action == actionQuit {
			return model, tea.Quit
		}
		return model, nil
	}
	if !hasAction {
		return model, nil
	}
	if action == actionQuit {
		return model, tea.Quit
	}
	if action == actionHelp {
		model.helpOpen = true
		model.helpOffset = 0
		return model, nil
	}
	if action == actionReset {
		now := time.Now()
		if model.resetArmed && now.Before(model.resetBy) {
			model.resetArmed = false
			model.resetToken++
			model.resetBy = time.Time{}
			if err := resetWorksheetState(); err != nil {
				model.status = fmt.Sprintf("Could not reset Worksheet; state preserved where possible: %v", err)
				return model, nil
			}
			model.worksheet = worksheet{}
			model.mode = startingNumberMode
			model.startInput = ""
			model.status = "Worksheet reset after archive; enter a positive starting number"
			return model, nil
		}
		model.resetArmed = true
		model.resetToken++
		model.resetBy = now.Add(resetConfirmationWindow)
		token := model.resetToken
		model.status = fmt.Sprintf("Reset armed — press %s again within 2 seconds to archive and reset this Worksheet", model.keymap.labels(actionReset))
		return model, tea.Tick(resetConfirmationWindow, func(time.Time) tea.Msg {
			return resetExpiredMsg{token: token}
		})
	}
	switch action {
	case actionChoose:
		model.mode = chooseMode
		model.chosen = nil
		model.status = "Choose answers to copy"
		return model, nil
	case actionPreviewDown, actionPreviewUp:
		delta := model.layout().panelRows
		if action == actionPreviewUp {
			delta = -delta
		}
		model.previewOffset = max(0, min(model.previewOffset+delta, max(0, len(model.previewLines())-model.layout().panelRows)))
		return model, nil
	case actionClear:
		selected := model.worksheet.Selected
		if model.worksheet.answer(selected) == "" {
			model.status = fmt.Sprintf("Answer Slot %d is already empty", selected)
			return model, nil
		}
		candidate := model.worksheet.withClearedAnswer()
		status := fmt.Sprintf("Answer Slot %d cleared", selected)
		return model.persistWorksheet(candidate, status), nil
	case actionUndo:
		if model.worksheet.Undo == nil {
			model.status = "Nothing to undo"
			return model, nil
		}
		candidate, number := model.worksheet.withUndo()
		status := fmt.Sprintf("Undid Answer Slot %d", number)
		return model.persistWorksheet(candidate, status), nil
	case actionCopy:
		return model, copyAnswerList(model.worksheet)
	case actionInline:
		model.editor.resize(model.layoutFor(inlineAnswerMode).width, model.layoutFor(inlineAnswerMode).panelRows)
		command, err := model.editor.open(model.worksheet.answer(model.worksheet.Selected))
		if err != nil {
			model.status = fmt.Sprintf("%v (%s)", err, model.keymap.labels(actionExternal))
			return model, nil
		}
		model.mode = inlineAnswerMode
		model.status = "Editing Custom Answer in Insert Mode"
		model = model.ensureSelectionVisible()
		return model, command
	case actionExternal:
		return model.openExternalEditor()
	case actionClearAndNext:
		selected := model.worksheet.Selected
		candidate, ok := model.worksheet.withClearedAnswerAndAdvanced()
		if !ok {
			model.status = "Answer Slot cannot advance beyond the supported integer range"
			return model, nil
		}
		status := fmt.Sprintf("Answer Slot %d cleared and advanced", selected)
		return model.persistWorksheet(candidate, status), nil
	case actionMoveDown:
		return model.moveSelection(1), nil
	case actionMoveUp:
		return model.moveSelection(-1), nil
	case actionRebaseDown:
		candidate, ok := model.worksheet.withRebasedNumbers(-1)
		if !ok {
			model.status = "Worksheet cannot rebase below 1"
			return model, nil
		}
		return model.persistWorksheet(candidate, "Worksheet numbers rebased by -1"), nil
	case actionRebaseUp:
		candidate, ok := model.worksheet.withRebasedNumbers(1)
		if !ok {
			model.status = "Worksheet cannot rebase beyond the supported integer range"
			return model, nil
		}
		return model.persistWorksheet(candidate, "Worksheet numbers rebased by +1"), nil
	case actionInsertAbove:
		selected := model.worksheet.Selected
		candidate, ok := model.worksheet.withInsertedSlot(selected)
		if !ok {
			model.status = "Worksheet cannot insert beyond the supported integer range"
			return model, nil
		}
		return model.persistWorksheet(candidate, fmt.Sprintf("Inserted blank Answer Slot above %d", selected)), nil
	case actionInsertBelow:
		selected := model.worksheet.Selected
		candidate, ok := model.worksheet.withInsertedSlot(selected + 1)
		if !ok {
			model.status = "Worksheet cannot insert beyond the supported integer range"
			return model, nil
		}
		return model.persistWorksheet(candidate, fmt.Sprintf("Inserted blank Answer Slot below %d", selected)), nil
	case actionDeleteSlot:
		selected := model.worksheet.Selected
		candidate, ok := model.worksheet.withDeletedSlot()
		if !ok {
			model.status = "Worksheet cannot delete the only Answer Slot"
			return model, nil
		}
		status := fmt.Sprintf("Deleted Answer Slot %d; range is now %d-%d", selected, candidate.FirstNumber, candidate.LastNumber)
		return model.persistWorksheet(candidate, status), nil
	case actionJumpFirst:
		if model.worksheet.Selected == model.worksheet.FirstNumber {
			return model, nil
		}
		candidate := model.worksheet
		candidate.Selected = candidate.FirstNumber
		return model.persistWorksheet(candidate, "Selection moved"), nil
	case actionJumpLast:
		selected := model.worksheet.FirstNumber
		if lastAnswered, ok := model.worksheet.lastAnsweredNumber(); ok {
			selected = lastAnswered
		}
		if model.worksheet.Selected == selected {
			return model, nil
		}
		candidate := model.worksheet
		candidate.Selected = selected
		return model.persistWorksheet(candidate, "Selection moved"), nil
	}
	if answer, ok := model.keymap.answerFor(action); ok {
		status := "Preset Answer committed"
		if action == actionExplain {
			status = "Answer committed"
		}
		return model.commitAnswer(answer, status), nil
	}
	return model, nil
}

func (model worksheetModel) handleInlineStep(key tea.KeyPressMsg) (worksheetModel, tea.Cmd) {
	var action keyAction
	var hasAction, waiting bool
	var command tea.Cmd
	model, action, hasAction, waiting, command = model.resolveSequence(inlineAnswerMode, keyStep(key))
	if waiting {
		return model, command
	}
	if hasAction {
		switch action {
		case actionSaveQuit:
			saved := model.commitEditor(actionFinish)
			if saved.mode == normalMode {
				return saved, tea.Quit
			}
			return saved, nil
		case actionCommitNext, actionFinish:
			return model.commitEditor(action), nil
		case actionBackspace:
			command := model.editor.backspace()
			return model, command
		case actionInsertNewline:
			command, err := model.editor.insert("\n")
			if err != nil {
				model.status = err.Error()
			}
			return model, command
		}
	}
	if keyStep(key) == " " {
		command, _ := model.editor.insert(" ")
		return model, command
	}
	return model.updateEditor(key)
}

func (model worksheetModel) updateEditor(message tea.Msg) (worksheetModel, tea.Cmd) {
	command, err := model.editor.update(message)
	if err != nil {
		model.status = err.Error()
	}
	return model, command
}

func (model worksheetModel) resolveSequence(mode interactionMode, step string) (worksheetModel, keyAction, bool, bool, tea.Cmd) {
	if len(model.pendingKeys) != 0 && !time.Now().Before(model.sequenceBy) {
		model.clearSequence()
		model.status = "Sequence expired"
	}
	sequence := append(append([]string(nil), model.pendingKeys...), step)
	action, hasAction := model.keymap.actionFor(mode, sequence)
	if !hasAction && model.keymap.hasPrefix(mode, sequence) {
		model.pendingKeys = sequence
		model.sequenceToken++
		model.sequenceBy = time.Now().Add(model.keymap.sequenceTimeout)
		token := model.sequenceToken
		return model, "", false, true, tea.Tick(model.keymap.sequenceTimeout, func(time.Time) tea.Msg { return sequenceExpiredMsg{token: token} })
	}
	if len(model.pendingKeys) != 0 {
		model.clearSequence()
		if !hasAction {
			model.status = "Sequence cancelled"
			return model.resolveSequence(mode, step)
		}
	}
	return model, action, hasAction, false, nil
}

func (model *worksheetModel) clearSequence() {
	model.pendingKeys = nil
	model.sequenceToken++
	model.sequenceBy = time.Time{}
}

func (model worksheetModel) updateStartingNumber(key tea.KeyPressMsg, action keyAction) worksheetModel {
	switch action {
	case actionPromptSubmit:
		start, err := parseStartingNumber(model.startInput)
		if err != nil {
			model.startInput = ""
			if errors.Is(err, errStartingNumberTooLarge) {
				model.status = "Starting number is too large for ten consecutive Answer Slots. Try again."
			} else {
				model.status = "Starting number must be a positive integer. Try again."
			}
			return model
		}
		created := newWorksheet(start)
		if err := saveWorksheet(created); err != nil {
			model.status = fmt.Sprintf("Could not create Worksheet: %v", err)
			return model
		}
		model.worksheet = created
		model.mode = normalMode
		model.startInput = ""
		model.status = "Worksheet created"
		return model
	}
	return model.updateNumberInput(key, action)
}

func (model worksheetModel) updateNumberInput(key tea.KeyPressMsg, action keyAction) worksheetModel {
	if action == actionPromptErase {
		if len(model.startInput) > 0 {
			model.startInput = model.startInput[:len(model.startInput)-1]
		}
		return model
	}
	text := key.Key().Text
	if len(text) > 0 {
		for _, typed := range text {
			if typed < '0' || typed > '9' {
				model.status = "Starting number must contain digits only. Try again."
				return model
			}
		}
		model.startInput += text
		model.status = ""
		return model
	}
	model.status = "Starting number must contain digits only. Try again."
	return model
}

func (model worksheetModel) updateResumeNumber(key tea.KeyPressMsg, action keyAction) worksheetModel {
	switch action {
	case actionPromptSubmit:
		start := model.worksheet.defaultResumeNumber()
		var err error
		if model.startInput != "" {
			start, err = parsePositiveNumber(model.startInput)
		}
		if err != nil {
			model.startInput = ""
			model.status = "Starting number must be a positive integer. Try again."
			return model
		}
		candidate := model.worksheet.expandAndSelect(start)
		model.mode = normalMode
		model.startInput = ""
		return model.persistWorksheet(candidate, "Worksheet resumed")
	}
	return model.updateNumberInput(key, action)
}

func (model worksheetModel) openExternalEditor() (worksheetModel, tea.Cmd) {
	editor := os.Getenv("VISUAL")
	if editor == "" {
		editor = os.Getenv("EDITOR")
	}
	if editor == "" {
		model.status = "Could not open external editor: set $VISUAL or $EDITOR to an executable path"
		return model, nil
	}

	draft, err := os.CreateTemp("", "grill-tui-custom-answer-*")
	if err != nil {
		model.status = fmt.Sprintf("Could not create external-editor draft; Answer Slot unchanged: %v", err)
		return model, nil
	}
	draftPath := draft.Name()
	answer := model.worksheet.answer(model.worksheet.Selected)
	if _, err := draft.WriteString(answer); err != nil {
		_ = draft.Close()
		_ = os.Remove(draftPath)
		model.status = fmt.Sprintf("Could not seed external-editor draft; Answer Slot unchanged: %v", err)
		return model, nil
	}
	if err := draft.Close(); err != nil {
		_ = os.Remove(draftPath)
		model.status = fmt.Sprintf("Could not prepare external-editor draft; Answer Slot unchanged: %v", err)
		return model, nil
	}

	model.status = fmt.Sprintf("Editing Custom Answer in %s", editor)
	command := exec.Command(editor, draftPath)
	return model, tea.ExecProcess(command, func(editorErr error) tea.Msg {
		defer os.Remove(draftPath)
		if editorErr != nil {
			return externalEditorFinishedMsg{err: fmt.Errorf("%w while running external editor %q", editorErr, editor)}
		}
		contents, readErr := os.ReadFile(draftPath)
		if readErr != nil {
			return externalEditorFinishedMsg{err: fmt.Errorf("read saved draft: %w", readErr)}
		}
		return externalEditorFinishedMsg{answer: string(contents), unchanged: string(contents) == answer}
	})
}

func (model worksheetModel) handleMouse(message tea.MouseMsg) worksheetModel {
	if (model.mode != normalMode && model.mode != chooseMode) || model.helpOpen || model.terminalTooSmall() {
		return model
	}
	mouse := message.Mouse()
	layout := model.layout()
	if mouse.X < layout.left || mouse.X >= layout.left+layout.width {
		return model
	}
	if mouse.Y >= layout.panelTop && mouse.Y < layout.panelTop+layout.panelRows {
		change := 0
		if mouse.Button == tea.MouseWheelUp {
			change = -1
		}
		if mouse.Button == tea.MouseWheelDown {
			change = 1
		}
		model.previewOffset = max(0, min(model.previewOffset+change, max(0, len(model.previewLines())-layout.panelRows)))
		return model
	}
	if mouse.Y < layout.ledgerTop || mouse.Y >= layout.ledgerTop+layout.ledgerRows {
		return model
	}
	switch mouse.Button {
	case tea.MouseWheelUp:
		return model.scrollViewport(-mouseWheelStep)
	case tea.MouseWheelDown:
		return model.scrollViewport(mouseWheelStep)
	case tea.MouseLeft:
		if _, clicked := message.(tea.MouseClickMsg); !clicked {
			return model
		}
		rowOffset := mouse.Y - layout.ledgerTop
		if rowOffset < 0 || rowOffset >= model.visibleAnswerSlots() || rowOffset > model.worksheet.LastNumber-model.worksheet.Viewport {
			return model
		}
		number := model.worksheet.Viewport + rowOffset
		if model.mode == chooseMode {
			return model.moveChooseCursor(number)
		}
		candidate := model.worksheet
		candidate.Selected = number
		return model.persistWorksheet(candidate, "Answer Slot selected")
	default:
		return model
	}
}

func (model worksheetModel) scrollViewport(change int) worksheetModel {
	change = max(model.worksheet.FirstNumber-model.worksheet.Selected, min(change, model.worksheet.LastNumber-model.worksheet.Selected))
	if change == 0 {
		return model
	}
	updated := model.moveSelection(change)
	if updated.worksheet.Selected != model.worksheet.Selected {
		updated.status = "Worksheet scrolled"
	}
	return updated
}

func (model worksheetModel) commitAnswer(answer, successStatus string) worksheetModel {
	candidate := model.worksheet.withCommittedAnswer(answer)
	return model.persistWorksheet(candidate, successStatus)
}

func (model worksheetModel) commitEditor(action keyAction) worksheetModel {
	answer := model.editor.draft()
	candidate := model.worksheet
	if action == actionCommitNext {
		candidate = model.worksheet.withCommittedAnswer(answer)
	} else {
		candidate = model.worksheet.withFinishedAnswer(answer)
	}
	committing := model
	committing.mode = normalMode
	saved, ok := committing.tryPersistWorksheet(candidate, "Custom Answer committed")
	if !ok {
		model.status = saved.status
		return model
	}
	saved.editor.finish()
	return saved
}

func (model worksheetModel) moveSelection(change int) worksheetModel {
	candidate, moved := model.worksheet.withSelection(change)
	if !moved {
		return model
	}
	if model.mode == chooseMode {
		return model.moveChooseCursor(candidate.Selected)
	}
	const status = "Selection moved"
	return model.persistWorksheet(candidate, status)
}

func (model worksheetModel) persistWorksheet(candidate worksheet, successStatus string) worksheetModel {
	updated, _ := model.tryPersistWorksheet(candidate, successStatus)
	return updated
}

func (model worksheetModel) tryPersistWorksheet(candidate worksheet, successStatus string) (worksheetModel, bool) {
	candidate.revealSelectionWithin(model.visibleAnswerSlots())
	if err := saveWorksheet(candidate); err != nil {
		model.status = fmt.Sprintf("Could not save Worksheet: %v", err)
		model.worksheet.revealSelectionWithin(model.visibleAnswerSlots())
		return model, false
	}
	model.worksheet = candidate
	model.previewOffset = 0
	model.status = successStatus
	return model, true
}

func (model worksheetModel) ensureSelectionVisible() worksheetModel {
	candidate := model.worksheet
	candidate.revealSelectionWithin(model.visibleAnswerSlots())
	if candidate.Viewport == model.worksheet.Viewport {
		return model
	}
	model.worksheet = candidate
	return model
}

func (model worksheetModel) View() tea.View {
	var content string
	if model.terminalTooSmall() {
		content = model.smallTerminalView()
	} else if model.mode == startingNumberMode || model.mode == resumeNumberMode {
		content = model.promptView()
	} else {
		content = model.worksheetView()
	}
	view := tea.NewView(content)
	view.AltScreen = true
	view.MouseMode = tea.MouseModeCellMotion
	if model.mode == inlineAnswerMode && !model.terminalTooSmall() {
		if cursor := model.editor.cursor(); cursor != nil {
			cursor.Position.Y += model.editorTopRow()
			cursor.Position.X += model.layout().left
			view.Cursor = cursor
		}
	}
	return view
}

func (model worksheetModel) promptView() string {
	var view strings.Builder
	if model.mode == resumeNumberMode {
		view.WriteString(model.styled(headingStyle, "Grill TUI — Resume Worksheet") + "\n\n")
		lastAnswered, answered := model.worksheet.lastAnsweredNumber()
		last := "none"
		if answered {
			last = strconv.Itoa(lastAnswered)
		}
		fmt.Fprintf(&view, "Last answered: %s. Start at [%d]: %s\n", last, model.worksheet.defaultResumeNumber(), model.startInput)
		if status := model.statusText(); status != "" {
			fmt.Fprintf(&view, "\n%s\n", runewidth.Wrap("Status: "+status, model.size.width))
		}
		fmt.Fprintf(&view, "\nHelp: %s resume • %s quit\n", model.keymap.labels(actionPromptSubmit), model.keymap.labels(actionPromptQuit))
		return strings.TrimSuffix(view.String(), "\n")
	}
	view.WriteString(model.styled(headingStyle, "Grill TUI — Create a Worksheet") + "\n\n")
	view.WriteString("Enter a positive starting number.\n")
	fmt.Fprintf(&view, "Starting number: %s\n", model.startInput)
	if status := model.statusText(); status != "" {
		fmt.Fprintf(&view, "\n%s\n", runewidth.Wrap("Status: "+status, model.size.width))
	}
	fmt.Fprintf(&view, "\nHelp: %s create • %s quit\n", model.keymap.labels(actionPromptSubmit), model.keymap.labels(actionPromptQuit))
	return strings.TrimSuffix(view.String(), "\n")
}

func (model worksheetModel) layout() ledgerLayout { return model.layoutFor(model.mode) }
func (model worksheetModel) layoutFor(mode interactionMode) ledgerLayout {
	return calculateLedgerLayout(model.size, mode)
}

func (model worksheetModel) worksheetView() string {
	if model.helpOpen {
		return model.helpView()
	}
	layout := model.layout()
	lines := make([]string, model.size.height)
	lines[0] = model.styled(headingStyle, "Grill TUI — Worksheet · "+model.modeLabel())
	if model.mode == chooseMode {
		heading := "Grill TUI — " + model.modeLabel()
		if runewidth.StringWidth(heading) > layout.width {
			heading = model.modeLabel()
		}
		lines[0] = model.styled(headingStyle, heading)
	}
	lines[1] = "Worksheet Name: " + string(activeWorksheetStore.name)
	countLabel := fmt.Sprintf(" · %d Answer Slots", model.worksheet.slotCount())
	if runewidth.StringWidth(lines[1]+countLabel) <= layout.width {
		lines[1] += countLabel
	}
	last := "none"
	if number, ok := model.worksheet.lastAnsweredNumber(); ok {
		last = strconv.Itoa(number)
	}
	lines[2] = fmt.Sprintf("Range: %d-%d · Answered: %d · Last Answered Number: %s", model.worksheet.FirstNumber, model.worksheet.LastNumber, len(model.worksheet.Answers), last)
	// Narrow layouts retain the full Last Answered label on the available gap.
	if runewidth.StringWidth(lines[2]) > layout.width {
		lines[2] = fmt.Sprintf("Range: %d-%d · Answered: %d", model.worksheet.FirstNumber, model.worksheet.LastNumber, len(model.worksheet.Answers))
		if runewidth.StringWidth(lines[2]) > layout.width {
			lines[2] = fmt.Sprintf("Range: %d-%d", model.worksheet.FirstNumber, model.worksheet.LastNumber)
			lines[3] = fmt.Sprintf("Answered: %d", len(model.worksheet.Answers))
		}
		lines[4] = "Last Answered Number: " + last
	} else {
		lines[4] = strings.Repeat("─", layout.width)
	}
	if lines[3] == "" {
		lines[3] = "   No. │ Answer (blank = unanswered; > = selected)"
	}
	if model.mode == chooseMode && strings.HasPrefix(lines[3], "   No.") {
		lines[3] = "   No. │ Answer ([x] chosen; > cursor)"
	}
	count := min(layout.ledgerRows, model.worksheet.LastNumber-model.worksheet.Viewport+1)
	for offset := 0; offset < count; offset++ {
		number := model.worksheet.Viewport + offset
		marker := " "
		if number == model.worksheet.Selected {
			marker = ">"
		}
		line := fmt.Sprintf("%s %d │ %s", marker, number, truncateGridAnswer(model.worksheet.answer(number), model.gridAnswerDisplayWidth(model.worksheet.Viewport+count-1)))
		if model.mode == chooseMode {
			chosen := " "
			if model.chosen.contains(number) {
				chosen = "x"
			}
			line = fmt.Sprintf("%s %d │ [%s] %s", marker, number, chosen, truncateGridAnswer(model.worksheet.answer(number), max(1, model.gridAnswerDisplayWidth(model.worksheet.Viewport+count-1)-4)))
		}
		if marker == ">" {
			line = model.styled(selectedStyle, line)
		}
		lines[layout.ledgerTop+offset] = line
	}
	selected := model.worksheet.Selected
	if model.mode == inlineAnswerMode {
		lines[layout.panelTop-1] = fmt.Sprintf("Insert Mode — Answer Slot %d", selected)
		copy(lines[layout.panelTop:layout.panelTop+layout.panelRows], strings.Split(model.editor.view(), "\n"))
	} else {
		lines[layout.panelTop-1] = fmt.Sprintf("Selected Answer %d (full):", selected)
		preview := model.previewLines()
		offset := min(model.previewOffset, max(0, len(preview)-layout.panelRows))
		copy(lines[layout.panelTop:layout.panelTop+layout.panelRows], preview[offset:min(len(preview), offset+layout.panelRows)])
		if len(preview) > layout.panelRows {
			lines[layout.panelTop-1] += fmt.Sprintf(" lines %d-%d/%d", offset+1, min(len(preview), offset+layout.panelRows), len(preview))
			up, down := actionPreviewUp, actionPreviewDown
			if model.mode == chooseMode {
				up, down = actionChoosePreviewUp, actionChoosePreviewDown
			}
			lines[layout.panelTop+layout.panelRows] = model.keymap.labels(up) + "/" + model.keymap.labels(down) + " preview · panel wheel"
		}
	}
	lines[layout.statusTop] = model.styled(statusStyle, "Status: "+displayedStatus(model.statusText()))
	actions := model.keymap.compactHelp()
	if model.mode == inlineAnswerMode {
		actions = model.insertHelp()
	}
	if model.mode == chooseMode {
		actions = model.keymap.chooseHelp()
	}
	copy(lines[layout.actionTop:], strings.Split(actions, "\n"))
	return model.presentLines(lines, layout)
}

func (model worksheetModel) modeLabel() string {
	if model.mode == chooseMode {
		return fmt.Sprintf("Choose Mode · Chosen: %d", model.chosen.count())
	}
	if model.mode == inlineAnswerMode {
		return "Insert Mode"
	}
	return "Normal Mode"
}

func (model worksheetModel) presentLines(lines []string, layout ledgerLayout) string {
	for index, line := range lines {
		lines[index] = strings.Repeat(" ", layout.left) + ansi.Truncate(line, layout.width, "…")
	}
	return strings.Join(lines, "\n")
}

func (model worksheetModel) previewLines() []string {
	return strings.Split(runewidth.Wrap(model.selectedPreview(model.worksheet), model.layout().width), "\n")
}

func (model worksheetModel) insertHelp() string {
	return fmt.Sprintf("Actions: %s commit+next · %s save+stay\n%s newline · %s save+quit", model.keymap.primaryLabel(actionCommitNext), model.keymap.primaryLabel(actionFinish), model.keymap.newlineLabel(), model.keymap.primaryLabel(actionSaveQuit))
}

func (model *worksheetModel) configureEditor() {
	layout := model.layout()
	model.editor.resize(layout.width, layout.panelRows)
}
func (model worksheetModel) editorTopRow() int { return model.layout().panelTop }

func (model worksheetModel) helpLines() []string {
	help := model.keymap.completeHelp()
	if model.mode == chooseMode {
		help = model.keymap.chooseCompleteHelp()
	}
	return strings.Split(runewidth.Wrap(strings.TrimSpace(help), model.layout().width), "\n")[1:]
}
func (model *worksheetModel) clampHelpOffset() {
	model.helpOffset = max(0, min(model.helpOffset, max(0, len(model.helpLines())-max(1, model.size.height-3))))
}
func (model worksheetModel) helpView() string {
	layout := model.layout()
	lines := make([]string, model.size.height)
	lines[0] = model.styled(headingStyle, "Grill TUI — Complete Help")
	help := model.helpLines()
	capacity := max(1, model.size.height-3)
	offset := min(model.helpOffset, max(0, len(help)-capacity))
	copy(lines[1:1+capacity], help[offset:min(len(help), offset+capacity)])
	lines[model.size.height-2] = "Status: " + displayedStatus(model.statusText())
	lines[model.size.height-1] = fmt.Sprintf("Help %d-%d/%d · %s next · %s close · %s quit", offset+1, min(len(help), offset+capacity), len(help), model.keymap.primaryLabel(actionHelpPageDown), model.keymap.primaryLabel(actionHelpClose), model.keymap.primaryLabel(actionHelpQuit))
	return model.presentLines(lines, layout)
}

func (model worksheetModel) terminalTooSmall() bool {
	return model.size.width < minimumTerminalSize.width || model.size.height < minimumTerminalSize.height
}

func (model worksheetModel) selectedPreview(storedWorksheet worksheet) string {
	answer := storedWorksheet.answer(storedWorksheet.Selected)
	if notice := model.editor.notice(answer, model.keymap.labels(actionExternal)); notice != "" {
		return notice
	}
	return selectedPreview(storedWorksheet)
}

func (model worksheetModel) visibleAnswerSlots() int { return model.layout().ledgerRows }

func (model worksheetModel) smallTerminalView() string {
	if model.mode == startingNumberMode {
		return model.renderSmallTerminalView("Please resize to create a Worksheet.", "No Worksheet has been created yet.")
	}
	if model.mode == resumeNumberMode {
		return model.renderSmallTerminalView("Please resize to resume the Worksheet.", "Worksheet data is safe.")
	}
	selected := model.worksheet.Selected
	assurance := fmt.Sprintf("Selected Answer Slot %d remains selected.\nWorksheet data is safe.", selected)
	return model.renderSmallTerminalView("Please resize to return to the Worksheet.", assurance)
}

func (model worksheetModel) renderSmallTerminalView(instruction, assurance string) string {
	lines := []string{"Grill TUI — Terminal too small", fmt.Sprintf("%d×%d; minimum %d×%d", model.size.width, model.size.height, minimumTerminalSize.width, minimumTerminalSize.height)}
	if model.mode == inlineAnswerMode {
		lines = append(lines, fmt.Sprintf("Selected Answer Slot %d; draft retained", model.worksheet.Selected), "Status: "+displayedStatus(model.statusText()), model.keymap.primaryLabel(actionFinish)+" save+stay · "+model.keymap.primaryLabel(actionCommitNext)+" commit+next", model.keymap.labels(actionSaveQuit)+" save+quit", "Please resize; Worksheet data is safe.")
	} else {
		lines = append(lines, strings.Split(assurance, "\n")...)
		quit := actionQuit
		if model.mode == chooseMode {
			quit = actionChooseQuit
			lines = append(lines, model.modeLabel(), model.keymap.primaryLabel(actionChooseClose)+" normal")
		}
		if model.mode == startingNumberMode || model.mode == resumeNumberMode {
			quit = actionPromptQuit
		}
		if model.helpOpen {
			quit = actionHelpQuit
		}
		lines = append(lines, model.keymap.primaryLabel(quit)+" quit", instruction, "Status: "+displayedStatus(model.statusText()))
		if model.helpOpen {
			lines = append(lines, model.keymap.primaryLabel(actionHelpClose)+" close help")
		}
	}
	for index := range lines {
		lines[index] = runewidth.Truncate(lines[index], max(1, model.size.width), "…")
	}
	return strings.Join(lines[:min(len(lines), max(1, model.size.height))], "\n")
}

func (model worksheetModel) styled(code, text string) string {
	if !model.useColor {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

func (model worksheetModel) gridAnswerDisplayWidth(lastVisible int) int {
	prefixWidth := runewidth.StringWidth(strconv.Itoa(lastVisible)) + 5
	return max(1, model.layout().width-prefixWidth)
}

func truncateGridAnswer(answer string, width int) string {
	display := singleLineAnswer(answer)
	if answer != "" && runewidth.StringWidth(strings.TrimSpace(display)) == 0 {
		display = "(answered, blank)"
	}
	return runewidth.Truncate(display, width, "…")
}

func singleLineAnswer(answer string) string {
	return strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ").Replace(answer)
}

func selectedPreview(storedWorksheet worksheet) string {
	preview := storedWorksheet.answer(storedWorksheet.Selected)
	if preview == "" {
		return "(empty)"
	}
	return preview
}

func displayedStatus(status string) string {
	if status == "" {
		return "Worksheet ready"
	}
	return status
}

func (model worksheetModel) statusText() string {
	if len(model.pendingKeys) != 0 {
		return "Pending input: " + strings.Join(model.pendingKeys, "")
	}
	return model.status
}
