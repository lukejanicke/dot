package dot

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/term"
)

type transferCandidate struct {
	Entry
	Managed       bool
	ManifestIndex int
}

func (c transferCandidate) label(command string) string {
	label := c.Library
	if command == "save" {
		label = c.System
	}
	if !c.Managed {
		label += " (not managed)"
	}
	return label
}

func installCandidates(selector string, manifest Manifest, home, library, workingDir string) ([]transferCandidate, error) {
	candidates, err := allInstallCandidates(manifest, library)
	if err != nil {
		return nil, err
	}

	if path, explicit := explicitSelectorPath(selector, home); explicit {
		if relative, inside := relativeFilePath(library, path); inside {
			if candidate, ok := candidateByLibrary(candidates, relative); ok {
				return []transferCandidate{candidate}, nil
			}
		}
		if display, _, displayErr := systemDisplay(home, path); displayErr == nil {
			if candidate, ok := candidateBySystem(candidates, display); ok {
				return []transferCandidate{candidate}, nil
			}
		}
		return nil, fmt.Errorf("no library file matches %q", selector)
	}

	cleanSelector := filepath.ToSlash(filepath.Clean(selector))
	if candidate, ok := candidateByLibrary(candidates, cleanSelector); ok {
		return []transferCandidate{candidate}, nil
	}
	matches := make([]transferCandidate, 0)
	for _, candidate := range candidates {
		if selectorMatches(cleanSelector, candidate.Library) {
			matches = append(matches, candidate)
		}
	}
	if len(matches) == 0 {
		return nil, fmt.Errorf("no library file matches %q", selector)
	}
	sort.Slice(matches, func(i, j int) bool { return matches[i].Library < matches[j].Library })

	workingDir = effectiveWorkingDir(workingDir)
	if localPath, ok := currentLibraryPath(library, workingDir, selector); ok {
		if moveLibraryCandidateFirst(matches, localPath) {
			return matches, nil
		}
	}
	if localSystem, _, localErr := systemDisplay(home, filepath.Join(workingDir, selector)); localErr == nil {
		moveSystemCandidateFirst(matches, localSystem)
	}
	return matches, nil
}

func allInstallCandidates(manifest Manifest, library string) ([]transferCandidate, error) {
	files, err := libraryFiles(library)
	if err != nil {
		return nil, err
	}
	managed := make(map[string]int, len(manifest.Files))
	for i, entry := range manifest.Files {
		managed[filepath.ToSlash(filepath.Clean(entry.Library))] = i
	}
	candidates := make([]transferCandidate, 0, len(files))
	for _, libraryPath := range files {
		if index, ok := managed[libraryPath]; ok {
			candidates = append(candidates, transferCandidate{Entry: manifest.Files[index], Managed: true, ManifestIndex: index})
		} else {
			candidates = append(candidates, transferCandidate{Entry: Entry{Library: libraryPath, System: "~/" + libraryPath}})
		}
	}
	return candidates, nil
}

func saveCandidates(selector string, manifest Manifest, home, library, workingDir string) ([]transferCandidate, error) {
	if path, explicit := explicitSelectorPath(selector, home); explicit {
		candidate, exists, err := candidateForSystemPath(path, manifest, home)
		if err != nil {
			return nil, err
		}
		if !exists {
			display, _, displayErr := systemDisplay(home, path)
			if displayErr != nil {
				return nil, displayErr
			}
			return nil, fmt.Errorf("system file does not exist: %s", display)
		}
		return []transferCandidate{candidate}, nil
	}

	workingDir = effectiveWorkingDir(workingDir)
	localPath := filepath.Join(workingDir, selector)
	var local transferCandidate
	var localExists bool
	if _, _, localPathErr := systemDisplay(home, localPath); localPathErr == nil {
		var candidateErr error
		local, localExists, candidateErr = candidateForSystemPath(localPath, manifest, home)
		if candidateErr != nil {
			return nil, candidateErr
		}
	}
	cleanSelector := filepath.ToSlash(filepath.Clean(selector))
	matches := make([]transferCandidate, 0, len(manifest.Files))
	for i, entry := range manifest.Files {
		checked, inspectErr := inspect(entry, library, home)
		if inspectErr != nil {
			return nil, inspectErr
		}
		systemPath := strings.TrimPrefix(entry.System, "~/")
		if checked.SystemOK && selectorMatches(cleanSelector, systemPath) {
			matches = append(matches, transferCandidate{Entry: entry, Managed: true, ManifestIndex: i})
		}
	}
	sort.Slice(matches, func(i, j int) bool { return matches[i].System < matches[j].System })
	if localExists {
		result := []transferCandidate{local}
		for _, candidate := range matches {
			if candidate.System != local.System {
				result = append(result, candidate)
			}
		}
		return result, nil
	}
	if len(matches) == 0 {
		return nil, fmt.Errorf("no system file matches %q", selector)
	}
	return matches, nil
}

