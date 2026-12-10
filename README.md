<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="./assets/readme/hero-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="./assets/readme/hero-light.svg">
    <img src="./assets/readme/hero-light.svg" width="100%" alt="grill-tui: a Linux terminal Worksheet that copies only the chosen numbered answers">
  </picture>
</p>

<p align="center"><strong>English</strong> · <a href="./README.ko.md">한국어</a></p>

grill-tui is a Linux terminal Worksheet for answering numbered questions quickly, then pasting
the answers back into the conversation that asked them. Use one-key Presets for common answers,
write multiline Custom answers, and copy a correctly numbered Answer List.

## How it works

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="./assets/readme/how-it-works-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="./assets/readme/how-it-works-light.svg">
    <img src="./assets/readme/how-it-works-light.svg" width="100%" alt="grill-tui architecture: CLI dispatch, Worksheet TUI, SQLite Worksheet Database, read-only subcommands, and clipboard backends">
  </picture>
</p>

`grill-tui` reads your keymap from `config.toml`, takes a per-name `flock`, loads the
Worksheet Database, and starts the Bubble Tea Worksheet. Every answer edit is saved to
`.grill-data/<name>/worksheet.sqlite` before the screen updates. In Choose Mode, the copy key
sends only the chosen answers, as a numbered Answer List, to the first clipboard backend that
works. The `list`, `result`, and `query` subcommands open the same database read-only, so they
work while the TUI is open.

## Quickstart

```sh
go install github.com/vimkim/grill-tui/cmd/grill-tui@latest
grill-tui --name planning 12
```

Go installs into `GOBIN` when set, otherwise `GOPATH/bin`; add that directory to `PATH`.
The tagged release may lag behind the workflow documented here. To try the current source:

```sh
git clone https://github.com/vimkim/grill-tui
cd grill-tui
just install
```

`just install` prints the destination. Run `just --choose` in the clone to pick any other
recipe from a menu.

## What it looks like

![Production Responsive Ledger at 80×24](docs/images/worksheet-80x24.png)

![Production Insert Mode at 120×36](docs/images/insert-120x36.png)

Both screenshots capture actual production PTY terminal cells, with a separate renderer's
palette, font, and title strip. They are static observations, so they cannot verify physical
cursor blink. [Raw ANSI, text, and provenance](docs/images/README.md) identify the source binary
and dimensions; the throwaway prototype is design evidence only.

## Usage

Run in the directory that should own the Worksheet:

```sh
grill-tui                         # implicit Worksheet Name: untitled
grill-tui 12                      # select Answer Slot 12 without a prompt
grill-tui --name planning         # independent named Worksheet
grill-tui --name planning 12      # name and positional START compose
```

A new Worksheet prompts for a positive starting number and initially has ten Answer Slots.
An existing Worksheet shows its Last Answered Number and asks where to resume. Enter chooses
that number plus one, or the first slot if no answers exist. Last Answered Number means the
highest currently non-empty answer, even if there are gaps; it is not the most recently edited
slot. Positional `START` bypasses the prompt and selects that number. Selecting outside the
logical range expands it without replacing earlier answers. Answering or clearing-and-advancing
from the final slot adds another slot. Large empty ranges are stored sparsely.

Worksheet Names match `[a-z0-9][a-z0-9_-]{0,63}`: 1 to 64 characters, lowercase letters or digits
first, then lowercase letters, digits, `_`, or `-`. Invalid names are rejected without
normalization or storage access. `untitled` is reserved: omit `--name` to select it;
explicit `--name untitled` is rejected.

The subcommand comes first; omit `--name` for the default Worksheet:

```sh
grill-tui list
grill-tui result --name planning                 # absolute SQLite path
grill-tui result --name planning --answers       # complete Answer List
grill-tui query 12 20 --name planning             # answered slots 12 to 20 inclusive
grill-tui query --name planning 12 20             # either flag position works
grill-tui config defaults
grill-tui config install                         # refuses to overwrite configuration
grill-tui config install --force                 # backs up the old file before replacement
grill-tui help
grill-tui version
```

