# One SQLite database per Worksheet

Each Worksheet stores its answers and interaction state together in one SQLite
database. This gives the interactive command, noninteractive commands, and SQL
readers a single source of truth: they observe the same committed state rather
than coordinating a state file with separately generated exports.

The public `answer_slots`, `answered_questions`, and `worksheet_info` views are the
SQL interface. Their columns describe Worksheet concepts while the application
can keep its storage tables private. The CLI and clipboard share the same Answer
List formatting, so a reader does not need a second export format to interpret
the saved answers.

SQLite transactions and WAL permit concurrent readers while one interactive
writer owns the selected Worksheet's advisory lock. Separate databases and locks
allow different Worksheets in the same directory to be edited independently.
Readers use read-only connections; supported writes go through the application
so numbering, undo, permissions, and validated backups remain coherent.

This chooses a database dependency and an explicit public SQL contract over the
simplicity of a JSON state file. Owner-only files, a validated backup, and reset
archives protect the authoritative database; backups and archives are recovery
copies rather than additional sources of truth. Unsupported schemas and legacy
state files require an explicit future migration decision.

The accepted [Worksheet specification](https://github.com/vimkim/grill-tui/issues/12)
defines this boundary. See [storage and SQL examples](../../README.md#storage-and-sql)
for the user workflow and public view columns.
