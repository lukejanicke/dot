package dot

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type App struct {
	Home       string
	WorkingDir string
	Stdout     io.Writer
	Stderr     io.Writer
	Version    string
}

func (a App) Run(args []string) error {
	if a.Home == "" {
		return errors.New("HOME is not set")
	}
	if len(args) == 0 {
		a.usage()
		return nil
	}
	switch args[0] {
	case "help", "-h", "--help":
		a.usage()
		return nil
	case "version", "--version", "-v":
		fmt.Fprintln(a.Stdout, a.Version)
		return nil
	case "library":
		if len(args) != 2 {
			return errors.New("usage: dot library PATH")
		}
		return a.setLibrary(args[1])
	case "status":
		if len(args) != 1 {
			return errors.New("usage: dot status")
		}
		_, _, err := a.check(true)
		return err
	case "manage", "save", "install", "unmanage":
		if len(args) != 2 {
			return fmt.Errorf("usage: dot %s FILE", args[0])
		}
		if args[0] == "manage" {
			return a.manage(args[1])
		}
		if args[0] == "unmanage" {
			return a.unmanage(args[1])
		}
		return a.transfer(args[0], args[1])
	case "completion":
		if len(args) != 2 || args[1] != "zsh" {
			return errors.New("usage: dot completion zsh")
		}
		fmt.Fprint(a.Stdout, zshCompletion)
		return nil
	case "_files":
		return a.completionFiles()
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func (a App) completionFiles() error {
	_, manifest, err := a.check(false)
	if err != nil {
		return err
	}
	counts := make(map[string]int)
	for _, entry := range manifest.Files {
		counts[filepath.Base(entry.Library)]++
	}
	for _, entry := range manifest.Files {
		selector := filepath.Base(entry.Library)
		if counts[selector] > 1 {
			selector = filepath.ToSlash(entry.Library)
		}
		fmt.Fprintf(a.Stdout, "%s:%s\n", selector, entry.System)
	}
	return nil
}

func (a App) usage() {
	fmt.Fprintln(a.Stdout, `dot manages individual dotfiles.

Usage:
  dot library PATH
  dot status
  dot manage FILE
  dot save FILE
  dot install FILE
  dot unmanage FILE
  dot completion zsh
  dot version | --version | -v`)
}

func (a App) setLibrary(input string) error {
	if strings.HasPrefix(input, "~/") {
		input = filepath.Join(a.Home, strings.TrimPrefix(input, "~/"))
	}
	abs, err := filepath.Abs(input)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return err
	}
	info, err := os.Stat(abs)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("library is not a directory: %s", abs)
	}
	if err := rejectSymlinks(abs, abs); err != nil {
		return err
	}
	if err := createManifest(filepath.Join(abs, manifestName)); err != nil {
		return err
	}
	if err := saveLibrary(a.Home, abs); err != nil {
		return err
	}
	fmt.Fprintf(a.Stdout, "Library: %s\n\n", displayPath(a.Home, abs))
	_, checked, err := checkLibrary(abs, a.Home)
	if err != nil {
		return err
	}
	a.report(abs, checked)
	return nil
}

func (a App) check(report bool) (string, Manifest, error) {
	library, err := loadLibrary(a.Home)
	if err != nil {
		return "", Manifest{}, err
	}
	manifest, checked, err := checkLibrary(library, a.Home)
	if err != nil {
		return "", Manifest{}, err
	}
	if report {
		a.report(library, checked)
	}
	return library, manifest, nil
}

func (a App) transfer(command, selector string) error {
	library, manifest, err := a.check(false)
	if err != nil {
		return err
	}
	var index int
	if command == "install" {
		index, err = resolveInstallSelector(selector, &manifest, a.Home, library, a.WorkingDir)
	} else {
		index, err = resolveTransferSelector(selector, &manifest, a.Home, a.WorkingDir)
	}
	if err != nil {
		if ambiguity, ok := err.(ambiguousError); ok {
			fmt.Fprintln(a.Stderr, "Multiple matches:")
			for _, candidate := range ambiguity.matches {
				fmt.Fprintln(a.Stderr, " ", candidate)
			}
		}
		return err
	}
	entry := manifest.Files[index]
	checked, err := inspect(entry, library, a.Home)
	if err != nil {
		return err
	}
	if command == "save" {
		if !checked.SystemOK {
			return fmt.Errorf("not installed: %s", checked.System)
		}
		err = copyFile(checked.SystemPath, checked.LibraryPath, a.Home, library)
	} else {
		if !checked.LibraryOK {
			return fmt.Errorf("not saved: %s", checked.Library)
		}
		err = copyFile(checked.LibraryPath, checked.SystemPath, library, a.Home)
	}
	if err != nil {
		return err
	}
	updated, err := inspect(entry, library, a.Home)
	if err != nil {
		return err
	}
	manifest.Files[index] = updated.Entry
	if err := saveManifest(filepath.Join(library, manifestName), manifest); err != nil {
		return err
	}
	a.report(library, []checkedEntry{updated})
	return nil
}

