# V1 release checklist

Use a reviewed candidate after automated gates pass. Check a box only after observing the
behavior in the named environment. PTY output, fixture programs, and static screenshots cannot
prove a physical cursor blinks or an actual desktop clipboard received text. All real-terminal
observations below are **pending** until a human records them; this document does not declare a
release, create a tag, or publish a binary.

## Candidate gates

- [ ] Record the intended commit and confirm a clean candidate checkout with `git status --short`.
- [ ] Run `GOFLAGS='-count=1 -timeout=180s' just check` for uncached formatting, vet, and the
      complete acceptance suite.
- [ ] Run `just test-race` (`GORACE='atexit_sleep_ms=0' GOFLAGS='-race' just test -count=1 -timeout=20m`).
      This instruments the harness and real executable without the race runtime's default
      exit delay on every CLI subprocess. The suite takes 4–6 minutes on an idle host and over
      7 minutes on a loaded one, so the 20-minute budget only stops a hung run.
- [ ] Run `just smoke-install`: temporary `GOBIN`, installation through `just install`, and
      `just test` driving that installed executable's named PTY and noninteractive workflow.
- [ ] If a candidate tag already exists, install its public module into a fresh temporary
      `GOBIN` with `go install github.com/vimkim/grill-tui/cmd/grill-tui@<tag>`, then run the
      installed command's help/version and named workflow from a temporary working directory.

## Headless evidence and its limits

On 2026-09-28, production source `7c23434` with this workflow's test/documentation changes
applied passed the following implementation checks. The candidate checklist above remains
a procedure for each release.

| Automated check | Observed result | Local log |
| --- | --- | --- |
| `GOFLAGS='-count=1 -timeout=180s' just check` | Formatting/vet passed; full acceptance suite passed in 77.002 s | `.tmp/issue25/final-check.log` |
| `just smoke-install` | Isolated installed named workflow passed in 1.201 s | `.tmp/issue25/final-smoke-install.log` |
| Failing executable selected in test harness | Failed the first CLI command as expected | `.tmp/issue25/selected-binary-negative.log` |
| Initial `GOFLAGS='-race' just test -count=1 -timeout=5m` | Suite budget expired; no assertion failure or data race was reported before timeout | `.tmp/issue25/race-final.log` |
| `GORACE='atexit_sleep_ms=0' GOFLAGS='-race' just test -count=1 -timeout=5m` | Full instrumented suite passed in 245.170 s; no race reports | `.tmp/issue25/race-no-exit-delay.log` |