`list` prints `NAME`, `RANGE`, `ANSWERED`, `LAST`, and `UPDATED`, ordered by most recent update
first (name breaks equal-time ties), including `untitled`. An empty Worksheet's `LAST` is `—`.
Archives are excluded. If any active Worksheet cannot be read, discovery names every unreadable
Worksheet on stderr and exits nonzero rather than presenting an incomplete list.

`result --answers` and `query` omit unanswered slots, order answers by number, and indent
multiline continuation lines beneath the answer text. Output contains stored answers and numbers;
question text is never stored or invented. Empty results have empty stdout and succeed. Query
bounds outside the range do not expand it. `list`, `result`, and `query` are read-only: they do
not create or repair databases, acquire a writer lock, or mutate saved Worksheet state.

`help`, `-h`, and `--help` show usage. Use `help launch`, `help list`, `help result`, `help query`,
`help config`, or a subcommand's `--help` for specific help. `version`, `-v`, and `--version`
print `grill-tui vX.Y.Z` for tagged binaries, or `grill-tui devel` with an abbreviated Git
revision when build metadata provides one. Help/version do not open or lock storage. Misspelled
flags fail with a useful suggestion. Configuration commands operate on user configuration,
without opening a Worksheet.

## Keys

Normal Mode bindings are case-sensitive. Uppercase `C`, `D`, `E`, and `Y` invoke commands.

| Normal Mode key | Action |
| --- | --- |
| `↑` / `↓`, `k` / `j`, `Ctrl-P` / `Ctrl-N` | Move between Answer Slots |
| `←` / `→` | Rebase every slot number by −1 / +1, preserving answers; invalid endpoints are refused |
| `gg` | Select the first slot |
| `G` | Select the Last Answered Number, or the first slot if empty |
| `Space` | Clear the current answer and advance; append a blank slot at the bottom |
| `r` / `R`, `y`, `n` / `N` | Answer `recommended`, `yes`, `no`, then advance |
| `1` to `5`, `a` to `e`, `A` / `B` | Answer with the exact number or letter, then advance |
| `x` | Answer `explain further`, then advance |
| `i` | Edit the current Custom answer in Insert Mode |
| `v` | Enter Choose Mode to copy a subset of answers |
| `E` | Edit the current answer with an external editor |
| `O` / `o` | Insert and select a blank slot above / below, shifting later answers with their numbers |
| `D` | Delete the slot and shift later slots upward; deleting the only slot is refused |
| `Backspace` / `Delete` | Clear the answer, keeping the slot and selection |
| `u` | Undo the last meaningful answer edit, clear, Preset, rebase, insertion, or deletion |
| `s`, `Ctrl-S`, `C`, `Y` | Enter Choose Mode without copying |
| `PgUp` / `PgDn` | Scroll the selected answer preview |
| `Ctrl-R` twice within two seconds | Archive and reset the selected Worksheet |
| `?` | Open grouped help with the effective bindings |
| `q`, `Ctrl-Q`, `Ctrl-C` | Quit |
| `Esc` | Do nothing |

A blank clear or other no-op preserves the previous one-level undo. Slot deletion selects the
shifted-in slot, or the new bottom slot. Click a ledger row to select it. Wheel over the ledger
moves three slots and clamps at range boundaries; a wheel at a true boundary is a no-op. Wheel
over the preview scrolls its wrapped content without moving selection.

## Custom answers

`i` opens the selected answer in the maintained Bubbles v2 multiline textarea.

| Insert Mode key | Action |
| --- | --- |
| `Enter` | Save and advance, extending the range when needed |
| `Esc` | Save and stay, returning to Normal Mode |
| `Ctrl-Q`, `Ctrl-C` | Save and stay, then quit |
| `Ctrl-J`, `Alt-Enter`, enhanced `Ctrl-Enter` | Insert a stored hard newline |

