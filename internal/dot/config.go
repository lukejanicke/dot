package dot

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func configPath(home string) string {
	if root := os.Getenv("DOT_CONFIG_HOME"); root != "" {
		return filepath.Join(root, "config.toml")
	}
	if root := os.Getenv("XDG_CONFIG_HOME"); root != "" {
		return filepath.Join(root, "dot", "config.toml")
	}
	return filepath.Join(home, ".config", "dot", "config.toml")
}

func configRoot(home string) string {
	if root := os.Getenv("DOT_CONFIG_HOME"); root != "" {
		return root
	}
	if root := os.Getenv("XDG_CONFIG_HOME"); root != "" {
		return root
	}
	return home
}

func loadLibrary(home string) (string, error) {
	path := configPath(home)
	if err := rejectSymlinks(configRoot(home), path); err != nil {
		return "", err
	}
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return "", fmt.Errorf("no library configured; run: dot library PATH")
	}
	if err != nil {
		return "", err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		parts := strings.SplitN(strings.TrimSpace(scanner.Text()), "=", 2)
		if len(parts) == 2 && strings.TrimSpace(parts[0]) == "library" {
			value, err := strconv.Unquote(strings.TrimSpace(parts[1]))
			if err != nil {
				return "", fmt.Errorf("invalid library value in %s", path)
			}
			return value, nil
		}
	}
	return "", fmt.Errorf("no library configured; run: dot library PATH")
}

func saveLibrary(home, library string) error {
	path := configPath(home)
	if err := rejectSymlinks(configRoot(home), path); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := rejectSymlinks(configRoot(home), path); err != nil {
		return err
	}
	return atomicWriteFile(path, []byte("library = "+strconv.Quote(library)+"\n"), 0o644)
}