func (a App) manage(input string) error {
	library, manifest, err := a.check(false)
	if err != nil {
		return err
	}
	path := input
	if strings.HasPrefix(path, "~/") {
		path = filepath.Join(a.Home, strings.TrimPrefix(path, "~/"))
	} else if !filepath.IsAbs(path) {
		workingDir := a.WorkingDir
		if workingDir == "" {
			workingDir, err = os.Getwd()
			if err != nil {
				return err
			}
		}
		path = filepath.Join(workingDir, path)
	}
	display, rel, err := systemDisplay(a.Home, path)
	if err != nil {
		return err
	}
	for _, entry := range manifest.Files {
		if entry.System == display || filepath.Clean(entry.Library) == filepath.Clean(rel) {
			return fmt.Errorf("already managed: %s", display)
		}
	}
	entry := Entry{Library: rel, System: display}
	checked, err := inspect(entry, library, a.Home)
	if err != nil {
		return err
	}
	if !checked.SystemOK {
		return fmt.Errorf("system file does not exist: %s", display)
	}
	manifest.Files = append(manifest.Files, checked.Entry)
	if err := saveManifest(filepath.Join(library, manifestName), manifest); err != nil {
		return err
	}
	a.report(library, []checkedEntry{checked})
	return nil
}

func (a App) unmanage(selector string) error {
	library, manifest, err := a.check(false)
	if err != nil {
		return err
	}
	index, err := resolveSelector(selector, &manifest, a.Home)
	if err != nil {
		if ambiguity, ok := err.(ambiguousError); ok {
			fmt.Fprintln(a.Stderr, "Multiple matches:")
			for _, candidate := range ambiguity.matches {
				fmt.Fprintln(a.Stderr, " ", candidate)
			}
		}
		return err
	}
	entry := manifest.Files[index]
	checked, err := inspect(entry, library, a.Home)
	if err != nil {
		return err
	}
	if !checked.SystemOK {
		return fmt.Errorf("cannot unmanage file; not installed: %s", checked.System)
	}
	if checked.LibraryOK {
		if err := rejectSymlinks(library, checked.LibraryPath); err != nil {
			return err
		}
		if err := os.Remove(checked.LibraryPath); err != nil {
			return err
		}
	}
	manifest.Files = append(manifest.Files[:index], manifest.Files[index+1:]...)
	if err := saveManifest(filepath.Join(library, manifestName), manifest); err != nil {
		return err
	}
	if checked.LibraryOK {
		fmt.Fprintf(a.Stdout, "Removed from library: %s\n", filepath.Join(displayPath(a.Home, library), filepath.FromSlash(entry.Library)))
	}
	fmt.Fprintf(a.Stdout, "No longer managed: %s\n", entry.System)
	return nil
}

type ambiguousError struct{ matches []string }

func (e ambiguousError) Error() string { return "file selector is ambiguous" }

func resolveSelector(selector string, manifest *Manifest, home string) (int, error) {
	if filepath.IsAbs(selector) || strings.HasPrefix(selector, "~/") {
		path := selector
		if strings.HasPrefix(path, "~/") {
			path = filepath.Join(home, strings.TrimPrefix(path, "~/"))
		}
		display, _, err := systemDisplay(home, path)
		if err != nil {
			return 0, err
		}
		for i, entry := range manifest.Files {
			if entry.System == display {
				return i, nil
			}
		}
		return 0, fmt.Errorf("file is not managed: %s", display)
	}
	selector = filepath.ToSlash(filepath.Clean(selector))
	var matches []int
	for i, entry := range manifest.Files {
		libraryPath := filepath.ToSlash(entry.Library)
		if libraryPath == selector || filepath.Base(libraryPath) == selector || strings.HasSuffix(libraryPath, "/"+selector) {
			matches = append(matches, i)
		}
	}
	if len(matches) == 0 {
		return 0, fmt.Errorf("no managed file matches %q; run dot manage FILE first", selector)
	}
	if len(matches) > 1 {
		candidates := make([]string, len(matches))
		for i, match := range matches {
			candidates[i] = manifest.Files[match].Library
		}
		sort.Strings(candidates)
		return 0, ambiguousError{matches: candidates}
	}
	return matches[0], nil
}

