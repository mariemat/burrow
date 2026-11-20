# Importing cmux names

cmux workspace names exist only inside cmux. Claude Code does not know them: a session in workspace "mr-easy" is still called `empty-96` (nameSource `derived`) in burrow and `claude --resume`. `burrow import-cmux-names` writes the cmux name into each session's transcript as a `custom-title` record, exactly what Claude's `/rename` appends.

## Install

```sh
scripts/bundle.sh          # builds build/burrow.app, CLI at Contents/Helpers/burrow
scripts/install-cli.sh     # symlinks it to ~/.local/bin/burrow (make sure that is on PATH)
```

## Usage

```sh
burrow import-cmux-names --dry-run   # print the plan only (always start here)
burrow import-cmux-names             # print the plan, then ask [y/N]
burrow import-cmux-names --yes       # no prompt
burrow import-cmux-names --force     # also overwrite custom names
```

The plan table shows: cmux workspace, session name now, new name, short session id, cwd; then skipped workspaces with reasons; then a summary (renamed / skipped / errors). Exit code is non-zero if cmux is missing or not running, the prompt is declined, or any write fails.

## How it maps

`cmux --json tree --all` gives workspaces, their terminal surfaces and ttys. `ps -t <tty>` yields pids; any pid with `~/.claude/sessions/<pid>.json` is a Claude session (sessionId, cwd). The transcript is `~/.claude/projects/<cwd with non-alphanumerics as "-">/<sessionId>.jsonl` (falls back to scanning project dirs by session id).

## Rules

- Name = workspace title with leading status glyphs and whitespace stripped (`✳ ◑ ⠋` and any other leading symbol characters; a title that starts with an emoji loses it).
- Skipped as "auto title": the workspace title equals a terminal surface title after stripping, i.e. cmux just mirrors Claude's title; not a name you chose.
- Only sessions with an auto-generated name (nameSource `derived`/`auto`, no existing custom-title) are renamed. Others are skipped as "has custom name" unless `--force`.
- Several Claude sessions in one workspace: the first (by pid) gets the name, the rest `name-2`, `name-3`, ... (marked `*` in the plan).
- Idempotent: a session already carrying the target name is skipped ("already named"), so re-runs append nothing.
- Workspaces without a running Claude session are ignored; sessions whose transcript is missing are skipped.

## Where the names show up

- burrow: after restarting burrow (it reindexes transcripts whose size/mtime changed). A transcript custom-title beats a derived/auto live name.
- Inside a running Claude: its in-memory name only changes after the session is resumed (`claude --resume <id>`); nothing running is touched.