Finishing an empty draft clears the answer. A completed edit is one Normal Mode undo action;
an unchanged draft preserves the previous undo. Save failures retain the draft and keep the
process running, including save-and-quit below the minimum terminal size. Typed `q` remains
answer text. Resize to recover the full editor, or use the configured save/stay or save/quit keys.

Use arrows for character/line movement, Home/End for line boundaries, Ctrl-Home/Ctrl-End for
document boundaries, and Ctrl-Left/Ctrl-Right or Alt-B/Alt-F for word movement. Backspace/Delete
erase before/after the cursor; Ctrl-W erases the previous word. Help lists the supported
additional textarea controls. Soft wrapping adds no stored newlines, and the editor scrolls
vertically to keep the cursor visible. There is no editor text selection, search/replace,
syntax highlighting, or separate Insert Mode undo history.

**Ctrl-J is the required newline fallback.** Some terminals cannot distinguish Ctrl-Enter
from Enter; enhanced keyboard reporting is needed for a distinct Ctrl-Enter event. The editor
prefers a real blinking terminal cursor, uses a reverse-video virtual cursor when capabilities
are unknown, and uses a blinking `|` marker for `TERM=dumb`. `NO_COLOR` keeps those cursor cues.
Physical visibility and blink require the [real-terminal checks](docs/release-checklist.md).

Terminal bracketed paste inserts text literally, including newlines and command letters;
it does not invoke Worksheet actions. Use the terminal's paste command: the textarea clipboard
shortcut is disabled. CRLF paste becomes LF; tabs expand to four spaces and other control
characters are removed. An untouched seeded answer retains its original bytes, including CRLF
and tabs; a changed draft uses normalized textarea text. The textarea supports at most 10,000
hard lines. An oversized saved answer, paste, or newline is refused before text changes;
use `E` for larger answers. Their saved bytes and Normal Mode undo remain intact.

`E` uses `$VISUAL` first, falling back to `$EDITOR` only when `$VISUAL` is empty or unset.
An invalid nonempty `$VISUAL` reports failure rather than trying `$EDITOR`. The value is one
executable path, not a shell command; use a wrapper script for flags. The editor receives a
private temporary file seeded with the complete answer. A successful changed result commits
and advances. An exactly unchanged file is a true no-op, preserving selection and prior undo.
An editor error or unreadable result preserves the answer, selection, and undo and reports failure.

## Copying your answers

In Normal Mode, `s`, `Ctrl-S`, `C`, and `Y` enter Choose Mode with empty choices and leave
the clipboard unchanged. Select the answers you need, then press a copy key in Choose Mode
to copy only those answers. Some terminals intercept Ctrl-S for flow control; plain `s`
is the dependable alternative. With no chosen answers, the clipboard is left unchanged.
The copied text uses the same numbered Answer List format as `result --answers` and `query`.
For the complete Answer List, choose all slots with `gg` then `f`, or run `result --answers`.

Available backends are tried in order: WSL `clip.exe`, Wayland `wl-copy`, X11 `xclip`, then
`xsel`, followed by OSC 52 to the controlling terminal. Desktop backends require their platform
environment variables and executables. A failing backend falls through to the next available
route. The status names the successful route; when all routes fail it reports an error without
changing answers. OSC 52 success means the sequence was written; the terminal or tmux must
permit clipboard updates for it to reach the actual clipboard. `TERM=dumb` cannot use that
fallback. Verify actual desktop/SSH clipboard receipt with the release checklist.

## Choosing answers for reasked questions

When you answer `explain further`, the conversation may rephrase that question and ask it
again alongside new questions. Update those answers in Normal or Insert Mode, then use
Choose Mode to copy just the numbers requested in the new round.

Press `v` or a copy key (`s`, `Ctrl-S`, `C`, `Y`) in Normal Mode. The cursor stays on the
current Answer Slot; choices start empty and entering the mode does not copy anything.
`>` identifies the cursor, while `[x]` marks a chosen slot and `[ ]` an unchosen slot.
The header shows Choose Mode and the chosen-slot count, including chosen unanswered slots.