These `.tmp` logs are ignored local review artifacts, not durable remote CI evidence.
The race rerun disables only the runtime's per-process exit sleep; race instrumentation
remains enabled in the CLI-heavy acceptance suite. Go documents the default 1000 ms exit
sleep under [race detector options](https://go.dev/doc/articles/race_detector#Options).

The acceptance suite observes the compiled executable via PTY output, stdout/stderr, exit
status, filesystem artifacts, public SQLite views, and clipboard/editor fixture effects.
Installed smoke covers named launch, Presets, bracketed Unicode multiline paste, save-and-stay,
persistence/resume, concurrent read-only CLI/SQL readers, list/result/query/config/help/version,
and the isolated installed executable. Its selector exists only in the test harness.

Production [screenshots](images/README.md) replay actual PTY terminal cells at 80×24 and
120×36. Raw ANSI, text, and JSON provenance accompany both modes at both sizes. Source revision
and binary digest are recorded per capture. The palette/font/title strip are capture-renderer
choices. Insert captures show one cursor position; their provenance explicitly says physical
blink was not verified. Review images for readable production hierarchy; use the manual tests
below for real terminal behavior.

Automated tests cover emitted real-cursor requests, virtual/plain fallback markers, synthetic
Ctrl-Enter sequences and required Ctrl-J, bracketed paste, fixture clipboard/editor routing,
resize geometry/state preservation, preview/help scrolling, tiny Insert save-and-quit, and
`NO_COLOR` cues. These are headless observations, not completed entries in the environment
matrix. Preserve automated gate logs with the candidate review; record actual manual results
separately with tester, date, commit, terminal, and environment.

## Common manual procedure

Use a new temporary working directory and isolated XDG configuration in every environment.
Launch `grill-tui --name release-check 41`; confirm the named range is 41–50, press `r`, then
plain `s` to enter Choose Mode without changing the clipboard. Press `gg`, Space, then `s`
to copy the chosen answer. Paste into an independent text target and confirm `41. recommended`. Record the
clipboard backend named by status. Quit, reopen the same name without START, confirm Last
Answered Number 41 and Enter's default 42, then inspect `result --answers`, inclusive `query`,
and `list` while the TUI is open. Open a second name independently; a second writer on
`release-check` must report it is already open.

Click a ledger row to select it. Wheel over the ledger must move three slots and clamp at
endpoints; wheel over the preview must scroll content without moving selection. Verify the
terminal's selection override (often Shift-drag) still selects terminal text during mouse
capture and Worksheet input continues afterward.

Plain `s` is required. Record whether Ctrl-S arrives, but interception by terminal flow
control, SSH, or tmux is informational. On an empty Worksheet, press `s` to enter Choose Mode,
then `s` again: it must report no answers and leave the existing clipboard content intact.

## Compatibility matrix

- [ ] **WSL under Windows Terminal:** common procedure in Linux; confirm `clip.exe` and actual
      Unicode/multiline paste into a Windows application.
- [ ] **Wayland:** with `WAYLAND_DISPLAY` and `wl-copy`, confirm that backend and actual receipt.
- [ ] **X11:** with `DISPLAY`, test `xclip`, then only `xsel`; verify routing and actual receipt.
- [ ] **SSH:** hide desktop clipboard tools and unset display variables; plain `s` must reach
      the clipboard of a supporting terminal that permits OSC 52.
- [ ] **tmux:** record client/server versions and clipboard settings; test common procedure,
      mouse/panel routing, terminal text selection, editor handoff, and actual clipboard receipt.
- [ ] **Direct OSC 52:** outside tmux, hide `clip.exe`, `wl-copy`, `xclip`, and `xsel`, unset
      desktop display variables, and confirm OSC 52 status plus actual clipboard receipt.

Record terminal/version, distribution, display server, SSH/tmux versions/settings, reported
backend, plain-s result, mouse result, terminal-selection result, optional Ctrl-S result, and
required terminal settings. OSC 52 status proves a sequence was sent, not that it was accepted.
A pass requires the applicable supported clipboard route to work in its actual environment.

## Cursor, editor, and paste

- [ ] Enter Insert Mode on empty and populated slots. Observe the physical insertion cursor's
      position, visibility, and blink in a capable terminal. Repeat with `NO_COLOR=1`.
- [ ] Observe the reverse-video virtual cursor with unknown capabilities and the blinking `|`
      marker with `TERM=dumb`. Confirm both remain visible with `NO_COLOR=1`; do not count a
      static image as blink evidence.
- [ ] Navigate/edit Unicode with arrows, Home/End, word/document keys, Backspace/Delete, and
      Ctrl-W; confirm no text corruption and readable wrapping/vertical scrolling.
- [ ] Insert hard newlines with **Ctrl-J** and Alt-Enter, save, and confirm stored paragraphs in
      `result --answers`. Ctrl-J is required in every environment.
- [ ] On an enhanced-keyboard terminal, record whether Ctrl-Enter arrives distinctly and inserts
      a newline. A legacy terminal's indistinguishable Ctrl-Enter is documented, not a release
      failure; Ctrl-J must work.
- [ ] Use the real terminal's bracketed-paste command for Unicode paragraphs, command letters
      (`q`, `r`, `D`), CRLF, and tabs. Confirm literal text, LF normalization/four-space tabs,
      and no Worksheet actions. Soft wrapping must not create stored hard newlines.
- [ ] Esc saves and stays; Enter saves and advances. Empty Esc clears; Normal `u` restores the
      complete prior answer. An unchanged edit must preserve an earlier meaningful undo.
- [ ] Ctrl-Q and Ctrl-C in Insert Mode save and stay before quitting. Typed `q` is answer text.
      Repeat below the minimum terminal size and inspect saved answers after reopening.
- [ ] Use a controlled persistence-failure fixture/candidate test to confirm save-and-quit
      retains the draft and keeps the process running. Record automated evidence separately
      if this cannot be safely reproduced in the real terminal.

## External editor handoff

- [ ] Set `$VISUAL` to a real editor executable or wrapper; set a different `$EDITOR`. `E` must
      hand the complete selected answer to VISUAL and restore the TUI correctly on exit.
- [ ] Save changed Unicode/multiline content and exit successfully: commit and advance. Undo
      must restore the complete prior answer.
- [ ] Exit successfully without changing exact file bytes: selection and previous undo must
      remain intact. Confirm this with an existing meaningful undo action.
- [ ] Use a failing wrapper/editor; answer, selection, and undo must survive with an error.
      An invalid nonempty VISUAL must not fall through to EDITOR. Empty/unset VISUAL uses EDITOR.
- [ ] Confirm a wrapper script works for editor flags; the configured value is a single
      executable path rather than a shell command.

## Choose Mode and repeated questions

All checks in this section remain **pending** until observed in a real terminal. Executable
PTY tests and fixture clipboard captures provide automated evidence separately.

- [ ] Answer through Q11, revise Q3 and Q5, and enter Choose Mode with `v` at Q3. Choose
      Q3, Q5, and Q8 with Space; confirm the cursor advances to Q9. Press `f`; confirm Q9–Q11
      are added, Q11 is current, and the chosen count is six. Copy with plain `s` into an
      independent application and verify only Q3, Q5, Q8–Q11, original numbers, and multiline text.
- [ ] Revisit a chosen slot and remove it with Space; verify the cursor advances. Repeat copy,
      choose only blanks, and copy an empty set: the last two must preserve the desktop clipboard.
      Clipboard failure must leave answers and choices intact. In Normal Mode, each of `s`,
      `Ctrl-S`, `C`, and `Y` must enter Choose Mode with empty choices without copying, including
      after leaving Choose Mode with Esc; the existing clipboard must remain intact.
- [ ] Distinguish cursor `>` from chosen `[x]` and unchosen `[ ]` under normal colors and
      `NO_COLOR=1`, at 80×24, narrow, and wide sizes. Resize and open/close mode-aware help without
      losing choices. Mouse navigation changes the cursor independently of membership.
- [ ] Rebind Choose Mode toggle, forward, copy, close, and quit; verify displayed actions and
      behavior. At tiny sizes, the effective return-to-Normal and quit keys remain available.
- [ ] Exit Choose Mode, then undo the prior answer action. Verify entering/choosing/copying
      preserved that undo, reset/edit/structural keys were inactive in Choose Mode, and the
      chosen set is empty when reentering or restarting.

## Live layout, help, and safety

- [ ] Resize the live Normal and Insert modes through **80×24, 120×36, 160×45, a narrow supported
      size such as 50×15, and a tiny size such as 40×10**, then restore. Check selected visibility,
      ledger row growth, 112-column centered cap, bounded preview/editor, separate status/actions,
      compact header clipping, and explicit minimum-size notice.
- [ ] Resize with a multiline draft and a previous undo action. Confirm no answer/selection/draft
      or undo loss, and no persistence caused by resizing alone. At tiny size, recover by resize
      or configured save/stay/save/quit actions.
- [ ] Scroll a long preview with PgUp/PgDn and panel wheel; reach hidden lines without changing
      selection. Open `?`, page through every group at narrow sizes, and close; verify effective
      bindings, including unbound actions, and intact Worksheet/undo state.
- [ ] Test a remapped sequence: visible prefix, expiry, and nonmatching-key replay. Verify the
      README's Ctrl-Q finish example also overrides Insert save_quit to avoid a conflict.
- [ ] Run with normal colors, a contrasting terminal palette, and `NO_COLOR=1`. Selected,
      answered/blank, mode, pending prefix, warning, and failure states must remain understandable.
- [ ] Ctrl-R once only arms reset; another key or expiry disarms it. Two presses within two
      seconds archive a valid database, remove active primary/backup, and return to the same-name
      starting prompt. Earlier archives remain and do not appear in `list`.

## Observation record

All physical/desktop observations are currently **pending**. Add one row per actual run;
do not replace pending with inferred passes from fixtures or screenshots.

| Commit / date / tester | Environment and terminal | Cursor / newlines / paste | Clipboard / editor | Resize / colors / NO_COLOR | Result and notes |
| --- | --- | --- | --- | --- | --- |
| Pending | WSL / Windows Terminal | Pending | Pending | Pending | Not observed |
| Pending | Wayland | Pending | Pending | Pending | Not observed |
| Pending | X11 | Pending | Pending | Pending | Not observed |
| Pending | SSH / OSC 52 | Pending | Pending | Pending | Not observed |
| Pending | tmux | Pending | Pending | Pending | Not observed |
| Pending | Direct OSC 52 | Pending | Pending | Pending | Not observed |

## Scope check

V1 supports Linux terminals, including Linux under WSL. Native Windows/macOS, AI-service
integration, legacy/schema migration, and packaging beyond `go install` are outside scope.
Prototype branches are design evidence only; production ships neither prototype code nor
layout-switch controls.
