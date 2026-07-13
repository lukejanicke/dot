package dot

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const manifestName = "dotfiles.toml"

type State string

const (
	InSync       State = "in-sync"
	OutOfSync    State = "out-of-sync"
	NotInstalled State = "not-installed"
	NotSaved     State = "not-saved"
)

type Entry struct {
	Library string
	System  string
	State   State
}

type Manifest struct {
	Version int
	Files   []Entry
}

type checkedEntry struct {
	Entry
	LibraryPath string
	SystemPath  string
	LibraryOK   bool
	SystemOK    bool
}

func inspect(entry Entry, library, home string) (checkedEntry, error) {
	libraryPath, err := resolveLibrary(library, entry.Library)
	if err != nil {
		return checkedEntry{}, err
	}
	systemPath, err := resolveSystem(home, entry.System)
	if err != nil {
		return checkedEntry{}, err
	}
	if err := rejectSymlinks(library, libraryPath); err != nil {
		return checkedEntry{}, fmt.Errorf("library %s: %w", entry.Library, err)
	}
	if err := rejectSymlinks(home, systemPath); err != nil {
		return checkedEntry{}, fmt.Errorf("system %s: %w", entry.System, err)
	}
	libraryOK, err := regularOrMissing(libraryPath)
	if err != nil {
		return checkedEntry{}, fmt.Errorf("library %s: %w", entry.Library, err)
	}
	systemOK, err := regularOrMissing(systemPath)
	if err != nil {
		return checkedEntry{}, fmt.Errorf("system %s: %w", entry.System, err)
	}
	entry.State, err = stateFor(libraryPath, systemPath, libraryOK, systemOK)
	if err != nil {
		return checkedEntry{}, err
	}
	return checkedEntry{Entry: entry, LibraryPath: libraryPath, SystemPath: systemPath, LibraryOK: libraryOK, SystemOK: systemOK}, nil
}

func stateFor(libraryPath, systemPath string, libraryOK, systemOK bool) (State, error) {
	switch {
	case libraryOK && systemOK:
		equal, err := filesEqual(libraryPath, systemPath)
		if err != nil {
			return "", fmt.Errorf("compare %s and %s: %w", libraryPath, systemPath, err)
		}
		if equal {
			return InSync, nil
		}
		return OutOfSync, nil
	case libraryOK:
		return NotInstalled, nil
	default:
		return NotSaved, nil
	}
}

func filesEqual(a, b string) (bool, error) {
	hash := func(path string) ([sha256.Size]byte, error) {
		f, err := os.Open(path)
		if err != nil {
			return [sha256.Size]byte{}, err
		}
		defer f.Close()
		h := sha256.New()
		_, err = io.Copy(h, f)
		var sum [sha256.Size]byte
		copy(sum[:], h.Sum(nil))
		return sum, err
	}
	aHash, aErr := hash(a)
	if aErr != nil {
		return false, fmt.Errorf("read %s: %w", a, aErr)
	}
	bHash, bErr := hash(b)
	if bErr != nil {
		return false, fmt.Errorf("read %s: %w", b, bErr)
	}
	return aHash == bHash, nil
}

func regularOrMissing(path string) (bool, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, fmt.Errorf("not a regular file")
	}
	return true, nil
}

func resolveLibrary(root, relative string) (string, error) {
	if filepath.IsAbs(relative) || relative == "." || relative == "" {
		return "", fmt.Errorf("invalid library path %q", relative)
	}
	clean := filepath.Clean(relative)
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("library path escapes the library: %q", relative)
	}
	return filepath.Join(root, clean), nil
}

func resolveSystem(home, display string) (string, error) {
	if display == "~" || !strings.HasPrefix(display, "~/") {
		return "", fmt.Errorf("system path must begin with ~/: %q", display)
	}
	rel := filepath.Clean(strings.TrimPrefix(display, "~/"))
	if rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("system path escapes the home directory: %q", display)
	}
	return filepath.Join(home, rel), nil
}

func systemDisplay(home, path string) (string, string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", "", err
	}
	rel, err := filepath.Rel(home, abs)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", "", fmt.Errorf("system path must be a file below %s", home)
	}
	return "~/" + filepath.ToSlash(rel), filepath.ToSlash(rel), nil
}