func candidateForSystemPath(path string, manifest Manifest, home string) (transferCandidate, bool, error) {
	display, relative, err := systemDisplay(home, path)
	if err != nil {
		return transferCandidate{}, false, err
	}
	if err := rejectSymlinks(home, filepath.Clean(path)); err != nil {
		return transferCandidate{}, false, err
	}
	exists, err := regularOrMissing(filepath.Clean(path))
	if err != nil {
		return transferCandidate{}, false, err
	}
	if !exists {
		return transferCandidate{}, false, nil
	}
	for i, entry := range manifest.Files {
		if entry.System == display {
			return transferCandidate{Entry: entry, Managed: true, ManifestIndex: i}, true, nil
		}
	}
	return transferCandidate{Entry: Entry{Library: relative, System: display}}, true, nil
}

func libraryFiles(library string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(library, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == library {
			return nil
		}
		relative, err := filepath.Rel(library, path)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.ToSlash(relative) == manifestName {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		files = append(files, filepath.ToSlash(relative))
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

func validateNewMapping(entry Entry, manifest Manifest) error {
	libraryPath := filepath.ToSlash(filepath.Clean(entry.Library))
	for _, managed := range manifest.Files {
		if filepath.ToSlash(filepath.Clean(managed.Library)) == libraryPath || managed.System == entry.System {
			return fmt.Errorf("mapping conflicts with managed file: %s", managed.System)
		}
	}
	return nil
}

func selectorMatches(selector, path string) bool {
	path = filepath.ToSlash(filepath.Clean(path))
	return path == selector || filepath.Base(path) == selector || strings.HasSuffix(path, "/"+selector)
}

func explicitSelectorPath(selector, home string) (string, bool) {
	if strings.HasPrefix(selector, "~/") {
		return filepath.Join(home, strings.TrimPrefix(selector, "~/")), true
	}
	return selector, filepath.IsAbs(selector)
}

func effectiveWorkingDir(workingDir string) string {
	if workingDir != "" {
		return workingDir
	}
	workingDir, _ = os.Getwd()
	return workingDir
}

func relativeFilePath(root, path string) (string, bool) {
	relative, err := filepath.Rel(root, filepath.Clean(path))
	if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", false
	}
	return filepath.ToSlash(relative), true
}

func currentLibraryPath(library, workingDir, selector string) (string, bool) {
	if workingDir == "" {
		return "", false
	}
	return relativeFilePath(library, filepath.Join(workingDir, selector))
}

func candidateByLibrary(candidates []transferCandidate, libraryPath string) (transferCandidate, bool) {
	for _, candidate := range candidates {
		if filepath.ToSlash(filepath.Clean(candidate.Library)) == libraryPath {
			return candidate, true
		}
	}
	return transferCandidate{}, false
}

func candidateBySystem(candidates []transferCandidate, systemPath string) (transferCandidate, bool) {
	for _, candidate := range candidates {
		if candidate.System == systemPath {
			return candidate, true
		}
	}
	return transferCandidate{}, false
}

func moveLibraryCandidateFirst(candidates []transferCandidate, libraryPath string) bool {
	for i, candidate := range candidates {
		if filepath.ToSlash(filepath.Clean(candidate.Library)) == libraryPath {
			copy(candidates[1:i+1], candidates[:i])
			candidates[0] = candidate
			return true
		}
	}
	return false
}

func moveSystemCandidateFirst(candidates []transferCandidate, systemPath string) bool {
	for i, candidate := range candidates {
		if candidate.System == systemPath {
			copy(candidates[1:i+1], candidates[:i])
			candidates[0] = candidate
			return true
		}
	}
	return false
}

var errSelectionCancelled = errors.New("selection cancelled")

func (a App) chooseTransferCandidate(command string, candidates []transferCandidate) (transferCandidate, error) {
	if len(candidates) == 0 {
		return transferCandidate{}, errors.New("no matching files")
	}
	if len(candidates) == 1 {
		return candidates[0], nil
	}
	labels := make([]string, len(candidates))
	for i, candidate := range candidates {
		labels[i] = candidate.label(command)
	}
	input, inputOK := a.Stdin.(*os.File)
	output, outputOK := a.Stderr.(*os.File)
	if !inputOK || !outputOK || !term.IsTerminal(int(input.Fd())) || !term.IsTerminal(int(output.Fd())) {
		fmt.Fprintln(a.Stderr, "Multiple matches:")
		for _, label := range labels {
			fmt.Fprintln(a.Stderr, " ", label)
		}
		return transferCandidate{}, ambiguousError{matches: labels}
	}

	state, err := term.MakeRaw(int(input.Fd()))
	if err != nil {
		return transferCandidate{}, err
	}
	fmt.Fprint(a.Stderr, "\x1b[?25l")
	selected, selectErr := runTransferPicker(input, a.Stderr, labels)
	fmt.Fprint(a.Stderr, "\x1b[?25h")
	restoreErr := term.Restore(int(input.Fd()), state)
	if selectErr != nil {
		return transferCandidate{}, selectErr
	}
	if restoreErr != nil {
		return transferCandidate{}, restoreErr
	}
	return candidates[selected], nil
}

func runTransferPicker(input io.Reader, output io.Writer, labels []string) (int, error) {
	selected := 0
	if err := renderTransferPicker(output, labels, selected, false); err != nil {
		return 0, err
	}
	for {
		key := []byte{0}
		if _, err := io.ReadFull(input, key); err != nil {
			return 0, err
		}
		switch key[0] {
		case '\r', '\n':
			return selected, nil
		case 'q', 'Q', 3:
			return 0, errSelectionCancelled
		case 'k':
			if selected > 0 {
				selected--
				if err := renderTransferPicker(output, labels, selected, true); err != nil {
					return 0, err
				}
			}
		case 'j':
			if selected < len(labels)-1 {
				selected++
				if err := renderTransferPicker(output, labels, selected, true); err != nil {
					return 0, err
				}
			}
		case 0x1b:
			sequence := []byte{0, 0}
			if _, err := io.ReadFull(input, sequence); err != nil {
				return 0, err
			}
			previous := selected
			if sequence[0] == '[' && sequence[1] == 'A' && selected > 0 {
				selected--
			}
			if sequence[0] == '[' && sequence[1] == 'B' && selected < len(labels)-1 {
				selected++
			}
			if selected != previous {
				if err := renderTransferPicker(output, labels, selected, true); err != nil {
					return 0, err
				}
			}
		}
	}
}

func renderTransferPicker(output io.Writer, labels []string, selected int, redraw bool) error {
	if redraw {
		if _, err := fmt.Fprintf(output, "\x1b[%dA", len(labels)+2); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprint(output, "\r\x1b[2KMultiple matches:\n"); err != nil {
		return err
	}
	for i, label := range labels {
		marker := "  "
		if i == selected {
			marker = "• "
		}
		if _, err := fmt.Fprintf(output, "\r\x1b[2K%s%s\n", marker, label); err != nil {
			return err
		}
	}
	_, err := fmt.Fprint(output, "\r\x1b[2K↑/↓ move, enter select, q cancel\r\n")
	return err
}
