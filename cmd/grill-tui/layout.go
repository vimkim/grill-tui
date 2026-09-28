package main

// ledgerLayout is presentation geometry only. No Worksheet or editor data enters
// this calculation, so content changes cannot move the ledger or action regions.
type ledgerLayout struct {
	width, left, ledgerTop, ledgerRows, panelTop, panelRows, statusTop, actionTop int
}

func calculateLedgerLayout(size terminalSize, mode interactionMode) ledgerLayout {
	width := max(1, min(112, size.width))
	panelRows := 3
	if size.height < 24 {
		panelRows = 2
	}
	if size.height >= 36 {
		panelRows = 4
	}
	if mode == inlineAnswerMode {
		panelRows = max(1, min(size.height-12, min(10, size.height/3)))
	}
	// Five header rows, a gap and panel heading, a gap, status, two actions.
	ledgerRows := max(1, size.height-panelRows-11)
	panelTop := 5 + ledgerRows + 2
	return ledgerLayout{width: width, left: max(0, (size.width-width)/2), ledgerTop: 5,
		ledgerRows: ledgerRows, panelTop: panelTop, panelRows: panelRows,
		statusTop: panelTop + panelRows + 1, actionTop: panelTop + panelRows + 2}
}
