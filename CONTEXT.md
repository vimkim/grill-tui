# Worksheets

A Worksheet collects numbered answers so they can be returned to the conversation
that asked the questions.

## Language

**Worksheet**:
A named collection of Answer Slots and the current place within that collection.
_Avoid_: Session, workspace.

**Worksheet Name**:
The label that distinguishes one Worksheet from other Worksheets in the same
working directory.

**Worksheet Database**:
The authoritative saved representation of a Worksheet, including its answers,
numbering, current place, and undoable change.

**Answer Slot**:
A numbered place for one answer. A slot is unanswered while its answer is empty.
_Avoid_: Question, record.

**Preset**:
A predefined answer selected with a shortcut, such as `recommended`, `yes`, or
`no`.

**Custom**:
A freely written answer, which may contain multiple lines.

**Normal Mode**:
The mode for navigating Answer Slots and invoking Worksheet actions.

**Insert Mode**:
The mode for editing the selected Answer Slot's Custom answer directly in the
Worksheet.

**Choose Mode**:
The mode for choosing which Answer Slots contribute to a copied Answer List.

**Chosen Answer Slots**:
The set of Answer Slots included in a Choose Mode copy. Membership is independent
of the current place in the Worksheet.

**Answer List**:
The numbered text of answered slots, ordered by number, with continuation lines
indented beneath their answer text.
_Avoid_: Export, transcript.

**Last Answered Number**:
The highest number of a currently answered Answer Slot. It is absent in an empty
Worksheet and does not mean the most recently edited slot.

**Keymap**:
The effective bindings from keys or key sequences to actions in each interaction
mode.