func resolveTransferSelector(selector string, manifest *Manifest, home, workingDir string) (int, error) {
	index, err := resolveSelector(selector, manifest, home)
	ambiguity, ambiguous := err.(ambiguousError)
	if !ambiguous {
		return index, err
	}
	if workingDir == "" {
		workingDir, _ = os.Getwd()
	}
	if workingDir == "" {
		return 0, err
	}
	localSystem, _, localErr := systemDisplay(home, filepath.Join(workingDir, selector))
	if localErr != nil {
		return 0, err
	}
	for i, entry := range manifest.Files {
		if entry.System != localSystem {
			continue
		}
		for _, candidate := range ambiguity.matches {
			if entry.Library == candidate {
				return i, nil
			}
		}
	}
	return 0, err
}

func resolveInstallSelector(selector string, manifest *Manifest, home, library, workingDir string) (int, error) {
	path := selector
	if strings.HasPrefix(path, "~/") {
		path = filepath.Join(home, strings.TrimPrefix(path, "~/"))
	}
	if filepath.IsAbs(path) {
		if index, matched := resolveLibraryPath(path, manifest, library); matched {
			return index, nil
		}
		return resolveTransferSelector(selector, manifest, home, workingDir)
	}
	if workingDir == "" {
		workingDir, _ = os.Getwd()
	}
	if workingDir != "" {
		if index, matched := resolveLibraryPath(filepath.Join(workingDir, selector), manifest, library); matched {
			return index, nil
		}
	}
	return resolveTransferSelector(selector, manifest, home, workingDir)
}

func resolveLibraryPath(path string, manifest *Manifest, library string) (int, bool) {
	relative, err := filepath.Rel(library, filepath.Clean(path))
	if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return 0, false
	}
	relative = filepath.ToSlash(relative)
	for i, entry := range manifest.Files {
		if filepath.ToSlash(filepath.Clean(entry.Library)) == relative {
			return i, true
		}
	}
	return 0, false
}

func (a App) report(library string, entries []checkedEntry) {
	for i, entry := range entries {
		if i > 0 {
			fmt.Fprintln(a.Stdout)
		}
		fmt.Fprintf(a.Stdout, "System:  %s", entry.System)
		if !entry.SystemOK {
			fmt.Fprint(a.Stdout, " — Not installed.")
		}
		fmt.Fprintln(a.Stdout)
		fmt.Fprintf(a.Stdout, "Library: %s", filepath.Join(displayPath(a.Home, library), filepath.FromSlash(entry.Library)))
		if !entry.LibraryOK {
			fmt.Fprint(a.Stdout, " — Not saved.")
		}
		fmt.Fprintln(a.Stdout)
		if entry.LibraryOK && entry.SystemOK {
			if entry.State == InSync {
				fmt.Fprintln(a.Stdout, "In sync")
			} else {
				fmt.Fprintln(a.Stdout, "Out of sync")
			}
		}
	}
	if len(entries) == 0 {
		fmt.Fprintln(a.Stdout, "No managed files.")
	}
}

func displayPath(home, path string) string {
	rel, err := filepath.Rel(home, path)
	if err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return filepath.Join("~", rel)
	}
	return path
}

const zshCompletion = `#compdef dot

_dot() {
  local state
  _arguments \
    '(-h --help)'{-h,--help}'[show help]' \
    '(-v --version)'{-v,--version}'[show version]' \
    '1:command:(library status manage save install unmanage completion version help)' \
    '*::arg:->args'
  case $words[2] in
    manage) _files ;;
    save|install|unmanage)
      local -a files
      files=("${(@f)$(dot _files 2>/dev/null)}")
      _describe 'managed file' files
      ;;
    completion) _values shell zsh ;;
  esac
}
compdef _dot dot
`
