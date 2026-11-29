# Contributing to Burrow

## Once per machine

Set your git identity (without it, `git commit` fails with "Author identity unknown"):

```sh
git config user.name  "Your Name"
git config user.email "you@example.com"
```

Without `--global`, this applies to this repository only.

## For every change

1. **One branch per change.** Do not commit directly on `main`:

   ```sh
   git switch -c fix/short-description     # or feat/...
   ```

2. **Build and test before committing** (the Wails app lives in `desktop/`):

   ```sh
   make -C desktop            # builds for this OS (adds -tags webkit2_41 by itself when needed)
   make -C desktop test       # Go tests
   make -C desktop windows    # vet and build for Windows (Burrow.exe)
   ```

   `make -C desktop help` lists the targets. The Makefile adds `$(go env GOPATH)/bin` to `PATH` so it finds `wails`.
   Then quit Burrow and reopen it to try the change.

3. **Add only the files of the change.** Check with `git status` and `git diff`, then:

   ```sh
   git add path/to/file
   ```

   Avoid `git add -A`: the working tree often has other changes in progress.

4. **Commit message:** an area prefix, lowercase, imperative mood, in English, like the existing history:

   ```
   desktop: send mouse-wheel reports when the app enables mouse tracking

   Why the change, in a few lines if it is not obvious.
   ```

   Prefixes in use: `desktop:` (the Wails app), `ci:`, `docs:`, `tests:`, or the name of the module you touched.

5. **Push the branch and open a pull request:**

   ```sh
   git push -u origin fix/short-description
   ```

6. **Releases** are made by pushing a tag that starts with `v` (for example `v0.2.0`). The `release` workflow then builds macOS, Linux and Windows and publishes a GitHub release.
