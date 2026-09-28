# grill-tui

A Linux terminal worksheet for answering a long run of numbered questions quickly, then
pasting the whole set back into the conversation that asked them.

When an AI grills you with twenty numbered questions, answering them in the chat box is
miserable. You lose your place, you retype the same three answers, and the numbering drifts.
`grill-tui` gives you a numbered grid, one-keystroke answers for the common cases, and a
single key that copies every answer you gave, correctly numbered, straight to your clipboard.

## Install

Install the latest tagged release with standard Go tooling:

```sh
go install github.com/vimkim/grill-tui/cmd/grill-tui@latest
```

If you want the source too:

```sh
git clone https://github.com/vimkim/grill-tui
cd grill-tui
just install
```

Both routes put the binary wherever your Go installation sends binaries, which is `GOBIN`
if you have set it and `GOPATH/bin` otherwise. The `just install` route prints the exact
destination, which is useful the first time, since that directory is not always on `PATH`.

## Usage

Run it in the directory you are working in:

```sh
grill-tui
```

The first run asks for a starting number, so the worksheet lines up with the question the
AI just asked. Pass it directly to skip the prompt:

```sh
grill-tui 12
```

Discover the complete command surface with `grill-tui help` (or `-h`/`--help`).
Command-specific help is available as `grill-tui help launch`, `grill-tui help list`,
`grill-tui help result`, `grill-tui help query`, and `grill-tui help config`; subcommands
also accept `-h` and `--help` directly.

Print build identity with `grill-tui version`, `grill-tui -v`, or
`grill-tui --version`. Tagged binaries use the format `grill-tui vX.Y.Z`.
Development binaries print `grill-tui devel` and add the abbreviated Git revision in
parentheses when Go build information provides one.

The worksheet belongs to the directory you started it from. Reopening it reports the last
answered number and asks where to resume; Enter continues after that answer (or at the first
slot when the worksheet is empty). Supplying a starting number selects that slot directly:

```sh
grill-tui 12
```

Earlier answers remain editable, and choosing a number outside the current range expands the
worksheet without replacing its answers.

You get ten numbered slots to begin with. Answer the last one and another appears, so a
long interview never runs out of room.

## Keys

| Key | What it does |
| --- | --- |
| `↑` `↓`, `j` `k`, `Ctrl-N` `Ctrl-P` | Move between slots |
| `g` `g` | Jump to the first Answer Slot |
| `Space` | Skip without answering |
| `r` `y` `n` | Answer `recommended`, `yes`, `no` |
| `1`-`5` | Answer with that number |
| `a`-`e` | Answer with that letter, keeping the case you typed |
| `x` | Answer `explain further` |
| `i` | Edit the selected answer in multiline Insert Mode |
| `o` | Write a custom answer in your editor |
| `Esc` | In Insert Mode, save and return to Normal Mode on the same slot |
| `u` | Undo the last change |
| `s` or `Ctrl-S` | Copy every answer to the clipboard |
| `Ctrl-R` twice within two seconds | Reset the Worksheet |
| `?` | Full help |
| `q`, `Ctrl-Q`, `Ctrl-C` | Quit |

Every answer advances to the next slot, so you can hold a rhythm without reaching for the
arrow keys. Capital letters work wherever lowercase does. The mouse works too: click to
select a slot, scroll to move through them.

Long answers are truncated in the grid so it stays scannable, and the selected answer is
always shown in full underneath.

## Copying your answers

`s` copies only the slots you actually answered, each one numbered, with continuation lines
of multi-line answers indented to line up under the first. Paste it back into the
conversation and the numbering matches the questions.

`Ctrl-S` does the same thing, but some terminals swallow it for flow control, which is why
plain `s` is the one to reach for.

The clipboard is found automatically. On WSL it uses `clip.exe`, on Wayland `wl-copy`, and
on X11 `xclip` or `xsel`. If none of those are available, which is the normal situation over
SSH, it falls back to OSC 52 and asks the terminal itself to take the text. The status line
names whichever one worked.

## Custom answers

Press `i` to open the selected Answer Slot in the Bubbles v2 multiline textarea. `Enter`
commits the draft and advances, extending the last slot when necessary. `Esc` commits and
stays on the current slot. Finishing an empty draft clears the answer. One Normal Mode `u`
restores the complete answer from before the edit; unchanged drafts preserve the previous undo.

Use arrows for character and line movement, Home/End for line boundaries, Ctrl-Home/Ctrl-End
for document boundaries, and Ctrl-Left/Ctrl-Right or Alt-B/Alt-F for word movement. Backspace
and Delete erase before and after the cursor; Ctrl-W erases the previous word. Long lines
soft-wrap without adding stored newlines, and the editor scrolls to keep the cursor visible.
Bracketed paste inserts text literally, including hard newlines, without running Worksheet
commands.

Ctrl-Enter, Ctrl-J, and Alt-Enter insert a stored hard newline. **Ctrl-J is the fallback** when
a terminal cannot distinguish Ctrl-Enter from Enter. The editor prefers a real blinking
terminal cursor, uses Bubbles' reverse-video cursor when terminal capabilities are unknown,
and uses a blinking `|` marker for `TERM=dumb`. `NO_COLOR` preserves these cursor cues.
Text selection, search/replace, highlighting, and a separate Insert Mode undo history are
outside this editor's scope.

