# dot

## Install

Download and install the archive for your Mac from the latest GitHub release.

```console
curl -fLO https://github.com/lukejanicke/dot/releases/latest/download/dot_darwin_arm64.tar.gz
mkdir -p ~/.local/bin
tar -xzf dot_darwin_arm64.tar.gz -C ~/.local/bin
rm dot_darwin_arm64.tar.gz
export PATH="$HOME/.local/bin:$PATH"
dot --version
```

The archive contains a single executable named `dot`. An [Intel Mac binary](https://github.com/lukejanicke/dot/releases/latest/download/dot_darwin_amd64.tar.gz) is also available. [SHA-256 checksums](https://github.com/lukejanicke/dot/releases/latest/download/SHA256SUMS) are provided for release downloads.

Add `~/.local/bin` to your shell configuration to keep it on your `PATH` in new terminal sessions. Installing a release binary does not require Go.

## Overview

dot is a small, single-file dotfiles manager for macOS. It explicitly manages mappings between system files below your home directory and saved copies in a personal library.

```text
dot manage FILE      add a system file without copying it
dot save FILE        system → library; begin managing if needed
dot install FILE     library → system; begin managing if needed
dot unmanage FILE    remove the mapping and library copy; keep system
```

Save and install overwrite the destination and automatically create a manifest mapping when needed. Unmanage never deletes the system file. dot does not perform Git operations or provide whole-directory transfers.

## Build and install from source

Building from source requires Go 1.26 or later. Run these commands from the repository root, alongside [PROJECT.md](PROJECT.md) and `go.mod`.

```console
go test ./...
go vet ./...
go build -o dot ./cmd/dot
mkdir -p ~/.local/bin
cp ./dot ~/.local/bin/dot
```

Ensure `~/.local/bin` is on your `PATH`.

## Configure a library

Choose the directory where saved copies will be stored:

```console
dot library ~/Documents/dotfiles
```

dot creates the directory and its `dotfiles.toml` manifest when necessary, records it as the active library, and prints the status of every managed file. Selecting another library replaces the previous active-library setting; files are not migrated.

The active library is recorded in `~/.config/dot/config.toml`. If `XDG_CONFIG_HOME` is set, dot uses `$XDG_CONFIG_HOME/dot/config.toml` instead.

## Manage without copying

Save and install automatically begin managing a file. The explicit manage command remains available when you want to record an existing system file without copying it:

```console
dot manage ~/.zshrc
dot manage "/Users/me/Library/Application Support/Code/User/settings.json"
```

`manage` also accepts a path relative to the current directory:

```console
cd ~
dot manage .zshrc
```

The file must exist, be regular, and resolve below your home directory without symbolic-link components. Its library path mirrors its path relative to home. Managing adds the manifest mapping and reports its state but does not copy the file.

## Save and install files

Save copies an existing system file to the mirrored path in the library. It accepts an absolute path, a path beginning with `~/`, or a path relative to the current directory. A short selector also searches existing managed system files by basename or distinguishing suffix.

Install copies a regular library file to its mirrored system path. An exact relative path is always interpreted from the library root, regardless of the current directory. Install also accepts an absolute library path, a system path for an existing mapping, a basename, or a distinguishing suffix:

```console
dot save .zshrc
dot install .zshrc
dot install .config/ghostty/config
dot install ~/Documents/dotfiles/.config/ghostty/config
```

Install searches every regular file in the active library, whether managed or not. It excludes `dotfiles.toml`, every `.git/` directory, symbolic links, and non-regular files. Installing an unmanaged library file adds its mirrored library and system paths to the manifest after the copy succeeds.

When save or install has multiple matches in an interactive terminal, dot presents an arrow-key picker. The current-directory match, when present, is listed first and initially marked with `•`; unmanaged candidates are labelled `(not managed)`. Use the up and down arrows to move, Enter to select, or `q` to cancel. Without an interactive terminal, dot prints the candidates and exits with an ambiguity error.

## Unmanage a system file

```console
dot unmanage .zshrc
```

Unmanage deletes the library copy when present, removes the manifest mapping, and leaves the system file untouched. It requires the system file to exist, so it refuses a library-only entry. A later save or install can begin managing the file again automatically.

## Check status

```console
dot status
```

Each managed file is reported as in sync, out of sync, not installed, or not saved. Status compares file contents, not modification times or permissions. It updates `dotfiles.toml` by refreshing observed states and removing mappings whose library and system files are both absent.

Status ignores library files absent from the manifest. Install discovers those files and begins managing the selected file automatically.

dot rejects symbolic links in managed file paths and in its configuration and manifest paths. Configuration and manifest updates are written to a temporary regular file in the destination directory and atomically renamed into place.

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

## Zsh completion

Generate the completion function into a directory on your `$fpath`:

```console
mkdir -p ~/.zsh/completions
dot completion zsh > ~/.zsh/completions/_dot
```

Alternatively, copy `completions/_dot` there after building from source. Configure `~/.zsh/completions` on `fpath` before Zsh runs `compinit`.

## Development

```console
gofmt -w cmd internal
go test ./...
go test -race ./...
go vet ./...
go build ./cmd/dot
```

The terminal picker uses `golang.org/x/term`; Go modules fetch it automatically when building from source.
