# dot project specification

This document defines dot's current product and implementation. The implementation lives in `cmd/dot/` and `internal/dot/` at the repository root. This specification describes the behaviour it is intended to preserve. See [README.md](README.md) for installation and build instructions.

## Purpose

dot is a small, single-file dotfiles manager for macOS. It explicitly manages mappings between regular system files below the current user's home directory and saved copies in a configured library. It reports mapping states, copies one selected file in one selected direction, and can stop managing a file while retaining its system copy.

dot does not use Git. The source repository and a user's library may independently use Git, but no dot command initializes a repository, inspects Git state, stages, commits, pulls, or pushes.

dot does not provide directory transfers, bulk transfers, reconciliation, conflict resolution, dry runs, backups, snapshots, rollback, system-file deletion, profiles, templates, hooks, or metadata synchronization beyond ordinary permission bits.

## Vocabulary

- **Library**: the configured directory containing saved copies.
- **System**: the live file used by an application, below the user's home directory.
- **Save**: copy system to library and overwrite the library destination.
- **Install**: copy library to system and overwrite the system destination.
- **Manage**: add an existing system file to the manifest without copying it.
- **Unmanage**: delete the library copy and manifest mapping while retaining the system file.
- **In sync**: both files exist and their bytes are identical.
- **Out of sync**: both files exist and their bytes differ.
- **Not installed**: the library copy exists and the system copy does not.
- **Not saved**: the system copy exists and the library copy does not.

## Commands

```text
dot library PATH
dot status
dot manage FILE
dot save FILE
dot install FILE
dot unmanage FILE
dot completion zsh
dot version
dot --version
dot -v
dot help
dot --help
dot -h
```

`dot _files` is a private command used by Zsh completion.

With no arguments, dot prints its help text. User-facing operational errors are written to standard error and exit with status 1.

### `dot library PATH`

This command:

1. expands a leading `~/` and normalizes the path to an absolute path;
2. creates the library directory if necessary;
3. creates `dotfiles.toml` if absent;
4. records the directory as the single active library, replacing the previous setting;
5. checks existing manifest entries, updates observed states, removes stale entries, and prints a report.

It does not copy managed files or migrate files from a previously configured library.

### `dot status`

This command checks and reports existing mappings in the active library. It does not alter managed system or library file contents. It rewrites `dotfiles.toml` to update states and remove entries whose system and library files are both absent. Unknown library files are ignored.

### `dot manage FILE`

This optional command adds an existing system file to the manifest without copying it. `FILE` is interpreted as a filesystem path: an absolute path, a path beginning with `~/`, or a relative path resolved from the current working directory. It must identify a regular file below the current user's home directory without symbolic-link path components. The library path mirrors the system path relative to home. An already managed path is an error. Save and install also create mappings automatically, so `manage` is not a prerequisite for transfers.

### `dot save FILE`

This command copies an existing system file to its mirrored library path, overwriting the destination. An absolute path, a path beginning with `~/`, or a path resolved from the current working directory may select an unmanaged system file. Relative selectors additionally search existing managed entries whose system files exist. After a successful first copy, save adds an unmanaged file to the manifest. It creates parent directories, applies the source's ordinary Unix permission bits, recalculates state, writes the manifest, and reports the selected file.

### `dot install FILE`

This command copies a regular library file to its system path, overwriting the destination. It discovers managed and unmanaged files throughout the active library. An exact relative path is resolved from the library root regardless of the process working directory. Absolute library paths, existing mapped system paths, basenames, and distinguishing suffixes are also accepted. For an unmanaged library file, the system destination mirrors its path relative to the library root and install adds the mapping after a successful copy. Parent creation, permissions, state update, manifest persistence, and reporting mirror `save`.

### `dot unmanage FILE`

This command stops managing the selected file. It deletes the library copy when present and removes the manifest mapping while retaining the system file. The command requires the system file to exist, refuses a library-only entry, and never deletes a system file.

### File selection

`install` scans regular library files and excludes the root `dotfiles.toml`, every directory named `.git`, symbolic links, and other non-regular files. It matches an exact library-relative path before considering basename and suffix matches. Managed candidates retain their recorded system destinations; unmanaged candidates derive `~/...` destinations by mirroring their library-relative paths.

`save` considers an existing regular file at `FILE` relative to the current working directory, plus existing system files in the manifest that match the selector. It never scans unknown library files.

When either transfer has multiple candidates in an interactive terminal, dot displays a multi-line picker. The candidate corresponding to the current directory is moved to the first row when present, `•` marks the active row, and unmanaged candidates include `(not managed)`. Up and down arrows move the selection, Enter confirms it, and `q` or Control-C cancels. When standard input or standard error is not a terminal, dot prints the candidates and returns `file selector is ambiguous` without modifying files.