The maintained textarea currently supports at most 10,000 hard lines. Insert Mode refuses an
oversized answer, paste, or newline before changing any text. Use `E` (the external editor)
for larger answers; their complete saved content and normal undo remain intact. Paste through
the terminal's bracketed-paste command rather than the textarea's clipboard shortcut.
CRLF paste becomes one LF per hard newline;
the textarea expands tabs to four spaces and removes other control characters. An untouched
seeded answer retains its original bytes, including CRLF and tabs; an edited draft uses the
textarea's normalized text.

These Insert Mode actions can be remapped separately from Normal Mode. A sequence prefix such
as the first `g` in `gg` appears in the status line, expires after one second by default,
and is cancelled if the next key does not match. That next key still performs its usual action.

Press `o` to open the current answer in your editor, which is `$VISUAL` if set and `$EDITOR`
otherwise. Save and exit successfully to commit and advance. An editor error leaves the Answer
Slot unchanged. The configured value is treated as a single executable path, so if you need
flags, point it at a small wrapper script.

## Where things are kept

Each Worksheet keeps its answers and interaction state in
`.grill-data/<name>/worksheet.sqlite` in the directory where you started the tool. A validated
SQLite backup is kept beside it as `worksheet.backup.sqlite`. If the primary is missing or
corrupt, Grill TUI recovers from a valid backup while preserving corrupt primary bytes under a
timestamped `worksheet.corrupt-*.sqlite` name. If neither database is usable, it stops with a
repair message instead of creating an empty Worksheet. The data root contains its own
`.gitignore`, uses owner-only permissions, and each Worksheet has its own single-writer lock.

To start over safely, press `Ctrl-R` twice within two seconds. The first press only arms reset;
any other key or expiry cancels it. Confirmation saves a valid, timestamped database under
`.grill-data/<name>/archive/`, removes the active primary and backup, retains every earlier
archive, and returns to the starting-number prompt for the same Worksheet Name.

Colors are used where the terminal supports them. Set `NO_COLOR` to turn them off.

## Customizing keys

Print the complete default Keymap as TOML with:

```sh
grill-tui config defaults
```

`grill-tui config install` creates that file in the platform's XDG configuration
directory without overwriting an existing file. To intentionally replace it, use
`grill-tui config install --force`; the command saves the previous file beside it as a
timestamped backup first.

Every action accepts an array of key names, so an action can have multiple bindings. The
configuration is strict: unknown actions, invalid key names, conflicting bindings, and
wrong value types are rejected before a Worksheet is opened. For
example, this keeps `q` as the only quit binding and makes `z` and `v` move down:

```toml
[keymap]
move_down = ["z", "v"]
quit = ["q"]
```

Normal Mode bindings live under `[keymap]`, Insert Mode bindings under
`[keymap.insert]`, and starting-number prompt bindings under `[keymap.prompt]`. A binding
can be a single key (`"z"`), a contiguous sequence (`"gg"`), or a space-separated sequence
of named keys (`"ctrl+x ctrl+y"`). Bindings in the same mode cannot be duplicates or
prefixes of one another. To adjust the sequence window:

```toml
[input]
sequence_timeout_ms = 1000 # 100–5000

[keymap.insert]
commit = ["enter"] # save and advance
finish = ["esc", "ctrl+q"] # save and stay
newline = ["ctrl+enter", "ctrl+j", "alt+enter"]
```

Help always shows the effective bindings, including actions intentionally set to `[]`.
`quit` may omit `ctrl+c`, but it cannot be empty. `copy` must retain at least one route
other than `ctrl+s`, since some terminals intercept that control key. Insert Mode `commit` and `finish`
and prompt `submit` and `quit` must also retain at least one binding each.

## V1 platform boundary

V1 supports Linux terminals, including Linux under WSL in Windows Terminal, Wayland, X11, SSH,
and tmux. Native Windows and macOS are not supported. The program does not connect to an AI
service, migrate unsupported Worksheet schemas, or ship through packaging systems other than
`go install`.

Maintainers use the [manual V1 compatibility checklist](docs/release-checklist.md) for the real
terminal behavior that headless CI cannot reproduce reliably. The interaction prototype on
branch `prototype/worksheet-interaction` at `22db4db`, with evaluation at `136e94a`, is design
evidence only; its code and layout-switch controls are not part of production.

## Development

The project uses [just](https://github.com/casey/just):

```sh
just           # list the recipes
just run 12    # run from source, with an optional starting number
just check     # formatting, vet, and the full test suite
just build     # build into .tmp/
just install   # install from this source tree
just smoke-install # install into an isolated GOBIN and exercise that binary
```

`just check` is the gate to run before pushing. The test suite drives the real binary
through a pseudo-terminal, so it exercises the keys as a terminal actually delivers them.
GitHub Actions runs the same formatting, vet, test, and installed-command gates from a clean
checkout.

## License

grill-tui is available under the [MIT License](LICENSE).
