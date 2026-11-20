# burrow

- Build with `make` (runs `scripts/bundle.sh release`), not a bare `swift build`: the user launches
  `build/burrow.app` from the Dock, and only the bundle script refreshes it.
- Never quit or relaunch burrow yourself: it hosts the user's live Claude sessions. Ask them to
  quit (⌘Q) and reopen it.
- `make test` runs the BurrowCore tests.