| Choose Mode key | Action |
| --- | --- |
| `↑` / `↓`, `k` / `j`, `Ctrl-P` / `Ctrl-N` | Move the cursor without changing choices |
| `gg` / `G` | First slot / Last Answered Number (first slot if empty) |
| `Space` | Toggle the current slot's choice, then advance; stay at the final logical slot |
| `f` | Add every slot from the cursor through Last Answered Number, then move there |
| `s`, `Ctrl-S`, `C`, `Y` | Copy only chosen answered slots; remain in Choose Mode |
| `PgUp` / `PgDn` | Scroll the selected answer preview |
| `?` | Open Choose Mode help, retaining choices when it closes |
| `Esc` | Return to Normal Mode and discard choices |
| `q`, `Ctrl-Q`, `Ctrl-C` | Quit |

For a round asking **Q3, Q5, and Q8 to Q11**, with Q11 the Last Answered Number:

1. Navigate to Q3 in Normal Mode and press `v`.
2. Press Space on Q3, navigate to Q5 and press Space, then navigate to Q8 and press Space.
   Q3, Q5, and Q8 are chosen; the cursor is now at Q9.
3. Press `f`. Q9 to Q11 are added to the earlier choices and the cursor moves to Q11.
4. Press `s`. The clipboard contains only answers to **3, 5, 8, 9, 10, 11**, in that order,
   with their original question numbers and multiline indentation.

Revisit a chosen slot and press Space to remove it and advance. `f` adds to the existing set;
it stops at the highest answered number, ignoring trailing blanks. With no answers, or with
the cursor beyond that number, it reports no forward answered range and leaves choices intact.
Gaps can be chosen but their unanswered slots are omitted from the copied Answer List. A chosen
answer still containing `explain further` is copied literally until you replace it.

With no chosen answered slots, copy leaves the clipboard unchanged and reports that outcome.
A copy failure preserves the choices and answers. Successful copy keeps the choices for repeat
copying or adjustment. Choices and Choose Mode navigation are temporary: they survive help and
resize, but are discarded on leaving the mode or restarting. They do not save Worksheet data
or consume the answer undo. Mouse click/wheel navigation moves the cursor without changing
choices; the preview wheel scrolls the answer.

Return to Normal Mode to edit answers, enter Presets, rebase, insert/delete slots, undo, or reset.
Finish an Insert Mode draft before entering Choose Mode. Space remains clear-and-advance in
Normal Mode and literal text in Insert Mode. The tool chooses answers manually; the conversation
decides which questions to reask.

## Storage and SQL

Each Worksheet has one authoritative SQLite database:

```text
.grill-data/<name>/worksheet.sqlite
.grill-data/<name>/worksheet.backup.sqlite
.grill-data/<name>/worksheet.lock
.grill-data/<name>/archive/<timestamp>.sqlite
```

Data directories use owner-only `0700` permissions; databases, backups, locks, archives, and
data files use `0600`. `.grill-data/.gitignore` excludes saved answers from Git. SQLite owns
answers, numbering, and saved interaction/undo state; there is no JSON mirror or generated
export database. The [architecture decision](docs/adr/0001-sqlite-per-worksheet.md) records why.

The stable public SQL views expose these columns **in this order**:

| View | Columns |
| --- | --- |
| `answer_slots` | `question_number`, `answer`, `is_answered` |
| `answered_questions` | `question_number`, `answer` |
| `worksheet_info` | `worksheet_name`, `first_number`, `last_number`, `last_answered_number`, `answered_count`, `updated_at` |

`answer_slots` includes every logical slot, even sparsely stored blanks: unanswered `answer`
is `''` and `is_answered` is `0`; non-empty answers use `1`. `answered_questions` omits blanks.
`worksheet_info` contains one row; `last_answered_number` is `NULL` when empty, otherwise the
highest answered number, and `updated_at` is an RFC 3339 timestamp. SQL rows have no guaranteed
order without `ORDER BY`. Private tables are not a compatibility interface.

With the optional SQLite CLI installed:

```sh
db="$(grill-tui result --name planning)"
sqlite3 -readonly "$db" 'SELECT question_number, answer, is_answered FROM answer_slots ORDER BY question_number;'
sqlite3 -readonly "$db" 'SELECT question_number, answer FROM answered_questions WHERE question_number BETWEEN 12 AND 20 ORDER BY question_number;'
sqlite3 -readonly "$db" 'SELECT worksheet_name, first_number, last_number, last_answered_number, answered_count, updated_at FROM worksheet_info;'
```

Different Worksheet Names can have simultaneous TUI writers. A per-name application `flock`
rejects a second writer for the same Worksheet clearly. SQLite transactions and WAL allow
concurrent read-only CLI and external SQLite readers to inspect committed answers while the
TUI is open. Use `-readonly` for external clients. External writes are unsupported: they bypass
application locking, undo, permission, and backup guarantees.

The application creates consistent SQLite backups and validates them before trusting them.
Interactive opening recovers a missing or corrupt primary from a valid backup, preserving
corrupt primary bytes as `worksheet.corrupt-*.sqlite` first. If neither copy is usable, it
stops with a repair message instead of creating an empty Worksheet. Unsupported schemas are
refused; legacy `.grill-tui` state is ignored. No legacy import or schema migration is provided.

`Ctrl-R` first arms reset; another key or expiry cancels it. A second Ctrl-R within two seconds
writes a valid timestamped archive, removes the active primary and backup, and returns to the
same Worksheet Name's starting-number prompt. Earlier archives remain indefinitely. Merely
opening or resuming a Worksheet never resets, replaces, or archives its answers.

## Responsive layout

The Responsive Ledger puts a compact product/mode/name/range/progress header above the ledger,
then a bounded preview or editor, a separate status line, and mode-specific actions. At 80×24,
Normal Mode shows ten ledger rows with a compact preview; Insert Mode gives more height to the
editor. Taller screens show more slots. Content is centered and capped at 112 columns; the
minimum supported size is 50×15, with an explicit notice below that size. Long names, header
metadata, and status messages can clip compactly at narrow widths.

The preview is bounded; PgUp/PgDn and its panel wheel reveal hidden wrapped lines. Resize,
preview scrolling, and help scrolling change only the visible layout, without saving Worksheet
state or losing answers, selection, an Insert draft, or undo. Colors repeat the textual selection,
blank, mode, warning, and error cues. Set `NO_COLOR=1` to disable colors.
Whitespace-only non-empty Custom answers keep an `(answered, blank)` ledger cue so they
remain distinguishable from unanswered slots.

## Customizing keys

`config defaults` prints complete TOML. `config install` writes
`$XDG_CONFIG_HOME/grill-tui/config.toml` (normally `~/.config/grill-tui/config.toml`) and refuses
to overwrite it. `--force` saves a timestamped backup first. Unknown actions, invalid keys,
wrong value types, duplicate bindings, and ambiguous prefixes in the same mode are rejected
before opening a Worksheet.

Bindings are arrays and mode-specific: `[keymap]` for Normal Mode, `[keymap.insert]` for Insert
Mode, `[keymap.choose]` for Choose Mode, `[keymap.prompt]` for starting/resume prompts, and
`[keymap.help_view]` for the help overlay. Normal Mode `copy` and `choose_mode` both enter
Choose Mode without copying; `[keymap.choose].copy` copies chosen answers. The default
Normal Mode `choose_mode` binding `v` must be rebound or disabled with `choose_mode = []`
if another Normal Mode action uses `v`.
Each binding can be a single key (`"z"`), contiguous sequence (`"gg"`), or named-key sequence
(`"ctrl+x ctrl+y"`). Sequences are case-sensitive. A pending prefix appears in status, expires
after one second by default, and is cancelled by a mismatch; the nonmatching key still performs
its normal action. Combined terminal input and successive keys behave alike.

For example, remap movement and give Ctrl-Q save-and-stay while keeping Ctrl-C save-and-quit:

```toml
[input]
sequence_timeout_ms = 1000 # allowed: 100 to 5000 milliseconds

[keymap]
choose_mode = ["ctrl+v"] # release v for the movement binding below
move_down = ["z", "v"]
quit = ["q"]
preview_up = ["pgup"]
preview_down = ["pgdown"]

[keymap.insert]
commit = ["enter"]
finish = ["esc", "ctrl+q"]
save_quit = ["ctrl+c"] # remove Ctrl-Q here to avoid a same-mode conflict
newline = ["ctrl+enter", "ctrl+j", "alt+enter"]

[keymap.choose]
toggle = ["space"]
forward = ["f"]
close = ["esc"]
move_down = ["down", "j", "ctrl+n"]
move_up = ["up", "k", "ctrl+p"]
jump_first = ["gg"]
jump_last = ["G"]
copy = ["s", "ctrl+s", "C", "Y"]
preview_up = ["pgup"]
preview_down = ["pgdown"]
help = ["?"]
quit = ["q", "ctrl+q", "ctrl+c"]

[keymap.help_view]
up = ["up", "k"]
down = ["down", "j"]
page_up = ["pgup"]
page_down = ["pgdown", "space"]
first = ["home"]
last = ["end"]
close = ["?", "esc"]
quit = ["q", "ctrl+q", "ctrl+c"]
```

Help groups Navigation, Answering, Editing, Structure, Output, and Worksheet, shows effective
bindings including `[]` as unbound, and pages at small sizes. The help controls above are the
defaults; closing help preserves Worksheet state and undo. Normal `quit`, Insert `commit`,
`finish`, and `save_quit`, prompt `submit` and `quit`, and help `close` and `quit` must retain at
least one binding each. Choose Mode `close`, `quit`, and `copy` must also retain bindings.
Both Normal and Choose Mode `copy` must retain a route other than Ctrl-S. Choose Mode uses
independent bindings, so remapping Normal Mode movement or copy does not change Choose Mode.
Mode separation lets the same key do different things in Normal, Insert, Choose, prompt,
and help modes. Choose Mode help displays its effective bindings, including unbound actions.

## V1 platform boundary

V1 supports Linux terminals, including Linux under WSL in Windows Terminal, Wayland, X11,
SSH, and tmux. Native Windows and macOS, AI-service integration, schema/legacy migration,
and packaging beyond `go install` are outside this release. See the
[release checklist](docs/release-checklist.md) for real-terminal observations and outstanding
manual checks. Prototype code and layout-switch controls are not part of production.

## Development

The project uses [just](https://github.com/casey/just). Run `just` to list the recipes, or
`just --choose` to pick one from a menu:

```sh
just run --name planning 12
just check           # formatting, vet, complete acceptance suite
just check-uncached  # check without the Go test cache
just test -run TestInstalledWorksheetWorkflow -count=1 -timeout=90s
just test-race       # full suite under the race detector
just build           # build into .tmp/
just install         # install current source and print its destination
just smoke-install   # isolated install, named PTY workflow, CLI and public SQL
```

Acceptance tests drive a freshly compiled executable through subprocesses and a PTY. The
installed smoke uses the same test code with a test-only external executable selector, installs
through `just install` into a temporary `GOBIN`, and runs the named workflow through `just test`.
It isolates working/configuration directories and checks persisted multiline answers, resume,
live readers, list/result/query/config/help/version, selective Choose Mode clipboard output,
and public SQL. Production CLI contains no test routes. Run `just check` before pushing;
GitHub Actions runs the repository gates.

Two recipes regenerate documentation assets:

```sh
just screenshots      # recapture docs/images from the production binary
just readme-diagrams  # re-export assets/readme/how-it-works-*.svg with Archify
```

`just screenshots` needs Python 3 and DejaVu Sans Mono; see
[production terminal captures](docs/images/README.md). `just readme-diagrams` renders
`assets/readme/source/how-it-works.json` and needs Node.js, Chromium, and the Archify skill
(set `ARCHIFY` to its directory). The hero banners in `assets/readme/` are hand-written SVG.

## License

Available under the [MIT License](LICENSE).
