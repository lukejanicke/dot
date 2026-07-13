package dot

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

func loadManifest(path string) (Manifest, error) {
	f, err := os.Open(path)
	if err != nil {
		return Manifest{}, err
	}
	defer f.Close()

	m := Manifest{Version: 1}
	var current *Entry
	scanner := bufio.NewScanner(f)
	for lineNo := 1; scanner.Scan(); lineNo++ {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if line == "[[file]]" {
			m.Files = append(m.Files, Entry{})
			current = &m.Files[len(m.Files)-1]
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			return Manifest{}, fmt.Errorf("%s:%d: expected key = value", path, lineNo)
		}
		key, raw := strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
		if key == "version" && current == nil {
			m.Version, err = strconv.Atoi(raw)
			if err != nil || m.Version != 1 {
				return Manifest{}, fmt.Errorf("%s:%d: unsupported manifest version", path, lineNo)
			}
			continue
		}
		if current == nil {
			return Manifest{}, fmt.Errorf("%s:%d: file field outside [[file]]", path, lineNo)
		}
		value, err := strconv.Unquote(raw)
		if err != nil {
			return Manifest{}, fmt.Errorf("%s:%d: value must be a quoted string", path, lineNo)
		}
		switch key {
		case "library":
			current.Library = value
		case "system":
			current.System = value
		case "state":
			current.State = State(value)
		default:
			return Manifest{}, fmt.Errorf("%s:%d: unknown key %q", path, lineNo, key)
		}
	}
	if err := scanner.Err(); err != nil {
		return Manifest{}, err
	}
	seenLibrary, seenSystem := map[string]bool{}, map[string]bool{}
	for i, entry := range m.Files {
		if entry.Library == "" || entry.System == "" {
			return Manifest{}, fmt.Errorf("%s: file %d requires library and system", path, i+1)
		}
		if seenLibrary[entry.Library] || seenSystem[entry.System] {
			return Manifest{}, fmt.Errorf("%s: duplicate file mapping for %q", path, entry.Library)
		}
		seenLibrary[entry.Library], seenSystem[entry.System] = true, true
	}
	return m, nil
}

func saveManifest(path string, m Manifest) error {
	sort.Slice(m.Files, func(i, j int) bool { return m.Files[i].Library < m.Files[j].Library })
	var b strings.Builder
	b.WriteString("version = 1\n")
	for _, entry := range m.Files {
		b.WriteString("\n[[file]]\n")
		fmt.Fprintf(&b, "library = %s\n", strconv.Quote(filepath.ToSlash(entry.Library)))
		fmt.Fprintf(&b, "system = %s\n", strconv.Quote(entry.System))
		fmt.Fprintf(&b, "state = %s\n", strconv.Quote(string(entry.State)))
	}
	return atomicWriteFile(path, []byte(b.String()), 0o644)
}

func createManifest(path string) error {
	if info, err := os.Lstat(path); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing to use symbolic link: %s", path)
		}
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	return saveManifest(path, Manifest{Version: 1})
}
