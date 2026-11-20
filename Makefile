# `make` rebuilds build/burrow.app (what the Dock icon launches). A bare `swift build` only
# updates .build/ and leaves the app stale. Quit and reopen burrow to pick up the new build.
.PHONY: app debug test run

app:
	scripts/bundle.sh release

debug:
	scripts/bundle.sh debug

test:
	swift test

run: app
	open build/burrow.app
