package main

import (
	"cmp"
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"
)

type chosenRange struct{ first, last int }

// Chosen slots use disjoint inclusive ranges, so choosing a sparse Worksheet
// costs space proportional to the user's choices rather than its logical size.
type chosenSlots []chosenRange

func (model worksheetModel) handleChooseStep(step string) (worksheetModel, tea.Cmd) {
	model, action, ok, waiting, command := model.resolveSequence(chooseMode, step)
	if waiting {
		return model, command
	}
	if !ok {
		return model, nil
	}
	if action == actionChooseQuit {
		return model, tea.Quit
	}
	if action == actionChooseClose {
		model.mode = normalMode
		model.chosen = nil
		model.status = "Returned to Normal Mode"
		return model, nil
	}
	if model.terminalTooSmall() {
		return model, nil
	}
	switch action {
	case actionChoosePreviewDown, actionChoosePreviewUp:
		delta := model.layout().panelRows
		if action == actionChoosePreviewUp {
			delta = -delta
		}
		model.previewOffset = max(0, min(model.previewOffset+delta, max(0, len(model.previewLines())-model.layout().panelRows)))
	case actionChooseCopy:
		return model, copyAnswerText(model.worksheet.renderAnswerList(model.chosen.contains))
	case actionChooseToggle:
		model.chosen = model.chosen.withToggle(model.worksheet.Selected)
		if model.worksheet.Selected < model.worksheet.LastNumber {
			model = model.moveChooseCursor(model.worksheet.Selected + 1)
		}
		model.status = "Choice toggled; answers unchanged"
	case actionChooseForward:
		last, answered := model.worksheet.lastAnsweredNumber()
		if !answered || model.worksheet.Selected > last {
			model.status = "No forward answered range; choices unchanged"
			return model, nil
		}
		model.chosen = model.chosen.withRange(model.worksheet.Selected, last)
		model = model.moveChooseCursor(last)
		model.status = fmt.Sprintf("Chosen through Answer Slot %d", last)
	case actionChooseDown:
		model = model.moveSelection(1)
	case actionChooseUp:
		model = model.moveSelection(-1)
	case actionChooseFirst:
		model = model.moveChooseCursor(model.worksheet.FirstNumber)
	case actionChooseLast:
		last, answered := model.worksheet.lastAnsweredNumber()
		if !answered {
			last = model.worksheet.FirstNumber
		}
		model = model.moveChooseCursor(last)
	case actionChooseHelp:
		model.helpOpen = true
		model.helpOffset = 0
	}
	return model, nil
}

func (model worksheetModel) moveChooseCursor(number int) worksheetModel {
	model.worksheet.Selected = number
	model.worksheet.revealSelectionWithin(model.visibleAnswerSlots())
	model.previewOffset = 0
	model.status = "Selection moved"
	return model
}

func (chosen chosenSlots) contains(number int) bool {
	for _, span := range chosen {
		if number < span.first {
			return false
		}
		if number <= span.last {
			return true
		}
	}
	return false
}

func (chosen chosenSlots) count() int {
	count := 0
	for _, span := range chosen {
		count += span.last - span.first + 1
	}
	return count
}

func (chosen chosenSlots) withRange(first, last int) chosenSlots {
	spans := append(slices.Clone(chosen), chosenRange{first, last})
	slices.SortFunc(spans, func(a, b chosenRange) int { return cmp.Compare(a.first, b.first) })
	merged := make(chosenSlots, 0, len(spans))
	for _, span := range spans {
		if len(merged) == 0 || span.first > merged[len(merged)-1].last && span.first-merged[len(merged)-1].last > 1 {
			merged = append(merged, span)
		} else {
			merged[len(merged)-1].last = max(merged[len(merged)-1].last, span.last)
		}
	}
	return merged
}

func (chosen chosenSlots) withToggle(number int) chosenSlots {
	if !chosen.contains(number) {
		return chosen.withRange(number, number)
	}
	remaining := make(chosenSlots, 0, len(chosen)+1)
	for _, span := range chosen {
		if number < span.first || number > span.last {
			remaining = append(remaining, span)
			continue
		}
		if number > span.first {
			remaining = append(remaining, chosenRange{span.first, number - 1})
		}
		if number < span.last {
			remaining = append(remaining, chosenRange{number + 1, span.last})
		}
	}
	return remaining
}