`unmanage` retains the manifest-only selector behavior: unique basename, exact library-relative path, unique distinguishing suffix, absolute system path, or a path beginning with `~/`.

Mappings can still be created explicitly without copying:

```console
dot manage ~/.gitconfig
dot manage "/Users/me/Library/Application Support/Code/User/settings.json"
```

`manage` also accepts paths relative to the current working directory. It always interprets its argument as a filesystem path, not as a manifest selector.

### `dot completion zsh`

This command prints the Zsh completion function embedded in the binary. The checked-in `completions/_dot` file is byte-identical to the embedded function.

Completion calls `dot _files`. It offers a basename when that basename is unique and the full library-relative path when duplicate basenames exist. Install completion includes unmanaged library files and labels them in the description. Descriptions show system paths.

## Reports

Entries are printed in lexical library-path order and separated by a blank line. Paths below home use `~`.

When both files exist, the report has three lines:

```text
System:  ~/.zshrc
Library: ~/Documents/dotfiles/.zshrc
In sync
```

The final line is `Out of sync` when the bytes differ.

When only the library file exists:

```text
System:  ~/.zshrc — Not installed.
Library: ~/Documents/dotfiles/.zshrc
```

When only the system file exists:

```text
System:  ~/.gitconfig
Library: ~/Documents/dotfiles/.gitconfig — Not saved.
```

A manifest without entries reports `No managed files.`

## Configuration

The active library is stored as an absolute path:

```toml
library = "/absolute/path/to/dotfiles"
```

Configuration path precedence is:

1. `DOT_CONFIG_HOME/config.toml` when `DOT_CONFIG_HOME` is set;
2. `$XDG_CONFIG_HOME/dot/config.toml` when `XDG_CONFIG_HOME` is set;
3. `~/.config/dot/config.toml` otherwise.

`DOT_CONFIG_HOME` exists primarily to isolate automated tests.

## Manifest

Each library contains `dotfiles.toml` at its root:

```toml
version = 1

[[file]]
library = ".zshrc"
system = "~/.zshrc"
state = "in-sync"
```

Each entry represents one regular file:

- `library` is a required library-relative path and may not be absolute or escape through `..`;
- `system` is a required `~/...` path that resolves below the current user's home;
- `state` is the most recently observed state.

States written by dot are `in-sync`, `out-of-sync`, `not-installed`, and `not-saved`.

Status ignores files in the library that do not have manifest entries. Save and install add a mapping after successfully transferring an unmanaged file; `manage` can add one without copying.

An existing mapping remains while either its library or system file exists. A mapping is removed when both files are absent. The manifest is written deterministically in lexical library-path order.

The manifest parser supports version 1, blank lines, whole-line comments, `[[file]]`, and quoted string fields. Unknown keys are errors. It does not support inline comments or advanced TOML syntax.

## Copy and comparison behavior

- File equality is determined by SHA-256 hashes of file bytes.
- Modification times do not determine state.
- Permission differences alone do not determine state.
- Copying uses byte-for-byte replacement with `O_TRUNC`, not symbolic links.
- Required parent directories are created with ordinary directory permissions.
- The destination receives the source's Unix permission bits.
- Direct symbolic-link sources and paths that inspect as non-regular files are rejected.
- Existing symbolic links in managed paths below the home or library root are rejected.
- Each invocation transfers one file only.
- Managed destination writes are direct and truncating.
- Configuration and manifest writes use a same-directory temporary regular file followed by atomic rename.
- Direct symbolic links at configuration and manifest destinations are rejected rather than replaced.

## Repository structure

```text
PROJECT.md                 project specification
cmd/dot/main.go          process entry point and exit handling
internal/dot/app.go      command parsing, selection, reports, and completion
internal/dot/config.go   active-library configuration
internal/dot/filesystem.go symlink checks and atomic metadata writes
internal/dot/library.go  mapping checks and file copying
internal/dot/manifest.go manifest reader and deterministic writer
internal/dot/model.go    state model, hashing, and path resolution
internal/dot/selection.go discovery, candidate ordering, and terminal picker
internal/dot/app_test.go end-to-end tests with isolated fixtures
internal/dot/selection_test.go discovery and picker tests
completions/_dot         checked-in Zsh completion
README.md
LICENSE
go.mod
go.sum
```

The module path is `github.com/lukejanicke/dot`. The implementation requires Go 1.26. Terminal detection and raw mode use `golang.org/x/term`.

## Verification

Tests use temporary home, library, and configuration directories. They must not use the developer's real home or personal library.

```console
gofmt -w cmd internal
go test ./...
go test -race ./...
go vet ./...
go build ./cmd/dot
```
